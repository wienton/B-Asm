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

type stringConcatOperand struct {
	token       Token
	pointerSlot int
	lengthSlot  int
}

func emitStringConcat(out []byte, first Token, nextToken, peekToken func() Token, state *compilerState, source string) ([]byte, error) {
	operands := []Token{first}
	for peekToken().Type == PLUS {
		nextToken()
		operand := nextToken()
		if operand.Type != STRING && operand.Type != IDENT {
			return nil, errors.New("string concatenation expects string literals or str values")
		}
		operands = append(operands, operand)
	}
	allConstant := true
	var constantBytes []byte
	for _, operand := range operands {
		if operand.Type != STRING {
			allConstant = false
			break
		}
		constantBytes = append(constantBytes, parseStringLiteral(operand.Literal(source))...)
	}
	if allConstant {
		out = emitStaticStringAddress(out, state, "\x00"+string(constantBytes))
		out = emitMovImm64ToReg(out, regRDX, uint64(len(constantBytes)))
		return out, nil
	}

	spillSlots := make([]stringConcatOperand, len(operands))
	totalLengthSlot, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	for index, operand := range operands {
		entry := stringConcatOperand{token: operand}
		entry.pointerSlot, err = state.allocateHiddenStackSlot()
		if err != nil {
			return nil, err
		}
		entry.lengthSlot, err = state.allocateHiddenStackSlot()
		if err != nil {
			return nil, err
		}
		if operand.Type == STRING {
			out = emitStaticStringAddress(out, state, operand.Literal(source))
			out = emitMovRegToStack(out, regRAX, entry.pointerSlot)
			out = emitMovImm64ToReg(out, regRAX, uint64(len(parseStringLiteral(operand.Literal(source)))))
			out = emitMovRegToStack(out, regRAX, entry.lengthSlot)
		} else {
			name := operand.Literal(source)
			valueType, typeErr := state.getType(name)
			if typeErr != nil || !valueType.isString {
				return nil, errors.New("string concatenation operands must have type str")
			}
			offset, offsetErr := state.getStackOffset(name)
			if offsetErr != nil {
				return nil, offsetErr
			}
			out = emitMovStackToReg(out, regRAX, offset)
			out = emitMovRegToStack(out, regRAX, entry.pointerSlot)
			out = emitMovStackToReg(out, regRAX, offset+8)
			out = emitMovRegToStack(out, regRAX, entry.lengthSlot)
		}
		if index == 0 {
			out = emitMovStackToReg(out, regR10, entry.lengthSlot)
		} else {
			out = emitMovStackToReg(out, regRAX, entry.lengthSlot)
			out = emitAddRegToReg(out, regRAX, regR10)
		}
		spillSlots[index] = entry
	}
	out = emitMovRegToStack(out, regR10, totalLengthSlot)
	out = emitMovStackToReg(out, regRSI, totalLengthSlot)
	out = emitAddImm64ToReg(out, regRSI, 1)
	if state.activeRegion != "" {
		arenaOffset, offsetErr := state.getStackOffset(state.activeRegion)
		if offsetErr != nil {
			return nil, offsetErr
		}
		out = emitMovStackToReg(out, regR12, arenaOffset)
		out = emitArenaBumpAllocation(out, regR12, regRSI)
		out = emitTestRegister(out, regRAX)
		var allocated int
		out, allocated = emitRel32Branch(out, 0x0F, 0x85)
		out = emitAllocationFailure(out)
		patchRel32(out, allocated, len(out))
	} else {
		out = emitMovImm64ToReg(out, regRDI, 0)
		out = emitMovImm64ToReg(out, regRDX, 3)
		out = emitMovImm64ToReg(out, regR10, 0x22)
		out = emitMovImm64ToReg(out, regR8, ^uint64(0))
		out = emitMovImm64ToReg(out, regR9, 0)
		out = emitSyscall(out, 9)
		out = append(out, 0x48, 0x83, 0xF8, 0x00)
		var allocated int
		out, allocated = emitRel32Branch(out, 0x0F, 0x89)
		out = emitAllocationFailure(out)
		patchRel32(out, allocated, len(out))
	}
	bufferSlot, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	out = emitMovRegToStack(out, regRAX, bufferSlot)
	out = emitMovRegToReg(out, regRAX, regRDI)
	for _, operand := range spillSlots {
		out = emitMovStackToReg(out, regRSI, operand.pointerSlot)
		out = emitMovStackToReg(out, regRCX, operand.lengthSlot)
		out = append(out, 0xF3, 0xA4)
	}
	out = append(out, 0xC6, 0x07, 0)
	out = emitMovStackToReg(out, regRAX, bufferSlot)
	out = emitMovStackToReg(out, regRDX, totalLengthSlot)
	return out, nil
}

func emitAllocationFailure(out []byte) []byte {
	out = emitMovImm64ToReg(out, regRDI, 1)
	out = emitMovImm64ToReg(out, regRAX, 60)
	out = append(out, 0x0F, 0x05, 0x0F, 0x0B)
	return out
}
