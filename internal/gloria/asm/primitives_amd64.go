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

import "unsafe"

//go:noescape
func copyWords(destination, source unsafe.Pointer, count uintptr)

//go:noescape
func hashBytes(data unsafe.Pointer, length uintptr) uint64

func fiberFrameSize() uintptr

func fiberSwitchStack(currentSP *uintptr, nextSP uintptr)

func CopyWords(destination, source unsafe.Pointer, count uintptr) {
	if count == 0 {
		return
	}
	copyWords(destination, source, count)
}

func HashBytes(data []byte) uint64 {
	return hashBytes(unsafe.Pointer(unsafe.SliceData(data)), uintptr(len(data)))
}

func FiberFrameSize() uintptr {
	return fiberFrameSize()
}
