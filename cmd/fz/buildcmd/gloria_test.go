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
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProcessGloriaWritesExecutableELF(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "main.glo")
	output := filepath.Join(directory, "gloria.bin")
	if err := os.WriteFile(source, []byte("fn main() { return 7 }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := ProcessGloria(source, output); err != nil || result != 0 {
		t.Fatalf("ProcessGloria() = (%d, %v), want (0, nil)", result, err)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("output mode = %o, want executable", info.Mode().Perm())
	}
	err = exec.Command(output).Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 7 {
		t.Fatalf("standalone exit = %v, want status 7", err)
	}
}

func TestProcessGloriaStaticallyLinksCObject(t *testing.T) {
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler is unavailable")
	}
	if _, err := exec.LookPath("ld"); err != nil {
		t.Skip("system linker is unavailable")
	}
	directory := t.TempDir()
	exampleDirectory, err := filepath.Abs(filepath.Join("..", "..", "..", "examples", "gloria", "static_ffi"))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(exampleDirectory, "main.glo")
	cSource := filepath.Join(exampleDirectory, "math.c")
	cObject := filepath.Join(directory, "math.o")
	output := filepath.Join(directory, "gloria-ffi")
	compileC := exec.Command(compiler, "-c", "-ffreestanding", "-fno-pic", "-fno-stack-protector", "-o", cObject, cSource)
	if output, err := compileC.CombinedOutput(); err != nil {
		t.Fatalf("compile C object: %v\n%s", err, output)
	}
	if result, err := ProcessGloriaWithOptions(source, output, GloriaBuildOptions{LinkInputs: []string{cObject}}); err != nil || result != 0 {
		t.Fatalf("static Gloria link = (%d, %v), want (0, nil)", result, err)
	}
	command := exec.Command(output)
	err = command.Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 42 {
		t.Fatalf("statically linked Gloria exit = %v, want status 42", err)
	}
}

func TestProcessGloriaStaticallyLinksCFunctionPointer(t *testing.T) {
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("C compiler is unavailable")
	}
	if _, err := exec.LookPath("ld"); err != nil {
		t.Skip("system linker is unavailable")
	}
	directory := t.TempDir()
	exampleDirectory, err := filepath.Abs(filepath.Join("..", "..", "..", "examples", "gloria", "static_ffi"))
	if err != nil {
		t.Fatal(err)
	}
	cObject := filepath.Join(directory, "math.o")
	output := filepath.Join(directory, "gloria-ffi-pointer")
	compileC := exec.Command(compiler, "-c", "-ffreestanding", "-fno-pic", "-fno-stack-protector", "-o", cObject, filepath.Join(exampleDirectory, "math.c"))
	if output, err := compileC.CombinedOutput(); err != nil {
		t.Fatalf("compile C object: %v\n%s", err, output)
	}
	source := filepath.Join(directory, "pointer.glo")
	program := "extern fn external_sum(left: u64, right: u64) -> u64;\n" +
		"fn main() -> u64 {\n" +
		"    let external: fn_ptr<u64, u64 -> u64> = &external_sum\n" +
		"    return external(19, 23)\n" +
		"}\n"
	if err := os.WriteFile(source, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := ProcessGloriaWithOptions(source, output, GloriaBuildOptions{LinkInputs: []string{cObject}}); err != nil || result != 0 {
		t.Fatalf("static Gloria function-pointer link = (%d, %v), want (0, nil)", result, err)
	}
	err = exec.Command(output).Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 42 {
		t.Fatalf("statically linked Gloria function pointer exit = %v, want status 42", err)
	}
}
