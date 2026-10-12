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
	"errors"
	"strings"
)

type fieldLayout struct {
	name   string
	typeOf string
	offset int
	size   int
}

type typeLayout struct {
	name              string
	size              int
	alignment         int
	pointerTo         string
	elementType       string
	isString          bool
	fixedAddress      uint64
	isFixedPointer    bool
	functionArgs      []typeLayout
	functionReturn    string
	isFunctionPointer bool
	enumBase          string
	fields            []fieldLayout
	visibility        SymbolVisibility
}

type SymbolVisibility uint8

const (
	VisibilityPublic SymbolVisibility = iota
	VisibilityPrivate
)

type structField struct {
	name   string
	typeOf string
}

func resolveTypeLayout(name string, structs map[string]typeLayout) (typeLayout, bool) {
	switch name {
	case "str":
		return typeLayout{name: name, size: 16, alignment: 8, isString: true}, true
	case "u8", "bool":
		return typeLayout{name: name, size: 1, alignment: 1}, true
	case "u16":
		return typeLayout{name: name, size: 2, alignment: 2}, true
	case "u32":
		return typeLayout{name: name, size: 4, alignment: 4}, true
	case "f32":
		return typeLayout{name: name, size: 4, alignment: 4}, true
	case "u64":
		return typeLayout{name: name, size: 8, alignment: 8}, true
	}
	if strings.HasPrefix(name, "Vector<") && strings.HasSuffix(name, ">") {
		elementType := name[7 : len(name)-1]
		if elementType != "u8" {
			return typeLayout{}, false
		}
		layout, ok := structs["Vector"]
		if !ok {
			return typeLayout{}, false
		}
		layout.name = name
		layout.elementType = elementType
		return layout, true
	}
	if strings.HasPrefix(name, "Map<") && strings.HasSuffix(name, ">") {
		inner := name[4 : len(name)-1]
		separator := strings.IndexByte(inner, ',')
		if separator < 0 {
			return typeLayout{}, false
		}
		keyType := inner[:separator]
		valueName := inner[separator+1:]
		if keyType != "str" && keyType != "ptr<u8>" {
			return typeLayout{}, false
		}
		valueType, ok := resolveTypeLayout(valueName, structs)
		if !ok || valueType.fields != nil || valueType.isString || !isMapValueType(valueType) {
			return typeLayout{}, false
		}
		if _, ok := structs["HashMap"]; !ok {
			return typeLayout{}, false
		}
		return typeLayout{name: name, size: 8, alignment: 8, pointerTo: "HashMap", elementType: valueName}, true
	}
	if len(name) > 5 && name[:4] == "ptr<" && name[len(name)-1] == '>' {
		elementType := name[4 : len(name)-1]
		if _, ok := resolveTypeLayout(elementType, structs); ok {
			return typeLayout{name: name, size: 8, alignment: 8, pointerTo: elementType}, true
		}
		return typeLayout{}, false
	}
	if len(name) > 11 && name[:10] == "fixed_ptr<" && name[len(name)-1] == '>' {
		address, err := parseIntegerLiteral(name[10 : len(name)-1])
		if err != nil || address == 0 {
			return typeLayout{}, false
		}
		return typeLayout{name: name, size: 8, alignment: 8, pointerTo: "u8", fixedAddress: address, isFixedPointer: true}, true
	}
	if strings.HasPrefix(name, "fn_ptr<") && strings.HasSuffix(name, ">") {
		inner := name[7 : len(name)-1]
		arrow := -1
		depth := 0
		for index := 0; index+1 < len(inner); index++ {
			switch inner[index] {
			case '<':
				depth++
			case '>':
				depth--
			}
			if depth == 0 && inner[index] == '-' && inner[index+1] == '>' {
				arrow = index
				break
			}
		}
		if arrow < 0 {
			return typeLayout{}, false
		}
		result, ok := resolveTypeLayout(inner[arrow+2:], structs)
		if !ok {
			return typeLayout{}, false
		}
		var arguments []typeLayout
		if argumentList := inner[:arrow]; argumentList != "" {
			start := 0
			depth := 0
			for index := 0; index <= len(argumentList); index++ {
				if index < len(argumentList) {
					switch argumentList[index] {
					case '<':
						depth++
					case '>':
						depth--
					}
				}
				if index != len(argumentList) && (argumentList[index] != ',' || depth != 0) {
					continue
				}
				argumentName := argumentList[start:index]
				argument, ok := resolveTypeLayout(argumentName, structs)
				if !ok {
					return typeLayout{}, false
				}
				arguments = append(arguments, argument)
				start = index + 1
			}
		}
		return typeLayout{name: name, size: 8, alignment: 8, functionArgs: arguments, functionReturn: result.name, isFunctionPointer: true}, true
	}
	layout, ok := structs[name]
	return layout, ok
}

func defineStructLayout(name string, fields []structField, structs map[string]typeLayout, packed ...bool) (typeLayout, error) {
	if name == "" || len(fields) == 0 {
		return typeLayout{}, errors.New("struct requires a name and at least one field")
	}
	isPacked := len(packed) != 0 && packed[0]
	layout := typeLayout{name: name, alignment: 1, fields: make([]fieldLayout, 0, len(fields))}
	seen := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		if field.name == "" {
			return typeLayout{}, errors.New("struct field name cannot be empty")
		}
		if _, exists := seen[field.name]; exists {
			return typeLayout{}, errors.New("duplicate struct field: " + field.name)
		}
		fieldType, ok := resolveTypeLayout(field.typeOf, structs)
		if !ok {
			return typeLayout{}, errors.New("unknown struct field type: " + field.typeOf)
		}
		alignment := fieldType.alignment
		if alignment == 0 {
			alignment = 1
		}
		if !isPacked {
			layout.size = (layout.size + alignment - 1) / alignment * alignment
		}
		seen[field.name] = struct{}{}
		layout.fields = append(layout.fields, fieldLayout{
			name:   field.name,
			typeOf: field.typeOf,
			offset: layout.size,
			size:   fieldType.size,
		})
		layout.size += fieldType.size
		if !isPacked && alignment > layout.alignment {
			layout.alignment = alignment
		}
	}
	if !isPacked {
		layout.size = (layout.size + layout.alignment - 1) / layout.alignment * layout.alignment
	}
	return layout, nil
}

func findStructField(layout typeLayout, name string) (fieldLayout, bool) {
	for _, field := range layout.fields {
		if field.name == name {
			return field, true
		}
	}
	return fieldLayout{}, false
}

type abiValueClass uint8

const (
	abiNoClass abiValueClass = iota
	abiIntegerClass
	abiSSEClass
	abiMemoryClass
)

func classifyABIValue(layout typeLayout, structs map[string]typeLayout) ([]abiValueClass, bool) {
	if layout.size <= 0 {
		return nil, true
	}
	if layout.size > 16 {
		return []abiValueClass{abiMemoryClass}, true
	}
	if layout.isString {
		return []abiValueClass{abiIntegerClass, abiIntegerClass}, false
	}
	if layout.fields == nil {
		if layout.name == "f32" {
			return []abiValueClass{abiSSEClass}, false
		}
		return []abiValueClass{abiIntegerClass}, false
	}

	classes := make([]abiValueClass, (layout.size+7)/8)
	for _, field := range layout.fields {
		fieldType, ok := resolveTypeLayout(field.typeOf, structs)
		if !ok || field.offset%fieldType.alignment != 0 {
			return []abiValueClass{abiMemoryClass}, true
		}
		fieldClasses, memory := classifyABIValue(fieldType, structs)
		if memory {
			return []abiValueClass{abiMemoryClass}, true
		}
		firstClass := field.offset / 8
		for index, fieldClass := range fieldClasses {
			classIndex := firstClass + index
			if classIndex >= len(classes) {
				return []abiValueClass{abiMemoryClass}, true
			}
			if classes[classIndex] == abiNoClass || fieldClass == abiIntegerClass {
				classes[classIndex] = fieldClass
			}
		}
	}
	return classes, false
}

func abiValueUsesMemory(layout typeLayout, structs map[string]typeLayout) bool {
	_, memory := classifyABIValue(layout, structs)
	return memory
}

type TokenType byte

const (
	ILLEGAL TokenType = iota
	EOF

	IDENT
	INT
	STRING
	ATREG
	COMMA
	DOT
	NUMBER // int

	LIT_INT
	CONST_INT

	PLUS         // +
	MINUS        // -
	PLUS_ASSIGN  // +=
	MINUS_ASSIGN // -=
	ASSIGN       // =
	SLASH        // /
	LBRACE       // {
	RBRACE       // }
	LPAREN       // (
	RPAREN       // )
	EQ
	LT
	GT
	ARROW
	SHIFT_RIGHT

	AMP
	STAR
	PERCENT

	PIPE
	PIPE_QUESTION
	CARET

	FN
	LET
	MUT
	CONST
	RETURN
	REG
	IF
	WHILE
	REPEAT
	UNSAFE
	REGION
	STRUCT
	ENUM
	COLON
	MODULE
	VECTOR
	HASHMAP
	FOR
	IN
	UNTIL
	FIBER
	YIELD
	ARENA
	DEFER
	LBRACKET
	RBRACKET
	RANGE
	COMPTIME
	USE
	AS
	SEMICOLON
	FLOAT // decimal floating-point literal
	BREAK
	CONTINUE
	SHIFT_LEFT
	TILDE
	NE
	LE
	GE
	LOGICAL_AND
	LOGICAL_OR
	BANG
)

func (t TokenType) String() string {
	names := [...]string{
		"ILLEGAL", "EOF", "IDENT", "INT", "STRING", "ATREG", "COMMA", "DOT",
		"NUMBER", "LIT_INT", "CONST_INT", "PLUS", "MINUS", "PLUS_ASSIGN",
		"MINUS_ASSIGN", "ASSIGN", "SLASH", "LBRACE", "RBRACE", "LPAREN",
		"RPAREN", "EQ", "LT", "GT", "ARROW", "SHIFT_RIGHT", "AMP", "STAR", "PERCENT", "PIPE",
		"PIPE_QUESTION", "CARET", "FN", "LET", "MUT", "CONST", "RETURN", "REG", "IF", "WHILE", "REPEAT", "UNSAFE", "REGION",
		"STRUCT", "ENUM", "COLON", "MODULE", "VECTOR", "HASHMAP", "FOR", "IN", "UNTIL", "FIBER", "YIELD", "ARENA", "DEFER",
		"LBRACKET", "RBRACKET", "RANGE", "COMPTIME", "USE", "AS", "SEMICOLON", "FLOAT", "BREAK", "CONTINUE", "SHIFT_LEFT", "TILDE", "NE", "LE", "GE", "LOGICAL_AND", "LOGICAL_OR", "BANG",
	}

	if int(t) < len(names) {
		return names[t]
	}

	return "UNKNOWN"
}

type Token struct {
	Type      TokenType
	Start     int
	End       int
	Synthetic bool
}

func (t Token) Literal(src string) string {
	if t.Start < 0 || t.End > len(src) || t.Start > t.End {
		return ""
	}
	return src[t.Start:t.End]
}
