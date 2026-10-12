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

func emitPrintCall(out []byte, nextToken func() Token, state *compilerState, source string) ([]byte, error) {
	if nextToken().Type != LPAREN {
		return nil, errors.New("expected '(' after print")
	}
	count := 0
	for {
		token := nextToken()
		if token.Type == RPAREN {
			if count == 0 {
				return nil, errors.New("print expects at least one argument")
			}
			return out, nil
		}
		if token.Type == COMMA {
			return nil, errors.New("print arguments cannot be empty")
		}
		var err error
		out, err = emitPrintValue(out, token, state, source)
		if err != nil {
			return nil, err
		}
		count++
		delimiter := nextToken()
		if delimiter.Type == RPAREN {
			return out, nil
		}
		if delimiter.Type != COMMA {
			return nil, errors.New("expected ',' or ')' after print argument")
		}
	}
}

func emitPrintWrite(out []byte) []byte {
	out = emitMovImm64ToReg(out, regRAX, 1)
	out = emitMovImm64ToReg(out, regRDI, 1)
	return append(out, 0x0F, 0x05)
}

func emitPrintInteger(out []byte) []byte {
	out = append(out, 0x48, 0x83, 0xEC, 0x20)
	out = append(out, 0x48, 0x8D, 0x74, 0x24, 0x1F)
	loopStart := len(out)
	out = emitMovImm64ToReg(out, regRCX, 10)
	out = append(out, 0x31, 0xD2, 0x48, 0xF7, 0xF1, 0x80, 0xC2, '0', 0x88, 0x16, 0x48, 0xFF, 0xCE, 0x48, 0x85, 0xC0)
	jumpPosition := len(out)
	out = append(out, 0x75, byte(int8(loopStart-(jumpPosition+2))))
	out = append(out, 0x48, 0xFF, 0xC6, 0x48, 0x8D, 0x54, 0x24, 0x20, 0x48, 0x29, 0xF2)
	out = emitPrintWrite(out)
	return append(out, 0x48, 0x83, 0xC4, 0x20)
}

func emitPrintCString(out []byte, value Token, state *compilerState, source string) ([]byte, error) {
	valueType, typeErr := state.getType(value.Literal(source))
	if typeErr == nil && valueType.isString {
		offset, err := state.getStackOffset(value.Literal(source))
		if err != nil {
			return nil, err
		}
		out = emitMovStackToReg(out, regRAX, offset)
		out = emitMovRegToReg(out, regRAX, regRSI)
		out = emitMovStackToReg(out, regRDX, offset+8)
		return emitPrintWrite(out), nil
	}
	var err error
	out, err = emitLoadValue(out, value, regRAX, state, source)
	if err != nil {
		return nil, err
	}
	if lengthOffset, hasLength := state.sliceLengths[value.Literal(source)]; hasLength {
		out = emitMovRegToReg(out, regRAX, regRSI)
		out = emitMovStackToReg(out, regRDX, lengthOffset)
		return emitPrintWrite(out), nil
	}
	out = emitMovRegToReg(out, regRAX, regRSI)
	out = emitMovRegToReg(out, regRSI, regRDI)
	out = append(out, 0x31, 0xC0)
	out = emitMovImm64ToReg(out, regRCX, ^uint64(0))
	out = append(out, 0xF2, 0xAE, 0x48, 0xF7, 0xD1, 0x48, 0xFF, 0xC9)
	out = emitMovRegToReg(out, regRCX, regRDX)
	return emitPrintWrite(out), nil
}

func emitPrintValue(out []byte, token Token, state *compilerState, source string) ([]byte, error) {
	switch token.Type {
	case STRING:
		value := token.Literal(source)
		out = emitStaticStringAddress(out, state, value)
		out = emitMovRegToReg(out, regRAX, regRSI)
		out = emitMovImm64ToReg(out, regRDX, uint64(len(parseStringLiteral(value))))
		return emitPrintWrite(out), nil
	case INT:
		value, err := parseIntegerLiteral(token.Literal(source))
		if err != nil {
			return nil, errors.New("invalid integer passed to print")
		}
		return emitPrintInteger(emitMovImm64ToReg(out, regRAX, value)), nil
	case IDENT:
		name := token.Literal(source)
		if constant, exists := state.getConstant(name); exists {
			if constant.typeOf.pointerTo != "" || constant.typeOf.fields != nil {
				return nil, errors.New("print does not support this constant type")
			}
			return emitPrintInteger(emitMovImm64ToReg(out, regRAX, constant.value)), nil
		}
		if valueType, err := state.getType(name); err == nil {
			if valueType.isString {
				return emitPrintCString(out, token, state, source)
			}
			if valueType.pointerTo != "" {
				if valueType.pointerTo != "u8" {
					return nil, errors.New("print expects ptr<u8> for string values")
				}
				return emitPrintCString(out, token, state, source)
			}
			if valueType.name != "u8" && valueType.name != "u16" && valueType.name != "u32" && valueType.name != "u64" && valueType.name != "bool" && valueType.enumBase == "" {
				return nil, errors.New("print expects an integer or ptr<u8>")
			}
			var err error
			out, err = emitLoadValue(out, token, regRAX, state, source)
			if err != nil {
				return nil, err
			}
			return emitPrintInteger(out), nil
		}
		if register, ok := pinnedRegisterIDs[name]; ok {
			out = emitMovRegToReg(out, register, regRAX)
			return emitPrintInteger(out), nil
		}
		return nil, errors.New("print refers to an unknown variable or register: " + name)
	default:
		return nil, errors.New("print expects a string, integer, variable, or register")
	}
}
