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

func emitCollectionAnd(out []byte, source, destination int) []byte {
	out = appendRexW(out, source, destination)
	return append(out, 0x21, 0xC0|byte((source&7)<<3)|byte(destination&7))
}

func emitCollectionCmpImm8(out []byte, register int, value byte) []byte {
	out = appendRexW(out, 7, register)
	return append(out, 0x83, 0xF8|byte(register&7), value)
}

func emitCollectionLoadByte(out []byte, destination, base int) []byte {
	rex := byte(0x40)
	if destination >= 8 {
		rex |= 0x04
	}
	if base >= 8 {
		rex |= 0x01
	}
	out = append(out, rex, 0x0F, 0xB6, 0x00|byte((destination&7)<<3)|byte(base&7))
	if base&7 == 4 {
		out = append(out, 0x20|byte(base&7))
	}
	return out
}

func emitCollectionXor(out []byte, source, destination int) []byte {
	out = appendRexW(out, source, destination)
	return append(out, 0x31, 0xC0|byte((source&7)<<3)|byte(destination&7))
}

func emitCollectionMultiply(out []byte, destination, source int) []byte {
	rex := byte(0x48)
	if destination >= 8 {
		rex |= 0x04
	}
	if source >= 8 {
		rex |= 0x01
	}
	out = append(out, rex, 0x0F, 0xAF, 0xC0|byte((destination&7)<<3)|byte(source&7))
	return out
}

func emitCollectionCall(out []byte, target string) ([]byte, Relocation) {
	position := len(out)
	out = append(out, 0xE8, 0, 0, 0, 0)
	return out, Relocation{CallInstructionOffset: position, TargetFuncName: target}
}

func compileHashMapFunction(function FuncAST) ([]byte, []Relocation, bool, error) {
	switch function.name {
	case "hashmap_new":
		code, err := compileHashMapNew(function)
		return code, nil, true, err
	case "map_new":
		code, err := compileHashMapNew(function)
		return code, nil, true, err
	case "map_new_in":
		code, err := compileHashMapNewIn(function)
		return code, nil, true, err
	case "hashmap_hash":
		code, err := compileHashMapHash(function)
		return code, nil, true, err
	case "hashmap_key_equal":
		code, err := compileHashMapKeyEqual(function)
		return code, nil, true, err
	case "HashMap.insert":
		code, relocs, err := compileHashMapInsert(function)
		return code, relocs, true, err
	case "map_set":
		code, relocs, err := compileHashMapInsert(function)
		return code, relocs, true, err
	case "HashMap.get":
		code, relocs, err := compileHashMapGet(function)
		return code, relocs, true, err
	case "map_get":
		code, relocs, err := compileHashMapGet(function)
		return code, relocs, true, err
	case "map_contains":
		code, relocs, err := compileHashMapContains(function)
		return code, relocs, true, err
	case "map_len":
		code, err := compileHashMapLength(function)
		return code, nil, true, err
	case "map_delete", "Map.delete", "HashMap.delete":
		code, relocs, err := compileHashMapRemove(function)
		return code, relocs, true, err
	case "HashMap.remove":
		code, relocs, err := compileHashMapRemove(function)
		return code, relocs, true, err
	case "HashMap.on":
		code, err := compileHashMapOn(function)
		return code, nil, true, err
	default:
		return nil, nil, false, nil
	}
}

func compileHashMapNew(function FuncAST) ([]byte, error) {
	code, _, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR12)
	code = emitCollectionMmap(code, 8192)
	code = append(code, 0x48, 0x83, 0xF8, 0x00)
	var allocationFailure int
	code, allocationFailure = emitRel32Branch(code, 0x0F, 0x8C)
	code = emitMovRegToReg(code, regRAX, regR12)
	code = emitAddImm64ToReg(code, regRAX, 4096)
	code = emitCollectionStore(code, regRAX, regR12, 0)
	code = emitMovImm64ToReg(code, regRDX, 8)
	code = emitCollectionStore(code, regRDX, regR12, 16)
	code = emitMovImm64ToReg(code, regRDX, 0)
	code = emitCollectionStore(code, regRDX, regR12, 24)
	code = emitMovRegToReg(code, regR12, regRAX)
	var success int
	code, success = emitRel32Branch(code, 0xE9)
	failure := len(code)
	code = append(code, 0x31, 0xC0)
	returnLabel := len(code)
	code = emitCollectionReturn(code, regR12)
	patchRel32(code, allocationFailure, failure)
	patchRel32(code, success, returnLabel)
	return code, nil
}

func compileHashMapNewIn(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR12)
	code = emitMovStackToReg(code, regRDI, state.vars[function.args[0]])
	code = emitMovImm64ToReg(code, regRSI, 160)
	code = emitArenaBumpAllocation(code, regRDI, regRSI)
	code = emitTestRegister(code, regRAX)
	var allocationFailure int
	code, allocationFailure = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regRAX, regR12)
	code = emitMovRegToReg(code, regR12, regRDI)
	code = emitMovImm64ToReg(code, regRCX, 20)
	code = emitMovImm64ToReg(code, regRAX, 0)
	code = append(code, 0xF3, 0x48, 0xAB)
	code = emitMovRegToReg(code, regR12, regRAX)
	code = emitAddImm64ToReg(code, regRAX, 32)
	code = emitCollectionStore(code, regRAX, regR12, 0)
	code = emitMovImm64ToReg(code, regRAX, 8)
	code = emitCollectionStore(code, regRAX, regR12, 16)
	code = emitMovStackToReg(code, regRAX, state.vars[function.args[0]])
	code = emitCollectionStore(code, regRAX, regR12, 24)
	code = emitMovRegToReg(code, regR12, regRAX)
	var success int
	code, success = emitRel32Branch(code, 0xE9)
	failure := len(code)
	code = append(code, 0x31, 0xC0)
	returnLabel := len(code)
	code = emitCollectionReturn(code, regR12)
	patchRel32(code, allocationFailure, failure)
	patchRel32(code, success, returnLabel)
	return code, nil
}

func compileHashMapOn(function FuncAST) ([]byte, error) {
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
	code = emitMovImm64ToReg(code, regRSI, 128)
	code = emitArenaBumpAllocation(code, regR13, regRSI)
	code = emitTestRegister(code, regRAX)
	var allocationFailed int
	code, allocationFailed = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regRAX, regR14)
	code = emitCollectionLoad(code, regR15, regR12, 0)
	code = emitMovImm64ToReg(code, regRCX, 128)
	code = emitMovRegToReg(code, regR15, regRSI)
	code = emitMovRegToReg(code, regR14, regRDI)
	code = append(code, 0xF3, 0xA4)
	code = emitMovRegToReg(code, regR15, regRDI)
	code = emitMovImm64ToReg(code, regRSI, 128)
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

func compileHashMapHash(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR8)
	code = emitCollectionLoad(code, regRSI, regRBP, int32(state.vars[function.args[0]]))
	code = emitMovImm64ToReg(code, regRAX, 0xcbf29ce484222325)
	code = emitMovImm64ToReg(code, regR8, 0x100000001b3)
	loop := len(code)
	code = emitCollectionLoadByte(code, regRDX, regRSI)
	code = emitTestRegister(code, regRDX)
	var doneBranch int
	code, doneBranch = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionXor(code, regRDX, regRAX)
	code = emitCollectionMultiply(code, regRAX, regR8)
	code = append(code, 0x48, 0xFF, 0xC6)
	var loopBranch int
	code, loopBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, loopBranch, loop)
	done := len(code)
	code = emitPopReg(code, regR8)
	code = append(code, 0xC9, 0xC3)
	patchRel32(code, doneBranch, done)
	return code, nil
}

func compileHashMapKeyEqual(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitCollectionLoad(code, regRDI, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regRSI, regRBP, int32(state.vars[function.args[1]]))
	loop := len(code)
	code = emitCollectionLoadByte(code, regRAX, regRDI)
	code = emitCollectionLoadByte(code, regRDX, regRSI)
	code = append(code, 0x39, 0xD0)
	var different int
	code, different = emitRel32Branch(code, 0x0F, 0x85)
	code = emitTestRegister(code, regRAX)
	var equal int
	code, equal = emitRel32Branch(code, 0x0F, 0x84)
	code = append(code, 0x48, 0xFF, 0xC7, 0x48, 0xFF, 0xC6)
	var loopBranch int
	code, loopBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, loopBranch, loop)
	equalLabel := len(code)
	code = append(code, 0xB8, 1, 0, 0, 0)
	var doneJump int
	code, doneJump = emitRel32Branch(code, 0xE9)
	differentLabel := len(code)
	code = append(code, 0x31, 0xC0)
	done := len(code)
	code = append(code, 0xC9, 0xC3)
	patchRel32(code, equal, equalLabel)
	patchRel32(code, different, differentLabel)
	patchRel32(code, doneJump, done)
	return code, nil
}

func compileHashMapInsert(function FuncAST) ([]byte, []Relocation, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, nil, err
	}
	newCapacityOffset, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, nil, err
	}
	registers := []int{regRBX, regR12, regR13, regR14, regR15}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regR13, regRBP, int32(state.vars[function.args[1]]))
	code = emitCollectionLoad(code, regR14, regRBP, int32(state.vars[function.args[2]]))
	code = emitCollectionLoad(code, regR15, regR12, 0)
	code = emitCollectionLoad(code, regRBX, regR12, 16)
	var relocs []Relocation
	probe := len(code)
	code = emitMovRegToReg(code, regR13, regRDI)
	var relocation Relocation
	code, relocation = emitCollectionCall(code, "hashmap_hash")
	relocs = append(relocs, relocation)
	code = emitMovRegToReg(code, regRBX, regR8)
	code = append(code, 0x49, 0xFF, 0xC8)
	code = emitCollectionAnd(code, regR8, regRAX)
	code = emitMovRegToReg(code, regRAX, regR8)
	code = append(code, 0x4D, 0x31, 0xDB)
	scan := len(code)
	code = emitMovRegToReg(code, regR8, regR10)
	code = emitCollectionShiftLeft(code, regR10, 4)
	code = emitMovRegToReg(code, regR15, regR9)
	code = emitAddRegToReg(code, regR10, regR9)
	code = emitCollectionLoad(code, regR10, regR9, 0)
	code = emitTestRegister(code, regR10)
	var emptyBranch int
	code, emptyBranch = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionCmpImm8(code, regR10, 1)
	var tombstoneBranch int
	code, tombstoneBranch = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCmpRegToReg(code, regR13, regR10)
	var foundBranch int
	code, foundBranch = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regR10, regRDI)
	code = emitMovRegToReg(code, regR13, regRSI)
	code, relocation = emitCollectionCall(code, "hashmap_key_equal")
	relocs = append(relocs, relocation)
	code = emitTestRegister(code, regRAX)
	var equalBranch int
	code, equalBranch = emitRel32Branch(code, 0x0F, 0x85)
	nextProbe := len(code)
	code = append(code, 0x49, 0xFF, 0xC0)
	code = emitMovRegToReg(code, regRBX, regR10)
	code = append(code, 0x49, 0xFF, 0xCA)
	code = emitCollectionAnd(code, regR10, regR8)
	var scanBranch int
	code, scanBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, scanBranch, scan)
	tombstone := len(code)
	code = emitTestRegister(code, regR11)
	var nextTombstone int
	code, nextTombstone = emitRel32Branch(code, 0x0F, 0x85)
	code = emitMovRegToReg(code, regR9, regR11)
	patchRel32(code, nextTombstone, nextProbe)
	var tombstoneScan int
	code, tombstoneScan = emitRel32Branch(code, 0xE9)
	patchRel32(code, tombstoneScan, nextProbe)
	empty := len(code)
	code = emitTestRegister(code, regR11)
	var reuseTombstone int
	code, reuseTombstone = emitRel32Branch(code, 0x0F, 0x85)
	code = emitCollectionLoad(code, regR10, regR12, 8)
	code = emitAddImm64ToReg(code, regR10, 1)
	code = emitCollectionMultiplyImmediate(code, regR10, regR10, 10)
	code = emitCollectionMultiplyImmediate(code, regRAX, regRBX, 7)
	code = emitCmpRegToReg(code, regRAX, regR10)
	var resizeBranch int
	code, resizeBranch = emitRel32Branch(code, 0x0F, 0x87)
	var placeCurrent int
	code, placeCurrent = emitRel32Branch(code, 0xE9)
	resize := len(code)
	code = emitMovRegToReg(code, regRBX, regR10)
	code = emitCollectionShiftLeft(code, regR10, 1)
	code = emitMovRegToStack(code, regR10, newCapacityOffset)
	code = emitCollectionMultiplyImmediate(code, regRSI, regR10, 16)
	code = emitCollectionLoad(code, regRDI, regR12, 24)
	code = emitTestRegister(code, regRDI)
	var useMmap int
	code, useMmap = emitRel32Branch(code, 0x0F, 0x84)
	code = emitArenaBumpAllocation(code, regRDI, regRSI)
	code = emitTestRegister(code, regRAX)
	var arenaAllocationFailure int
	code, arenaAllocationFailure = emitRel32Branch(code, 0x0F, 0x84)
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
	code = emitMovStackToReg(code, regR10, newCapacityOffset)
	code = append(code, 0x48, 0x83, 0xF8, 0x00)
	var resizeFailure int
	code, resizeFailure = emitRel32Branch(code, 0x0F, 0x8C)
	allocationReady := len(code)
	patchRel32(code, arenaAllocated, allocationReady)
	patchRel32(code, arenaAllocationFailure, resizeFailure)
	code = emitMovRegToReg(code, regRAX, regR9)
	code = emitMovImm64ToReg(code, regR8, 0)
	rehash := len(code)
	code = emitCmpRegToReg(code, regRBX, regR8)
	var rehashDone int
	code, rehashDone = emitRel32Branch(code, 0x0F, 0x83)
	code = emitMovRegToReg(code, regR8, regR11)
	code = emitCollectionShiftLeft(code, regR11, 4)
	code = emitMovRegToReg(code, regR15, regRCX)
	code = emitAddRegToReg(code, regR11, regRCX)
	code = emitCollectionLoad(code, regR10, regRCX, 0)
	code = emitTestRegister(code, regR10)
	var skipRehashEmpty int
	code, skipRehashEmpty = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionCmpImm8(code, regR10, 1)
	var skipRehashTombstone int
	code, skipRehashTombstone = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regR10, regRDI)
	code, relocation = emitCollectionCall(code, "hashmap_hash")
	relocs = append(relocs, relocation)
	code = emitMovStackToReg(code, regRDX, newCapacityOffset)
	code = emitSubImm64ToReg(code, regRDX, 1)
	code = emitCollectionAnd(code, regRDX, regRAX)
	code = emitMovRegToReg(code, regRAX, regR11)
	code = emitCollectionShiftLeft(code, regR11, 4)
	code = emitMovRegToReg(code, regR9, regRDI)
	code = emitAddRegToReg(code, regR11, regRDI)
	newProbe := len(code)
	code = emitCollectionLoad(code, regRDX, regRDI, 0)
	code = emitTestRegister(code, regRDX)
	var newSlot int
	code, newSlot = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovStackToReg(code, regRDX, newCapacityOffset)
	code = emitSubImm64ToReg(code, regRDX, 1)
	code = emitAddImm64ToReg(code, regRAX, 1)
	code = emitCollectionAnd(code, regRDX, regRAX)
	code = emitCollectionShiftLeft(code, regRAX, 4)
	code = emitMovRegToReg(code, regR9, regRDI)
	code = emitAddRegToReg(code, regRAX, regRDI)
	var newProbeBranch int
	code, newProbeBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, newProbeBranch, newProbe)
	newSlotLabel := len(code)
	code = emitCollectionStore(code, regR10, regRDI, 0)
	code = emitCollectionLoad(code, regRDX, regRCX, 8)
	code = emitCollectionStore(code, regRDX, regRDI, 8)
	code = append(code, 0x49, 0xFF, 0xC0)
	var rehashBranch int
	code, rehashBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, rehashBranch, rehash)
	rehashSkip := len(code)
	code = append(code, 0x49, 0xFF, 0xC0)
	var rehashSkipBranch int
	code, rehashSkipBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, rehashSkipBranch, rehash)
	patchRel32(code, skipRehashEmpty, rehashSkip)
	patchRel32(code, skipRehashTombstone, rehashSkip)
	patchRel32(code, newSlot, newSlotLabel)
	rehashComplete := len(code)
	code = emitMovRegToReg(code, regR15, regRDI)
	code = emitCollectionLoad(code, regRAX, regR12, 24)
	code = emitTestRegister(code, regRAX)
	var releaseMmap int
	code, releaseMmap = emitRel32Branch(code, 0x0F, 0x84)
	var releasedOldTable int
	code, releasedOldTable = emitRel32Branch(code, 0xE9)
	munmapOldTable := len(code)
	patchRel32(code, releaseMmap, munmapOldTable)
	code = emitCollectionMultiplyImmediate(code, regRSI, regRBX, 16)
	code = emitSyscall(code, 11)
	patchRel32(code, releasedOldTable, len(code))
	code = emitMovStackToReg(code, regR10, newCapacityOffset)
	code = emitCollectionStore(code, regR9, regR12, 0)
	code = emitCollectionStore(code, regR10, regR12, 16)
	code = emitMovRegToReg(code, regR9, regR15)
	code = emitMovRegToReg(code, regR10, regRBX)
	var retryProbe int
	code, retryProbe = emitRel32Branch(code, 0xE9)
	patchRel32(code, retryProbe, probe)
	patchRel32(code, rehashDone, rehashComplete)
	place := len(code)
	code = emitMovRegToReg(code, regR13, regR10)
	code = emitCollectionStore(code, regR10, regR9, 0)
	code = emitCollectionStore(code, regR14, regR9, 8)
	code = emitCollectionLoad(code, regRAX, regR12, 8)
	code = emitAddImm64ToReg(code, regRAX, 1)
	code = emitCollectionStore(code, regRAX, regR12, 8)
	var insertionDone int
	code, insertionDone = emitRel32Branch(code, 0xE9)
	tombstoneSlot := len(code)
	code = emitMovRegToReg(code, regR11, regR9)
	code = emitCollectionStore(code, regR13, regR9, 0)
	code = emitCollectionStore(code, regR14, regR9, 8)
	code = emitCollectionLoad(code, regRAX, regR12, 8)
	code = emitAddImm64ToReg(code, regRAX, 1)
	code = emitCollectionStore(code, regRAX, regR12, 8)
	var tombstoneDone int
	code, tombstoneDone = emitRel32Branch(code, 0xE9)
	found := len(code)
	code = emitCollectionStore(code, regR14, regR9, 8)
	code = append(code, 0x31, 0xC0)
	var foundDone int
	code, foundDone = emitRel32Branch(code, 0xE9)
	resizeError := len(code)
	var errorDone int
	code, errorDone = emitRel32Branch(code, 0xE9)
	done := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, emptyBranch, empty)
	patchRel32(code, tombstoneBranch, tombstone)
	patchRel32(code, foundBranch, found)
	patchRel32(code, equalBranch, found)
	patchRel32(code, resizeBranch, resize)
	patchRel32(code, placeCurrent, place)
	patchRel32(code, reuseTombstone, tombstoneSlot)
	patchRel32(code, resizeFailure, resizeError)
	patchRel32(code, insertionDone, done)
	patchRel32(code, tombstoneDone, done)
	patchRel32(code, foundDone, done)
	patchRel32(code, errorDone, done)
	return code, relocs, nil
}

func compileHashMapGet(function FuncAST) ([]byte, []Relocation, error) {
	return compileHashMapLookup(function, false)
}

func compileHashMapContains(function FuncAST) ([]byte, []Relocation, error) {
	return compileHashMapLookup(function, true)
}

func compileHashMapLookup(function FuncAST, presenceOnly bool) ([]byte, []Relocation, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, nil, err
	}
	registers := []int{regRBX, regR12, regR13, regR15}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regR13, regRBP, int32(state.vars[function.args[1]]))
	code = emitCollectionLoad(code, regR15, regR12, 0)
	code = emitCollectionLoad(code, regRBX, regR12, 16)
	code = emitMovRegToReg(code, regR13, regRDI)
	code, hashReloc := emitCollectionCall(code, "hashmap_hash")
	code = emitMovRegToReg(code, regRBX, regR8)
	code = append(code, 0x49, 0xFF, 0xC8)
	code = emitCollectionAnd(code, regR8, regRAX)
	code = emitMovRegToReg(code, regRAX, regR8)
	scan := len(code)
	code = emitMovRegToReg(code, regR8, regR10)
	code = emitCollectionShiftLeft(code, regR10, 4)
	code = emitMovRegToReg(code, regR15, regR9)
	code = emitAddRegToReg(code, regR10, regR9)
	code = emitCollectionLoad(code, regR10, regR9, 0)
	code = emitTestRegister(code, regR10)
	var missing int
	code, missing = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionCmpImm8(code, regR10, 1)
	var nextTombstone int
	code, nextTombstone = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCmpRegToReg(code, regR13, regR10)
	var found int
	code, found = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regR10, regRDI)
	code = emitMovRegToReg(code, regR13, regRSI)
	code, equalReloc := emitCollectionCall(code, "hashmap_key_equal")
	code = emitTestRegister(code, regRAX)
	var equalFound int
	code, equalFound = emitRel32Branch(code, 0x0F, 0x85)
	next := len(code)
	code = append(code, 0x49, 0xFF, 0xC0)
	code = emitMovRegToReg(code, regRBX, regR10)
	code = append(code, 0x49, 0xFF, 0xCA)
	code = emitCollectionAnd(code, regR10, regR8)
	var nextBranch int
	code, nextBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, nextBranch, scan)
	foundLabel := len(code)
	if presenceOnly {
		code = emitMovImm64ToReg(code, regRAX, 1)
	} else {
		code = emitCollectionLoad(code, regRAX, regR9, 8)
	}
	var doneJump int
	code, doneJump = emitRel32Branch(code, 0xE9)
	missingLabel := len(code)
	code = append(code, 0x31, 0xC0)
	done := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, missing, missingLabel)
	patchRel32(code, found, foundLabel)
	patchRel32(code, equalFound, foundLabel)
	patchRel32(code, nextTombstone, next)
	patchRel32(code, doneJump, done)
	return code, []Relocation{hashReloc, equalReloc}, nil
}

func compileHashMapLength(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	mapOffset := state.vars[function.args[0]]
	code = emitCollectionLoad(code, regRAX, regRBP, int32(mapOffset))
	code = emitCollectionLoad(code, regRAX, regRAX, 8)
	return append(code, 0xC9, 0xC3), nil
}

func compileHashMapRemove(function FuncAST) ([]byte, []Relocation, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, nil, err
	}
	registers := []int{regRBX, regR12, regR13, regR15}
	for _, register := range registers {
		code = emitPushReg(code, register)
	}
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regR13, regRBP, int32(state.vars[function.args[1]]))
	code = emitCollectionLoad(code, regR15, regR12, 0)
	code = emitCollectionLoad(code, regRBX, regR12, 16)
	code = emitMovRegToReg(code, regR13, regRDI)
	code, hashReloc := emitCollectionCall(code, "hashmap_hash")
	code = emitMovRegToReg(code, regRBX, regR8)
	code = append(code, 0x49, 0xFF, 0xC8)
	code = emitCollectionAnd(code, regR8, regRAX)
	code = emitMovRegToReg(code, regRAX, regR8)
	scan := len(code)
	code = emitMovRegToReg(code, regR8, regR10)
	code = emitCollectionShiftLeft(code, regR10, 4)
	code = emitMovRegToReg(code, regR15, regR9)
	code = emitAddRegToReg(code, regR10, regR9)
	code = emitCollectionLoad(code, regR10, regR9, 0)
	code = emitTestRegister(code, regR10)
	var missing int
	code, missing = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCollectionCmpImm8(code, regR10, 1)
	var nextTombstone int
	code, nextTombstone = emitRel32Branch(code, 0x0F, 0x84)
	code = emitCmpRegToReg(code, regR13, regR10)
	var found int
	code, found = emitRel32Branch(code, 0x0F, 0x84)
	code = emitMovRegToReg(code, regR10, regRDI)
	code = emitMovRegToReg(code, regR13, regRSI)
	code, equalReloc := emitCollectionCall(code, "hashmap_key_equal")
	code = emitTestRegister(code, regRAX)
	var equalFound int
	code, equalFound = emitRel32Branch(code, 0x0F, 0x85)
	next := len(code)
	code = append(code, 0x49, 0xFF, 0xC0)
	code = emitMovRegToReg(code, regRBX, regR10)
	code = append(code, 0x49, 0xFF, 0xCA)
	code = emitCollectionAnd(code, regR10, regR8)
	var nextBranch int
	code, nextBranch = emitRel32Branch(code, 0xE9)
	patchRel32(code, nextBranch, scan)
	foundLabel := len(code)
	code = emitMovImm64ToReg(code, regRAX, 1)
	code = emitCollectionStore(code, regRAX, regR9, 0)
	code = emitCollectionLoad(code, regRAX, regR12, 8)
	code = emitSubImm64ToReg(code, regRAX, 1)
	code = emitCollectionStore(code, regRAX, regR12, 8)
	var doneJump int
	code, doneJump = emitRel32Branch(code, 0xE9)
	missingLabel := len(code)
	code = append(code, 0x31, 0xC0)
	done := len(code)
	code = emitCollectionReturn(code, registers...)
	patchRel32(code, missing, missingLabel)
	patchRel32(code, found, foundLabel)
	patchRel32(code, equalFound, foundLabel)
	patchRel32(code, nextTombstone, next)
	patchRel32(code, doneJump, done)
	return code, []Relocation{hashReloc, equalReloc}, nil
}
