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

import "encoding/binary"

func emitCollectionMem64(out []byte, opcode byte, register, base int, displacement int32) []byte {
	out = appendRexW(out, register, base)
	modRM := byte(0x80 | ((register & 7) << 3) | (base & 7))
	out = append(out, opcode, modRM)
	if base&7 == 4 {
		out = append(out, 0x20|byte(base&7))
	}
	return appendInt32(out, displacement)
}

func emitCollectionLoad(out []byte, destination, base int, displacement int32) []byte {
	return emitCollectionMem64(out, 0x8B, destination, base, displacement)
}

func emitCollectionStore(out []byte, source, base int, displacement int32) []byte {
	return emitCollectionMem64(out, 0x89, source, base, displacement)
}

func emitCollectionIndexedLoad(out []byte, destination, base, index, scale int) []byte {
	rex := byte(0x48)
	if destination >= 8 {
		rex |= 0x04
	}
	if index >= 8 {
		rex |= 0x02
	}
	if base >= 8 {
		rex |= 0x01
	}
	out = append(out, rex)
	out = append(out, 0x8B, 0x84|byte((destination&7)<<3), byte((scale&3)<<6)|byte((index&7)<<3)|byte(base&7))
	return appendInt32(out, 0)
}

func emitCollectionIndexedStore(out []byte, source, base, index, scale int) []byte {
	rex := byte(0x48)
	if source >= 8 {
		rex |= 0x04
	}
	if index >= 8 {
		rex |= 0x02
	}
	if base >= 8 {
		rex |= 0x01
	}
	out = append(out, rex)
	out = append(out, 0x89, 0x84|byte((source&7)<<3), byte((scale&3)<<6)|byte((index&7)<<3)|byte(base&7))
	return appendInt32(out, 0)
}

func emitCollectionIndexedByteLoad(out []byte, destination, base, index, scale int) []byte {
	rex := byte(0x40)
	if destination >= 8 {
		rex |= 0x04
	}
	if index >= 8 {
		rex |= 0x02
	}
	if base >= 8 {
		rex |= 0x01
	}
	out = append(out, rex, 0x0F, 0xB6, 0x84|byte((destination&7)<<3))
	out = append(out, byte((scale&3)<<6)|byte((index&7)<<3)|byte(base&7))
	return appendInt32(out, 0)
}

func emitCollectionIndexedByteStore(out []byte, source, base, index, scale int) []byte {
	rex := byte(0x40)
	if source >= 8 {
		rex |= 0x04
	}
	if index >= 8 {
		rex |= 0x02
	}
	if base >= 8 {
		rex |= 0x01
	}
	out = append(out, rex, 0x88, 0x84|byte((source&7)<<3))
	out = append(out, byte((scale&3)<<6)|byte((index&7)<<3)|byte(base&7))
	return appendInt32(out, 0)
}

func appendInt32(out []byte, value int32) []byte {
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], uint32(value))
	return append(out, encoded[:]...)
}

func emitCollectionShiftLeft(out []byte, register, amount int) []byte {
	out = appendRexW(out, 4, register)
	return append(out, 0xC1, 0xC0|byte(register&7), byte(amount))
}

func emitCollectionMultiplyImmediate(out []byte, destination, source int, immediate int32) []byte {
	out = appendRexW(out, destination, source)
	out = append(out, 0x69, 0xC0|byte((destination&7)<<3)|byte(source&7))
	return appendInt32(out, immediate)
}

func emitCollectionMmap(out []byte, size uint64) []byte {
	out = emitMovImm64ToReg(out, regRDI, 0)
	out = emitMovImm64ToReg(out, regRSI, size)
	out = emitMovImm64ToReg(out, regRDX, 3)
	out = emitMovImm64ToReg(out, 10, 0x22)
	out = emitMovImm64ToReg(out, regR8, ^uint64(0))
	out = emitMovImm64ToReg(out, regR9, 0)
	return emitSyscall(out, 9)
}

func emitArenaBumpAllocation(out []byte, arenaRegister, sizeRegister int) []byte {
	out = emitMovRegToReg(out, arenaRegister, regRDI)
	out = emitCollectionLoad(out, regR10, regRDI, 8)
	out = emitCollectionLoad(out, regRAX, regRDI, 0)
	out = emitMovRegToReg(out, sizeRegister, regRSI)
	out = emitMovRegToReg(out, regR10, regRDX)
	out = emitAddRegToReg(out, regRSI, regRDX)
	out = emitCollectionLoad(out, regRCX, regRDI, 16)
	out = emitCmpRegToReg(out, regRCX, regRDX)
	var inBounds int
	out, inBounds = emitRel32Branch(out, 0x0F, 0x86)
	out = append(out, 0x31, 0xC0)
	var done int
	out, done = emitRel32Branch(out, 0xE9)
	inBoundsLabel := len(out)
	out = emitAddRegToReg(out, regR10, regRAX)
	out = emitCollectionStore(out, regRDX, regRDI, 8)
	doneLabel := len(out)
	patchRel32(out, inBounds, inBoundsLabel)
	patchRel32(out, done, doneLabel)
	return out
}

func emitCollectionReturn(out []byte, registers ...int) []byte {
	for index := len(registers) - 1; index >= 0; index-- {
		out = emitPopReg(out, registers[index])
	}
	out = append(out, 0xC9, 0xC3)
	return out
}

func compileCollectionFunction(function FuncAST) ([]byte, []Relocation, bool, error) {
	if code, relocs, handled, err := compileMemoryFunction(function); handled || err != nil {
		return code, relocs, handled, err
	}
	if code, relocs, handled, err := compileArenaFunction(function); handled || err != nil {
		return code, relocs, handled, err
	}
	switch function.name {
	case "vector_new":
		code, err := compileVectorNew(function)
		return code, nil, true, err
	case "Vector.push":
		code, err := compileVectorPush(function)
		return code, nil, true, err
	case "Vector.pop":
		code, err := compileVectorPop(function)
		return code, nil, true, err
	case "Vector.get":
		code, err := compileVectorGet(function)
		return code, nil, true, err
	case "Vector.extend":
		code, err := compileVectorExtend(function)
		return code, nil, true, err
	case "Vector.read_from":
		code, err := compileVectorReadFrom(function)
		return code, nil, true, err
	case "Vector.on":
		code, err := compileVectorOn(function)
		return code, nil, true, err
	default:
		return compileHashMapFunction(function)
	}
}

func emitVectorExtendCore(out []byte) []byte {
	registers := []int{regRBX, regR12, regR13, regR14, regR15}
	for _, register := range registers {
		out = emitPushReg(out, register)
	}
	out = emitMovRegToReg(out, regRDI, regR12)
	out = emitMovRegToReg(out, regRSI, regR13)
	out = emitMovRegToReg(out, regRDX, regR14)
	out = emitCollectionLoad(out, regR15, regR12, 0)
	out = emitCollectionLoad(out, regRBX, regR12, 8)
	out = emitCollectionLoad(out, regR8, regR12, 16)
	out = emitMovRegToReg(out, regRBX, regR9)
	out = emitAddRegToReg(out, regR14, regR9)
	out = emitCmpRegToReg(out, regR8, regR9)
	var appendWithoutResize int
	out, appendWithoutResize = emitRel32Branch(out, 0x0F, 0x86)
	out = emitMovRegToReg(out, regR8, regR15)
	out = emitTestRegister(out, regR15)
	var capacityReady int
	out, capacityReady = emitRel32Branch(out, 0x0F, 0x85)
	out = emitMovImm64ToReg(out, regR15, 8)
	capacityLoop := len(out)
	out = emitCmpRegToReg(out, regR9, regR15)
	var capacityLargeEnough int
	out, capacityLargeEnough = emitRel32Branch(out, 0x0F, 0x83)
	out = emitCollectionShiftLeft(out, regR15, 1)
	var capacityContinue int
	out, capacityContinue = emitRel32Branch(out, 0xE9)
	patchRel32(out, capacityContinue, capacityLoop)
	allocate := len(out)
	patchRel32(out, capacityReady, capacityLoop)
	patchRel32(out, capacityLargeEnough, allocate)
	out = emitCollectionLoad(out, regRDI, regR12, 24)
	out = emitTestRegister(out, regRDI)
	var useMmap int
	out, useMmap = emitRel32Branch(out, 0x0F, 0x84)
	out = emitArenaBumpAllocation(out, regRDI, regR15)
	out = emitTestRegister(out, regRAX)
	var arenaAllocationFailed int
	out, arenaAllocationFailed = emitRel32Branch(out, 0x0F, 0x84)
	var arenaAllocated int
	out, arenaAllocated = emitRel32Branch(out, 0xE9)
	mmapAllocation := len(out)
	patchRel32(out, useMmap, mmapAllocation)
	out = emitMovImm64ToReg(out, regRDI, 0)
	out = emitMovRegToReg(out, regR15, regRSI)
	out = emitMovImm64ToReg(out, regRDX, 3)
	out = emitMovImm64ToReg(out, 10, 0x22)
	out = emitMovImm64ToReg(out, regR8, ^uint64(0))
	out = emitMovImm64ToReg(out, regR9, 0)
	out = emitSyscall(out, 9)
	out = append(out, 0x48, 0x83, 0xF8, 0x00)
	var allocationFailure int
	out, allocationFailure = emitRel32Branch(out, 0x0F, 0x8C)
	allocationReady := len(out)
	patchRel32(out, arenaAllocated, allocationReady)
	patchRel32(out, arenaAllocationFailed, allocationFailure)
	out = emitMovRegToReg(out, regRAX, regR10)
	out = emitCollectionLoad(out, regRSI, regR12, 0)
	out = emitMovRegToReg(out, regR10, regRDI)
	out = emitMovRegToReg(out, regRBX, regRCX)
	out = append(out, 0xF3, 0xA4)
	out = emitCollectionLoad(out, regRAX, regR12, 24)
	out = emitTestRegister(out, regRAX)
	var arenaBuffer int
	out, arenaBuffer = emitRel32Branch(out, 0x0F, 0x85)
	out = emitCollectionLoad(out, regRDI, regR12, 0)
	out = emitCollectionLoad(out, regRSI, regR12, 16)
	out = emitSyscall(out, 11)
	patchRel32(out, arenaBuffer, len(out))
	out = emitCollectionStore(out, regR10, regR12, 0)
	out = emitCollectionStore(out, regR15, regR12, 16)
	appendData := len(out)
	patchRel32(out, appendWithoutResize, appendData)
	out = emitCollectionLoad(out, regRDI, regR12, 0)
	out = emitAddRegToReg(out, regRBX, regRDI)
	out = emitMovRegToReg(out, regR13, regRSI)
	out = emitMovRegToReg(out, regR14, regRCX)
	out = append(out, 0xF3, 0xA4)
	out = emitMovRegToReg(out, regRBX, regRAX)
	out = emitAddRegToReg(out, regR14, regRAX)
	out = emitCollectionStore(out, regRAX, regR12, 8)
	var done int
	out, done = emitRel32Branch(out, 0xE9)
	allocationError := len(out)
	for index := len(registers) - 1; index >= 0; index-- {
		out = emitPopReg(out, registers[index])
	}
	patchRel32(out, allocationFailure, allocationError)
	patchRel32(out, done, len(out))
	return out
}

func compileVectorExtend(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitMovStackToReg(code, regRDI, state.vars[function.args[0]])
	code = emitMovStackToReg(code, regRSI, state.vars[function.args[1]])
	code = emitMovStackToReg(code, regRDX, state.vars[function.args[2]])
	code = emitVectorExtendCore(code)
	return append(code, 0xC9, 0xC3), nil
}

func collectionFunctionPrologue(function FuncAST) ([]byte, *compilerState, error) {
	state := newCompilerState(function.structs)
	for name, value := range function.constants {
		state.constants[name] = value
	}
	code, err := EmitPrologue(nil, state, function.args, function.argTypes)
	return code, state, err
}

func compileVectorNew(function FuncAST) ([]byte, error) {
	code, _, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR12)
	code = emitCollectionMmap(code, 32)
	code = append(code, 0x48, 0x83, 0xF8, 0x00)
	var headerFailure int
	code, headerFailure = emitRel32Branch(code, 0x0F, 0x8C)
	code = emitMovRegToReg(code, regRAX, regR12)
	code = emitCollectionMmap(code, 8)
	code = append(code, 0x48, 0x83, 0xF8, 0x00)
	var dataFailure int
	code, dataFailure = emitRel32Branch(code, 0x0F, 0x8C)
	code = emitCollectionStore(code, regRAX, regR12, 0)
	code = emitMovImm64ToReg(code, regRDX, 8)
	code = emitCollectionStore(code, regRDX, regR12, 16)
	code = emitMovImm64ToReg(code, regRDX, 0)
	code = emitCollectionStore(code, regRDX, regR12, 24)
	code = emitMovRegToReg(code, regR12, regRAX)
	var successJump int
	code, successJump = emitRel32Branch(code, 0xE9)
	cleanup := len(code)
	code = emitPushReg(code, regRAX)
	code = emitMovRegToReg(code, regR12, regRDI)
	code = emitMovImm64ToReg(code, regRSI, 32)
	code = emitSyscall(code, 11)
	code = emitPopReg(code, regRAX)
	returnLabel := len(code)
	code = emitCollectionReturn(code, regR12)
	patchRel32(code, headerFailure, returnLabel)
	patchRel32(code, dataFailure, cleanup)
	patchRel32(code, successJump, returnLabel)
	return code, nil
}

func compileVectorOn(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	registers := []int{regRBX, regR12, regR13, regR14, regR15}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regR13, regRBP, int32(state.vars[function.args[1]]))
	code = emitCollectionLoad(code, regRBX, regR12, 16)
	code = emitMovRegToReg(code, regRBX, regRSI)
	code = emitArenaBumpAllocation(code, regR13, regRSI)
	code = emitTestRegister(code, regRAX)
	var allocationFailed int
	code, allocationFailed = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regRAX, regR14)
	code = emitCollectionLoad(code, regR15, regR12, 0)
	code = emitCollectionLoad(code, regRCX, regR12, 8)
	code = emitMovRegToReg(code, regR15, regRSI)
	code = emitMovRegToReg(code, regR14, regRDI)
	code = append(code, 0xF3, 0xA4)
	code = emitMovRegToReg(code, regR15, regRDI)
	code = emitMovRegToReg(code, regRBX, regRSI)
	code = emitSyscall(code, 11)
	code = emitCollectionStore(code, regR14, regR12, 0)
	code = emitCollectionStore(code, regR13, regR12, 24)
	code = emitMovRegToReg(code, regR12, regRAX)
	var done int
	code, done = emitRel32Branch(code, 0xE9)
	failureLabel := len(code)
	code = append(code, 0x31, 0xC0)
	doneLabel := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, allocationFailed, failureLabel)
	patchRel32(code, done, doneLabel)
	return code, nil
}

func compileVectorPush(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	selfOffset := state.vars[function.args[0]]
	valueOffset := state.vars[function.args[1]]
	registers := []int{regRBX, regR12, regR13, regR14, regR15}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(selfOffset))
	code = emitCollectionLoad(code, regR13, regR12, 0)
	code = emitCollectionLoad(code, regR14, regR12, 8)
	code = emitCollectionLoad(code, regR15, regR12, 16)
	code = emitCmpRegToReg(code, regR15, regR14)
	var appendExisting int
	code, appendExisting = emitRel32Branch(code, 0x0F, 0x82)
	code = emitMovRegToReg(code, regR15, regR11)
	code = emitMovRegToReg(code, regR15, regR8)
	code = emitCollectionShiftLeft(code, regR15, 1)
	code = emitMovRegToReg(code, regR15, regRSI)
	code = emitCollectionLoad(code, regRDI, regR12, 24)
	code = emitTestRegister(code, regRDI)
	var useMmap int
	code, useMmap = emitRel32Branch(code, 0x0F, 0x84)
	code = emitArenaBumpAllocation(code, regRDI, regR15)
	code = emitTestRegister(code, regRAX)
	var arenaAllocationFailed int
	code, arenaAllocationFailed = emitRel32Branch(code, 0x0F, 0x84)
	var arenaAllocated int
	code, arenaAllocated = emitRel32Branch(code, 0xE9)
	mmapAllocation := len(code)
	patchRel32(code, useMmap, mmapAllocation)
	code = emitMovImm64ToReg(code, regRDI, 0)
	code = emitMovImm64ToReg(code, regRDX, 3)
	code = emitMovImm64ToReg(code, 10, 0x22)
	code = emitMovImm64ToReg(code, regR8, ^uint64(0))
	code = emitMovImm64ToReg(code, regR9, 0)
	code = emitSyscall(code, 9)
	code = append(code, 0x48, 0x83, 0xF8, 0x00)
	var resizeFailure int
	code, resizeFailure = emitRel32Branch(code, 0x0F, 0x8C)
	allocationReady := len(code)
	patchRel32(code, arenaAllocated, allocationReady)
	patchRel32(code, arenaAllocationFailed, resizeFailure)
	code = emitMovRegToReg(code, regRAX, regRBX)
	code = emitMovRegToReg(code, regRBX, regRDI)
	code = emitMovRegToReg(code, regR13, regRSI)
	code = emitMovRegToReg(code, regR14, regRCX)
	code = append(code, 0xF3, 0xA4)
	code = emitCollectionLoad(code, regRAX, regR12, 24)
	code = emitTestRegister(code, regRAX)
	var arenaBuffer int
	code, arenaBuffer = emitRel32Branch(code, 0x0F, 0x85)
	code = emitMovRegToReg(code, regR13, regRDI)
	code = emitMovRegToReg(code, regR11, regRSI)
	code = emitSyscall(code, 11)
	patchRel32(code, arenaBuffer, len(code))
	code = emitMovRegToReg(code, regRBX, regR13)
	code = emitCollectionStore(code, regR13, regR12, 0)
	code = emitCollectionStore(code, regR15, regR12, 16)
	appendValue := len(code)
	patchRel32(code, appendExisting, appendValue)
	code = emitCollectionLoad(code, regRDX, regRBP, int32(valueOffset))
	code = emitCollectionIndexedByteStore(code, regRDX, regR13, regR14, 0)
	code = emitAddImm64ToReg(code, regR14, 1)
	code = emitCollectionStore(code, regR14, regR12, 8)
	code = append(code, 0x31, 0xC0)
	var doneJump int
	code, doneJump = emitRel32Branch(code, 0xE9)
	errorPath := len(code)
	var errorJump int
	code, errorJump = emitRel32Branch(code, 0xE9)
	done := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, resizeFailure, errorPath)
	patchRel32(code, doneJump, done)
	patchRel32(code, errorJump, done)
	return code, nil
}

func compileVectorPop(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	registers := []int{regR12, regR13, regR14}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regR14, regR12, 8)
	code = emitTestRegister(code, regR14)
	var empty int
	code, empty = emitRel32Branch(code, 0x0F, 0x84)
	code = append(code, 0x49, 0xFF, 0xCE)
	code = emitCollectionStore(code, regR14, regR12, 8)
	code = emitCollectionLoad(code, regR13, regR12, 0)
	code = emitCollectionIndexedByteLoad(code, regRAX, regR13, regR14, 0)
	var doneJump int
	code, doneJump = emitRel32Branch(code, 0xE9)
	emptyLabel := len(code)
	code = append(code, 0x31, 0xC0)
	done := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, empty, emptyLabel)
	patchRel32(code, doneJump, done)
	return code, nil
}

func compileVectorGet(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitCollectionLoad(code, regRDI, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regRSI, regRBP, int32(state.vars[function.args[1]]))
	var missing int
	if function.boundsChecks {
		code = emitCollectionLoad(code, regRDX, regRDI, 8)
		code = emitCmpRegToReg(code, regRDX, regRSI)
		code, missing = emitRel32Branch(code, 0x0F, 0x83)
	}
	code = emitCollectionLoad(code, regRDX, regRDI, 0)
	code = emitCollectionIndexedByteLoad(code, regRAX, regRDX, regRSI, 0)
	if function.boundsChecks {
		var doneJump int
		code, doneJump = emitRel32Branch(code, 0xE9)
		missingLabel := len(code)
		code = append(code, 0x31, 0xC0)
		done := len(code)
		patchRel32(code, missing, missingLabel)
		patchRel32(code, doneJump, done)
	}
	code = append(code, 0xC9, 0xC3)
	return code, nil
}

func compileVectorReadFrom(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	registers := []int{regRBX, regR12, regR13, regR14}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitTestRegister(code, regR12)
	var invalidHandle int
	code, invalidHandle = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionLoad(code, regR13, regR12, 0)
	code = emitTestRegister(code, regR13)
	var invalidData int
	code, invalidData = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionLoad(code, regR14, regR12, 8)
	code = emitCollectionLoad(code, regRBX, regR12, 16)
	code = emitCmpRegToReg(code, regR14, regRBX)
	var invalidLength int
	code, invalidLength = emitRel32Branch(code, 0x0F, 0x82)
	code = emitMovRegToReg(code, regRBX, regR8)
	code = emitSubRegToReg(code, regR14, regR8)
	code = emitMovStackToReg(code, regRDX, state.vars[function.args[2]])
	code = emitCmpRegToReg(code, regR8, regRDX)
	var insufficientCapacity int
	code, insufficientCapacity = emitRel32Branch(code, 0x0F, 0x87)
	code = emitMovStackToReg(code, regRDI, state.vars[function.args[1]])
	code = emitMovRegToReg(code, regR13, regRSI)
	code = emitAddRegToReg(code, regR14, regRSI)
	code = emitSyscall(code, 0)
	code = emitTestRegister(code, regRAX)
	var syscallFailed int
	code, syscallFailed = emitRel32Branch(code, 0x0F, 0x88)
	code = emitAddRegToReg(code, regRAX, regR14)
	code = emitCollectionStore(code, regR14, regR12, 8)
	var done int
	code, done = emitRel32Branch(code, 0xE9)
	invalid := len(code)
	code = emitMovImm64ToReg(code, regRAX, ^uint64(0))
	doneLabel := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, invalidHandle, invalid)
	patchRel32(code, invalidData, invalid)
	patchRel32(code, invalidLength, invalid)
	patchRel32(code, insufficientCapacity, invalid)
	patchRel32(code, syscallFailed, doneLabel)
	patchRel32(code, done, doneLabel)
	return code, nil
}
