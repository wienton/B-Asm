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
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

import (
	"bytes"
	"io"
	"os"
	"syscall"
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
	"golang.org/x/sys/unix"
)

func TestGloriaFiberInterleaving(t *testing.T) {
	code, err := EmitFile("concurrency_smoke.glo")
	if err != nil {
		t.Fatal("compile fiber smoke test: " + err.Error())
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := int(os.Stdout.Fd())
	saved, err := syscall.Dup(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Dup2(int(writer.Fd()), stdout); err != nil {
		t.Fatal(err)
	}
	outputChannel := make(chan string, 1)
	go func() {
		var output bytes.Buffer
		_, _ = io.Copy(&output, reader)
		outputChannel <- output.String()
	}()
	result := utils.ExecRawRet(code)
	_ = writer.Close()
	_ = unix.Dup2(saved, stdout)
	_ = syscall.Close(saved)
	output := <-outputChannel
	_ = reader.Close()
	if result != 5 {
		t.Fatalf("fiber shared result = %d, want 5", result)
	}
	if output != "BACDE" {
		t.Fatalf("fiber output = %q, want %q", output, "BACDE")
	}
}

func TestGloriaFiberLocalsSurviveYield(t *testing.T) {
	code, err := EmitFile("test_fiber_locals.glo")
	if err != nil {
		t.Fatal("compile fiber-local persistence test: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 52 {
		t.Fatalf("fiber-local persistence result = %d, want 52", result)
	}
}

func TestGloriaSleepSecZero(t *testing.T) {
	code, err := EmitFile("time_smoke.glo")
	if err != nil {
		t.Fatal("compile sleep_sec smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("sleep_sec(0) = %d, want 0", result)
	}
}
