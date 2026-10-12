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
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestStringConcatenationConstantAndRuntime(t *testing.T) {
	code, err := EmitFile("test_string_concat.glo")
	if err != nil {
		t.Fatal("compile string concatenation fixture: " + err.Error())
	}
	if copies := bytes.Count(code, []byte("Compile time")); copies != 1 {
		t.Fatalf("folded string appears %d times in the image, want once", copies)
	}
	if got := utils.ExecRawRet(code); got != 220 {
		t.Fatalf("string concatenation result = %d, want 220", got)
	}
}

func TestNativeAssertionReportsLocationAndExits102(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("standalone Gloria assertions require Linux/AMD64")
	}
	code, err := EmitFile("test_assertions.glo")
	if err != nil {
		t.Fatal("compile assertion fixture: " + err.Error())
	}
	executable, err := WrapLinuxAMD64ELF(code)
	if err != nil {
		t.Fatal("wrap assertion executable: " + err.Error())
	}
	path := filepath.Join(t.TempDir(), "assertions")
	if err := os.WriteFile(path, executable, 0o700); err != nil {
		t.Fatal("write assertion executable: " + err.Error())
	}
	output, err := exec.Command(path).CombinedOutput()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 102 {
		t.Fatalf("assertion exit = %v, output=%q; want status 102", err, output)
	}
	for _, expected := range []string{"test_assertions.glo:19: main: assertion failed", "expected assertion failure"} {
		if !strings.Contains(string(output), expected) {
			t.Fatalf("assertion output %q does not contain %q", output, expected)
		}
	}
}

func TestAssertionsCanBeStripped(t *testing.T) {
	code, err := EmitFileWithOptions("test_assertions.glo", CompilerOptions{DisableAssertions: true})
	if err != nil {
		t.Fatal("compile with assertions stripped: " + err.Error())
	}
	if bytes.Contains(code, []byte("expected assertion failure")) {
		t.Fatal("stripped assertion message remains in the generated image")
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("stripped assertion result = %d, want 0", result)
	}
}

func TestAssertionsWorkInsideControlFlow(t *testing.T) {
	source := `fn main() -> u64 {
	let mut index: u64 = 0
	if 1 {
		assert(1 == 1, "if assertion")
	}
	while index < 2 {
		assert(index < 2, "while assertion")
		index += 1
	}
	return index
}`
	code, err := Emit(source)
	if err != nil {
		t.Fatal("compile nested assertions: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 2 {
		t.Fatalf("nested assertion result = %d, want 2", result)
	}
}
