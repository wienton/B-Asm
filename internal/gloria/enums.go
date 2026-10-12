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

import "errors"

func parseEnumDeclaration(lexer *Lexer, source string, layouts map[string]typeLayout) (typeLayout, map[string]constantValue, error) {
	nameToken := lexer.NextToken()
	if nameToken.Type != IDENT {
		return typeLayout{}, nil, errors.New("expected enum name")
	}
	name := nameToken.Literal(source)
	if _, exists := layouts[name]; exists {
		return typeLayout{}, nil, errors.New("duplicate type: " + name)
	}
	if lexer.NextToken().Type != COLON {
		return typeLayout{}, nil, errors.New("enum requires an integer base type")
	}
	baseName, err := parseTypeName(lexer.NextToken, source)
	if err != nil {
		return typeLayout{}, nil, err
	}
	baseType, ok := resolveTypeLayout(baseName, layouts)
	if !ok || baseType.pointerTo != "" || baseType.fields != nil || baseType.name == "bool" {
		return typeLayout{}, nil, errors.New("enum base type must be u8, u16, u32, or u64")
	}
	if lexer.NextToken().Type != LBRACE {
		return typeLayout{}, nil, errors.New("expected '{' after enum base type")
	}
	enumType := typeLayout{name: name, size: baseType.size, alignment: baseType.alignment, enumBase: baseType.name}
	variants := make(map[string]constantValue)
	var nextValue uint64
	for {
		variant := lexer.NextToken()
		if variant.Type == RBRACE {
			break
		}
		if variant.Type != IDENT {
			return typeLayout{}, nil, errors.New("expected enum variant name")
		}
		delimiter := lexer.NextToken()
		value := nextValue
		if delimiter.Type == ASSIGN {
			literal := lexer.NextToken()
			if literal.Type != INT {
				return typeLayout{}, nil, errors.New("enum discriminant must be an integer literal")
			}
			value, err = parseIntegerLiteral(literal.Literal(source))
			if err != nil || !integerFitsType(value, baseType) {
				return typeLayout{}, nil, errors.New("enum discriminant does not fit base type")
			}
			delimiter = lexer.NextToken()
		}
		if delimiter.Type != COMMA && delimiter.Type != RBRACE {
			return typeLayout{}, nil, errors.New("expected ',' or '}' after enum variant")
		}
		qualifiedName := name + "." + variant.Literal(source)
		if _, exists := variants[qualifiedName]; exists {
			return typeLayout{}, nil, errors.New("duplicate enum variant: " + qualifiedName)
		}
		variants[qualifiedName] = constantValue{value: value, typeOf: enumType}
		if value == ^uint64(0) {
			nextValue = value
		} else {
			nextValue = value + 1
		}
		if delimiter.Type == RBRACE {
			break
		}
	}
	if len(variants) == 0 {
		return typeLayout{}, nil, errors.New("enum requires at least one variant")
	}
	return enumType, variants, nil
}
