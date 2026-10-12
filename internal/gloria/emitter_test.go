//go:build linux
// +build linux

/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestGloriaRegisterCarnage(t *testing.T) {
	src := `

	fn main() {
    let x = 10
    let y = 5

    print("hello")
    return add(x, y)
}

fn add(a, b) {
    return a + b
}



`

	code, err := Emit(src)
	if err != nil {
		t.Fatalf("Compiler error: %v", err)
	}

	out := utils.ExecRawRet(code)

	result := int(out)
	expected := 15
	if result != expected {

		t.Errorf("Unexpected result: got %d, want %d", result, expected)
	}

	t.Logf("Gloria Register Carnage success! Result: %d, Machine code size: %d bytes", out, len(code))
}

func TestGloriaWhile(t *testing.T) {
	src := `
	fn main() {
		let mut running = 3
		while running {
			print("x")
			running -= 1
		}
		return running
	}
	`

	code, err := Emit(src)
	if err != nil {
		t.Fatalf("compiler err: %v", err)
	}

	out := utils.ExecRawRet(code)
	result := int(out)
	expected := 0
	if result != expected {
		t.Errorf("unexpected result: got %d, want %d", result, expected)
	}
}

func TestGloriaMath(t *testing.T) {

	src := `
	fn main() {
		let a = 150
		let b = 20

		return a - b
	}
	`

	code, err := Emit(src)
	if err != nil {
		t.Fatalf("compiler error: %v", err)
	}

	out := utils.ExecRawRet(code)

	result := int(out)

	expected := 130

	if result != expected {
		t.Errorf("unexpected result: got %d, want %d", result, expected)
	}

	t.Logf("gloria test math success! result: %d. Machine code size: %d bytes", out, len(code))
}

func TestGloriaPrint(t *testing.T) {
	src := `
	fn main() {
		let greeting = "hello "
		let answer: u64 = 42
		let zero: u64 = 0
		let maximum: u64 = 18446744073709551615
		print(greeting, answer, " world ", zero, " ", maximum, " ", 0x2A)
	}
	`

	code, err := Emit(src)
	if err != nil {
		t.Fatalf("compiler err: %v", err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}

	stdoutFd := int(os.Stdout.Fd())
	clonedStdoutFd, err := syscall.Dup(stdoutFd)
	if err != nil {
		t.Fatalf("failed to clone stdout fd: %v", err)
	}

	err = unix.Dup2(int(w.Fd()), stdoutFd)
	if err != nil {
		t.Fatalf("failed to redirect stdout fd: %v", err)
	}

	outChan := make(chan string)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		outChan <- buf.String()
	}()

	utils.ExecRawRet(code)

	w.Close()
	_ = unix.Dup2(clonedStdoutFd, stdoutFd)
	_ = syscall.Close(clonedStdoutFd)

	result := <-outChan
	expected := "hello 42 world 0 18446744073709551615 42"

	if result != expected {
		t.Errorf("unexpected result: got %q, want %q", result, expected)
	}
}

func TestEmitBuiltinCallRejectsOutOfRangeImmediates(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "port too large", args: []string{"65536", "1"}},
		{name: "data too large", args: []string{"1", "256"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := emitBuiltinCall(nil, "out8", tt.args, &compilerState{})
			if err == nil {
				t.Fatalf("emitBuiltinCall(%q) expected error for out-of-range immediate", tt.args)
			}
		})
	}
}

func TestLexerUnsafeAndHexTokens(t *testing.T) {
	source := "unsafe 0xB8 255"
	lexer := NewLexer(source)
	want := []struct {
		tokenType TokenType
		literal   string
	}{
		{UNSAFE, "unsafe"},
		{INT, "0xB8"},
		{INT, "255"},
		{EOF, ""},
	}
	for _, expected := range want {
		got := lexer.NextToken()
		if got.Type != expected.tokenType || got.Literal(source) != expected.literal {
			t.Fatalf("token = (%s, %q), want (%s, %q)", got.Type, got.Literal(source), expected.tokenType, expected.literal)
		}
	}
}

func TestLexerFileIOOperators(t *testing.T) {
	source := ">> |?"
	lexer := NewLexer(source)
	for _, expected := range []TokenType{SHIFT_RIGHT, PIPE_QUESTION, EOF} {
		if token := lexer.NextToken(); token.Type != expected {
			t.Fatalf("token = %s, want %s", token.Type, expected)
		}
	}
}

func TestLexerRepeatKeyword(t *testing.T) {
	source := "repeat 4 as index {}"
	lexer := NewLexer(source)
	if token := lexer.NextToken(); token.Type != REPEAT {
		t.Fatalf("repeat token = %s, want REPEAT", token.Type)
	}
}

func TestEmitInlineOpcodes(t *testing.T) {
	source := "asm(0xB8, 42, 0, 0, 0)"
	lexer := NewLexer(source)
	if lexer.NextToken().Literal(source) != "asm" {
		t.Fatal("expected asm identifier")
	}
	opcodes, err := emitInlineOpcodes(lexer.NextToken, source)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0xB8, 42, 0, 0, 0}
	if !bytes.Equal(opcodes, want) {
		t.Fatalf("opcodes = %x, want %x", opcodes, want)
	}
}

func TestEmitInlineOpcodesRejectsInvalidBytes(t *testing.T) {
	for _, source := range []string{"asm(256)", "asm(0xGG)", "asm()", "asm(1 2)"} {
		t.Run(source, func(t *testing.T) {
			lexer := NewLexer(source)
			lexer.NextToken()
			if _, err := emitInlineOpcodes(lexer.NextToken, source); err == nil {
				t.Fatalf("expected invalid asm bytes to fail: %s", source)
			}
		})
	}
}

func TestEmitRequiresUnsafeForInlineOpcodesAndMemory(t *testing.T) {
	for _, source := range []string{
		"fn main() { asm(0x90) return 0 }",
		"fn main() { let address = 1 let value = peek(address) return value }",
		"fn main() { poke(1, 2) return 0 }",
	} {
		t.Run(source, func(t *testing.T) {
			if _, err := Emit(source); err == nil {
				t.Fatalf("unsafe operation compiled without unsafe scope: %s", source)
			}
		})
	}
}

func TestEmitInlineOpcodesInsideUnsafe(t *testing.T) {
	source := "fn main() { unsafe { asm(0x90) } return 7 }"
	code, err := Emit(source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(code, []byte{0x90}) {
		t.Fatal("inline opcode was not emitted")
	}
}

func TestEmitAllowsPointerOperationsInsideUnsafe(t *testing.T) {
	source := "fn main() { let address: ptr<u8> = 1 unsafe { let value: u8 = deref(address) poke(address, value) } return 0 }"
	if _, err := Emit(source); err != nil {
		t.Fatal(err)
	}
}

func TestEmitCStructLayoutConstants(t *testing.T) {
	source := "struct Header { tag: u8, count: u32, next: ptr<u8> } fn main() { let size = sizeof(Header) let offset = offsetof(Header, count) return size + offset }"
	code, err := Emit(source)
	if err != nil {
		t.Fatal(err)
	}
	if got := utils.ExecRawRet(code); got != 20 {
		t.Fatalf("struct size plus field offset = %d, want 20", got)
	}
}

func TestEmitStructRejectsDuplicateField(t *testing.T) {
	source := "struct Bad { value: u8, value: u32 } fn main() { return 0 }"
	if _, err := Emit(source); err == nil {
		t.Fatal("duplicate struct field accepted")
	}
}

func TestEmitRejectsImplicitTypeConversions(t *testing.T) {
	for _, source := range []string{
		"fn main() { let small: u8 = 256 return 0 }",
		"fn main() { let small: u8 = 1 let wide: u32 = small return wide }",
		"fn main() { let address: ptr<u8> = 0 return 0 }",
	} {
		t.Run(source, func(t *testing.T) {
			if _, err := Emit(source); err == nil {
				t.Fatalf("invalid typed program compiled: %s", source)
			}
		})
	}
}

func TestEmitExplicitIntegerCast(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		want   uint64
	}{
		{
			name: "widen and use in arithmetic",
			source: `fn main() {
    let small: u8 = 2
    let wide: u64 = small as u64 + 3
    return wide
}`,
			want: 5,
		},
		{
			name: "narrow explicitly",
			source: `fn main() {
    let wide: u64 = 300
    let narrow: u8 = wide as u8
    return narrow
}`,
			want: 44,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, err := Emit(test.source)
			if err != nil {
				t.Fatal("compile explicit integer cast: " + err.Error())
			}
			if result := utils.ExecRawRet(code); result != test.want {
				t.Fatalf("explicit integer cast result = %d, want %d", result, test.want)
			}
		})
	}

	if _, err := Emit(`fn main(address: ptr<u8>) {
    let converted: ptr<u16> = address as ptr<u16>
    return 0
}`); err == nil || !strings.Contains(err.Error(), "pointer casts require an unsafe block") {
		t.Fatalf("safe pointer cast error = %v, want unsafe-block diagnostic", err)
	}
	if _, err := Emit(`fn main(address: ptr<u8>) {
    unsafe {
        let converted: ptr<u16> = address as ptr<u16>
    }
    return 0
}`); err != nil {
		t.Fatal("compile unsafe pointer cast: " + err.Error())
	}
	if _, err := Emit(`fn main(value: u64) -> f32 {
    return value as f32
}`); err == nil || !strings.Contains(err.Error(), "u64 to f32 casts are not supported") {
		t.Fatalf("u64-to-f32 cast error = %v, want unsupported-conversion diagnostic", err)
	}
	for _, test := range []struct {
		source      string
		instruction []byte
	}{
		{
			source: `fn main(value: u32) -> f32 {
    return value as f32
}`,
			instruction: []byte{0xF3, 0x48, 0x0F, 0x2A, 0xC0},
		},
		{
			source: `fn main(value: f32) -> u32 {
    return value as u32
}`,
			instruction: []byte{0xF3, 0x0F, 0x2C, 0xC0},
		},
	} {
		code, err := Emit(test.source)
		if err != nil {
			t.Fatal("compile explicit f32 cast: " + err.Error())
		}
		if !bytes.Contains(code, test.instruction) {
			t.Fatalf("cast code is missing instruction % X", test.instruction)
		}
	}
}

func TestEmitF32Literal(t *testing.T) {
	code, err := Emit(`fn main() -> f32 {
	let value = 3.14 + 1.0 * 2.0
	return value
}`)
	if err != nil {
		t.Fatal("compile f32 literal: " + err.Error())
	}
	if !bytes.Contains(code, []byte{0x66, 0x0F, 0x6E, 0xC0}) {
		t.Fatal("f32 literal was not loaded into an XMM register")
	}
}

func TestEmitRejectsUnsafeRegisterPins(t *testing.T) {
	for _, source := range []string{
		"fn main() { let @r12 first: u64 = 1 let @r12 second: u64 = 2 return first }",
		"fn main() { let @rax value: u64 = 1 let other = 2 return value }",
		"fn main() { let @rbx value: u64 = 1 unsafe { raw { 0x90 } } return value }",
	} {
		t.Run(source, func(t *testing.T) {
			if _, err := Emit(source); err == nil {
				t.Fatalf("unsafe register pin compiled: %s", source)
			}
		})
	}
}

func TestEmitRejectsUnknownPrintVariable(t *testing.T) {
	if _, err := Emit("fn main() { print(missing) return 0 }"); err == nil {
		t.Fatal("print accepted an unknown variable")
	}
}

func TestEmitModuleOmitsPrivateSymbols(t *testing.T) {
	source := "public { struct Visible { value: u64 } const LIMIT: u16 = 12 fn exposed() { return 1 } } private { struct Hidden { value: u8 } const SECRET: u8 = 9 fn local() { return 2 } } fn main() { return local() }"
	_, symbols, err := EmitModule(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := symbols.Functions["exposed"]; !exists {
		t.Fatal("public function missing from module symbols")
	}
	if _, exists := symbols.Functions["local"]; exists {
		t.Fatal("private function exported")
	}
	if symbols.Types["Visible"] != 8 {
		t.Fatalf("public type size = %d, want 8", symbols.Types["Visible"])
	}
	if _, exists := symbols.Types["Hidden"]; exists {
		t.Fatal("private type exported")
	}
	if symbols.Constants["LIMIT"] != 12 || symbols.ConstantTypes["LIMIT"] != "u16" {
		t.Fatal("public constant missing or has incorrect type")
	}
	if _, exists := symbols.Constants["SECRET"]; exists {
		t.Fatal("private constant exported")
	}
}

func TestEmitRemovesUnreachableFunctions(t *testing.T) {
	withoutDead := `fn main() { return 7 }`
	withDead := `fn main() { return 7 } fn unused() { return 999 }`
	base, err := Emit(withoutDead)
	if err != nil {
		t.Fatal(err)
	}
	optimized, err := Emit(withDead)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(optimized, base) {
		t.Fatalf("unreachable function changed output size: got %d bytes, want %d", len(optimized), len(base))
	}
}

func TestEmitFileRejectsPrivateImportsAndCycles(t *testing.T) {
	t.Run("private symbol", func(t *testing.T) {
		dir := t.TempDir()
		libraryPath := filepath.Join(dir, "library.glo")
		mainPath := filepath.Join(dir, "main.glo")
		if err := os.WriteFile(libraryPath, []byte("private { fn hidden() { return 9 } }"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mainPath, []byte("module \"library.glo\" fn main() { return hidden() }"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := EmitFile(mainPath); err == nil {
			t.Fatal("consumer accessed a private library function")
		}
	})

	t.Run("cycle", func(t *testing.T) {
		dir := t.TempDir()
		firstPath := filepath.Join(dir, "first.glo")
		secondPath := filepath.Join(dir, "second.glo")
		if err := os.WriteFile(firstPath, []byte("module \"second.glo\" fn main() { return 0 }"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(secondPath, []byte("module \"first.glo\" fn helper() { return 1 }"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := EmitFile(firstPath); err == nil {
			t.Fatal("cyclic module imports compiled")
		}
	})
}
