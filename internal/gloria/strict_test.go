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
	"strings"
	"testing"
)

func TestStrictModePromotesWarningsToErrors(t *testing.T) {
	source := `fn main() {
    let unused: u64 = 1
    return 0
	}`
	_, err := EmitWithOptions(source, CompilerOptions{Strict: true})
	if err == nil || !strings.Contains(err.Error(), "declared but never read") || !strings.Contains(err.Error(), "<input>:2:9:") {
		t.Fatalf("strict unused-variable result = %v, want warning promoted to error", err)
	}
}

func TestStrictModeRejectsShadowedVariablesWithLocation(t *testing.T) {
	source := `fn main() {
    let value: u64 = 1
    {
        let value: u64 = 2
        return value
    }
}`
	_, err := EmitWithOptions(source, CompilerOptions{Strict: true})
	if err == nil || !strings.Contains(err.Error(), "shadows a parent-scope declaration") || !strings.Contains(err.Error(), "<input>:4:13:") {
		t.Fatalf("strict shadow result = %v, want a location-bearing shadow error", err)
	}
}

func TestStrictModeRejectsUnusedParametersWithLocation(t *testing.T) {
	source := `fn ignored(value: u64) -> u64 {
    return 0
}
fn main() -> u64 {
    return ignored(1)
}`
	_, err := EmitWithOptions(source, CompilerOptions{Strict: true})
	if err == nil || !strings.Contains(err.Error(), "variable 'value' is declared but never read") || !strings.Contains(err.Error(), "<input>:1:") {
		t.Fatalf("strict unused parameter result = %v, want a location-bearing error", err)
	}
}

func TestStrictModeRejectsImplicitNumericPromotion(t *testing.T) {
	source := `fn main() {
    let small: u8 = 1
    let wide: u64 = 2
    let result: u64 = small + wide
    return result
}`
	if _, err := EmitWithOptions(source, CompilerOptions{Strict: true}); err == nil || !strings.Contains(err.Error(), "strict mode forbids implicit numeric promotion") || !strings.Contains(err.Error(), "<input>:4:") {
		t.Fatalf("strict promotion result = %v, want a strict-mode diagnostic", err)
	}
}

func TestStrictModeAcceptsWarningFreeCode(t *testing.T) {
	if _, err := EmitWithOptions(`fn main() -> u64 {
    let used: u64 = 42
    return used
}`, CompilerOptions{Strict: true}); err != nil {
		t.Fatalf("strict warning-free compile failed: %v", err)
	}
}
