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

import "testing"

func TestDefineStructLayoutUsesCAlignment(t *testing.T) {
	fields := []structField{
		{name: "tag", typeOf: "u8"},
		{name: "count", typeOf: "u32"},
		{name: "next", typeOf: "ptr<u8>"},
	}
	layout, err := defineStructLayout("Header", fields, nil)
	if err != nil {
		t.Fatal(err)
	}
	if layout.size != 16 {
		t.Fatalf("struct size = %d, want 16", layout.size)
	}
	wantOffsets := []int{0, 4, 8}
	for index, field := range layout.fields {
		if field.offset != wantOffsets[index] {
			t.Fatalf("field %s offset = %d, want %d", field.name, field.offset, wantOffsets[index])
		}
	}
}

func TestDefineStructLayoutRejectsUnknownAndDuplicateFields(t *testing.T) {
	if _, err := defineStructLayout("Bad", []structField{{name: "x", typeOf: "unknown"}}, nil); err == nil {
		t.Fatal("unknown field type accepted")
	}
	if _, err := defineStructLayout("Bad", []structField{{name: "x", typeOf: "u8"}, {name: "x", typeOf: "u64"}}, nil); err == nil {
		t.Fatal("duplicate field accepted")
	}
}

func TestDefinePackedStructLayoutOmitsPadding(t *testing.T) {
	fields := []structField{
		{name: "tag", typeOf: "u8"},
		{name: "count", typeOf: "u64"},
	}
	layout, err := defineStructLayout("PackedHeader", fields, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if layout.size != 9 || layout.fields[1].offset != 1 {
		t.Fatalf("packed layout = size %d, second offset %d; want size 9 and offset 1", layout.size, layout.fields[1].offset)
	}
}

func TestClassifySystemVAggregates(t *testing.T) {
	structs := make(map[string]typeLayout)
	pair, err := defineStructLayout("Pair", []structField{{name: "left", typeOf: "u64"}, {name: "right", typeOf: "u64"}}, structs)
	if err != nil {
		t.Fatal(err)
	}
	structs[pair.name] = pair
	classes, memory := classifyABIValue(pair, structs)
	if memory || len(classes) != 2 || classes[0] != abiIntegerClass || classes[1] != abiIntegerClass {
		t.Fatalf("Pair ABI classes = %v, memory=%t, want two INTEGER eightbytes", classes, memory)
	}

	status, err := defineStructLayout("AgentStatus", []structField{
		{name: "hostname", typeOf: "str"},
		{name: "cpu_load", typeOf: "f32"},
		{name: "mem_free", typeOf: "u64"},
		{name: "uptime_sec", typeOf: "u64"},
	}, structs)
	if err != nil {
		t.Fatal(err)
	}
	classes, memory = classifyABIValue(status, structs)
	if !memory || len(classes) != 1 || classes[0] != abiMemoryClass {
		t.Fatalf("AgentStatus ABI classes = %v, memory=%t, want MEMORY", classes, memory)
	}

	floatValue, ok := resolveTypeLayout("f32", structs)
	if !ok {
		t.Fatal("resolve f32")
	}
	classes, memory = classifyABIValue(floatValue, structs)
	if memory || len(classes) != 1 || classes[0] != abiSSEClass {
		t.Fatalf("f32 ABI classes = %v, memory=%t, want one SSE eightbyte", classes, memory)
	}

	packedHeader, err := defineStructLayout("PackedHeader", []structField{
		{name: "tag", typeOf: "u8"},
		{name: "payload_length", typeOf: "u16"},
		{name: "sequence_id", typeOf: "u32"},
		{name: "checksum", typeOf: "u16"},
	}, structs, true)
	if err != nil {
		t.Fatal(err)
	}
	classes, memory = classifyABIValue(packedHeader, structs)
	if !memory || len(classes) != 1 || classes[0] != abiMemoryClass {
		t.Fatalf("PackedHeader ABI classes = %v, memory=%t, want MEMORY", classes, memory)
	}
}
