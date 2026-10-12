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
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestLogicalConditionsShortCircuit(t *testing.T) {
	code, err := Emit(`fn bomb() -> u64 {
    unsafe { syscall(60, 73) }
    return 1
}
fn truth() -> u64 { return 1 }
fn main() {
    let zero: u64 = 0
    let one: u64 = 1
    if zero && bomb() { return 2 }
	if one || bomb() {}
    if one && truth() { return 7 }
    if !(zero || one) { return 3 }
    return 4
}`)
	if err != nil {
		t.Fatal("compile short-circuit conditions: " + err.Error())
	}
	if got := utils.ExecRawRet(code); got != 7 {
		t.Fatalf("short-circuit result = %d, want 7", got)
	}
}

func TestDoubleNegationMatchesCondition(t *testing.T) {
	doubleNegation, err := Emit(`fn main() {
    let value: u64 = 1
    if !!value { return 7 }
    return 3
}`)
	if err != nil {
		t.Fatal("compile double negation: " + err.Error())
	}
	singleCondition, err := Emit(`fn main() {
    let value: u64 = 1
    if value { return 7 }
    return 3
}`)
	if err != nil {
		t.Fatal("compile single condition: " + err.Error())
	}
	if len(doubleNegation) != len(singleCondition) {
		t.Fatalf("double-negation code size = %d, single-condition code size = %d", len(doubleNegation), len(singleCondition))
	}
	if result := utils.ExecRawRet(doubleNegation); result != 7 {
		t.Fatalf("double-negation result = %d, want 7", result)
	}
}

func TestLexerLogicalOperators(t *testing.T) {
	lexer := NewLexer("left && right || !other")
	want := []TokenType{IDENT, LOGICAL_AND, IDENT, LOGICAL_OR, BANG, IDENT, EOF}
	for _, expected := range want {
		if token := lexer.NextToken(); token.Type != expected {
			t.Fatalf("token = %s, want %s", token.Type, expected)
		}
	}
}

func TestWhileLogicalCondition(t *testing.T) {
	code, err := Emit(`fn is_ready() -> u64 { return 1 }
fn main() {
    let mut remaining: u64 = 3
    let mut iterations: u64 = 0
    while remaining && is_ready() {
        iterations += 1
        remaining -= 1
    }
    return iterations
}`)
	if err != nil {
		t.Fatal("compile logical while condition: " + err.Error())
	}
	if got := utils.ExecRawRet(code); got != 3 {
		t.Fatalf("logical while result = %d, want 3", got)
	}
}
