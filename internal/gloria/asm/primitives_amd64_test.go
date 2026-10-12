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

package asm

import (
	"testing"
	"unsafe"
)

func TestCopyWords(t *testing.T) {
	source := []uint64{1, 2, 3, 4}
	destination := make([]uint64, len(source))
	CopyWords(unsafe.Pointer(unsafe.SliceData(destination)), unsafe.Pointer(unsafe.SliceData(source)), uintptr(len(source)))
	for index, value := range source {
		if destination[index] != value {
			t.Fatalf("copied word %d = %d, want %d", index, destination[index], value)
		}
	}
}

func TestHashBytes(t *testing.T) {
	if hash := HashBytes([]byte("hello")); hash != 0xa430d84680aabd0b {
		t.Fatalf("FNV-1a hash = %#x, want %#x", hash, uint64(0xa430d84680aabd0b))
	}
}

func TestFiberFrameSize(t *testing.T) {
	if size := FiberFrameSize(); size != 136 {
		t.Fatalf("fiber frame size = %d, want 136", size)
	}
}
