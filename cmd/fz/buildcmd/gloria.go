/*
 * Copyright (c) 2026 forgezero-cli
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package buildcmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/forgezero-cli/ForgeZero/cmd/fz/stdio"

	"github.com/forgezero-cli/ForgeZero/internal/gloria"
	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func ProcessGloria(path string, outBin string, boundsChecks ...bool) (int, error) {
	options := GloriaBuildOptions{}
	if len(boundsChecks) != 0 {
		options.EnableBoundsChecks = boundsChecks[0]
	}
	return ProcessGloriaWithOptions(path, outBin, options)
}

type GloriaBuildOptions struct {
	EnableBoundsChecks bool
	Strict             bool
	LinkInputs         []string
}

func ProcessGloriaWithOptions(path string, outBin string, options GloriaBuildOptions) (int, error) {
	if filepath.Ext(path) != ".glo" {
		return 0, stdio.Errorf("Gloria file must have .glo extension!")
	}

	outName := outBin
	if outName == "" {
		outName = "gloria.bin"
	}
	compilerOptions := gloria.CompilerOptions{
		EnableBoundsChecks: options.EnableBoundsChecks,
		Strict:             options.Strict,
	}
	if len(options.LinkInputs) != 0 {
		object, err := gloria.EmitObjectFileWithOptions(path, compilerOptions)
		if err != nil {
			return 0, stdio.Errorf("Gloria compiler error: %v", err)
		}
		objectFile, err := os.CreateTemp("", "fz-gloria-*.o")
		if err != nil {
			return 0, stdio.Errorf("cannot create temporary Gloria object: %v", err)
		}
		objectPath := objectFile.Name()
		defer os.Remove(objectPath)
		if _, err := objectFile.Write(object); err != nil {
			_ = objectFile.Close()
			return 0, stdio.Errorf("cannot write temporary Gloria object: %v", err)
		}
		if err := objectFile.Close(); err != nil {
			return 0, stdio.Errorf("cannot close temporary Gloria object: %v", err)
		}
		arguments := []string{"-static", "-z", "noexecstack", "-e", "_start", "-o", outName, objectPath}
		arguments = append(arguments, options.LinkInputs...)
		command := exec.Command("ld", arguments...)
		linkerOutput, err := command.CombinedOutput()
		if err != nil {
			return 0, stdio.Errorf("static Gloria link failed: %v: %s", err, strings.TrimSpace(string(linkerOutput)))
		}
		if err := os.Chmod(outName, 0o700); err != nil {
			return 0, stdio.Errorf("cannot make standalone Gloria executable: %v", err)
		}
		stdio.WriteFmt(1, "[ForgeZero] Gloria successfully compiled to standalone executable: %s\n", outName)
		return 0, nil
	}

	machineCode, err := gloria.EmitFileWithOptions(path, compilerOptions)
	if err != nil {
		return 0, stdio.Errorf("Gloria compiler error: %v", err)
	}
	output := machineCode
	if outBin != "" {
		output, err = gloria.WrapLinuxAMD64ELF(machineCode)
		if err != nil {
			return 0, stdio.Errorf("cannot create standalone Gloria executable: %v", err)
		}
	}

	err = utils.SecureWriteFile(outName, output)
	if err != nil {
		return 0, stdio.Errorf("error writing output binary: %v", err)
	}
	if outBin != "" {
		if err := os.Chmod(outName, 0o700); err != nil {
			return 0, stdio.Errorf("cannot make standalone Gloria executable: %v", err)
		}
	}

	kind := "raw binary"
	if outBin != "" {
		kind = "standalone executable"
	}
	stdio.WriteFmt(1, "[ForgeZero] Gloria successfully compiled to %s: %s (%d bytes)\n", kind, outName, len(output))
	if outBin != "" {
		return 0, nil
	}
	result := utils.ExecRawRet(machineCode)
	return int(result & 0xff), nil
}
