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
	"os"
	"strconv"
	"strings"
	"testing"
)

func requireDiagnostic(t *testing.T, err error, category, message string) {
	t.Helper()
	if err == nil {
		t.Fatal("invalid Gloria source compiled successfully")
	}
	text := err.Error()
	for _, expected := range []string{"[" + category + " Error]", message, "^"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("diagnostic %q does not contain %q", text, expected)
		}
	}
	header := strings.SplitN(text, "\n", 2)[0]
	fields := strings.Fields(header)
	if len(fields) < 3 {
		t.Fatalf("diagnostic header has no location: %q", header)
	}
	location := strings.Split(fields[2], ":")
	if len(location) < 3 {
		t.Fatalf("diagnostic header has no line and column: %q", header)
	}
	line, lineErr := strconv.Atoi(location[1])
	column, columnErr := strconv.Atoi(location[2])
	if lineErr != nil || columnErr != nil || line < 1 || column < 1 {
		t.Fatalf("diagnostic contains invalid line/column: %q", header)
	}
}

func TestInvalidSyntaxRejectsTrailingFixtureJunk(t *testing.T) {
	source := `fn reader() {
    let message = "HELLO"
    unsafe {
        let first: u8 = peek(message)
        return first
    }
}
;fdsfsffdsfdsf

fdsffsdf
fn duplicate() {
    let message = "HELLO"
    print(message)
}`
	_, err := Emit(source)
	requireDiagnostic(t, err, "Syntax", "unexpected token ';'")
}

func TestInvalidSyntaxRejectsWorkspaceTestStringFixture(t *testing.T) {
	validSource, err := os.ReadFile("test_string.glo")
	if err != nil {
		t.Fatal("read test_string.glo: " + err.Error())
	}
	source := string(validSource) + "\n;fdsfsffdsfdsf\n\nfdsffsdf\n"
	_, err = EmitWithOptions(source, CompilerOptions{Filename: "test_string.glo"})
	if err == nil {
		t.Fatal("malformed test_string.glo compiled successfully")
	}
	requireDiagnostic(t, err, "Syntax", "unexpected token ';'")
	if !strings.Contains(err.Error(), "test_string.glo") {
		t.Fatalf("diagnostic does not identify test_string.glo: %v", err)
	}
}

func TestWorkspaceTestStringFixtureRemainsValid(t *testing.T) {
	if _, err := EmitFile("test_string.glo"); err != nil {
		t.Fatalf("valid test_string.glo failed to compile: %v", err)
	}
}

func TestInvalidSyntaxReportsLexicalFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		source  string
		message string
	}{
		{name: "unknown character", source: "fn main() { # }", message: "unexpected character"},
		{name: "unclosed string", source: "fn main() { let text = \"hello", message: "unclosed string literal"},
		{name: "unclosed comment", source: "fn main() { /* open", message: "unclosed block comment"},
		{name: "invalid hex", source: "fn main() { let value = 0xG }", message: "hexadecimal integer requires"},
		{name: "range outside slice", source: "fn main() { let value = 123..45 }", message: "range '..' is only valid inside a slice"},
		{name: "NUL byte", source: "fn main() {\x00 return 0 }", message: "unexpected NUL byte"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Emit(test.source)
			requireDiagnostic(t, err, "Lexical", test.message)
		})
	}
}

func TestInvalidSyntaxReportsUnclosedFunction(t *testing.T) {
	_, err := Emit("fn main() {\n    return 0\n")
	requireDiagnostic(t, err, "Syntax", "unexpected EOF inside function body")
}

func TestCompilerReportsErrorsAcrossFunctions(t *testing.T) {
	source := `fn first() -> u64 { return missing }
fn second() -> u64 { return absent }
fn main() {
	let first_value: u64 = first()
	let second_value: u64 = second()
	return first_value + second_value
}`
	_, err := Emit(source)
	if err == nil {
		t.Fatal("invalid functions compiled successfully")
	}
	for _, expected := range []string{"variable 'missing' is not declared", "variable 'absent' is not declared"} {
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("combined diagnostics %q do not contain %q", err, expected)
		}
	}
}

func TestCompilerRecoversAcrossStatements(t *testing.T) {
	source := `fn main() {
    let first = missing;
    let second = absent;
    return 0
}`
	_, err := Emit(source)
	if err == nil {
		t.Fatal("invalid statements compiled successfully")
	}
	for _, expected := range []string{"variable 'missing' is not declared", "variable 'absent' is not declared"} {
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("recovered diagnostics %q do not contain %q", err, expected)
		}
	}
}

func TestCompilerRecoversAtClosingBraces(t *testing.T) {
	source := `fn main() {
    let enabled: u64 = 1
    if enabled { let first = missing; }
    if enabled { let second = absent; }
    return 0
}`
	_, err := Emit(source)
	if err == nil {
		t.Fatal("invalid block statements compiled successfully")
	}
	for _, expected := range []string{"variable 'missing' is not declared", "variable 'absent' is not declared"} {
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("recovered diagnostics %q do not contain %q", err, expected)
		}
	}
}

func TestInvalidSyntaxRejectsTokensAfterReturn(t *testing.T) {
	_, err := Emit("fn main() {\n    return 0\n    stray_identifier\n}")
	requireDiagnostic(t, err, "Syntax", "unexpected token 'stray_identifier'")
}

func TestInvalidSyntaxRejectsMisplacedTokensInControlFlow(t *testing.T) {
	for _, source := range []string{
		"fn main() { let a = 1 let b = 1 if a == b { ) } return 0 }",
		"fn main() { let mut a = 1 let b = 1 if a == b { a = 2 } else { ] } return 0 }",
		"fn main() { let condition = 1 while condition { ) } return 0 }",
	} {
		_, err := Emit(source)
		if err == nil {
			t.Fatalf("invalid control-flow body compiled: %s", source)
		}
		if !strings.Contains(err.Error(), "[Syntax Error]") || !strings.Contains(err.Error(), "^") {
			t.Fatalf("control-flow diagnostic lacks syntax location: %v", err)
		}
	}
}

func FuzzGloriaCompilerDoesNotPanic(f *testing.F) {
	for _, seed := range []string{
		"return 0",
		"let value: u64 = 1 + 2 * 3 return value",
		"if value == other { return value }",
		"unsafe { let value: ptr<u8> = null }",
		"fn nested() { return 1 }",
		"} {{{ + * / % , ;",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 4096 {
			t.Skip()
		}
		_, _ = EmitWithOptions("fn main() {\n"+body+"\n}", CompilerOptions{Filename: "fuzz.glo"})
	})
}
