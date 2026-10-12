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

func compileArenaFunction(function FuncAST) ([]byte, []Relocation, bool, error) {
	switch function.name {
	case "arena_new":
		code, err := compileArenaNew(function)
		return code, nil, true, err
	case "Arena.alloc":
		code, err := compileArenaAlloc(function)
		return code, nil, true, err
	case "Arena.reset":
		code, err := compileArenaReset(function)
		return code, nil, true, err
	case "Arena.used":
		code, err := compileArenaUsed(function)
		return code, nil, true, err
	case "Arena.free":
		code, err := compileArenaFree(function)
		return code, nil, true, err
	default:
		return nil, nil, false, nil
	}
}

func compileArenaPrologue(function FuncAST) ([]byte, *compilerState, error) {
	state := newCompilerState(function.structs)
	for name, value := range function.constants {
		state.constants[name] = value
	}
	code, err := EmitPrologue(nil, state, function.args, function.argTypes)
	return code, state, err
}

func compileArenaNew(function FuncAST) ([]byte, error) {
	code, state, err := compileArenaPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR12)
	code = emitMovStackToReg(code, regRSI, state.vars[function.args[0]])
	code = emitAddImm64ToReg(code, regRSI, 24)
	code = emitMovImm64ToReg(code, regRDI, 0)
	code = emitMovImm64ToReg(code, regRDX, 3)
	code = emitMovImm64ToReg(code, 10, 0x22)
	code = emitMovImm64ToReg(code, regR8, ^uint64(0))
	code = emitMovImm64ToReg(code, regR9, 0)
	code = emitSyscall(code, 9)
	code = append(code, 0x48, 0x83, 0xF8, 0x00)
	var failed int
	code, failed = emitRel32Branch(code, 0x0F, 0x8C)
	code = emitMovRegToReg(code, regRAX, regR12)
	code = emitAddImm64ToReg(code, regRAX, 24)
	code = emitCollectionStore(code, regRAX, regR12, 0)
	code = emitMovImm64ToReg(code, regRAX, 0)
	code = emitCollectionStore(code, regRAX, regR12, 8)
	code = emitMovStackToReg(code, regRAX, state.vars[function.args[0]])
	code = emitCollectionStore(code, regRAX, regR12, 16)
	out := len(code)
	code = emitMovRegToReg(code, regR12, regRAX)
	code = emitPopReg(code, regR12)
	code = append(code, 0xC9, 0xC3)
	failedLabel := len(code)
	code = append(code, 0x31, 0xC0, 0xC9, 0xC3)
	patchRel32(code, failed, failedLabel)
	_ = out
	return code, nil
}

func compileArenaAlloc(function FuncAST) ([]byte, error) {
	code, state, err := compileArenaPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR12)
	code = emitPushReg(code, regR13)
	code = emitPushReg(code, regR14)
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regR13, regR12, 8)
	code = emitCollectionLoad(code, regR14, regRBP, int32(state.vars[function.args[1]]))
	code = emitMovRegToReg(code, regR13, regRAX)
	code = emitAddRegToReg(code, regR14, regRAX)
	code = emitCollectionLoad(code, regRDX, regR12, 16)
	code = emitCmpRegToReg(code, regRAX, regRDX)
	var inBounds int
	code, inBounds = emitRel32Branch(code, 0x0F, 0x83)
	code = append(code, 0x31, 0xC0)
	var done int
	code, done = emitRel32Branch(code, 0xE9)
	inBoundsLabel := len(code)
	code = emitCollectionLoad(code, regRAX, regR12, 0)
	code = emitAddRegToReg(code, regR13, regRAX)
	code = emitAddRegToReg(code, regR14, regR13)
	code = emitCollectionStore(code, regR14, regR12, 8)
	doneLabel := len(code)
	code = emitPopReg(code, regR14)
	code = emitPopReg(code, regR13)
	code = emitPopReg(code, regR12)
	code = append(code, 0xC9, 0xC3)
	patchRel32(code, inBounds, inBoundsLabel)
	patchRel32(code, done, doneLabel)
	return code, nil
}

func compileArenaReset(function FuncAST) ([]byte, error) {
	code, state, err := compileArenaPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitCollectionLoad(code, regRAX, regRBP, int32(state.vars[function.args[0]]))
	code = append(code, 0x48, 0xC7, 0x40, 0x08, 0, 0, 0, 0)
	code = append(code, 0x31, 0xC0, 0xC9, 0xC3)
	return code, nil
}

func compileArenaUsed(function FuncAST) ([]byte, error) {
	code, state, err := compileArenaPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitCollectionLoad(code, regRAX, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regRAX, regRAX, 8)
	code = append(code, 0xC9, 0xC3)
	return code, nil
}

func compileArenaFree(function FuncAST) ([]byte, error) {
	code, state, err := compileArenaPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitPushReg(code, regR12)
	code = emitCollectionLoad(code, regR12, regRBP, int32(state.vars[function.args[0]]))
	code = emitCollectionLoad(code, regRDI, regR12, 0)
	code = emitSubImm64ToReg(code, regRDI, 24)
	code = emitCollectionLoad(code, regRSI, regR12, 16)
	code = emitAddImm64ToReg(code, regRSI, 24)
	code = emitSyscall(code, 11)
	code = emitPopReg(code, regR12)
	code = append(code, 0xC9, 0xC3)
	return code, nil
}
