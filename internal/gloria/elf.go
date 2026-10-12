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
	"encoding/binary"
	"errors"
	"runtime"
)

func WrapLinuxAMD64ELF(code []byte) ([]byte, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, errors.New("standalone Gloria executables require Linux/AMD64")
	}
	const fileOffset = 4096
	const entryAddress = 0x401000
	const entrySize = 17
	image := make([]byte, fileOffset+entrySize+len(code))
	copy(image[:4], []byte{0x7f, 'E', 'L', 'F'})
	image[4], image[5], image[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], entryAddress)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 1)
	programHeader := image[64:120]
	binary.LittleEndian.PutUint32(programHeader[0:], 1)
	binary.LittleEndian.PutUint32(programHeader[4:], 7)
	binary.LittleEndian.PutUint64(programHeader[8:], 0)
	binary.LittleEndian.PutUint64(programHeader[16:], 0x400000)
	binary.LittleEndian.PutUint64(programHeader[24:], 0x400000)
	binary.LittleEndian.PutUint64(programHeader[32:], uint64(len(image)))
	binary.LittleEndian.PutUint64(programHeader[40:], uint64(len(image)))
	binary.LittleEndian.PutUint64(programHeader[48:], fileOffset)
	entry := image[fileOffset : fileOffset+entrySize]
	entry[0] = 0xE8
	binary.LittleEndian.PutUint32(entry[1:], entrySize-5)
	entry[5], entry[6], entry[7] = 0x48, 0x89, 0xC7
	entry[8], entry[9], entry[10], entry[11], entry[12], entry[13], entry[14] = 0x48, 0xC7, 0xC0, 60, 0, 0, 0
	entry[15], entry[16] = 0x0F, 0x05
	copy(image[fileOffset+entrySize:], code)
	return image, nil
}
