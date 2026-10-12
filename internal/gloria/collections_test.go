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

func TestGloriaVectorNativeCollection(t *testing.T) {
	code, err := EmitFile("collections_smoke.glo")
	if err != nil {
		t.Fatal("compile vector collection smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 9 {
		t.Fatalf("vector growth/push/pop result = %d, want 9", result)
	}
	getCode, err := EmitFile("collections_get_smoke.glo")
	if err != nil {
		t.Fatal("compile vector get smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(getCode); result != 1 {
		t.Fatalf("vector get result = %d, want 1", result)
	}
}

func TestGloriaVectorExtend(t *testing.T) {
	code, err := EmitFile("collections_extend_smoke.glo")
	if err != nil {
		t.Fatal("compile vector extend smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 'c' {
		t.Fatalf("vector extend/get result = %d, want %d", result, 'c')
	}
}

func TestGloriaVectorUsesArenaForGrowth(t *testing.T) {
	code, err := EmitFile("collections_arena_smoke.glo")
	if err != nil {
		t.Fatal("compile arena-backed vector smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 9 {
		t.Fatalf("ninth vector byte after arena growth = %d, want 9", result)
	}
}

func TestGloriaHashMapNativeCollection(t *testing.T) {
	code, err := EmitFile("collections_hashmap_smoke.glo")
	if err != nil {
		t.Fatal("compile hashmap collection smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 450 {
		t.Fatalf("hashmap resize/insert/arena usage result = %d, want 450", result)
	}
	removeCode, err := EmitFile("collections_remove_smoke.glo")
	if err != nil {
		t.Fatal("compile hashmap remove smoke test: " + err.Error())
	}
	if result := utils.ExecRawRet(removeCode); result != 0 {
		t.Fatalf("hashmap get after remove = %d, want 0", result)
	}
}

func TestHashMapCreationUsesOneMapping(t *testing.T) {
	code, _, handled, err := compileHashMapFunction(FuncAST{name: "map_new"})
	if err != nil || !handled {
		t.Fatalf("compile map_new = (handled=%t, err=%v)", handled, err)
	}
	if syscalls := bytes.Count(code, []byte{0x0F, 0x05}); syscalls != 1 {
		t.Fatalf("map_new syscall count = %d, want one mapping syscall", syscalls)
	}
}

func TestArenaHashMapCreationUsesNoMappings(t *testing.T) {
	function := FuncAST{
		name: "map_new_in",
		args: []string{"arena"},
		argTypes: []typeLayout{{
			name: "ptr<Arena>", size: 8, alignment: 8, pointerTo: "Arena",
		}},
	}
	code, _, handled, err := compileHashMapFunction(function)
	if err != nil || !handled {
		t.Fatalf("compile map_new_in = (handled=%t, err=%v)", handled, err)
	}
	if syscalls := bytes.Count(code, []byte{0x0F, 0x05}); syscalls != 0 {
		t.Fatalf("arena-backed map constructor syscall count = %d, want zero", syscalls)
	}
}

func TestMapsAllocateFromArenaPool(t *testing.T) {
	code, err := EmitFile("collections_pool_smoke.glo")
	if err != nil {
		t.Fatal("compile arena map-pool fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 10000 {
		t.Fatalf("arena-backed map creation result = %d, want 10000", result)
	}
}

func TestGloriaMapOperations(t *testing.T) {
	code, err := EmitFile("test_maps.glo")
	if err != nil {
		t.Fatal("compile map operations: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 23 {
		t.Fatalf("map get/contains/length result = %d, want 23", result)
	}
}

func TestGloriaMapDeleteReusesSlots(t *testing.T) {
	code, err := EmitFile("test_map_delete.glo")
	if err != nil {
		t.Fatal("compile map deletion: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 25 {
		t.Fatalf("map delete/reinsert result = %d, want 25", result)
	}
}

func TestGloriaCollectionLayouts(t *testing.T) {
	for _, test := range []struct {
		path string
		want uint64
	}{
		{path: "collections_layout_smoke.glo", want: 32},
		{path: "collections_offset_smoke.glo", want: 16},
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

func TestGloriaVectorBoundsChecksAreEnabledByDefault(t *testing.T) {
	code, err := EmitFile("collections_get_smoke.glo")
	if err != nil {
		t.Fatal("compile vector access with bounds checks: " + err.Error())
	}
	checked, err := EmitFileWithOptions("collections_get_smoke.glo", CompilerOptions{EnableBoundsChecks: true})
	if err != nil {
		t.Fatal("compile explicitly checked vector access: " + err.Error())
	}
	if len(code) != len(checked) {
		t.Fatalf("default checked code size = %d, explicitly checked code size = %d", len(code), len(checked))
	}
}
