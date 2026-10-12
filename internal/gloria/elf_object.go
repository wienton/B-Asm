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
	"debug/elf"
	"encoding/binary"
	"errors"
	"sort"
	"strings"
)

type ExternalRelocation struct {
	CallInstructionOffset int
	Symbol                string
	IsAddress             bool
}

type elfObjectSection struct {
	name      string
	typeID    uint32
	flags     uint64
	data      []byte
	link      uint32
	info      uint32
	alignment uint64
	entrySize uint64
	offset    uint64
}

func BuildLinuxAMD64Object(code []byte, relocations []ExternalRelocation) ([]byte, error) {
	if len(code) == 0 {
		return nil, errors.New("Gloria object code cannot be empty")
	}
	relocations = append([]ExternalRelocation(nil), relocations...)
	entry := []byte{0xE8, 12, 0, 0, 0, 0x48, 0x89, 0xC7, 0x48, 0xC7, 0xC0, 60, 0, 0, 0, 0x0F, 0x05}
	text := make([]byte, 0, len(entry)+len(code))
	text = append(text, entry...)
	text = append(text, code...)

	symbolNames := make([]string, 0, len(relocations))
	symbolSet := make(map[string]struct{}, len(relocations))
	for _, relocation := range relocations {
		if relocation.Symbol == "" || strings.IndexByte(relocation.Symbol, 0) >= 0 || relocation.CallInstructionOffset < 0 {
			return nil, errors.New("invalid external function relocation")
		}
		if relocation.IsAddress {
			if relocation.CallInstructionOffset > len(code)-7 || code[relocation.CallInstructionOffset] != 0x48 || code[relocation.CallInstructionOffset+1] != 0x8D || code[relocation.CallInstructionOffset+2] != 0x05 {
				return nil, errors.New("invalid external function address relocation")
			}
		} else if len(code) < 5 || relocation.CallInstructionOffset > len(code)-5 || code[relocation.CallInstructionOffset] != 0xE8 {
			return nil, errors.New("invalid external function call relocation")
		}
		if _, exists := symbolSet[relocation.Symbol]; !exists {
			symbolSet[relocation.Symbol] = struct{}{}
			symbolNames = append(symbolNames, relocation.Symbol)
		}
	}
	sort.Strings(symbolNames)
	sort.Slice(relocations, func(left, right int) bool {
		if relocations[left].CallInstructionOffset != relocations[right].CallInstructionOffset {
			return relocations[left].CallInstructionOffset < relocations[right].CallInstructionOffset
		}
		return relocations[left].Symbol < relocations[right].Symbol
	})
	for index := 1; index < len(relocations); index++ {
		if relocations[index-1].CallInstructionOffset == relocations[index].CallInstructionOffset {
			return nil, errors.New("multiple external symbols share one call relocation")
		}
	}

	stringTable := []byte{0}
	stringOffsets := make(map[string]uint32, len(symbolNames)+1)
	stringOffsets["_start"] = 1
	stringTable = append(stringTable, []byte("_start")...)
	stringTable = append(stringTable, 0)
	for _, name := range symbolNames {
		stringOffsets[name] = uint32(len(stringTable))
		stringTable = append(stringTable, name...)
		stringTable = append(stringTable, 0)
	}

	const entrySymbolCount = 2
	symbolIndices := make(map[string]uint32, len(symbolNames))
	symbolTable := make([]byte, 24*(entrySymbolCount+len(symbolNames)))
	writeSymbol(symbolTable[24:48], stringOffsets["_start"], 0x12, 1, 0, uint64(len(entry)))
	for index, name := range symbolNames {
		symbolIndices[name] = uint32(entrySymbolCount + index)
		start := 24 * (entrySymbolCount + index)
		writeSymbol(symbolTable[start:start+24], stringOffsets[name], 0x12, 0, 0, 0)
	}

	relocationData := make([]byte, 24*len(relocations))
	for index, relocation := range relocations {
		start := index * 24
		relocationOffset := relocation.CallInstructionOffset + 1
		relocationType := elf.R_X86_64_PLT32
		if relocation.IsAddress {
			relocationOffset = relocation.CallInstructionOffset + 3
			relocationType = elf.R_X86_64_PC32
		}
		binary.LittleEndian.PutUint64(relocationData[start:], uint64(len(entry)+relocationOffset))
		info := uint64(symbolIndices[relocation.Symbol])<<32 | uint64(relocationType)
		binary.LittleEndian.PutUint64(relocationData[start+8:], info)
		binary.LittleEndian.PutUint64(relocationData[start+16:], ^uint64(3))
	}

	sectionNames := []byte{0}
	sectionNameOffsets := make(map[string]uint32, 6)
	for _, name := range []string{".text", ".rela.text", ".symtab", ".strtab", ".shstrtab", ".note.GNU-stack"} {
		sectionNameOffsets[name] = uint32(len(sectionNames))
		sectionNames = append(sectionNames, name...)
		sectionNames = append(sectionNames, 0)
	}
	sections := []elfObjectSection{
		{},
		{name: ".text", typeID: 1, flags: 0x6, data: text, alignment: 16},
		{name: ".rela.text", typeID: 4, data: relocationData, link: 3, info: 1, alignment: 8, entrySize: 24},
		{name: ".symtab", typeID: 2, data: symbolTable, link: 4, info: 1, alignment: 8, entrySize: 24},
		{name: ".strtab", typeID: 3, data: stringTable, alignment: 1},
		{name: ".shstrtab", typeID: 3, data: sectionNames, alignment: 1},
		{name: ".note.GNU-stack", typeID: 1, alignment: 1},
	}

	image := make([]byte, 64)
	copy(image[:4], []byte{0x7f, 'E', 'L', 'F'})
	image[4], image[5], image[6] = 2, 1, 1
	for index := 1; index < len(sections); index++ {
		alignment := sections[index].alignment
		image = appendAligned(image, alignment)
		sections[index].offset = uint64(len(image))
		image = append(image, sections[index].data...)
	}
	image = appendAligned(image, 8)
	sectionHeaderOffset := uint64(len(image))
	for index, section := range sections {
		sectionHeader := make([]byte, 64)
		if index != 0 {
			binary.LittleEndian.PutUint32(sectionHeader[0:], sectionNameOffsets[section.name])
			binary.LittleEndian.PutUint32(sectionHeader[4:], section.typeID)
			binary.LittleEndian.PutUint64(sectionHeader[8:], section.flags)
			binary.LittleEndian.PutUint64(sectionHeader[24:], section.offset)
			binary.LittleEndian.PutUint64(sectionHeader[32:], uint64(len(section.data)))
			binary.LittleEndian.PutUint32(sectionHeader[40:], section.link)
			binary.LittleEndian.PutUint32(sectionHeader[44:], section.info)
			binary.LittleEndian.PutUint64(sectionHeader[48:], section.alignment)
			binary.LittleEndian.PutUint64(sectionHeader[56:], section.entrySize)
		}
		image = append(image, sectionHeader...)
	}

	binary.LittleEndian.PutUint16(image[16:], uint16(elf.ET_REL))
	binary.LittleEndian.PutUint16(image[18:], uint16(elf.EM_X86_64))
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[40:], sectionHeaderOffset)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[58:], 64)
	binary.LittleEndian.PutUint16(image[60:], uint16(len(sections)))
	binary.LittleEndian.PutUint16(image[62:], 5)
	return image, nil
}

func writeSymbol(destination []byte, nameOffset uint32, info byte, section uint16, value, size uint64) {
	binary.LittleEndian.PutUint32(destination[0:], nameOffset)
	destination[4] = info
	binary.LittleEndian.PutUint16(destination[6:], section)
	binary.LittleEndian.PutUint64(destination[8:], value)
	binary.LittleEndian.PutUint64(destination[16:], size)
}

func appendAligned(data []byte, alignment uint64) []byte {
	if alignment <= 1 {
		return data
	}
	padding := (int(alignment) - len(data)%int(alignment)) % int(alignment)
	return append(data, make([]byte, padding)...)
}
