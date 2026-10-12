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

type bodyCallContext struct {
	functions  map[string]FunctionProto
	stringPool *staticStringPool
}

type loopControl struct {
	breakPositions    []int
	continuePositions []int
}

func emitWhileLoop(out []byte, nextToken, peekToken func() Token, state *compilerState, source string, contexts ...bodyCallContext) ([]byte, error) {
	firstConditionToken := nextToken()
	condition, err := parseLogicalExpressionFrom(firstConditionToken, nextToken, peekToken, source)
	if err != nil {
		return nil, err
	}
	if nextToken().Type != LBRACE {
		return nil, errors.New("expected '{' after while condition")
	}
	var functions map[string]FunctionProto
	if len(contexts) != 0 {
		functions = contexts[0].functions
	}
	loopStart := len(out)
	out, err = emitLogicalExpression(out, condition, state, functions, state.staticPool, source)
	if err != nil {
		return nil, err
	}
	out = emitTestRegister(out, regRAX)
	out, loopEnd := emitRel32Branch(out, 0x0F, 0x84)
	loopContext := &loopControl{}
	state.loopStack = append(state.loopStack, loopContext)
	out, err = emitUntilBody(out, nextToken, peekToken, state, source, contexts...)
	if err != nil {
		state.loopStack = state.loopStack[:len(state.loopStack)-1]
		return nil, err
	}
	out, repeat := emitRel32Branch(out, 0xE9)
	patchRel32(out, repeat, loopStart)
	loopEndOffset := len(out)
	patchRel32(out, loopEnd, loopEndOffset)
	patchLoopControl(out, loopContext, loopEndOffset, loopStart)
	state.loopStack = state.loopStack[:len(state.loopStack)-1]
	return out, nil
}

func emitLoopControlJump(out []byte, state *compilerState, token TokenType) ([]byte, error) {
	if len(state.loopStack) == 0 {
		if token == BREAK {
			return nil, errors.New("break requires an enclosing loop")
		}
		return nil, errors.New("continue requires an enclosing loop")
	}
	var position int
	out, position = emitRel32Branch(out, 0xE9)
	context := state.loopStack[len(state.loopStack)-1]
	if token == BREAK {
		context.breakPositions = append(context.breakPositions, position)
	} else {
		context.continuePositions = append(context.continuePositions, position)
	}
	return out, nil
}

func patchLoopControl(out []byte, context *loopControl, breakTarget, continueTarget int) {
	for _, position := range context.breakPositions {
		patchRel32(out, position, breakTarget)
	}
	for _, position := range context.continuePositions {
		patchRel32(out, position, continueTarget)
	}
}

func structFieldOffset(layout typeLayout, name string) (int32, bool) {
	for _, field := range layout.fields {
		if field.name == name {
			return int32(field.offset), true
		}
	}
	return 0, false
}

func emitUntilBody(out []byte, nextToken func() Token, peekToken func() Token, state *compilerState, source string, contexts ...bodyCallContext) ([]byte, error) {
	stackOffset := state.stackOffset
	fiberLocalOffset := state.fiberLocalOffset
	var locals []string
	for {
		token := nextToken()
		if token.Type == RBRACE {
			for index := len(locals) - 1; index >= 0; index-- {
				state.undeclareLocal(locals[index])
				delete(state.fiberLocals, locals[index])
			}
			state.stackOffset = stackOffset
			state.fiberLocalOffset = fiberLocalOffset
			return out, nil
		}
		if token.Type == EOF {
			return nil, errors.New("unclosed '{' in for-until loop")
		}
		if token.Type == RETURN {
			value := nextToken()
			if value.Type == INT {
				immediate, err := parseIntegerLiteral(value.Literal(source))
				if err != nil {
					return nil, err
				}
				out = emitMovImm64ToReg(out, regRAX, immediate)
			} else if value.Type == IDENT {
				var err error
				out, err = emitLoadValue(out, value, regRAX, state, source)
				if err != nil {
					return nil, err
				}
			} else {
				return nil, errors.New("expected return value")
			}
			out = EmitEpilogue(out, state.pinnedRegisters...)
			continue
		}
		if token.Type == LBRACE {
			var err error
			out, err = emitUntilBody(out, nextToken, peekToken, state, source, contexts...)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == BREAK || token.Type == CONTINUE {
			updated, err := emitLoopControlJump(out, state, token.Type)
			if err != nil {
				return nil, err
			}
			out = updated
			continue
		}
		if token.Type == YIELD {
			if !state.fiberEnabled {
				return nil, errors.New("yield requires a fiber-enabled function")
			}
			out = emitYield(out, state)
			continue
		}
		if token.Type == LET {
			if !state.inFiberBody {
				var name string
				var err error
				out, name, err = emitBlockLocalDeclaration(out, nextToken, peekToken, state, locals, source)
				if err != nil {
					return nil, err
				}
				locals = append(locals, name)
				continue
			}
			mutable := false
			nameToken := nextToken()
			if nameToken.Type == MUT {
				mutable = true
				nameToken = nextToken()
			}
			if nameToken.Type != IDENT {
				return nil, errors.New("expected fiber local name after let")
			}
			localType := typeLayout{name: "u64", size: 8, alignment: 8}
			if nextToken().Type == COLON {
				typeName, err := parseTypeName(nextToken, source)
				if err != nil {
					return nil, err
				}
				var ok bool
				localType, ok = resolveTypeLayout(typeName, state.structs)
				if !ok {
					return nil, errors.New("unknown fiber local type: " + typeName)
				}
				if localType.fields != nil || localType.isString {
					return nil, errors.New("fiber locals currently support scalar types only")
				}
			} else if peekToken().Type != ASSIGN {
				return nil, errors.New("fiber local declaration requires an initializer")
			}
			if nextToken().Type != ASSIGN {
				return nil, errors.New("expected '=' in fiber local declaration")
			}
			name := nameToken.Literal(source)
			offset, err := state.declareFiberLocal(name, localType)
			if err != nil {
				return nil, err
			}
			state.mutable[name] = mutable
			locals = append(locals, name)
			value := nextToken()
			if value.Type == IDENT && value.Literal(source) == "fiber_load" && peekToken().Type == LPAREN {
				if !state.inFiberBody || localType.fields != nil || localType.isString {
					return nil, errors.New("fiber_load requires a scalar local inside a fiber")
				}
				arguments, err := parseFunctionCallArguments(nextToken, source, nil)
				if err != nil || len(arguments) != 1 || arguments[0].Type != INT {
					return nil, errors.New("fiber_load expects one slot index from 0 through 7")
				}
				slot, err := parseIntegerLiteral(arguments[0].Literal(source))
				if err != nil || slot >= fiberStorageSlots {
					return nil, errors.New("fiber_load slot index must be from 0 through 7")
				}
				out = emitMovRspToReg(out, regRAX, fiberStorageOffset+int(slot)*8)
				out = emitStoreLocal(out, state, name, regRAX, offset)
				continue
			}
			if value.Type == IDENT && peekToken().Type != LPAREN {
				sourceName := value.Literal(source)
				sourceType, err := state.getType(sourceName)
				if err != nil || sourceType.name != localType.name {
					return nil, errors.New("fiber local copy requires a matching source type")
				}
				sourceOffset, err := state.getStackOffset(sourceName)
				if err != nil {
					return nil, err
				}
				out = emitLoadLocal(out, state, sourceName, regRAX, sourceOffset)
				out = emitStoreLocal(out, state, name, regRAX, offset)
				continue
			}
			if value.Type == IDENT && peekToken().Type == LPAREN {
				if len(contexts) == 0 {
					return nil, errors.New("function call context is unavailable in this body")
				}
				arguments, err := parseFunctionCallArguments(nextToken, source, nil)
				if err != nil {
					return nil, err
				}
				functionName := value.Literal(source)
				callee, exists := contexts[0].functions[functionName]
				if !exists || len(callee.ReturnTypes) != 1 || callee.ReturnTypes[0].name != localType.name {
					return nil, errors.New("fiber local initializer call must return its declared type")
				}
				var relocs []Relocation
				out, relocs, err = emitResolvedFunctionCall(out, functionName, arguments, state, contexts[0].functions, contexts[0].stringPool, source)
				if err != nil {
					return nil, err
				}
				if state.pendingRelocations == nil {
					return nil, errors.New("fiber function call has no relocation context")
				}
				*state.pendingRelocations = append(*state.pendingRelocations, relocs...)
				out = emitStoreLocal(out, state, name, regRAX, offset)
				continue
			}
			if value.Type != INT {
				return nil, errors.New("fiber local initializer currently requires an integer literal")
			}
			immediate, err := parseIntegerLiteral(value.Literal(source))
			if err != nil || !integerFitsType(immediate, localType) {
				return nil, errors.New("fiber local initializer does not fit its type")
			}
			out = emitMovImm64ToReg(out, regRAX, immediate)
			out = emitStoreLocal(out, state, name, regRAX, offset)
			continue
		}
		if token.Type == WHILE {
			var err error
			out, err = emitWhileLoop(out, nextToken, peekToken, state, source, contexts...)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == IDENT && token.Literal(source) == "assert" {
			var functions map[string]FunctionProto
			var err error
			if len(contexts) != 0 {
				functions = contexts[0].functions
			}
			out, err = emitAssertStatement(out, nextToken, peekToken, state, source, functions, token.Start)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == FOR {
			var err error
			out, err = emitForUntil(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == IDENT && token.Literal(source) == "fiber_store" {
			if !state.inFiberBody {
				return nil, errors.New("fiber_store is only available inside a fiber")
			}
			arguments, err := parseFunctionCallArguments(nextToken, source, nil)
			if err != nil || len(arguments) != 2 || arguments[0].Type != INT {
				return nil, errors.New("fiber_store expects a slot index and scalar value")
			}
			slot, err := parseIntegerLiteral(arguments[0].Literal(source))
			if err != nil || slot >= fiberStorageSlots {
				return nil, errors.New("fiber_store slot index must be from 0 through 7")
			}
			if arguments[1].Type == IDENT {
				valueType, typeErr := state.getType(arguments[1].Literal(source))
				if typeErr != nil || valueType.fields != nil || valueType.isString {
					return nil, errors.New("fiber_store only accepts scalar or pointer values")
				}
			}
			out, err = emitLoadValue(out, arguments[1], regRAX, state, source)
			if err != nil {
				return nil, err
			}
			out = emitMovRegToRsp(out, regRAX, fiberStorageOffset+int(slot)*8)
			continue
		}
		if token.Type != IDENT {
			return nil, errors.New("for-until body supports print, file pipelines, yield, and integer assignment")
		}
		name := token.Literal(source)
		if name == "print" {
			var err error
			out, err = emitPrintCall(out, nextToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		if peekToken().Type == LPAREN {
			if len(contexts) == 0 {
				return nil, errors.New("function call context is unavailable in this body")
			}
			arguments, err := parseFunctionCallArguments(nextToken, source, nil)
			if err != nil {
				return nil, err
			}
			functionName := token.Literal(source)
			if _, exists := contexts[0].functions[functionName]; !exists {
				return nil, errors.New("undefined function call: " + functionName)
			}
			var relocs []Relocation
			out, relocs, err = emitResolvedFunctionCall(out, functionName, arguments, state, contexts[0].functions, contexts[0].stringPool, source)
			if err != nil {
				return nil, err
			}
			if state.pendingRelocations == nil {
				return nil, errors.New("fiber function call has no relocation context")
			}
			*state.pendingRelocations = append(*state.pendingRelocations, relocs...)
			continue
		}
		if name == "file" && peekToken().Type == DOT {
			var err error
			out, _, err = emitFileIOChain(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		if peekToken().Type == DOT {
			receiverType, typeErr := state.getType(name)
			if typeErr != nil {
				return nil, typeErr
			}
			if receiverType.pointerTo != "Vector<u8>" {
				return nil, errors.New("loop method calls are supported only for Vector<u8>")
			}
			nextToken()
			method := nextToken()
			if method.Type != IDENT || method.Literal(source) != "extend" {
				return nil, errors.New("Vector<u8> loop bodies support extend")
			}
			arguments, parseErr := parseFunctionCallArguments(nextToken, source, nil)
			if parseErr != nil {
				return nil, parseErr
			}
			if len(arguments) != 2 {
				return nil, errors.New("Vector.extend expects a slice and length")
			}
			var err error
			out, err = emitLoadValue(out, token, regRDI, state, source)
			if err != nil {
				return nil, err
			}
			switch arguments[0].Type {
			case STRING:
				out = emitStaticStringAddress(out, state, arguments[0].Literal(source))
				out = emitMovRegToReg(out, regRAX, regRSI)
				out = emitMovImm64ToReg(out, regRDX, uint64(len(parseStringLiteral(arguments[0].Literal(source)))))
			case IDENT:
				dataType, typeErr := state.getType(arguments[0].Literal(source))
				if typeErr != nil || dataType.pointerTo != "u8" {
					return nil, errors.New("Vector.extend data must be ptr<u8>")
				}
				out, err = emitLoadValue(out, arguments[0], regRSI, state, source)
				if err != nil {
					return nil, err
				}
				lengthType, typeErr := state.getType(arguments[1].Literal(source))
				if typeErr != nil || lengthType.name != "u64" {
					return nil, errors.New("Vector.extend length must have type u64")
				}
				out, err = emitLoadValue(out, arguments[1], regRDX, state, source)
				if err != nil {
					return nil, err
				}
			default:
				return nil, errors.New("Vector.extend data must be a ptr<u8> or string")
			}
			if arguments[1].Type == INT && arguments[0].Type == STRING {
				value, parseErr := parseIntegerLiteral(arguments[1].Literal(source))
				if parseErr != nil || value != uint64(len(parseStringLiteral(arguments[0].Literal(source)))) {
					return nil, errors.New("string Vector.extend length must match the literal length")
				}
			}
			var relocation Relocation
			out, relocation = emitCollectionCall(out, "Vector.extend")
			if state.pendingRelocations == nil {
				return nil, errors.New("Vector.extend call has no relocation context")
			}
			*state.pendingRelocations = append(*state.pendingRelocations, relocation)
			out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		offset, err := state.getStackOffset(name)
		if err != nil {
			return nil, err
		}
		targetType, err := state.getType(name)
		if err != nil {
			return nil, err
		}
		operator := nextToken()
		value := nextToken()
		if operator.Type == ASSIGN && value.Type == IDENT && value.Literal(source) == "file" && peekToken().Type == DOT {
			var result fileIOResult
			out, result, err = emitFileIOChain(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			if result.typeOf.name != targetType.name {
				return nil, errors.New("file pipeline result does not match loop local type")
			}
			state.setType(name, result.typeOf)
			out = emitStoreLocal(out, state, name, regRAX, offset)
			if result.hasLength {
				lengthOffset, lengthErr := state.allocateHiddenStackSlot()
				if lengthErr != nil {
					return nil, lengthErr
				}
				state.sliceLengths[name] = lengthOffset
				out = emitMovRegToStack(out, regRDX, lengthOffset)
			}
			continue
		}
		if operator.Type == ASSIGN && value.Type == IDENT && value.Literal(source) == "syscall" {
			if nextToken().Type != LPAREN {
				return nil, errors.New("expected '(' after syscall")
			}
			args, callErr := parseBuiltinArgs(nextToken, source)
			if callErr != nil {
				return nil, callErr
			}
			out, err = emitBuiltinCall(out, "syscall", args, state)
			if err != nil {
				return nil, err
			}
			out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			out = emitStoreLocal(out, state, name, regRAX, offset)
			continue
		}
		if value.Type != INT && value.Type != IDENT {
			return nil, errors.New("for-until assignment expects an integer or typed variable")
		}
		if value.Type == INT {
			immediate, parseErr := parseIntegerLiteral(value.Literal(source))
			if parseErr != nil || !integerFitsType(immediate, targetType) {
				return nil, errors.New("for-until assignment does not fit variable type")
			}
			if operator.Type == ASSIGN {
				out = emitMovImm64ToReg(out, regRAX, immediate)
			} else if operator.Type == PLUS_ASSIGN || operator.Type == MINUS_ASSIGN {
				out = emitLoadLocal(out, state, name, regRAX, offset)
				if operator.Type == PLUS_ASSIGN {
					out = emitAddImm64ToReg(out, regRAX, immediate)
				} else {
					out = emitSubImm64ToReg(out, regRAX, immediate)
				}
			} else {
				return nil, errors.New("for-until assignment requires '=', '+=', or '-='")
			}
		} else {
			valueName := value.Literal(source)
			valueType, typeErr := state.getType(valueName)
			if typeErr != nil {
				return nil, typeErr
			}
			if valueType.name != targetType.name {
				return nil, errors.New("implicit for-until assignment conversion is forbidden")
			}
			if operator.Type == ASSIGN {
				out, err = emitLoadValue(out, value, regRAX, state, source)
				if err != nil {
					return nil, err
				}
			} else if operator.Type == PLUS_ASSIGN || operator.Type == MINUS_ASSIGN {
				out = emitLoadLocal(out, state, name, regRAX, offset)
				out, err = emitLoadValue(out, value, regRDX, state, source)
				if err != nil {
					return nil, err
				}
				if operator.Type == PLUS_ASSIGN {
					out = emitAddRegToReg(out, regRDX, regRAX)
				} else {
					out = emitSubRegToReg(out, regRDX, regRAX)
				}
			} else {
				return nil, errors.New("for-until assignment requires '=', '+=', or '-='")
			}
		}
		out = emitStoreLocal(out, state, name, regRAX, offset)
	}
}

func emitForUntil(out []byte, nextToken, peekToken func() Token, state *compilerState, source string) ([]byte, error) {
	itemToken := nextToken()
	if itemToken.Type != IDENT || nextToken().Type != IN {
		return nil, errors.New("for-until syntax is 'for item in source until delimiter'")
	}
	sourceToken := nextToken()
	if sourceToken.Type != IDENT || nextToken().Type != UNTIL {
		return nil, errors.New("for-until requires a source variable and 'until'")
	}
	delimiter := nextToken()
	if delimiter.Type != INT && delimiter.Type != STRING && delimiter.Type != IDENT {
		return nil, errors.New("for-until delimiter must be a u8 value or one-byte string")
	}
	if delimiter.Type == STRING && len(parseStringLiteral(delimiter.Literal(source))) != 1 {
		return nil, errors.New("for-until string delimiter must contain exactly one byte")
	}
	if nextToken().Type != LBRACE {
		return nil, errors.New("expected '{' after for-until header")
	}
	itemName := itemToken.Literal(source)
	itemLengthName := itemName + "_len"
	forStackOffset := state.stackOffset
	itemOffset, err := state.declareTypedAndAlloc(itemName, typeLayout{name: "ptr<u8>", size: 8, alignment: 8, pointerTo: "u8"})
	if err != nil {
		return nil, err
	}
	itemLengthOffset, err := state.declareTypedAndAlloc(itemLengthName, typeLayout{name: "u64", size: 8, alignment: 8})
	if err != nil {
		return nil, err
	}
	state.sliceLengths[itemName] = itemLengthOffset
	cursorOffset, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	remainingOffset, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	delimiterOffset, err := state.allocateHiddenStackSlot()
	if err != nil {
		return nil, err
	}
	sourceType, err := state.getType(sourceToken.Literal(source))
	if err != nil {
		return nil, err
	}
	out, err = emitLoadValue(out, sourceToken, regRAX, state, source)
	if err != nil {
		return nil, err
	}
	if sourceType.pointerTo == "u8" || sourceType.isString {
		sourceName := sourceToken.Literal(source)
		lengthName := sourceName + "_len"
		if sourceType.isString {
			sourceOffset, offsetErr := state.getStackOffset(sourceName)
			if offsetErr != nil {
				return nil, offsetErr
			}
			out = emitMovRegToStack(out, regRAX, cursorOffset)
			out = emitMovStackToReg(out, regRDX, sourceOffset+8)
			out = emitMovRegToStack(out, regRDX, remainingOffset)
		} else if state.declared[lengthName] {
			lengthType, typeErr := state.getType(lengthName)
			if typeErr != nil || lengthType.name != "u64" {
				return nil, errors.New("for-until source_len companion must have type u64")
			}
			lengthOffset, offsetErr := state.getStackOffset(lengthName)
			if offsetErr != nil {
				return nil, offsetErr
			}
			out = emitMovRegToStack(out, regRAX, cursorOffset)
			out = emitMovStackToReg(out, regRDX, lengthOffset)
			out = emitMovRegToStack(out, regRDX, remainingOffset)
		} else if lengthOffset, knownLength := state.sliceLengths[sourceName]; knownLength {
			out = emitMovRegToStack(out, regRAX, cursorOffset)
			out = emitMovStackToReg(out, regRDX, lengthOffset)
			out = emitMovRegToStack(out, regRDX, remainingOffset)
		} else {
			out = emitMovRegToStack(out, regRAX, cursorOffset)
			out = emitMovRegToReg(out, regRAX, regRDI)
			out = emitMovImm64ToReg(out, regRAX, 0)
			out = emitMovImm64ToReg(out, regRCX, ^uint64(0))
			out = append(out, 0xF2, 0xAE, 0x48, 0xF7, 0xD1, 0x48, 0xFF, 0xC9)
			out = emitMovRegToStack(out, regRCX, remainingOffset)
		}
	} else if sourceType.pointerTo == "Vector<u8>" {
		layout, exists := state.structs["Vector"]
		if !exists {
			return nil, errors.New("Vector type must be imported before iteration")
		}
		dataOffset, hasData := structFieldOffset(layout, "ptr_to_data")
		lengthOffset, hasLength := structFieldOffset(layout, "len")
		if !hasData || !hasLength {
			return nil, errors.New("Vector layout must contain ptr_to_data and len fields")
		}
		out = emitCollectionLoad(out, regRDX, regRAX, dataOffset)
		out = emitMovRegToStack(out, regRDX, cursorOffset)
		out = emitCollectionLoad(out, regRDX, regRAX, lengthOffset)
		out = emitMovRegToStack(out, regRDX, remainingOffset)
	} else {
		return nil, errors.New("for-until source must be ptr<u8> or ptr<Vector<u8>>")
	}
	switch delimiter.Type {
	case INT:
		value, parseErr := parseIntegerLiteral(delimiter.Literal(source))
		if parseErr != nil || value > 0xff {
			return nil, errors.New("for-until delimiter does not fit u8")
		}
		out = emitMovImm64ToReg(out, regRAX, value)
	case STRING:
		out = emitMovImm64ToReg(out, regRAX, uint64(parseStringLiteral(delimiter.Literal(source))[0]))
	case IDENT:
		valueType, typeErr := state.getType(delimiter.Literal(source))
		if typeErr != nil || valueType.name != "u8" {
			return nil, errors.New("for-until delimiter variable must have type u8")
		}
		out, err = emitLoadValue(out, delimiter, regRAX, state, source)
		if err != nil {
			return nil, err
		}
	}
	out = emitMovRegToStack(out, regRAX, delimiterOffset)
	loopStart := len(out)
	out = emitMovStackToReg(out, regRCX, remainingOffset)
	out = emitTestRegister(out, regRCX)
	var exitBranch int
	out, exitBranch = emitRel32Branch(out, 0x0F, 0x84)
	out = emitMovStackToReg(out, regRDI, cursorOffset)
	out = emitMovStackToReg(out, regRDX, remainingOffset)
	out = emitMovStackToReg(out, regRAX, delimiterOffset)
	out = emitMovRegToStack(out, regRDI, itemOffset)
	out = emitMovRegToReg(out, regRDX, regRCX)
	out = append(out, 0xF2, 0xAE)
	var notFound int
	out, notFound = emitRel32Branch(out, 0x0F, 0x85)
	out = emitMovStackToReg(out, regRDX, remainingOffset)
	out = emitSubRegToReg(out, regRCX, regRDX)
	out = emitSubImm64ToReg(out, regRDX, 1)
	out = emitMovRegToStack(out, regRDX, itemLengthOffset)
	out = emitMovRegToStack(out, regRDI, cursorOffset)
	out = emitMovRegToStack(out, regRCX, remainingOffset)
	var bodyJump int
	out, bodyJump = emitRel32Branch(out, 0xE9)
	notFoundLabel := len(out)
	out = emitMovStackToReg(out, regRDX, remainingOffset)
	out = emitMovRegToStack(out, regRDX, itemLengthOffset)
	out = append(out, 0x31, 0xC0)
	out = emitMovRegToStack(out, regRAX, remainingOffset)
	out = emitMovRegToStack(out, regRDI, cursorOffset)
	bodyStart := len(out)
	patchRel32(out, bodyJump, bodyStart)
	loopContext := &loopControl{}
	state.loopStack = append(state.loopStack, loopContext)
	out, err = emitUntilBody(out, nextToken, peekToken, state, source)
	state.loopStack = state.loopStack[:len(state.loopStack)-1]
	if err != nil {
		return nil, err
	}
	var loopBranch int
	out, loopBranch = emitRel32Branch(out, 0xE9)
	patchRel32(out, loopBranch, loopStart)
	patchRel32(out, notFound, notFoundLabel)
	patchRel32(out, exitBranch, len(out))
	patchLoopControl(out, loopContext, len(out), loopStart)
	state.undeclareLocal(itemName)
	state.undeclareLocal(itemLengthName)
	state.stackOffset = forStackOffset
	return out, nil
}
