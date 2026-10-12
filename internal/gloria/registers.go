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

var pinnedRegisterIDs = map[string]int{
	"rax": 0,
	"rcx": 1,
	"rdx": 2,
	"rbx": 3,
	"rsi": 6,
	"rdi": 7,
	"r8":  8,
	"r9":  9,
	"r10": 10,
	"r11": 11,
	"r12": 12,
	"r13": 13,
	"r14": 14,
	"r15": 15,
}

var calleeSavedPinnedRegisters = map[int]bool{
	3:  true,
	12: true,
	13: true,
	14: true,
	15: true,
}

type registerAllocation struct {
	variables map[string]int
	owners    map[int]string
	ordered   []int
}

func resolvePinnedRegister(literal string) (int, error) {
	name := strings.TrimPrefix(literal, "@")
	reg, ok := pinnedRegisterIDs[name]
	if !ok {
		return 0, errors.New("invalid register hint; rsp and rbp cannot be pinned")
	}
	return reg, nil
}

func collectRegisterHints(tokens []Token, source string) (*registerAllocation, error) {
	allocation := &registerAllocation{
		variables: make(map[string]int),
		owners:    make(map[int]string),
	}
	hasRawEmission := false
	for index, token := range tokens {
		if token.Type == IDENT && (token.Literal(source) == "asm" || token.Literal(source) == "raw") {
			hasRawEmission = true
		}
		if token.Type != LET {
			continue
		}
		declarationIndex := index + 1
		if declarationIndex < len(tokens) && tokens[declarationIndex].Type == MUT {
			declarationIndex++
		}
		if declarationIndex+1 >= len(tokens) || tokens[declarationIndex].Type != ATREG || tokens[declarationIndex+1].Type != IDENT {
			continue
		}
		name := tokens[declarationIndex+1].Literal(source)
		reg, err := resolvePinnedRegister(tokens[declarationIndex].Literal(source))
		if err != nil {
			return nil, err
		}
		if owner, occupied := allocation.owners[reg]; occupied {
			return nil, errors.New("register is already pinned by '" + owner + "'")
		}
		allocation.variables[name] = reg
		allocation.owners[reg] = name
		if calleeSavedPinnedRegisters[reg] {
			allocation.ordered = append(allocation.ordered, reg)
		}
	}
	if hasRawEmission && len(allocation.ordered) != 0 {
		return nil, errors.New("raw assembly cannot be combined with pinned registers")
	}
	if err := validateVolatileRegisterPins(tokens, source, allocation); err != nil {
		return nil, err
	}
	return allocation, nil
}

func validateVolatileRegisterPins(tokens []Token, source string, allocation *registerAllocation) error {
	var volatileName string
	for name, reg := range allocation.variables {
		if !calleeSavedPinnedRegisters[reg] {
			if volatileName != "" {
				return errors.New("only one volatile register may be pinned in a function")
			}
			volatileName = name
		}
	}
	if volatileName == "" {
		return nil
	}
	var significant []Token
	for _, token := range tokens {
		if token.Type != ILLEGAL && token.Type != MUT {
			significant = append(significant, token)
		}
	}
	if len(significant) != 9 || significant[0].Type != LET || significant[1].Type != ATREG || significant[2].Type != IDENT || significant[3].Type != COLON || significant[4].Type != IDENT || significant[5].Type != ASSIGN || significant[6].Type != INT || significant[7].Type != RETURN || significant[8].Type != IDENT || significant[2].Literal(source) != volatileName || significant[8].Literal(source) != volatileName {
		return errors.New("volatile register pin is clobbered by this function's emitted operations")
	}
	if _, err := resolvePinnedRegister(significant[1].Literal(source)); err != nil {
		return err
	}
	return nil
}

func emitStoreLocal(out []byte, state *compilerState, name string, srcReg, offset int) []byte {
	valueType, hasType := state.varTypes[name]
	if fiberOffset, inFiber := state.fiberLocals[name]; inFiber {
		if hasType && valueType.size == 1 {
			return emitMovByteRegToRsp(out, srcReg, fiberOffset)
		}
		return emitMovRegToRsp(out, srcReg, fiberOffset)
	}
	if hasType && valueType.size == 1 {
		out = emitMovByteRegToStack(out, srcReg, offset)
		if pinnedReg, pinned := state.pinnedVariables[name]; pinned {
			out = emitMovzxByteRegToReg(out, srcReg, pinnedReg)
		}
		return out
	}
	out = emitMovRegToStack(out, srcReg, offset)
	if pinnedReg, pinned := state.pinnedVariables[name]; pinned {
		out = emitMovRegToReg(out, srcReg, pinnedReg)
	}
	return out
}

func emitLoadLocal(out []byte, state *compilerState, name string, dstReg, offset int) []byte {
	if fiberOffset, inFiber := state.fiberLocals[name]; inFiber {
		if valueType, hasType := state.varTypes[name]; hasType && valueType.size == 1 {
			return emitMovzxByteRspToReg(out, dstReg, fiberOffset)
		}
		return emitMovRspToReg(out, dstReg, fiberOffset)
	}
	if valueType, hasType := state.varTypes[name]; hasType && valueType.size == 1 {
		return emitMovzxByteStackToReg(out, dstReg, offset)
	}
	return emitMovStackToReg(out, dstReg, offset)
}
