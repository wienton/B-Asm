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

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestForUntilSlices(t *testing.T) {
	for _, test := range []struct {
		path string
		want uint64
	}{
		{path: "loops_until_smoke.glo", want: 6},
		{path: "loops_until_final_smoke.glo", want: 3},
		{path: "loops_until_vector_smoke.glo", want: 5},
		{path: "loops_until_buffer_smoke.glo", want: 6},
	} {
		code, err := EmitFile(test.path)
		if err != nil {
			t.Fatalf("compile %s: %v", test.path, err)
		}
		if result := utils.ExecRawRet(code); result != test.want {
			t.Errorf("%s result = %d, want %d", test.path, result, test.want)
		}
	}
}

func TestLexerControlFlowTokens(t *testing.T) {
	lexer := NewLexer(`for item in source until "," { fiber { yield } }`)
	want := []TokenType{FOR, IDENT, IN, IDENT, UNTIL, STRING, LBRACE, FIBER, LBRACE, YIELD, RBRACE, RBRACE, EOF}
	for _, tokenType := range want {
		if token := lexer.NextToken(); token.Type != tokenType {
			t.Fatalf("token = %s, want %s", token.Type, tokenType)
		}
	}
}

func TestLoopBindingsAreScopedToTheirLoop(t *testing.T) {
	for _, source := range []string{
		`fn main() {
    repeat 1 as index {}
    return index
}`,
		`fn main() {
    let source: str = "a,"
    for item in source until "," {}
    return item
}`,
	} {
		if _, err := Emit(source); err == nil || !strings.Contains(err.Error(), "is not declared") {
			t.Fatalf("loop binding escaped its scope: source=%q error=%v", source, err)
		}
	}
}

func TestControlBlockLocalsStayScoped(t *testing.T) {
	code, err := Emit(`fn main() {
    let enabled: u64 = 1
    if enabled {
        let local = 7
        return local
    }
    return 0
}`)
	if err != nil {
		t.Fatal("compile local used inside if block: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 7 {
		t.Fatalf("if block local result = %d, want 7", result)
	}
	for _, source := range []string{
		`fn main() {
    let enabled: u64 = 1
    if enabled { let local = 7 }
    return local
}`,
		`fn main() {
    let mut enabled: u64 = 1
    while enabled {
        let local = 7
        enabled = 0
    }
    return local
}`,
	} {
		if _, err := Emit(source); err == nil || !strings.Contains(err.Error(), "variable 'local' is not declared") {
			t.Fatalf("control block local escaped its scope: source=%q error=%v", source, err)
		}
	}
	code, err = Emit(`fn main() {
    {
        let local = 11
		return local
    }
	return 0
}`)
	if err != nil {
		t.Fatal("compile standalone scoped block: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 11 {
		t.Fatalf("standalone block result = %d, want 11", result)
	}
	if _, err := Emit(`fn main() {
    { let local = 11 }
    return local
}`); err == nil || !strings.Contains(err.Error(), "variable 'local' is not declared") {
		t.Fatalf("standalone block local escaped its scope: %v", err)
	}
}

func TestLoopBodyLocalsStayScoped(t *testing.T) {
	for _, test := range []struct {
		source string
		want   uint64
	}{
		{
			source: `fn main() {
    let mut total: u64 = 0
    repeat 1 {
        let local = 7
        total += local
    }
    return total
}`,
			want: 7,
		},
		{
			source: `fn main() {
    let source: str = "a,"
    let mut total: u64 = 0
    for item in source until "," {
        let local = 7
        total += local
    }
    return total
}`,
			want: 7,
		},
	} {
		code, err := Emit(test.source)
		if err != nil {
			t.Fatalf("compile loop local: %v", err)
		}
		if result := utils.ExecRawRet(code); result != test.want {
			t.Fatalf("loop local result = %d, want %d", result, test.want)
		}
	}
	for _, source := range []string{
		`fn main() { repeat 1 { let local = 7 } return local }`,
		`fn main() {
    let source: str = "a,"
    for item in source until "," { let local = 7 }
    return local
}`,
	} {
		if _, err := Emit(source); err == nil || !strings.Contains(err.Error(), "variable 'local' is not declared") {
			t.Fatalf("loop body local escaped its scope: source=%q error=%v", source, err)
		}
	}
}

func TestCompilerWarnsForUnusedAndShadowedLocals(t *testing.T) {
	source := `fn main() {
    let value: u64 = 5
    {
        let value: u64 = 7
        let copy: u64 = value
    }
    return value
}`
	var warnings []CompilerWarning
	code, err := EmitWithOptions(source, CompilerOptions{Warnings: &warnings})
	if err != nil {
		t.Fatal("compile shadowed locals: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 5 {
		t.Fatalf("outer binding after shadow scope = %d, want 5", result)
	}
	var sawShadow, sawUnused bool
	for _, warning := range warnings {
		sawShadow = sawShadow || strings.Contains(warning.Message, "shadows a parent-scope declaration")
		sawUnused = sawUnused || strings.Contains(warning.Message, "'copy' is declared but never read")
	}
	if !sawShadow || !sawUnused {
		t.Fatalf("warnings = %#v, want shadowing and unused-local warnings", warnings)
	}
}

func TestLoopBreakAndContinue(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		want   uint64
	}{
		{
			name: "while continue",
			source: `fn main() {
    let mut count: u64 = 0
	let mut condition: u64 = 2
	while condition {
        count += 1
		condition -= 1
        continue
        count += 1
    }
    return count
}`,
			want: 2,
		},
		{
			name: "while break",
			source: `fn main() {
    let mut count: u64 = 0
	let condition: u64 = 1
	while condition {
        count += 1
		break
		count += 1
    }
    return count
}`,
			want: 1,
		},
		{
			name: "for-until continue",
			source: `fn main() {
    let source: str = "a,b,c,"
    let mut count: u64 = 0
    for item in source until "," {
        count += 1
        continue
    }
    return count
}`,
			want: 3,
		},
		{
			name: "for-until break",
			source: `fn main() {
    let source: str = "a,b,c,"
    let mut count: u64 = 0
    for item in source until "," {
        count += 1
        break
    }
    return count
}`,
			want: 1,
		},
		{
			name: "nested loop break targets inner loop",
			source: `fn main() {
	let source: str = "a,b,"
	let mut count: u64 = 0
	let mut condition: u64 = 1
	while condition {
		for item in source until "," {
			count += 1
			break
		}
		condition = 0
		continue
	}
	return count
}`,
			want: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, err := Emit(test.source)
			if err != nil {
				t.Fatal("compile loop jump program: " + err.Error())
			}
			if got := utils.ExecRawRet(code); got != test.want {
				t.Fatalf("loop jump result = %d, want %d", got, test.want)
			}
		})
	}

	for _, token := range []string{"break", "continue"} {
		if _, err := Emit("fn main() { " + token + " return 0 }"); err == nil {
			t.Fatalf("%s outside a loop was accepted", token)
		}
	}
}

func TestNestedWhileLoopsAndInnermostControl(t *testing.T) {
	code, err := EmitFile("test_nested_while.glo")
	if err != nil {
		t.Fatal("compile nested while fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 6 {
		t.Fatalf("nested while result = %d, want 6", result)
	}
}
