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
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestPhase6ArenaAllocationResetAndFree(t *testing.T) {
	code, err := EmitFile("phase6_arena_smoke.glo")
	if err != nil {
		t.Fatal("compile arena smoke program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 66 {
		t.Fatalf("arena allocation/reset result = %d, want 66", result)
	}
}

func TestPhase6DeferRunsInLIFOOrder(t *testing.T) {
	code, err := Emit(`fn main() {
	let mut value: u64 = 0
    defer { value = 1 }
    defer { value = 2 }
    return value
}`)
	if err != nil {
		t.Fatal("compile defer program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 1 {
		t.Fatalf("defer order result = %d, want 1", result)
	}
}

func TestPhase6DeferRunsAtNestedScopeExit(t *testing.T) {
	code, err := Emit(`fn main() {
    let zero: u64 = 0
	let mut value: u64 = 0
    if zero == zero {
        defer { value = 2 }
        value = 10
    }
    value += 4
    return value
}`)
	if err != nil {
		t.Fatal("compile nested defer program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 6 {
		t.Fatalf("nested defer result = %d, want 6", result)
	}
}

func TestPhase6DeferExpression(t *testing.T) {
	code, err := Emit(`fn main() {
	let mut value: u64 = 0
    defer value = 9
    value = 2
    return value
}`)
	if err != nil {
		t.Fatal("compile defer expression program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 9 {
		t.Fatalf("defer expression result = %d, want 9", result)
	}
}

func TestPhase6DeferRunsEveryRepeatIteration(t *testing.T) {
	code, err := Emit(`fn main() {
    let mut value: u64 = 0
    repeat 3 {
        defer { value += 1 }
    }
    return value
}`)
	if err != nil {
		t.Fatal("compile repeat defer program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 3 {
		t.Fatalf("repeat defer result = %d, want 3", result)
	}
}

func TestPhase6DeferSurvivesFiberYield(t *testing.T) {
	code, err := Emit(`fn main() {
    let mut value: u64 = 0
    fiber {
        defer { value = 7 }
        yield
    }
	yield
	yield
    return value
}`)
	if err != nil {
		t.Fatal("compile defer/yield program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 7 {
		t.Fatalf("defer after fiber yield = %d, want 7", result)
	}
}

func TestPhase6Mutability(t *testing.T) {
	if _, err := Emit(`fn main() {
    let value: u64 = 1
    value = 2
    return value
}`); err == nil {
		t.Fatal("assignment to immutable local was accepted")
	}
	code, err := Emit(`fn main() {
    let mut value: u64 = 1
    value = 2
    return value
}`)
	if err != nil {
		t.Fatal("compile mutable local program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 2 {
		t.Fatalf("mutable local result = %d, want 2", result)
	}
}

func TestPhase6FatStringSliceAndLength(t *testing.T) {
	code, err := Emit(`fn main() {
    let text: str = "hello"
	let start: u64 = 1
	let end: u64 = 4
	let part: str = text[start..end]
    let length: u64 = part.len
    return length
}`)
	if err != nil {
		t.Fatal("compile fat string slice program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 3 {
		t.Fatalf("fat string slice length = %d, want 3", result)
	}
}

func TestPhase6RegisterMappedAssembly(t *testing.T) {
	code, err := Emit(`fn main() {
	let left: u64 = 17
	let right: u64 = 25
	let mut result: u64 = 0
	@asm(in: left -> rax, right -> rbx, out: rcx -> result) {
		"add rax, rbx"
		"mov rcx, rax"
	}
	return result
}`)
	if err != nil {
		t.Fatal("compile register-mapped assembly: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("register-mapped assembly result = %d, want 42", result)
	}
}

func TestPhase6MultipleReturnDestructuring(t *testing.T) {
	code, err := Emit(`fn get_pair() -> (u64, str) {
    return 42, "ok"
}
fn main() {
    let (number, text) = get_pair()
    let length: u64 = text.len
    return number + length
}`)
	if err != nil {
		t.Fatal("compile multiple return program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 44 {
		t.Fatalf("multiple return result = %d, want 44", result)
	}
}

func TestPhase6ArithmeticFixture(t *testing.T) {
	code, err := EmitFile("test_arithmetic.glo")
	if err != nil {
		t.Fatal("compile arithmetic fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 4 {
		t.Fatalf("arithmetic fixture result = %d, want 4", result)
	}
	floatCode, err := Emit(`fn main(left: f32, right: f32) -> f32 {
    let sum: f32 = left + right
    let difference: f32 = left - right
    let product: f32 = sum * difference
    let quotient: f32 = product / right
    return quotient % left
}`)
	if err != nil {
		t.Fatal("compile f32 arithmetic: " + err.Error())
	}
	for _, instruction := range [][]byte{
		{0xF3, 0x0F, 0x58, 0xC1},
		{0xF3, 0x0F, 0x5C, 0xC1},
		{0xF3, 0x0F, 0x59, 0xC1},
		{0xF3, 0x0F, 0x5E, 0xC1},
		{0xD9, 0xF8},
	} {
		if !bytes.Contains(floatCode, instruction) {
			t.Fatalf("arithmetic fixture is missing f32 instruction % X", instruction)
		}
	}
}

func TestPhase6ReturnHandlingFixture(t *testing.T) {
	_, err := EmitFile("test_return_handling.glo")
	requireDiagnostic(t, err, "Syntax", "unexpected token 'let' after return")

	code, err := Emit(`fn answer() -> u64 {
    return 42
}
fn main() {
    let value: u64 = answer()
    return value
}`)
	if err != nil {
		t.Fatal("compile return handling program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("return handling result = %d, want 42", result)
	}
}

func TestPhase6WorkspaceProgramsCompile(t *testing.T) {
	for _, path := range []string{
		"server.glo",
		"../../cmd/telemetry_server/main.glo",
		"../../cmd/telemetry_agent/main.glo",
	} {
		if _, err := EmitFile(path); err != nil {
			t.Errorf("compile %s: %v", path, err)
		}
	}
}

func TestPhase6FatStringFunctionABI(t *testing.T) {
	code, err := Emit(`fn identity(value: str) -> str {
    return value
}
fn main() {
    let text: str = identity("cat")
	let length: u64 = text.len
	return length
}`)
	if err != nil {
		t.Fatal("compile fat string ABI program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 3 {
		t.Fatalf("fat string ABI length = %d, want 3", result)
	}
}

func TestPhase6ComptimeFNV1a(t *testing.T) {
	code, err := Emit(`fn main() {
    let hash: u64 = comptime fnv1a("a")
    return hash
}`)
	if err != nil {
		t.Fatal("compile comptime hash program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 12638187200555641996 {
		t.Fatalf("comptime FNV-1a hash = %d, want %d", result, uint64(12638187200555641996))
	}
}

func TestPhase6ComptimeArithmetic(t *testing.T) {
	code, err := Emit(`fn main() {
    let value: u64 = comptime { 7 * 6 }
    return value
}`)
	if err != nil {
		t.Fatal("compile comptime arithmetic program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("comptime arithmetic result = %d, want 42", result)
	}
}

func TestPhase6U8ArithmeticWrapsAtByteWidth(t *testing.T) {
	code, err := Emit(`fn main() {
    let mut value: u8 = 255
    value += 1
    return value
}`)
	if err != nil {
		t.Fatal("compile u8 arithmetic program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("u8 arithmetic result = %d, want 0", result)
	}
}

func TestPhase6U8LocalAssignment(t *testing.T) {
	code, err := Emit(`fn main() {
    let source: u8 = 41
    let mut target: u8 = 0
    target = source
    target += 1
    return target
}`)
	if err != nil {
		t.Fatal("compile u8 local assignment program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("u8 local assignment result = %d, want 42", result)
	}
}

func TestPhase6U8WhileCondition(t *testing.T) {
	code, err := Emit(`fn main() {
    let mut condition: u8 = 1
    while condition {
        condition -= 1
    }
    return condition
}`)
	if err != nil {
		t.Fatal("compile u8 while condition program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("u8 while result = %d, want 0", result)
	}
}

func TestPhase6WhileFunctionCallAssignment(t *testing.T) {
	code, err := Emit(`fn decrement(value: u64) -> u64 {
    return value - 1
}
fn main() {
    let mut count: u64 = 2
    while count {
        count = decrement(count)
    }
    return count
}`)
	if err != nil {
		t.Fatal("compile while function-call assignment: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("while function-call assignment result = %d, want 0", result)
	}
}

func TestPhase6MemoryIntrinsics(t *testing.T) {
	code, err := EmitFile("phase6_memory_smoke.glo")
	if err != nil {
		t.Fatal("compile memory intrinsic program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("memory comparison result = %d, want 0", result)
	}
}

func TestPhase6PackedStructLayout(t *testing.T) {
	code, err := Emit(`@packed struct Header {
    tag: u8,
    count: u64
}
fn main() {
	let size: u64 = sizeof(Header)
	return size
}`)
	if err != nil {
		t.Fatal("compile packed struct program: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 9 {
		t.Fatalf("packed struct size = %d, want 9", result)
	}
}

func FuzzGloriaEmitDoesNotPanic(f *testing.F) {
	f.Add("fn main() { return 0 }")
	f.Add("fn main() { let value: u8 = 255; return value }")
	f.Add("@packed struct Header { tag: u8, count: u64 } fn main() { return sizeof(Header) }")
	f.Fuzz(func(t *testing.T, source string) {
		_, _ = Emit(source)
	})
}
