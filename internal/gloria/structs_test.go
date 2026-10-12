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

func TestGloriaStructFieldLayoutAndPointerAccess(t *testing.T) {
	code, err := EmitFile("test_structs.glo")
	if err != nil {
		t.Fatal("compile struct layout fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 63 {
		t.Fatalf("struct field access result = %d, want 63", result)
	}
}
