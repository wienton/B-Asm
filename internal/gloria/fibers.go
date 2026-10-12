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

var fiberSavedRegisters = []int{
	regRAX, regRCX, regRDX, regRBX, regRBP, regRSI, regRDI,
	regR8, regR9, 10, 11, regR12, regR13, regR14, regR15,
}

func emitInitializeFiberScheduler(out []byte, state *compilerState) []byte {
	out = emitCollectionMmap(out, 4096)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var mappingFailure int
	out, mappingFailure = emitRel32Branch(out, 0x0F, 0x8C)
	out = emitMovRegToStack(out, regRAX, state.fiberSchedulerOffset)
	out = emitMovStackToReg(out, regRDI, state.fiberSchedulerOffset)
	out = emitMovImm64ToReg(out, regRAX, 1)
	out = emitCollectionStore(out, regRAX, regRDI, 0)
	out = emitMovImm64ToReg(out, regRAX, 0)
	out = emitCollectionStore(out, regRAX, regRDI, 8)
	out = emitMovImm64ToReg(out, regRAX, 1)
	out = emitCollectionStore(out, regRAX, regRDI, 24)
	out = emitCollectionMmap(out, 255*4096)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var stackPoolFailure int
	out, stackPoolFailure = emitRel32Branch(out, 0x0F, 0x8C)
	out = emitMovRegToStack(out, regRAX, state.fiberStackPoolOffset)
	var initializationDone int
	out, initializationDone = emitRel32Branch(out, 0xE9)
	failure := len(out)
	out = emitMovImm64ToReg(out, regRAX, 0)
	out = emitMovRegToStack(out, regRAX, state.fiberSchedulerOffset)
	out = emitMovRegToStack(out, regRAX, state.fiberStackPoolOffset)
	complete := len(out)
	patchRel32(out, mappingFailure, failure)
	patchRel32(out, stackPoolFailure, failure)
	patchRel32(out, initializationDone, complete)
	return out
}

func emitFiberScheduler(out []byte) []byte {
	out = emitRspLoad(out, regR15, 128)
	out = emitCollectionLoad(out, regRAX, regR15, 8)
	out = emitMovRegToReg(out, regRAX, regRDX)
	out = emitCollectionShiftLeft(out, regRDX, 4)
	out = emitAddRegToReg(out, regR15, regRDX)
	out = emitAddImm64ToReg(out, regRDX, 16)
	out = emitCollectionStore(out, regRSP, regRDX, 0)
	out = emitCollectionLoad(out, regR8, regR15, 0)
	nextCandidate := len(out)
	out = append(out, 0x48, 0xFF, 0xC0)
	out = emitCmpRegToReg(out, regR8, regRAX)
	var inRange int
	out, inRange = emitRel32Branch(out, 0x0F, 0x82)
	out = emitMovImm64ToReg(out, regRAX, 0)
	inRangeLabel := len(out)
	out = emitMovRegToReg(out, regRAX, regRDX)
	out = emitCollectionShiftLeft(out, regRDX, 4)
	out = emitAddRegToReg(out, regR15, regRDX)
	out = emitAddImm64ToReg(out, regRDX, 16)
	out = emitCollectionLoad(out, regR10, regRDX, 8)
	out = emitTestRegister(out, regR10)
	var inactive int
	out, inactive = emitRel32Branch(out, 0x0F, 0x84)
	out = emitCollectionStore(out, regRAX, regR15, 8)
	out = emitCollectionLoad(out, regR10, regRDX, 0)
	out = emitCollectionLoad(out, regRBP, regR10, 88)
	out = emitMovRegToReg(out, regR15, regRBX)
	out = emitMovRegToReg(out, regR10, regRSP)
	out = append(out, 0xC3)
	inactiveLabel := len(out)
	var scanAgain int
	out, scanAgain = emitRel32Branch(out, 0xE9)
	patchRel32(out, scanAgain, nextCandidate)
	patchRel32(out, inRange, inRangeLabel)
	patchRel32(out, inactive, inactiveLabel)
	return out
}

func emitYield(out []byte, state *compilerState) []byte {
	out = emitMovStackToReg(out, regRAX, state.fiberSchedulerOffset)
	out = emitPushReg(out, regRAX)
	for _, register := range fiberSavedRegisters {
		out = emitPushReg(out, register)
	}
	var schedulerCall int
	out, schedulerCall = emitRel32Branch(out, 0xE8)
	for index := len(fiberSavedRegisters) - 1; index >= 0; index-- {
		out = emitPopReg(out, fiberSavedRegisters[index])
	}
	out = append(out, 0x48, 0x83, 0xC4, 0x08)
	var skipScheduler int
	out, skipScheduler = emitRel32Branch(out, 0xE9)
	scheduler := len(out)
	out = emitFiberScheduler(out)
	resumeScheduler := len(out)
	patchRel32(out, schedulerCall, scheduler)
	patchRel32(out, skipScheduler, resumeScheduler)
	return out
}

func emitFiberBody(out []byte, body []Token, state *compilerState, functionTable map[string]FunctionProto, stringPool *staticStringPool, source string) ([]byte, error) {
	body = append(body, Token{Type: RBRACE})
	index := 0
	nextToken := func() Token {
		if index >= len(body) {
			return Token{Type: EOF}
		}
		token := body[index]
		index++
		return token
	}
	peekToken := func() Token {
		if index >= len(body) {
			return Token{Type: EOF}
		}
		return body[index]
	}
	previousInFiber := state.inFiberBody
	previousOffset := state.fiberLocalOffset
	previousLocals := state.fiberLocals
	state.inFiberBody = true
	state.fiberLocalOffset = 0
	state.fiberLocals = make(map[string]int)
	out = emitSubRsp(out, 128)
	context := bodyCallContext{functions: functionTable, stringPool: stringPool}
	out, err := emitUntilBody(out, nextToken, peekToken, state, source, context)
	for name := range state.fiberLocals {
		delete(state.vars, name)
		delete(state.declared, name)
		delete(state.mutable, name)
		delete(state.varTypes, name)
	}
	state.inFiberBody = previousInFiber
	state.fiberLocalOffset = previousOffset
	state.fiberLocals = previousLocals
	return out, err
}

func emitCmpImmediate32(out []byte, register int, value int32) []byte {
	out = appendRexW(out, 7, register)
	out = append(out, 0x81, 0xF8|byte(register&7))
	return appendInt32(out, value)
}

func emitFiberBlock(out []byte, nextToken func() Token, state *compilerState, functionTable map[string]FunctionProto, stringPool *staticStringPool, source string) ([]byte, error) {
	if nextToken().Type != LBRACE {
		return nil, errors.New("expected '{' after fiber")
	}
	var body []Token
	depth := 1
	for depth > 0 {
		token := nextToken()
		if token.Type == EOF {
			return nil, errors.New("unclosed '{' in fiber block")
		}
		if token.Type == LBRACE {
			depth++
		}
		if token.Type == RBRACE {
			depth--
			if depth == 0 {
				break
			}
		}
		body = append(body, token)
	}
	fiberLocals := make(map[string]struct{})
	for index, token := range body {
		if token.Type != LET {
			continue
		}
		nameIndex := index + 1
		if nameIndex < len(body) && body[nameIndex].Type == MUT {
			nameIndex++
		}
		if nameIndex < len(body) && body[nameIndex].Type == ATREG {
			nameIndex++
		}
		if nameIndex < len(body) && body[nameIndex].Type == IDENT {
			fiberLocals[body[nameIndex].Literal(source)] = struct{}{}
		}
	}
	for index, token := range body {
		if token.Type != IDENT {
			continue
		}
		name := token.Literal(source)
		if origin, exists := state.pointerOrigins[name]; exists {
			if _, isLocal := fiberLocals[name]; !isLocal {
				return nil, makeDiagnostic(source, state.filename, "Semantic", token.Start, "cannot capture pointer to stack local '"+origin+"' in fiber")
			}
		}
		if name != "addr_of" || index+2 >= len(body) || body[index+1].Type != LPAREN || body[index+2].Type != IDENT {
			continue
		}
		origin := body[index+2].Literal(source)
		if _, isLocal := fiberLocals[origin]; isLocal || !state.declared[origin] {
			continue
		}
		return nil, makeDiagnostic(source, state.filename, "Semantic", body[index+2].Start, "cannot capture pointer to stack local '"+origin+"' in fiber")
	}
	stackOffset, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	entryOffset, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	out = emitMovStackToReg(out, regRAX, state.fiberStackPoolOffset)
	out = emitTestRegister(out, regRAX)
	var allocationFailure int
	out, allocationFailure = emitRel32Branch(out, 0x0F, 0x84)
	out = emitMovStackToReg(out, regR12, state.fiberSchedulerOffset)
	out = emitCollectionLoad(out, regR13, regR12, 0)
	out = emitMovImm64ToReg(out, regR14, 1)
	findReusableSlot := len(out)
	out = emitCmpRegToReg(out, regR13, regR14)
	var allocateNewSlot int
	out, allocateNewSlot = emitRel32Branch(out, 0x0F, 0x83)
	out = emitMovRegToReg(out, regR14, regR15)
	out = emitCollectionShiftLeft(out, regR15, 4)
	out = emitAddRegToReg(out, regR12, regR15)
	out = emitAddImm64ToReg(out, regR15, 16)
	out = emitCollectionLoad(out, regRAX, regR15, 8)
	out = emitTestRegister(out, regRAX)
	var reusableSlot int
	out, reusableSlot = emitRel32Branch(out, 0x0F, 0x84)
	out = append(out, 0x49, 0xFF, 0xC6)
	var nextSlot int
	out, nextSlot = emitRel32Branch(out, 0xE9)
	patchRel32(out, nextSlot, findReusableSlot)
	newSlot := len(out)
	patchRel32(out, allocateNewSlot, newSlot)
	out = emitCmpImmediate32(out, regR13, 255)
	var fullScheduler int
	out, fullScheduler = emitRel32Branch(out, 0x0F, 0x83)
	out = emitMovRegToReg(out, regR13, regR14)
	out = append(out, 0x49, 0xFF, 0xC5)
	out = emitCollectionStore(out, regR13, regR12, 0)
	out = emitMovRegToReg(out, regR14, regR15)
	out = emitCollectionShiftLeft(out, regR15, 4)
	out = emitAddRegToReg(out, regR12, regR15)
	out = emitAddImm64ToReg(out, regR15, 16)
	patchRel32(out, reusableSlot, len(out))
	out = emitMovImm64ToReg(out, regRAX, 1)
	out = emitCollectionStore(out, regRAX, regR15, 8)
	out = emitMovStackToReg(out, regRAX, state.fiberStackPoolOffset)
	out = emitMovRegToReg(out, regR14, regR10)
	out = emitCollectionShiftLeft(out, regR10, 12)
	out = emitAddRegToReg(out, regRAX, regR10)
	out = emitMovRegToStack(out, regR10, stackOffset)
	out = emitMovRegToStack(out, regR15, entryOffset)
	out = emitMovStackToReg(out, regR15, stackOffset)
	out = emitAddImm64ToReg(out, regR15, 3960)
	out = emitMovRegToStack(out, regR15, entryOffset+8)
	out = emitMovRegToReg(out, regR15, regRDI)
	out = emitMovImm64ToReg(out, regRCX, 17)
	out = emitMovImm64ToReg(out, regRAX, 0)
	out = append(out, 0xF3, 0x48, 0xAB)
	out = emitMovStackToReg(out, regR15, entryOffset+8)
	leaPosition := len(out)
	out = append(out, 0x48, 0x8D, 0x05, 0, 0, 0, 0)
	out = emitCollectionStore(out, regRAX, regR15, 0)
	out = emitCollectionStore(out, regRBP, regR15, 88)
	out = emitMovStackToReg(out, regRAX, state.fiberSchedulerOffset)
	out = emitCollectionStore(out, regRAX, regR15, 96)
	out = emitMovStackToReg(out, regR14, entryOffset)
	out = emitCollectionStore(out, regR15, regR14, 0)
	var skipBody int
	out, skipBody = emitRel32Branch(out, 0xE9)
	fiberEntry := len(out)
	patchRel32(out, leaPosition+3, fiberEntry)
	out, err = emitFiberBody(out, body, state, functionTable, stringPool, source)
	if err != nil {
		return nil, err
	}
	out = emitMovStackToReg(out, regR12, state.fiberSchedulerOffset)
	out = emitCollectionLoad(out, regR13, regR12, 8)
	out = emitMovRegToReg(out, regR13, regR14)
	out = emitCollectionShiftLeft(out, regR14, 4)
	out = emitAddRegToReg(out, regR12, regR14)
	out = emitAddImm64ToReg(out, regR14, 16)
	out = emitMovImm64ToReg(out, regRAX, 0)
	out = emitCollectionStore(out, regRAX, regR14, 8)
	out = emitYield(out, state)
	out = append(out, 0x0F, 0x0B)
	afterBody := len(out)
	patchRel32(out, skipBody, afterBody)
	patchRel32(out, allocationFailure, afterBody)
	patchRel32(out, fullScheduler, afterBody)
	return out, nil
}
