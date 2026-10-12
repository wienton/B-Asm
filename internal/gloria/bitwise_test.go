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

func TestBitwiseExpressionsAcrossIntegerWidths(t *testing.T) {
	for _, test := range []struct {
		name   string
		typeOf string
		value  string
		shift  string
		want   uint64
	}{
		{name: "u8", typeOf: "u8", value: "0xAA", shift: "4", want: 86},
		{name: "u16", typeOf: "u16", value: "0xA55A", shift: "12", want: 182},
		{name: "u32", typeOf: "u32", value: "0xA5A55A5A", shift: "28", want: 182},
		{name: "u64", typeOf: "u64", value: "0xA5A55A5A5A5AA5A5", shift: "60", want: 76},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `fn main() {
    let bits: ` + test.typeOf + ` = ` + test.value + `
    let mask: ` + test.typeOf + ` = 0x7f
    let result: ` + test.typeOf + ` = (((bits & mask) << 1) | ((~bits) >> ` + test.shift + `)) ^ 3
    return result
}`
			code, err := Emit(source)
			if err != nil {
				t.Fatal("compile bitwise expression: " + err.Error())
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("bitwise result = %d, want %d", got, test.want)
			}
		})
	}
}

func TestLexerBitwiseOperators(t *testing.T) {
	lexer := NewLexer("value << 1 >> 2 & 3 ^ 4 | 5 ~")
	want := []TokenType{IDENT, SHIFT_LEFT, INT, SHIFT_RIGHT, INT, AMP, INT, CARET, INT, PIPE, INT, TILDE, EOF}
	for _, expected := range want {
		if token := lexer.NextToken(); token.Type != expected {
			t.Fatalf("token = %s, want %s", token.Type, expected)
		}
	}
}

func TestBitwisePrecedenceAndTypeValidation(t *testing.T) {
	code, err := Emit(`fn main() {
    let result: u64 = 12 | 3 ^ 1 & 7 << 1
    return result
}`)
	if err != nil {
		t.Fatal("compile precedence expression: " + err.Error())
	}
	if got := utils.ExecRawRet(code); got != 15 {
		t.Fatalf("bitwise precedence result = %d, want 15", got)
	}
	if _, err := Emit(`fn main(value: f32) {
    let invalid = value & 1
    return 0
}`); err == nil {
		t.Fatal("bitwise operation on f32 was accepted")
	}
}
