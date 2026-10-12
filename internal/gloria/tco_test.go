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

func TestSelfTailCallUsesConstantStack(t *testing.T) {
	code, err := EmitFile("test_tco.glo")
	if err != nil {
		t.Fatal("compile tail-call fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 0 {
		t.Fatalf("tail-call recursion result = %d, want 0", result)
	}
}
