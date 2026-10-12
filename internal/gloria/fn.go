/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

import (
	"errors"
)

func ParseFunctionHeader(l *Lexer, src string) ([]string, error) {
	if l.NextToken().Type != IDENT {
		return nil, errors.New("expected function name")
	}
	if l.NextToken().Type != LPAREN {
		return nil, errors.New("expected (")
	}

	var args []string
	for {
		tok := l.NextToken()
		if tok.Type == RPAREN {
			break
		}
		if tok.Type == IDENT {
			args = append(args, tok.Literal(src))
			next := l.NextToken()
			if next.Type == RPAREN {
				break
			}
			if next.Literal(src) == "," || next.Type == COMMA {
				continue
			}
			if next.Type == IDENT {
				args = append(args, next.Literal(src))
				continue
			}
		} else {
			if tok.Literal(src) == "," || tok.Type == COMMA {
				continue
			}
			return nil, errors.New("expected argument name or ')'")
		}
	}

	if len(args) > 6 {
		return nil, errors.New("gloria supports max 6 arguments for now (system V ABI limits)")
	}

	if l.NextToken().Type != LBRACE {
		return nil, errors.New("expected {")
	}

	return args, nil
}

func EmitPrologue(out []byte, state *compilerState, args []string, argumentTypes ...[]typeLayout) ([]byte, error) {
	for _, reg := range state.pinnedRegisters {
		out = emitPushReg(out, reg)
	}
	// push rbp (0x55)
	out = append(out, 0x55)

	// mov rbp, rsp (0x48 0x89 0xE5)
	out = append(out, 0x48, 0x89, 0xE5)

	// sub rsp, 128 (allocate 128 bytes for locals: 0x48 0x81 0xEC 0x80 0x00 0x00 0x00)
	out = append(out, 0x48, 0x81, 0xEC, 0x80, 0x00, 0x00, 0x00)

	registerIndex := 0
	sseRegisterIndex := 0
	stackArgumentOffset := 16
	if state.structReturnOffset != 0 {
		out = emitMovRegToStack(out, regRDI, state.structReturnOffset)
		registerIndex = 1
	}
	for i, argName := range args {
		argumentType := typeLayout{name: "u64", size: 8}
		if len(argumentTypes) != 0 && i < len(argumentTypes[0]) {
			argumentType = argumentTypes[0][i]
		}
		offset, err := state.declareTypedAndAlloc(argName, argumentType)
		if err != nil {
			return nil, err
		}
		if argumentType.fields != nil {
			classes, memory := classifyABIValue(argumentType, state.structs)
			if memory {
				out = emitCopyStackRange(out, offset, stackArgumentOffset, argumentType.size)
				stackArgumentOffset += (argumentType.size + 7) / 8 * 8
				continue
			}
			for index, class := range classes {
				switch class {
				case abiIntegerClass:
					if registerIndex >= len(abiArgRegs) {
						return nil, errors.New("struct parameter exceeds System V integer registers")
					}
					out = emitMovRegToStack(out, abiArgRegs[registerIndex], offset+index*8)
					registerIndex++
				case abiSSEClass:
					if sseRegisterIndex >= 8 {
						return nil, errors.New("struct parameter exceeds System V SSE registers")
					}
					out = emitMovXmmToStack(out, sseRegisterIndex, offset+index*8)
					sseRegisterIndex++
				default:
					return nil, errors.New("struct parameter has unsupported System V register class")
				}
			}
			continue
		}
		if argumentType.name == "f32" {
			if sseRegisterIndex >= 8 {
				return nil, errors.New("Gloria function arguments exceed the System V SSE register limit")
			}
			out = emitMovXmmToStack(out, sseRegisterIndex, offset)
			sseRegisterIndex++
			continue
		}
		if registerIndex >= len(abiArgRegs) || (argumentType.isString && registerIndex+1 >= len(abiArgRegs)) {
			return nil, errors.New("Gloria function arguments exceed the System V register limit")
		}
		out = emitMovRegToStack(out, abiArgRegs[registerIndex], offset)
		registerIndex++
		if argumentType.isString {
			out = emitMovRegToStack(out, abiArgRegs[registerIndex], offset+8)
			registerIndex++
		}
	}

	return out, nil
}

func EmitEpilogue(out []byte, pinnedRegisters ...int) []byte {
	// leave (0xC9): equivalent to mov rsp, rbp; pop rbp
	out = append(out, 0xC9)
	for index := len(pinnedRegisters) - 1; index >= 0; index-- {
		out = emitPopReg(out, pinnedRegisters[index])
	}

	// ret (0xC3)
	out = append(out, 0xC3)

	return out
}
