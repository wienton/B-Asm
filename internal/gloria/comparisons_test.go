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
	"strings"
	"testing"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestUnsignedComparisonOperators(t *testing.T) {
	for _, test := range []struct {
		operator string
		want     uint64
	}{
		{operator: "==", want: 0},
		{operator: "!=", want: 1},
		{operator: "<", want: 1},
		{operator: ">", want: 0},
		{operator: "<=", want: 1},
		{operator: ">=", want: 0},
	} {
		t.Run(test.operator, func(t *testing.T) {
			source := `fn main() {
    let lower: u64 = 10
    let higher: u64 = 20
    if lower ` + test.operator + ` higher {
        return 1
    }
    return 0
}`
			code, err := Emit(source)
			if err != nil {
				t.Fatal("compile comparison: " + err.Error())
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("comparison result = %d, want %d", got, test.want)
			}
		})
	}
}

func TestConstantComparisonsFoldToBooleanLoads(t *testing.T) {
	for _, test := range []struct {
		operator string
		setCode  byte
		want     uint64
	}{
		{operator: "==", setCode: 0x94, want: 0},
		{operator: "!=", setCode: 0x95, want: 1},
		{operator: "<", setCode: 0x92, want: 1},
		{operator: ">", setCode: 0x97, want: 0},
		{operator: "<=", setCode: 0x96, want: 1},
		{operator: ">=", setCode: 0x93, want: 0},
	} {
		t.Run(test.operator, func(t *testing.T) {
			source := `fn main() -> u64 {
    if 5 ` + test.operator + ` 6 {
        return 1
    }
    return 0
}`
			code, err := Emit(source)
			if err != nil {
				t.Fatal("compile constant comparison: " + err.Error())
			}
			if bytes.Contains(code, []byte{0x0F, test.setCode, 0xC0}) {
				t.Fatalf("constant comparison still emits setcc for %s: %x", test.operator, code)
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("constant comparison result = %d, want %d", got, test.want)
			}
		})
	}
}

func TestPointerEqualityAndNullComparison(t *testing.T) {
	for _, test := range []struct {
		name  string
		op    string
		right string
		want  uint64
	}{
		{name: "same address", op: "==", right: "same", want: 1},
		{name: "different from null", op: "!=", right: "null", want: 1},
		{name: "non-null equality", op: "==", right: "null", want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `fn main() {
    let address: ptr<u8> = 1
    let same: ptr<u8> = address
    if address ` + test.op + ` ` + test.right + ` {
        return 1
    }
    return 0
}`
			code, err := Emit(source)
			if err != nil {
				t.Fatal("compile pointer comparison: " + err.Error())
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("pointer comparison result = %d, want %d", got, test.want)
			}
		})
	}
	if _, err := Emit(`fn main(left: ptr<u8>, right: ptr<u8>) {
    if left < right { return 1 }
    return 0
}`); err == nil || !strings.Contains(err.Error(), "relational comparisons are not supported for pointers") {
		t.Fatalf("pointer ordering error = %v, want explicit rejection", err)
	}
	if _, err := Emit(`fn main(value: u64) {
    if value == null { return 1 }
    return 0
}`); err == nil || !strings.Contains(err.Error(), "null may only be compared with a pointer") {
		t.Fatalf("integer/null comparison error = %v, want type diagnostic", err)
	}
}

func TestF32Comparisons(t *testing.T) {
	for _, test := range []struct {
		operator string
		want     uint64
	}{
		{operator: "==", want: 0},
		{operator: "!=", want: 1},
		{operator: "<", want: 1},
		{operator: ">", want: 0},
		{operator: "<=", want: 1},
		{operator: ">=", want: 0},
	} {
		t.Run(test.operator, func(t *testing.T) {
			source := `fn main() {
    let lower: f32 = 1.25
    let higher: f32 = 2.5
    if lower ` + test.operator + ` higher { return 1 }
    return 0
}`
			code, err := Emit(source)
			if err != nil {
				t.Fatal("compile f32 comparison: " + err.Error())
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("f32 comparison result = %d, want %d", got, test.want)
			}
		})
	}
}

func TestF32NaNComparisons(t *testing.T) {
	for _, test := range []struct {
		operator string
		want     uint64
	}{
		{operator: "==", want: 0},
		{operator: "!=", want: 1},
		{operator: "<", want: 0},
		{operator: ">", want: 0},
		{operator: "<=", want: 0},
		{operator: ">=", want: 0},
	} {
		t.Run(test.operator, func(t *testing.T) {
			source := `fn main() {
    let zero: f32 = 0.0
    let nan: f32 = zero / zero
    if nan ` + test.operator + ` nan { return 1 }
    return 0
}`
			code, err := Emit(source)
			if err != nil {
				t.Fatal("compile NaN comparison: " + err.Error())
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("NaN comparison result = %d, want %d", got, test.want)
			}
		})
	}
}
