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

func compileMemoryFunction(function FuncAST) ([]byte, []Relocation, bool, error) {
	switch function.name {
	case "mem_copy":
		code, err := compileMemCopy(function)
		return code, nil, true, err
	case "mem_set":
		code, err := compileMemSet(function)
		return code, nil, true, err
	case "mem_cmp":
		code, err := compileMemCompare(function)
		return code, nil, true, err
	default:
		return nil, nil, false, nil
	}
}

func compileMemCopy(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitMovStackToReg(code, regRDI, state.vars[function.args[0]])
	code = emitMovStackToReg(code, regRSI, state.vars[function.args[1]])
	code = emitMovStackToReg(code, regRCX, state.vars[function.args[2]])
	code = emitMovRegToReg(code, regRCX, regRAX)
	code = append(code, 0xF3, 0xA4)
	return append(code, 0xC9, 0xC3), nil
}

func compileMemSet(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitMovStackToReg(code, regRDI, state.vars[function.args[0]])
	code = emitMovzxByteStackToReg(code, regRAX, state.vars[function.args[1]])
	code = emitMovStackToReg(code, regRCX, state.vars[function.args[2]])
	code = emitMovRegToReg(code, regRCX, regRDX)
	code = append(code, 0xF3, 0xAA)
	code = emitMovRegToReg(code, regRDX, regRAX)
	return append(code, 0xC9, 0xC3), nil
}

func compileMemCompare(function FuncAST) ([]byte, error) {
	code, state, err := collectionFunctionPrologue(function)
	if err != nil {
		return nil, err
	}
	code = emitMovStackToReg(code, regRDI, state.vars[function.args[0]])
	code = emitMovStackToReg(code, regRSI, state.vars[function.args[1]])
	code = emitMovStackToReg(code, regRCX, state.vars[function.args[2]])
	code = emitTestRegister(code, regRCX)
	var empty int
	code, empty = emitRel32Branch(code, 0x0F, 0x84)
	code = append(code, 0xF3, 0xA6)
	var different int
	code, different = emitRel32Branch(code, 0x0F, 0x85)
	code = append(code, 0x31, 0xC0)
	var done int
	code, done = emitRel32Branch(code, 0xE9)
	differentLabel := len(code)
	code = emitMovImm64ToReg(code, regRAX, 1)
	var finish int
	code, finish = emitRel32Branch(code, 0xE9)
	emptyLabel := len(code)
	code = append(code, 0x31, 0xC0)
	doneLabel := len(code)
	code = append(code, 0xC9, 0xC3)
	patchRel32(code, empty, emptyLabel)
	patchRel32(code, different, differentLabel)
	patchRel32(code, done, doneLabel)
	patchRel32(code, finish, doneLabel)
	return code, nil
}
