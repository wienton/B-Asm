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
	"strings"
	"testing"
)

func TestInvalidSemanticDiagnostics(t *testing.T) {
	for _, test := range []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "undeclared variable",
			source:  "fn main() {\n    return missing\n}",
			message: "variable 'missing' is not declared",
		},
		{
			name:    "typed string mismatch",
			source:  "fn main() {\n    let value: u64 = \"hello\"\n    return value\n}",
			message: "string literals have type",
		},
		{
			name:    "immutable reassignment",
			source:  "fn main() {\n    let value: u64 = 1\n    value = 2\n    return value\n}",
			message: "cannot assign to immutable variable 'value'",
		},
		{
			name:    "function argument mismatch",
			source:  "fn consume(value: u64) { return value }\nfn main() { return consume(\"text\") }",
			message: "function arguments must be typed variables or integer literals",
		},
		{
			name:    "incompatible arithmetic operands",
			source:  "fn main() { let number: u64 = 1 let text: str = \"text\" let result = number + text return result }",
			message: "arithmetic",
		},
		{
			name:    "null pointer dereference",
			source:  "fn main() { unsafe { let value: u8 = peek(null) } return 0 }",
			message: "cannot dereference a null pointer",
		},
		{
			name:    "unsafe block local scope",
			source:  "fn main() { unsafe { let value: u64 = 1 } return value }",
			message: "variable 'value' is not declared",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Emit(test.source)
			requireDiagnostic(t, err, "Semantic", test.message)
		})
	}
}

func TestUndeclaredVariableSuggestion(t *testing.T) {
	_, err := Emit(`fn main() {
    let server_status: u64 = 1
    return server_stat
}`)
	if err == nil || !strings.Contains(err.Error(), "did you mean 'server_status'") {
		t.Fatalf("typo diagnostic = %v, want a server_status suggestion", err)
	}
}
