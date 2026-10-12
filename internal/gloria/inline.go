/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

import (
	"errors"
	"strings"
)

type asmRegisterBinding struct {
	name     string
	register int
}

func emitRegisterMappedASM(out []byte, nextToken, peekToken func() Token, state *compilerState, source string) ([]byte, error) {
	if nextToken().Type != LPAREN {
		return nil, errors.New("expected '(' after @asm")
	}
	var inputs []asmRegisterBinding
	var outputs []asmRegisterBinding
	section := ""
	for {
		token := nextToken()
		if token.Type == RPAREN {
			break
		}
		if (token.Type == IN || token.Type == IDENT) && (token.Literal(source) == "in" || token.Literal(source) == "out") {
			section = token.Literal(source)
			if nextToken().Type != COLON {
				return nil, errors.New("expected ':' after @asm binding section")
			}
			token = nextToken()
		}
		if section == "in" {
			if token.Type != IDENT || nextToken().Type != ARROW {
				return nil, errors.New("@asm input must use variable -> register")
			}
			registerToken := nextToken()
			register, err := resolvePinnedRegister(registerToken.Literal(source))
			if registerToken.Type != IDENT || err != nil {
				return nil, errors.New("invalid @asm input register")
			}
			inputs = append(inputs, asmRegisterBinding{name: token.Literal(source), register: register})
		} else if section == "out" {
			if token.Type != IDENT || nextToken().Type != ARROW {
				return nil, errors.New("@asm output must use register -> variable")
			}
			register, err := resolvePinnedRegister(token.Literal(source))
			nameToken := nextToken()
			if err != nil || nameToken.Type != IDENT {
				return nil, errors.New("invalid @asm output binding")
			}
			outputs = append(outputs, asmRegisterBinding{name: nameToken.Literal(source), register: register})
		} else {
			return nil, errors.New("@asm bindings require an in: or out: section")
		}
		delimiter := nextToken()
		if delimiter.Type == RPAREN {
			break
		}
		if delimiter.Type != COMMA {
			return nil, errors.New("expected ',' or ')' after @asm binding")
		}
	}
	if nextToken().Type != LBRACE {
		return nil, errors.New("expected '{' after @asm bindings")
	}
	type instruction struct {
		operation string
		left      int
		right     int
	}
	var instructions []instruction
	usedRegisters := make(map[int]bool)
	for _, binding := range inputs {
		usedRegisters[binding.register] = true
	}
	for _, binding := range outputs {
		usedRegisters[binding.register] = true
	}
	for {
		token := nextToken()
		if token.Type == RBRACE {
			break
		}
		if token.Type != STRING {
			return nil, errors.New("@asm body accepts quoted instructions only")
		}
		parts := strings.Fields(string(parseStringLiteral(token.Literal(source))))
		if len(parts) < 2 {
			return nil, errors.New("@asm supports register-to-register instructions only")
		}
		operands := strings.Split(strings.Join(parts[1:], ""), ",")
		if len(operands) != 2 {
			return nil, errors.New("@asm instruction requires two registers")
		}
		left, leftErr := resolvePinnedRegister(strings.TrimSpace(operands[0]))
		right, rightErr := resolvePinnedRegister(strings.TrimSpace(operands[1]))
		if leftErr != nil || rightErr != nil || (parts[0] != "mov" && parts[0] != "add") {
			return nil, errors.New("@asm currently supports mov and add with general-purpose registers")
		}
		instructions = append(instructions, instruction{operation: parts[0], left: left, right: right})
		usedRegisters[left] = true
		usedRegisters[right] = true
	}
	var saved []int
	for _, register := range []int{regRBX, regR12, regR13, regR14, regR15} {
		if usedRegisters[register] {
			out = emitPushReg(out, register)
			saved = append(saved, register)
		}
	}
	for _, binding := range inputs {
		offset, err := state.getStackOffset(binding.name)
		if err != nil {
			return nil, err
		}
		out = emitMovStackToReg(out, binding.register, offset)
	}
	for _, instruction := range instructions {
		if instruction.operation == "mov" {
			out = emitMovRegToReg(out, instruction.right, instruction.left)
		} else {
			out = emitAddRegToReg(out, instruction.right, instruction.left)
		}
	}
	for _, binding := range outputs {
		if !state.declared[binding.name] {
			return nil, errors.New("@asm output variable is not declared: " + binding.name)
		}
		if err := state.requireMutable(binding.name); err != nil {
			return nil, err
		}
		offset, err := state.getStackOffset(binding.name)
		if err != nil {
			return nil, err
		}
		out = emitMovRegToStack(out, binding.register, offset)
	}
	for index := len(saved) - 1; index >= 0; index-- {
		out = emitPopReg(out, saved[index])
	}
	_ = peekToken
	return out, nil
}

func functionAddressTaken(declarations []FuncAST, name, source string) bool {
	for _, declaration := range declarations {
		for index, token := range declaration.bodyTokens {
			if token.Type == AMP && index+1 < len(declaration.bodyTokens) && declaration.bodyTokens[index+1].Type == IDENT && declaration.bodyTokens[index+1].Literal(source) == name {
				return true
			}
		}
	}
	return false
}

func isInlineExpression(tokens []Token) bool {
	if len(tokens) != 2 && len(tokens) != 4 {
		return false
	}
	if tokens[0].Type != RETURN {
		return false
	}
	if tokens[1].Type != IDENT && tokens[1].Type != INT {
		return false
	}
	if len(tokens) == 4 {
		if tokens[2].Type != PLUS && tokens[2].Type != MINUS {
			return false
		}
		if tokens[3].Type != IDENT && tokens[3].Type != INT {
			return false
		}
	}
	return true
}

func emitInlineFunction(out []byte, function FunctionProto, callArgs []Token, state *compilerState, source string) ([]byte, error) {
	var body []Token
	for _, token := range function.BodyTokens {
		if token.Type != ILLEGAL {
			body = append(body, token)
		}
	}
	if !isInlineExpression(body) {
		return nil, errors.New("inline functions must contain one return expression")
	}
	loadOperand := func(out []byte, token Token, register int) ([]byte, error) {
		if token.Type == INT {
			value, err := parseIntegerLiteral(token.Literal(source))
			if err != nil {
				return nil, errors.New("invalid integer in inline expression")
			}
			return emitMovImm64ToReg(out, register, value), nil
		}
		if token.Type != IDENT {
			return nil, errors.New("inline expressions support integer operands only")
		}
		for index, argumentName := range function.Args {
			if token.Literal(source) != argumentName {
				continue
			}
			argument := callArgs[index]
			expectedType := function.ArgTypes[index]
			if argument.Type == INT {
				value, err := parseIntegerLiteral(argument.Literal(source))
				if err != nil || !integerFitsType(value, expectedType) {
					return nil, errors.New("inline call argument does not fit parameter type")
				}
				return emitMovImm64ToReg(out, register, value), nil
			}
			actualType, err := state.getType(argument.Literal(source))
			if err != nil {
				return nil, err
			}
			if actualType.name != expectedType.name {
				return nil, errors.New("implicit inline argument conversion is forbidden")
			}
			return emitLoadValue(out, argument, register, state, source)
		}
		return nil, errors.New("inline return expression may only reference parameters")
	}
	var err error
	out, err = loadOperand(out, body[1], regRAX)
	if err != nil {
		return nil, err
	}
	if len(body) == 4 {
		if body[2].Type != PLUS && body[2].Type != MINUS {
			return nil, errors.New("inline expression supports only '+' and '-'")
		}
		out, err = loadOperand(out, body[3], regRCX)
		if err != nil {
			return nil, err
		}
		if body[2].Type == PLUS {
			out = emitAddRegToReg(out, regRCX, regRAX)
		} else {
			out = emitSubRegToReg(out, regRCX, regRAX)
		}
	}
	return out, nil
}
