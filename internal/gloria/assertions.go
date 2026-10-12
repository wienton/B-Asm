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
	"strconv"
)

func emitAssertStatement(out []byte, nextToken, peekToken func() Token, state *compilerState, source string, functions map[string]FunctionProto, position int) ([]byte, error) {
	if nextToken().Type != LPAREN {
		return nil, errors.New("expected '(' after assert")
	}
	firstConditionToken := nextToken()
	condition, err := parseLogicalExpressionFrom(firstConditionToken, nextToken, peekToken, source)
	if err != nil {
		return nil, err
	}
	if nextToken().Type != COMMA {
		return nil, errors.New("assert expects a condition and string message")
	}
	messageToken := nextToken()
	if messageToken.Type != STRING || nextToken().Type != RPAREN {
		return nil, errors.New("assert expects a string message and closing ')'")
	}
	if state.disableAssertions {
		return out, nil
	}
	location := makeDiagnostic(source, state.filename, "Semantic", position, "assertion failed").(*DiagnosticError)
	failureMessage := state.filename + ":" + strconv.Itoa(location.Line) + ": " + state.functionName + ": assertion failed: " + string(parseStringLiteral(messageToken.Literal(source))) + "\n"
	out, err = emitLogicalExpression(out, condition, state, functions, state.staticPool, source)
	if err != nil {
		return nil, err
	}
	out = emitTestRegister(out, regRAX)
	var assertionPassed int
	out, assertionPassed = emitRel32Branch(out, 0x0F, 0x85)
	out = emitStaticStringAddress(out, state, failureMessage)
	out = emitMovRegToReg(out, regRAX, regRSI)
	out = emitMovImm64ToReg(out, regRDX, uint64(len(failureMessage)))
	out = emitMovImm64ToReg(out, regRDI, 2)
	out = emitMovImm64ToReg(out, regRAX, 1)
	out = append(out, 0x0F, 0x05)
	out = emitMovImm64ToReg(out, regRDI, 102)
	out = emitMovImm64ToReg(out, regRAX, 60)
	out = append(out, 0x0F, 0x05, 0x0F, 0x0B)
	patchRel32(out, assertionPassed, len(out))
	return out, nil
}
