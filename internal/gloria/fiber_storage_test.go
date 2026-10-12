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

func TestGloriaFiberLocalStorageIsIsolated(t *testing.T) {
	code, err := EmitFile("test_fiber_storage.glo")
	if err != nil {
		t.Fatal("compile fiber local storage fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 52 {
		t.Fatalf("fiber local storage result = %d, want 52", result)
	}
}

func TestFiberStackSlotsAreRecycled(t *testing.T) {
	code, err := EmitFile("test_fiber_reuse.glo")
	if err != nil {
		t.Fatal("compile fiber stack-reuse fixture: " + err.Error())
	}
	if syscalls := bytes.Count(code, []byte{0x0F, 0x05}); syscalls != 2 {
		t.Fatalf("fiber stack-pool syscall sites = %d, want two fixed mappings", syscalls)
	}
	if result := utils.ExecRawRet(code); result != 10000 {
		t.Fatalf("repeated fiber result = %d, want 10000", result)
	}
}
