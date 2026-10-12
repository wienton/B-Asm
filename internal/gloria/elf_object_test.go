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
	"debug/elf"
	"encoding/binary"
	"testing"
)

func TestBuildLinuxAMD64ObjectEmitsPLT32Relocation(t *testing.T) {
	code := []byte{0xE8, 0, 0, 0, 0, 0xC3, 0x48, 0x8D, 0x05, 0, 0, 0, 0}
	object, err := BuildLinuxAMD64Object(code, []ExternalRelocation{
		{CallInstructionOffset: 0, Symbol: "external_sum"},
		{CallInstructionOffset: 6, Symbol: "external_sum", IsAddress: true},
	})
	if err != nil {
		t.Fatal("build relocatable object: " + err.Error())
	}
	file, err := elf.NewFile(bytes.NewReader(object))
	if err != nil {
		t.Fatal("parse relocatable object: " + err.Error())
	}
	if file.Type != elf.ET_REL || file.Machine != elf.EM_X86_64 {
		t.Fatalf("object type/machine = %v/%v, want ET_REL/EM_X86_64", file.Type, file.Machine)
	}
	relocations, err := file.Section(".rela.text").Data()
	if err != nil {
		t.Fatal("read relocation section: " + err.Error())
	}
	if len(relocations) != 48 {
		t.Fatalf("relocation section size = %d, want 48", len(relocations))
	}
	if got := binary.LittleEndian.Uint64(relocations[8:]); elf.R_X86_64(got&0xffffffff) != elf.R_X86_64_PLT32 {
		t.Fatalf("call relocation type = %d, want R_X86_64_PLT32", got&0xffffffff)
	}
	if got := int64(binary.LittleEndian.Uint64(relocations[16:])); got != -4 {
		t.Fatalf("call relocation addend = %d, want -4", got)
	}
	if got := binary.LittleEndian.Uint64(relocations[32:]); elf.R_X86_64(got&0xffffffff) != elf.R_X86_64_PC32 {
		t.Fatalf("address relocation type = %d, want R_X86_64_PC32", got&0xffffffff)
	}
	if got := int64(binary.LittleEndian.Uint64(relocations[40:])); got != -4 {
		t.Fatalf("address relocation addend = %d, want -4", got)
	}
	symbols, err := file.Symbols()
	if err != nil {
		t.Fatal("read object symbols: " + err.Error())
	}
	foundExternal := false
	for _, symbol := range symbols {
		if symbol.Name == "external_sum" && symbol.Section == elf.SHN_UNDEF {
			foundExternal = true
		}
	}
	if !foundExternal {
		t.Fatal("external_sum is not an undefined object symbol")
	}
}

func TestBuildLinuxAMD64ObjectRejectsInvalidRelocations(t *testing.T) {
	if _, err := BuildLinuxAMD64Object([]byte{0xC3}, []ExternalRelocation{{CallInstructionOffset: 0, Symbol: "missing"}}); err == nil {
		t.Fatal("out-of-range external relocation accepted")
	}
	if _, err := BuildLinuxAMD64Object([]byte{0x48, 0x8D, 0x05, 0, 0, 0, 0}, []ExternalRelocation{{CallInstructionOffset: 0, Symbol: "bad\x00symbol", IsAddress: true}}); err == nil {
		t.Fatal("external symbol containing NUL accepted")
	}
}
