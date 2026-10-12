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

func isCollectionIntrinsic(name string) bool {
	switch name {
	case "vector_new", "hashmap_new", "map_new", "map_new_in", "map_set", "map_get", "map_contains", "map_len", "map_delete", "Map.delete", "HashMap.delete", "arena_new", "Arena.alloc", "Arena.reset", "Arena.used", "Arena.free", "hashmap_hash", "hashmap_key_equal", "Vector.push", "Vector.pop", "Vector.get", "Vector.extend", "Vector.read_from", "Vector.on", "HashMap.insert", "HashMap.get", "HashMap.remove", "HashMap.on", "mem_copy", "mem_set", "mem_cmp":
		return true
	default:
		return false
	}
}

func collectionReturnType(name string) (string, bool) {
	switch name {
	case "vector_new":
		return "ptr<Vector<u8>>", true
	case "hashmap_new":
		return "ptr<HashMap>", true
	case "map_new", "map_new_in":
		return "Map<ptr<u8>,u64>", true
	case "arena_new":
		return "ptr<Arena>", true
	case "Arena.alloc":
		return "ptr<u8>", true
	case "Vector.pop", "Vector.get":
		return "u8", true
	case "Vector.on":
		return "ptr<Vector<u8>>", true
	case "HashMap.on":
		return "ptr<HashMap>", true
	case "Arena.reset", "Arena.free", "Vector.push", "Vector.extend", "Vector.read_from", "HashMap.insert", "HashMap.get", "HashMap.remove", "HashMap.delete", "map_set", "map_get", "map_contains", "map_len", "map_delete", "Map.delete":
		return "u64", true
	case "Arena.used":
		return "u64", true
	case "mem_copy", "mem_set":
		return "u64", true
	case "mem_cmp":
		return "u64", true
	default:
		return "", false
	}
}

func collectionMethodOwner(valueType typeLayout) string {
	owner := valueType.name
	if valueType.pointerTo != "" {
		owner = valueType.pointerTo
	}
	if genericStart := strings.IndexByte(owner, '<'); genericStart >= 0 {
		owner = owner[:genericStart]
	}
	return owner
}

func compatibleMapHandles(left, right typeLayout) bool {
	return strings.HasPrefix(left.name, "Map<") && left.pointerTo == "HashMap" && strings.HasPrefix(right.name, "Map<") && right.pointerTo == "HashMap"
}

func isMapValueType(value typeLayout) bool {
	return value.pointerTo != "" || value.enumBase != "" || value.name == "u8" || value.name == "u16" || value.name == "u32" || value.name == "u64" || value.name == "bool" || value.name == "f32"
}

func parseFunctionCallArguments(nextToken func() Token, source string, receiver *Token) ([]Token, error) {
	if nextToken().Type != LPAREN {
		return nil, errors.New("expected '(' after function name")
	}
	arguments := make([]Token, 0, 4)
	if receiver != nil {
		arguments = append(arguments, *receiver)
	}
	for {
		argument := nextToken()
		if argument.Type == RPAREN {
			return arguments, nil
		}
		if argument.Type != IDENT && argument.Type != INT && argument.Type != STRING {
			return nil, errors.New("function arguments must be variables, integer literals, or strings")
		}
		arguments = append(arguments, argument)
		delimiter := nextToken()
		if delimiter.Type == RPAREN {
			return arguments, nil
		}
		if delimiter.Type != COMMA {
			return nil, errors.New("expected ',' or ')' after function argument")
		}
	}
}

func emitResolvedFunctionCall(out []byte, name string, arguments []Token, state *compilerState, funcTable map[string]FunctionProto, stringPool *staticStringPool, source string, aggregateReturnOffset ...int) ([]byte, []Relocation, error) {
	callee, exists := funcTable[name]
	if !exists {
		return nil, nil, errors.New("undefined function call: " + name)
	}
	if len(arguments) != len(callee.ArgTypes) {
		return nil, nil, errors.New("function argument count mismatch: " + name)
	}
	largeReturn := len(callee.ReturnTypes) == 1 && callee.ReturnTypes[0].fields != nil && abiValueUsesMemory(callee.ReturnTypes[0], state.structs)
	if largeReturn && len(aggregateReturnOffset) == 0 {
		return nil, nil, errors.New("large struct return requires a destination local")
	}
	if callee.Inline && largeReturn {
		return nil, nil, errors.New("large struct returns cannot use inline functions")
	}
	stackOffsets := make([]int, len(arguments))
	stackArgumentSize := 0
	for index, expected := range callee.ArgTypes {
		if expected.fields != nil && abiValueUsesMemory(expected, state.structs) {
			stackOffsets[index] = stackArgumentSize
			stackArgumentSize += (expected.size + 7) / 8 * 8
		}
	}
	if stackArgumentSize%16 != 0 {
		stackArgumentSize = (stackArgumentSize + 15) / 16 * 16
	}
	if stackArgumentSize != 0 {
		out = emitSubRsp(out, stackArgumentSize)
	}
	registerIndex := 0
	sseRegisterIndex := 0
	if largeReturn {
		out = emitLeaRbpOffset(out, regRDI, aggregateReturnOffset[0])
		registerIndex = 1
	}
	for index, argument := range arguments {
		expected := callee.ArgTypes[index]
		if expected.fields != nil {
			if argument.Type != IDENT {
				return nil, nil, errors.New("struct function arguments require a struct local")
			}
			argumentName := argument.Literal(source)
			argumentType, err := state.getType(argumentName)
			if err != nil || argumentType.name != expected.name || argumentType.fields == nil {
				return nil, nil, errors.New("struct function argument type mismatch: " + argumentName)
			}
			offset, err := state.getStackOffset(argumentName)
			if err != nil {
				return nil, nil, err
			}
			classes, memory := classifyABIValue(expected, state.structs)
			if memory {
				out = emitCopyStackToRspRange(out, stackOffsets[index], offset, expected.size)
				continue
			}
			for classIndex, class := range classes {
				switch class {
				case abiIntegerClass:
					if registerIndex >= len(abiArgRegs) {
						return nil, nil, errors.New("struct argument exceeds System V integer registers")
					}
					out = emitMovStackToReg(out, abiArgRegs[registerIndex], offset+classIndex*8)
					registerIndex++
				case abiSSEClass:
					if sseRegisterIndex >= 8 {
						return nil, nil, errors.New("struct argument exceeds System V SSE registers")
					}
					out = emitMovStackToXmm(out, sseRegisterIndex, offset+classIndex*8)
					sseRegisterIndex++
				default:
					return nil, nil, errors.New("struct argument has unsupported System V register class")
				}
			}
			continue
		}
		if expected.name == "f32" {
			if argument.Type != IDENT {
				return nil, nil, errors.New("f32 function arguments require an f32 local")
			}
			argumentName := argument.Literal(source)
			argumentType, err := state.getType(argumentName)
			if err != nil || argumentType.name != "f32" {
				return nil, nil, errors.New("f32 function argument type mismatch: " + argumentName)
			}
			if sseRegisterIndex >= 8 {
				return nil, nil, errors.New("function arguments exceed the System V SSE register limit")
			}
			offset, err := state.getStackOffset(argumentName)
			if err != nil {
				return nil, nil, err
			}
			out = emitMovStackToXmm(out, sseRegisterIndex, offset)
			sseRegisterIndex++
			continue
		}
		register := abiArgRegs[registerIndex]
		switch argument.Type {
		case INT:
			value, err := parseIntegerLiteral(argument.Literal(source))
			if err != nil || !integerFitsType(value, expected) {
				return nil, nil, errors.New("integer call argument does not fit parameter type")
			}
			out = emitMovImm64ToReg(out, register, value)
			registerIndex++
		case STRING:
			if !expected.isString && expected.name != "ptr<u8>" {
				return nil, nil, errors.New("string call argument requires str or ptr<u8>")
			}
			out = emitStaticStringAddress(out, state, argument.Literal(source))
			out = emitMovRegToReg(out, regRAX, register)
			registerIndex++
			if expected.isString {
				out = emitMovImm64ToReg(out, abiArgRegs[registerIndex], uint64(len(parseStringLiteral(argument.Literal(source)))))
				registerIndex++
			}
		case IDENT:
			argumentName := argument.Literal(source)
			if constant, exists := state.getConstant(argumentName); exists {
				if constant.typeOf.name != expected.name {
					return nil, nil, errors.New("function argument type mismatch: " + argumentName)
				}
				out = emitMovImm64ToReg(out, register, constant.value)
				registerIndex++
				continue
			}
			argumentType, err := state.getType(argumentName)
			if err != nil {
				return nil, nil, err
			}
			mapPayload := name == "map_set" && index == 2 && isMapValueType(argumentType)
			if argumentType.name != expected.name && !compatibleMapHandles(argumentType, expected) && !mapPayload {
				if name != "mem_copy" || index > 1 || argumentType.pointerTo == "" || expected.pointerTo == "" {
					return nil, nil, errors.New("function argument type mismatch: " + argumentName)
				}
			}
			out, err = emitLoadValue(out, argument, register, state, source)
			if err != nil {
				return nil, nil, err
			}
			registerIndex++
			if expected.isString {
				if !argumentType.isString {
					return nil, nil, errors.New("function argument type mismatch: " + argumentName)
				}
				offset, err := state.getStackOffset(argumentName)
				if err != nil {
					return nil, nil, err
				}
				out = emitMovStackToReg(out, abiArgRegs[registerIndex], offset+8)
				registerIndex++
			}
		default:
			return nil, nil, errors.New("unsupported function argument")
		}
	}
	if state.activeRegion != "" {
		var err error
		out, err = emitRegionVectorCallCheck(out, name, state)
		if err != nil {
			return nil, nil, err
		}
	}
	if callee.Inline {
		inlined, err := emitInlineFunction(out, callee, arguments, state, source)
		return inlined, nil, err
	}
	if callee.ExternalAddress != 0 {
		out = emitMovImm64ToReg(out, regR11, uint64(callee.ExternalAddress))
		out = append(out, 0x41, 0xFF, 0xD3)
		if stackArgumentSize != 0 {
			out = emitAddRsp(out, stackArgumentSize)
		}
		return out, nil, nil
	}
	callOffset := len(out)
	out = append(out, 0xE8, 0, 0, 0, 0)
	if stackArgumentSize != 0 {
		out = emitAddRsp(out, stackArgumentSize)
	}
	return out, []Relocation{{CallInstructionOffset: callOffset, TargetFuncName: name}}, nil
}

func emitRegionVectorCallCheck(out []byte, name string, state *compilerState) ([]byte, error) {
	if name != "Vector.get" && name != "Vector.push" && name != "Vector.pop" && name != "Vector.extend" && name != "Vector.read_from" && name != "Vector.on" {
		return out, nil
	}
	argumentRegisters := []int{regRDI, regRSI, regRDX, regRCX, regR8, regR9}
	for _, register := range argumentRegisters {
		out = emitPushReg(out, register)
	}
	if name == "Vector.on" {
		out = emitCollectionLoad(out, regRDI, regRAX, 0)
		out = emitCollectionLoad(out, regR9, regRAX, 8)
		var err error
		out, err = emitRegionRuntimeBoundsCheck(out, state)
		if err != nil {
			return nil, err
		}
		for index := len(argumentRegisters) - 1; index >= 0; index-- {
			out = emitPopReg(out, argumentRegisters[index])
		}
		return out, nil
	}
	if name == "Vector.extend" || name == "Vector.read_from" {
		out = emitMovRegToReg(out, regRDX, regR9)
	}
	out = emitMovRegToReg(out, regRDI, regRAX)
	out = emitCollectionLoad(out, regRDX, regRAX, 0)
	if name == "Vector.get" {
		out = emitAddRegToReg(out, regRSI, regRDX)
		out = emitMovImm64ToReg(out, regR9, 1)
	} else if name == "Vector.push" {
		out = emitCollectionLoad(out, regR8, regRAX, 8)
		out = emitAddRegToReg(out, regR8, regRDX)
		out = emitMovImm64ToReg(out, regR9, 1)
	} else if name == "Vector.pop" {
		out = emitCollectionLoad(out, regR8, regRAX, 8)
		out = emitTestRegister(out, regR8)
		var empty int
		out, empty = emitRel32Branch(out, 0x0F, 0x84)
		out = emitSubImm64ToReg(out, regR8, 1)
		out = emitAddRegToReg(out, regR8, regRDX)
		out = emitMovImm64ToReg(out, regR9, 1)
		out = emitMovRegToReg(out, regRDX, regRDI)
		var err error
		out, err = emitRegionRuntimeBoundsCheck(out, state)
		if err != nil {
			return nil, err
		}
		restoreArguments := len(out)
		patchRel32(out, empty, restoreArguments)
		for index := len(argumentRegisters) - 1; index >= 0; index-- {
			out = emitPopReg(out, argumentRegisters[index])
		}
		return out, nil
	} else {
		out = emitCollectionLoad(out, regR8, regRAX, 8)
		out = emitAddRegToReg(out, regR8, regRDX)
	}
	out = emitMovRegToReg(out, regRDX, regRDI)
	var err error
	out, err = emitRegionRuntimeBoundsCheck(out, state)
	if err != nil {
		return nil, err
	}
	if name == "Vector.extend" {
		out = emitMovRegToReg(out, regRSI, regRDI)
		out, err = emitRegionRuntimeBoundsCheck(out, state)
		if err != nil {
			return nil, err
		}
	}
	for index := len(argumentRegisters) - 1; index >= 0; index-- {
		out = emitPopReg(out, argumentRegisters[index])
	}
	return out, nil
}

func emitCollectionCallResult(out []byte, functionName, localName string, arguments []Token, targetType typeLayout, explicitType bool, state *compilerState, funcTable map[string]FunctionProto, stringPool *staticStringPool, source string, aggregateReturnOffset ...int) ([]byte, []Relocation, error) {
	resultTypeName, isCollectionCall := collectionReturnType(functionName)
	if !isCollectionCall {
		if !explicitType {
			return nil, nil, errors.New("function return type requires an explicitly typed local")
		}
		called, relocs, err := emitResolvedFunctionCall(out, functionName, arguments, state, funcTable, stringPool, source, aggregateReturnOffset...)
		return called, relocs, err
	}
	resultType, ok := resolveTypeLayout(resultTypeName, state.structs)
	if !ok {
		return nil, nil, errors.New("unknown collection result type: " + resultTypeName)
	}
	mapPayload := functionName == "map_get" && isMapValueType(targetType)
	if explicitType && resultType.name != targetType.name && !compatibleMapHandles(resultType, targetType) && !mapPayload {
		return nil, nil, errors.New("collection call result type does not match local type")
	}
	if !explicitType {
		state.setType(localName, resultType)
	}
	return emitResolvedFunctionCall(out, functionName, arguments, state, funcTable, stringPool, source)
}
