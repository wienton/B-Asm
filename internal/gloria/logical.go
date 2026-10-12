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

type logicalExpression struct {
	operator TokenType
	value    Token
	args     []Token
	call     bool
	left     *logicalExpression
	right    *logicalExpression
}

func parseLogicalExpression(nextToken func() Token, peekToken func() Token, source string) (*logicalExpression, error) {
	return parseLogicalExpressionFrom(Token{}, nextToken, peekToken, source)
}

func parseLogicalExpressionFrom(firstToken Token, nextToken func() Token, peekToken func() Token, source string) (*logicalExpression, error) {
	var parseOr func() (*logicalExpression, error)
	var parseAnd func() (*logicalExpression, error)
	var parseUnary func() (*logicalExpression, error)
	var parseAtom func() (*logicalExpression, error)
	firstPending := firstToken.Type != TokenType(0)
	parseAtom = func() (*logicalExpression, error) {
		var token Token
		if firstPending {
			token = firstToken
			firstPending = false
		} else {
			token = nextToken()
		}
		if token.Type == LPAREN {
			expression, err := parseOr()
			if err != nil {
				return nil, err
			}
			if nextToken().Type != RPAREN {
				return nil, errors.New("expected ')' in boolean expression")
			}
			return expression, nil
		}
		if token.Type != IDENT && token.Type != INT {
			return nil, errors.New("expected boolean variable or function call")
		}
		atom := &logicalExpression{value: token}
		if token.Type == IDENT && peekToken().Type == LPAREN {
			atom.call = true
			arguments, err := parseFunctionCallArguments(nextToken, source, nil)
			if err != nil {
				return nil, err
			}
			atom.args = arguments
		}
		return atom, nil
	}
	parseUnary = func() (*logicalExpression, error) {
		if peekToken().Type == BANG {
			nextToken()
			value, err := parseUnary()
			if err != nil {
				return nil, err
			}
			return &logicalExpression{operator: BANG, right: value}, nil
		}
		left, err := parseAtom()
		if err != nil {
			return nil, err
		}
		switch peekToken().Type {
		case EQ, NE, LT, GT, LE, GE:
			operator := nextToken().Type
			right, err := parseAtom()
			if err != nil {
				return nil, err
			}
			return &logicalExpression{operator: operator, left: left, right: right}, nil
		default:
			return left, nil
		}
	}
	parseAnd = func() (*logicalExpression, error) {
		left, err := parseUnary()
		if err != nil {
			return nil, err
		}
		for peekToken().Type == LOGICAL_AND {
			nextToken()
			right, err := parseUnary()
			if err != nil {
				return nil, err
			}
			left = &logicalExpression{operator: LOGICAL_AND, left: left, right: right}
		}
		return left, nil
	}
	parseOr = func() (*logicalExpression, error) {
		left, err := parseAnd()
		if err != nil {
			return nil, err
		}
		for peekToken().Type == LOGICAL_OR {
			nextToken()
			right, err := parseAnd()
			if err != nil {
				return nil, err
			}
			left = &logicalExpression{operator: LOGICAL_OR, left: left, right: right}
		}
		return left, nil
	}
	return parseOr()
}

func emitLogicalExpression(out []byte, expression *logicalExpression, state *compilerState, functions map[string]FunctionProto, pool *staticStringPool, source string) ([]byte, error) {
	switch expression.operator {
	case LOGICAL_AND:
		var leftFalse, rightFalse, done int
		var err error
		out, err = emitLogicalExpression(out, expression.left, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		out = emitTestRegister(out, regRAX)
		out, leftFalse = emitRel32Branch(out, 0x0F, 0x84)
		out, err = emitLogicalExpression(out, expression.right, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		out = emitTestRegister(out, regRAX)
		out, rightFalse = emitRel32Branch(out, 0x0F, 0x84)
		out = emitMovImm64ToReg(out, regRAX, 1)
		out, done = emitRel32Branch(out, 0xE9)
		falseLabel := len(out)
		out = append(out, 0x31, 0xC0)
		end := len(out)
		patchRel32(out, leftFalse, falseLabel)
		patchRel32(out, rightFalse, falseLabel)
		patchRel32(out, done, end)
		return out, nil
	case LOGICAL_OR:
		var leftTrue, rightTrue, done int
		var err error
		out, err = emitLogicalExpression(out, expression.left, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		out = emitTestRegister(out, regRAX)
		out, leftTrue = emitRel32Branch(out, 0x0F, 0x85)
		out, err = emitLogicalExpression(out, expression.right, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		out = emitTestRegister(out, regRAX)
		out, rightTrue = emitRel32Branch(out, 0x0F, 0x85)
		out = append(out, 0x31, 0xC0)
		out, done = emitRel32Branch(out, 0xE9)
		trueLabel := len(out)
		out = emitMovImm64ToReg(out, regRAX, 1)
		end := len(out)
		patchRel32(out, leftTrue, trueLabel)
		patchRel32(out, rightTrue, trueLabel)
		patchRel32(out, done, end)
		return out, nil
	case BANG:
		if expression.right.operator == BANG {
			return emitLogicalExpression(out, expression.right.right, state, functions, pool, source)
		}
		var err error
		out, err = emitLogicalExpression(out, expression.right, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		out = emitTestRegister(out, regRAX)
		out = append(out, 0x0F, 0x94, 0xC0, 0x0F, 0xB6, 0xC0)
		return out, nil
	case EQ, NE, LT, GT, LE, GE:
		if value, folded, err := foldLogicalComparison(expression, state, source); err != nil {
			return nil, err
		} else if folded {
			return emitMovImm64ToReg(out, regRAX, value), nil
		}
		leftOut, leftType, err := emitLogicalAtom(out, expression.left, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		if leftType.name == "f32" {
			leftOut = append(leftOut, 0x48, 0x83, 0xEC, 0x08, 0xF3, 0x0F, 0x11, 0x04, 0x24)
		} else {
			leftOut = append(leftOut, 0x50)
		}
		rightOut, rightType, err := emitLogicalAtom(leftOut, expression.right, state, functions, pool, source)
		if err != nil {
			return nil, err
		}
		leftIsNull := leftType.name == "null"
		rightIsNull := rightType.name == "null"
		if leftIsNull && rightIsNull {
			if expression.operator != EQ && expression.operator != NE {
				return nil, errors.New("null supports equality comparisons only")
			}
		} else if leftIsNull {
			if rightType.pointerTo == "" {
				return nil, errors.New("null may only be compared with a pointer")
			}
			leftType = rightType
		} else if rightIsNull {
			if leftType.pointerTo == "" {
				return nil, errors.New("null may only be compared with a pointer")
			}
			rightType = leftType
		}
		if leftType.name != rightType.name {
			return nil, errors.New("comparison operands must have matching types")
		}
		if leftType.pointerTo != "" && expression.operator != EQ && expression.operator != NE {
			return nil, errors.New("relational comparisons are not supported for pointers")
		}
		if leftType.name == "f32" {
			rightOut = append(rightOut, 0x0F, 0x28, 0xC8)
			rightOut = append(rightOut, 0xF3, 0x0F, 0x10, 0x04, 0x24, 0x48, 0x83, 0xC4, 0x08, 0x0F, 0x2E, 0xC1)
			setCondition := byte(0x94)
			switch expression.operator {
			case NE:
				setCondition = 0x95
			case LT:
				setCondition = 0x92
			case GT:
				setCondition = 0x97
			case LE:
				setCondition = 0x96
			case GE:
				setCondition = 0x93
			}
			rightOut = append(rightOut, 0x0F, setCondition, 0xC0)
			switch expression.operator {
			case EQ, LT, LE:
				rightOut = append(rightOut, 0x0F, 0x9B, 0xC2, 0x20, 0xD0)
			case NE:
				rightOut = append(rightOut, 0x0F, 0x9A, 0xC2, 0x08, 0xD0)
			}
			rightOut = append(rightOut, 0x0F, 0xB6, 0xC0)
			return rightOut, nil
		}
		rightOut = append(rightOut, 0x48, 0x89, 0xC1, 0x58)
		rightOut = emitCmpRegToReg(rightOut, regRCX, regRAX)
		setCondition := byte(0x94)
		switch expression.operator {
		case NE:
			setCondition = 0x95
		case LT:
			setCondition = 0x92
		case GT:
			setCondition = 0x97
		case LE:
			setCondition = 0x96
		case GE:
			setCondition = 0x93
		}
		rightOut = append(rightOut, 0x0F, setCondition, 0xC0, 0x0F, 0xB6, 0xC0)
		return rightOut, nil
	default:
		out, _, err := emitLogicalAtom(out, expression, state, functions, pool, source)
		return out, err
	}
}

func foldLogicalComparison(expression *logicalExpression, state *compilerState, source string) (uint64, bool, error) {
	leftType, leftValue, leftKnown, err := foldLogicalConstant(expression.left, state, source)
	if err != nil || !leftKnown {
		return 0, false, err
	}
	rightType, rightValue, rightKnown, err := foldLogicalConstant(expression.right, state, source)
	if err != nil || !rightKnown {
		return 0, false, err
	}
	leftIsNull := leftType.name == "null"
	rightIsNull := rightType.name == "null"
	if leftIsNull && rightIsNull {
		if expression.operator != EQ && expression.operator != NE {
			return 0, false, errors.New("null supports equality comparisons only")
		}
	} else if leftIsNull || rightIsNull {
		return 0, false, nil
	}
	if leftType.name != rightType.name {
		return 0, false, nil
	}
	if leftType.pointerTo != "" {
		if expression.operator != EQ && expression.operator != NE {
			return 0, false, errors.New("relational comparisons are not supported for pointers")
		}
		return comparisonResult(expression.operator, leftValue, rightValue), true, nil
	}
	if !isIntegerArithmeticType(leftType) {
		return 0, false, nil
	}
	return comparisonResult(expression.operator, leftValue, rightValue), true, nil
}

func foldLogicalConstant(expression *logicalExpression, state *compilerState, source string) (typeLayout, uint64, bool, error) {
	if expression == nil || expression.operator != TokenType(0) || expression.call {
		return typeLayout{}, 0, false, nil
	}
	switch expression.value.Type {
	case INT:
		value, err := parseIntegerLiteral(expression.value.Literal(source))
		return typeLayout{name: "u64", size: 8}, value, err == nil, err
	case IDENT:
		name := expression.value.Literal(source)
		if name == "null" {
			return typeLayout{name: "null", size: 8}, 0, true, nil
		}
		constant, exists := state.getConstant(name)
		if !exists {
			return typeLayout{}, 0, false, nil
		}
		return constant.typeOf, constant.value, true, nil
	default:
		return typeLayout{}, 0, false, nil
	}
}

func comparisonResult(operator TokenType, left, right uint64) uint64 {
	var result bool
	switch operator {
	case EQ:
		result = left == right
	case NE:
		result = left != right
	case LT:
		result = left < right
	case GT:
		result = left > right
	case LE:
		result = left <= right
	case GE:
		result = left >= right
	}
	if result {
		return 1
	}
	return 0
}

func emitLogicalAtom(out []byte, expression *logicalExpression, state *compilerState, functions map[string]FunctionProto, pool *staticStringPool, source string) ([]byte, typeLayout, error) {
	if expression.value.Type == INT {
		value, err := parseIntegerLiteral(expression.value.Literal(source))
		if err != nil {
			return nil, typeLayout{}, errors.New("invalid integer boolean operand")
		}
		return emitMovImm64ToReg(out, regRAX, value), typeLayout{name: "u64", size: 8}, nil
	}
	name := expression.value.Literal(source)
	if expression.call {
		function, exists := functions[name]
		if !exists || len(function.ReturnTypes) != 1 || (!isIntegerArithmeticType(function.ReturnTypes[0]) && function.ReturnTypes[0].name != "f32") {
			return nil, typeLayout{}, errors.New("logical function operand must return one scalar value")
		}
		var relocations []Relocation
		var err error
		out, relocations, err = emitResolvedFunctionCall(out, name, expression.args, state, functions, pool, source)
		if err != nil {
			return nil, typeLayout{}, err
		}
		if state.pendingRelocations == nil {
			return nil, typeLayout{}, errors.New("logical function call has no relocation context")
		}
		*state.pendingRelocations = append(*state.pendingRelocations, relocations...)
		return out, function.ReturnTypes[0], nil
	}
	if name == "null" {
		return emitMovImm64ToReg(out, regRAX, 0), typeLayout{name: "null", size: 8}, nil
	}
	valueType, err := state.getType(name)
	if err != nil {
		return nil, typeLayout{}, err
	}
	if !isIntegerArithmeticType(valueType) && valueType.pointerTo == "" && valueType.name != "f32" {
		return nil, typeLayout{}, errors.New("logical operands must be integer or boolean values")
	}
	if valueType.name == "f32" {
		offset, err := state.getStackOffset(name)
		if err != nil {
			return nil, typeLayout{}, err
		}
		return emitMovStackToXmm(out, 0, offset), valueType, nil
	}
	offset, err := state.getStackOffset(name)
	if err != nil {
		return nil, typeLayout{}, err
	}
	return emitLoadLocal(out, state, name, regRAX, offset), valueType, nil
}
