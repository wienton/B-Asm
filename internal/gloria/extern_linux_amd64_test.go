//go:build linux && amd64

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
	"syscall"
	"testing"
	"unsafe"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
)

func TestExternFunctionPointerBinding(t *testing.T) {
	function, err := syscall.Mmap(-1, 0, 4096, syscall.PROT_READ|syscall.PROT_WRITE|syscall.PROT_EXEC, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		t.Fatal("allocate external function mapping: " + err.Error())
	}
	defer syscall.Munmap(function)
	copy(function, []byte{0x48, 0x89, 0xF8, 0x48, 0x01, 0xF0, 0xC3})
	address := uintptr(unsafe.Pointer(&function[0]))
	code, err := EmitFileWithOptions("test_extern.glo", CompilerOptions{ExternalSymbols: map[string]uintptr{"external_add": address}})
	if err != nil {
		t.Fatal("compile extern fixture: " + err.Error())
	}
	if result := utils.ExecRawRet(code); result != 42 {
		t.Fatalf("extern function result = %d, want 42", result)
	}
}
