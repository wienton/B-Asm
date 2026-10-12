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
	"encoding/binary"
	"errors"
)

func emitRspLoad(out []byte, destination, displacement int) []byte {
	out = appendRexW(out, destination, regRSP)
	out = append(out, 0x8B, 0x84|byte((destination&7)<<3), 0x24)
	value := int32(displacement)
	return append(out, byte(value), byte(value>>8), byte(value>>16), byte(value>>24))
}

func emitSyscall(out []byte, number uint64) []byte {
	out = emitMovImm64ToReg(out, regRAX, number)
	return append(out, 0x0F, 0x05)
}

func emitRel32Branch(out []byte, opcode ...byte) ([]byte, int) {
	out = append(out, opcode...)
	position := len(out)
	out = append(out, 0, 0, 0, 0)
	return out, position
}

func patchRel32(out []byte, displacementPosition, target int) {
	displacement := int32(target - (displacementPosition + 4))
	binary.LittleEndian.PutUint32(out[displacementPosition:displacementPosition+4], uint32(displacement))
}

func fileOpenFlags(mode string) (uint64, bool) {
	switch mode {
	case "r":
		return 0, true
	case "r+":
		return 2, true
	case "rw":
		return 2, true
	case "w":
		return 1 | 64 | 512, true
	case "w+":
		return 2 | 64 | 512, true
	case "a":
		return 1 | 64 | 1024, true
	case "a+":
		return 2 | 64 | 1024, true
	default:
		return 0, false
	}
}

func emitFileOpen(out []byte, path Token, mode Token, state *compilerState, source string) ([]byte, error) {
	flags, ok := fileOpenFlags(mode.Literal(source))
	if !ok {
		return nil, errors.New("unsupported file mode; expected r, r+, w, w+, a, or a+")
	}
	out = emitStaticStringAddress(out, state, path.Literal(source))
	out = emitMovRegToReg(out, regRAX, regRDI)
	out = emitMovImm64ToReg(out, regRSI, flags)
	creationMode := uint64(0)
	if flags&64 != 0 {
		creationMode = 0o644
	}
	out = emitMovImm64ToReg(out, regRDX, creationMode)
	return emitSyscall(out, 2), nil
}

func emitFileDescriptor(out []byte, descriptor Token, state *compilerState, source string) ([]byte, error) {
	if descriptor.Type == INT {
		value, err := parseIntegerLiteral(descriptor.Literal(source))
		if err != nil {
			return nil, errors.New("invalid file descriptor")
		}
		return emitMovImm64ToReg(out, regRAX, value), nil
	}
	if descriptor.Type != IDENT {
		return nil, errors.New("file.fd expects a descriptor variable or integer")
	}
	if constant, exists := state.getConstant(descriptor.Literal(source)); exists {
		return emitMovImm64ToReg(out, regRAX, constant.value), nil
	}
	return emitLoadValue(out, descriptor, regRAX, state, source)
}

func emitFileReadAll(out []byte) []byte {
	out = emitPushReg(out, regR12)
	out = emitPushReg(out, regR13)
	out = emitPushReg(out, regR14)
	out = emitMovRegToReg(out, regRAX, regR14)
	out = append(out, 0x48, 0x81, 0xEC, 0x90, 0x00, 0x00, 0x00)
	out = emitMovRegToReg(out, regR14, regRDI)
	out = append(out, 0x48, 0x89, 0xE6)
	out = emitSyscall(out, 5)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var fstatFailure int
	out, fstatFailure = emitRel32Branch(out, 0x0F, 0x8C)
	out = emitRspLoad(out, regRDX, 48)
	out = append(out, 0x48, 0x89, 0xD6)
	out = append(out, 0x31, 0xFF)
	out = emitMovImm64ToReg(out, regRDX, 1)
	out = emitMovImm64ToReg(out, regR10, 2)
	out = emitMovRegToReg(out, regR14, regR8)
	out = append(out, 0x4D, 0x31, 0xC9)
	out = emitSyscall(out, 9)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var mmapFailure int
	out, mmapFailure = emitRel32Branch(out, 0x0F, 0x8C)
	out = emitRspLoad(out, regRDX, 48)
	var mmapSuccess int
	out, mmapSuccess = emitRel32Branch(out, 0xE9)
	fallback := len(out)
	patchRel32(out, mmapFailure, fallback)
	out = append(out, 0x31, 0xFF)
	out = emitMovImm64ToReg(out, regRSI, 65536)
	out = emitMovImm64ToReg(out, regRDX, 3)
	out = emitMovImm64ToReg(out, regR10, 0x22)
	out = emitMovImm64ToReg(out, regR8, ^uint64(0))
	out = append(out, 0x4D, 0x31, 0xC9)
	out = emitSyscall(out, 9)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var anonymousMapFailure int
	out, anonymousMapFailure = emitRel32Branch(out, 0x0F, 0x8C)
	out = emitMovRegToReg(out, regRAX, regR12)
	out = emitMovImm64ToReg(out, regR13, 65536)
	readLoop := len(out)
	out = emitMovRegToReg(out, regR14, regRDI)
	out = emitMovRegToReg(out, regR12, regRSI)
	out = emitMovRegToReg(out, regR13, regRDX)
	out = emitSyscall(out, 0)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var readFailure int
	out, readFailure = emitRel32Branch(out, 0x0F, 0x8C)
	var readEOF int
	out, readEOF = emitRel32Branch(out, 0x0F, 0x84)
	out = emitAddRegToReg(out, regRAX, regR12)
	out = emitSubRegToReg(out, regRAX, regR13)
	out = append(out, 0x4D, 0x85, 0xED)
	var readComplete int
	out, readComplete = emitRel32Branch(out, 0x0F, 0x84)
	var readAgain int
	out, readAgain = emitRel32Branch(out, 0xE9)
	readSuccess := len(out)
	out = emitMovImm64ToReg(out, regRDX, 65536)
	out = emitSubRegToReg(out, regR13, regRDX)
	out = emitMovRegToReg(out, regR12, regRAX)
	out = emitSubRegToReg(out, regRDX, regRAX)
	var bufferFull int
	out, bufferFull = emitRel32Branch(out, 0xE9)
	bufferFullHandler := len(out)
	out = emitMovImm64ToReg(out, regRAX, ^uint64(26))
	cleanup := len(out)
	patchRel32(out, fstatFailure, cleanup)
	patchRel32(out, anonymousMapFailure, cleanup)
	patchRel32(out, readFailure, cleanup)
	patchRel32(out, readEOF, readSuccess)
	patchRel32(out, readComplete, bufferFullHandler)
	patchRel32(out, readAgain, readLoop)
	patchRel32(out, bufferFull, cleanup)
	patchRel32(out, mmapSuccess, cleanup)
	out = append(out, 0x48, 0x81, 0xC4, 0x90, 0x00, 0x00, 0x00)
	out = emitPopReg(out, regR14)
	out = emitPopReg(out, regR13)
	out = emitPopReg(out, regR12)
	return out
}

func emitFileWrite(out []byte, value Token, state *compilerState, source string) ([]byte, error) {
	out = emitPushReg(out, regR12)
	out = emitPushReg(out, regR13)
	out = emitPushReg(out, regR14)
	out = emitMovRegToReg(out, regRAX, regR14)
	switch value.Type {
	case STRING:
		text := value.Literal(source)
		out = emitStaticStringAddress(out, state, text)
		out = emitMovRegToReg(out, regRAX, regR12)
		out = emitMovImm64ToReg(out, regR13, uint64(len(parseStringLiteral(text))))
	case IDENT:
		valueType, err := state.getType(value.Literal(source))
		if err != nil {
			return nil, err
		}
		if valueType.pointerTo != "u8" && !valueType.isString {
			return nil, errors.New("file.write expects ptr<u8>, str, or a string literal")
		}
		out, err = emitLoadValue(out, value, regR12, state, source)
		if err != nil {
			return nil, err
		}
		if valueType.isString {
			offset, err := state.getStackOffset(value.Literal(source))
			if err != nil {
				return nil, err
			}
			out = emitMovStackToReg(out, regR13, offset+8)
		} else if lengthOffset, hasKnownLength := state.sliceLengths[value.Literal(source)]; hasKnownLength {
			out = emitMovStackToReg(out, regR13, lengthOffset)
		} else {
			out = emitMovRegToReg(out, regR12, regRDI)
			out = append(out, 0x31, 0xC0)
			out = emitMovImm64ToReg(out, regRCX, ^uint64(0))
			out = append(out, 0xF2, 0xAE, 0x48, 0xF7, 0xD1, 0x48, 0xFF, 0xC9)
			out = emitMovRegToReg(out, regRCX, regR13)
		}
	default:
		return nil, errors.New("file.write expects a string or ptr<u8> variable")
	}
	loopStart := len(out)
	out = append(out, 0x4D, 0x85, 0xED)
	var emptyWrite int
	out, emptyWrite = emitRel32Branch(out, 0x0F, 0x84)
	out = emitMovRegToReg(out, regR14, regRDI)
	out = emitMovRegToReg(out, regR12, regRSI)
	out = emitMovRegToReg(out, regR13, regRDX)
	out = emitSyscall(out, 1)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var zeroWrite int
	out, zeroWrite = emitRel32Branch(out, 0x0F, 0x84)
	var syscallError int
	out, syscallError = emitRel32Branch(out, 0x0F, 0x8C)
	out = emitAddRegToReg(out, regRAX, regR12)
	out = emitSubRegToReg(out, regRAX, regR13)
	out = append(out, 0x4D, 0x85, 0xED)
	var remaining int
	out, remaining = emitRel32Branch(out, 0x0F, 0x85)
	var doneJump int
	out, doneJump = emitRel32Branch(out, 0xE9)
	zeroWriteHandler := len(out)
	out = emitMovImm64ToReg(out, regRAX, ^uint64(4))
	done := len(out)
	for _, position := range []int{emptyWrite, zeroWrite, syscallError, doneJump} {
		patchRel32(out, position, done)
	}
	patchRel32(out, remaining, loopStart)
	patchRel32(out, zeroWrite, zeroWriteHandler)
	out = emitPopReg(out, regR14)
	out = emitPopReg(out, regR13)
	out = emitPopReg(out, regR12)
	return out, nil
}

func emitFileIOErrorHandler(out []byte, nextToken func() Token, state *compilerState, source string) ([]byte, error) {
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var errorBranch int
	out, errorBranch = emitRel32Branch(out, 0x0F, 0x8C)
	var successBranch int
	out, successBranch = emitRel32Branch(out, 0xE9)
	errorHandler := len(out)
	patchRel32(out, errorBranch, errorHandler)
	out = emitPushReg(out, regRAX)
	errorToken := nextToken()
	switch {
	case errorToken.Type == STRING:
		var err error
		out, err = emitPrintValue(out, errorToken, state, source)
		if err != nil {
			return nil, err
		}
	case errorToken.Type == IDENT && errorToken.Literal(source) == "print":
		var err error
		out, err = emitPrintCall(out, nextToken, state, source)
		if err != nil {
			return nil, err
		}
	case errorToken.Type == IDENT && errorToken.Literal(source) == "eprint":
		if nextToken().Type != LPAREN {
			return nil, errors.New("expected '(' after eprint")
		}
		message := nextToken()
		if message.Type != STRING || nextToken().Type != RPAREN {
			return nil, errors.New("eprint expects one string literal")
		}
		out = emitStaticStringAddress(out, state, message.Literal(source))
		out = emitMovRegToReg(out, regRAX, regRSI)
		out = emitMovImm64ToReg(out, regRDI, 2)
		out = emitMovImm64ToReg(out, regRDX, uint64(len(parseStringLiteral(message.Literal(source)))))
		out = emitMovImm64ToReg(out, regRAX, 1)
		out = append(out, 0x0F, 0x05)
	case errorToken.Type == IDENT && errorToken.Literal(source) == "halt":
		if nextToken().Type != LPAREN {
			return nil, errors.New("expected '(' after halt")
		}
		status := nextToken()
		if status.Type != INT || nextToken().Type != RPAREN {
			return nil, errors.New("halt expects one integer status")
		}
		value, err := parseIntegerLiteral(status.Literal(source))
		if err != nil {
			return nil, err
		}
		out = emitMovImm64ToReg(out, regRDI, value)
		out = emitSyscall(out, 60)
		out = append(out, 0x0F, 0x0B)
	default:
		return nil, errors.New("error handler must be a string, print(...), or halt(status)")
	}
	out = emitPopReg(out, regRAX)
	patchRel32(out, successBranch, len(out))
	return out, nil
}

func emitOptionalIOErrorHandler(out []byte, nextToken, peekToken func() Token, state *compilerState, source string) ([]byte, error) {
	if peekToken().Type != PIPE_QUESTION {
		return out, nil
	}
	nextToken()
	return emitFileIOErrorHandler(out, nextToken, state, source)
}

type fileIOResult struct {
	typeOf    typeLayout
	hasLength bool
}

func emitFileIOChain(out []byte, nextToken, peekToken func() Token, state *compilerState, source string) ([]byte, fileIOResult, error) {
	if nextToken().Type != DOT {
		return nil, fileIOResult{}, errors.New("expected '.' after file namespace")
	}
	method := nextToken()
	var err error
	switch method.Literal(source) {
	case "open":
		if nextToken().Type != LPAREN {
			return nil, fileIOResult{}, errors.New("expected '(' after file.open")
		}
		path := nextToken()
		if path.Type != STRING || nextToken().Type != COMMA {
			return nil, fileIOResult{}, errors.New("file.open expects a path string and mode string")
		}
		mode := nextToken()
		if mode.Type != STRING || nextToken().Type != RPAREN {
			return nil, fileIOResult{}, errors.New("file.open expects a path string and mode string")
		}
		out, err = emitFileOpen(out, path, mode, state, source)
		if err != nil {
			return nil, fileIOResult{}, err
		}
	case "fd":
		if nextToken().Type != LPAREN {
			return nil, fileIOResult{}, errors.New("expected '(' after file.fd")
		}
		descriptor := nextToken()
		if nextToken().Type != RPAREN {
			return nil, fileIOResult{}, errors.New("file.fd expects one descriptor")
		}
		out, err = emitFileDescriptor(out, descriptor, state, source)
		if err != nil {
			return nil, fileIOResult{}, err
		}
	default:
		return nil, fileIOResult{}, errors.New("file namespace supports open and fd")
	}
	result := fileIOResult{typeOf: typeLayout{name: "u64", size: 8}}
	for peekToken().Type == SHIFT_RIGHT {
		nextToken()
		if nextToken().Type != DOT {
			return nil, fileIOResult{}, errors.New("expected '.method' after '>>'")
		}
		method = nextToken()
		if method.Type != IDENT || nextToken().Type != LPAREN {
			return nil, fileIOResult{}, errors.New("expected file method call after '>>'")
		}
		switch method.Literal(source) {
		case "read_all":
			if nextToken().Type != RPAREN {
				return nil, fileIOResult{}, errors.New("read_all expects no arguments")
			}
			out = emitFileReadAll(out)
			result.typeOf, _ = resolveTypeLayout("ptr<u8>", state.structs)
			result.hasLength = true
		case "write":
			value := nextToken()
			if value.Type != STRING && value.Type != IDENT {
				return nil, fileIOResult{}, errors.New("write expects a string or ptr<u8> variable")
			}
			if nextToken().Type != RPAREN {
				return nil, fileIOResult{}, errors.New("write expects exactly one argument")
			}
			out, err = emitFileWrite(out, value, state, source)
			if err != nil {
				return nil, fileIOResult{}, err
			}
			result = fileIOResult{typeOf: typeLayout{name: "u64", size: 8}}
		case "close":
			if nextToken().Type != RPAREN {
				return nil, fileIOResult{}, errors.New("close expects no arguments")
			}
			out = emitMovRegToReg(out, regRAX, regRDI)
			out = emitSyscall(out, 3)
			result = fileIOResult{typeOf: typeLayout{name: "u64", size: 8}}
		default:
			return nil, fileIOResult{}, errors.New("unsupported file method: " + method.Literal(source))
		}
	}
	if peekToken().Type == PIPE_QUESTION {
		nextToken()
		out, err = emitFileIOErrorHandler(out, nextToken, state, source)
		if err != nil {
			return nil, fileIOResult{}, err
		}
	}
	return out, result, nil
}
