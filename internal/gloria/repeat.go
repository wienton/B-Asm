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

func emitTestRegister(out []byte, register int) []byte {
	out = appendRexW(out, register, register)
	return append(out, 0x85, 0xC0|byte((register&7)<<3)|byte(register&7))
}

func emitDecRegister(out []byte, register int) []byte {
	out = appendRexW(out, 1, register)
	return append(out, 0xFF, 0xC8|byte(register&7))
}

func repeatBound(token Token, state *compilerState, source string) (uint64, error) {
	if token.Type == INT {
		value, err := parseIntegerLiteral(token.Literal(source))
		if err != nil {
			return 0, errors.New("invalid repeat bound")
		}
		return value, nil
	}
	if token.Type == IDENT {
		constant, exists := state.getConstant(token.Literal(source))
		if exists && constant.typeOf.name == "u64" {
			return constant.value, nil
		}
	}
	return 0, errors.New("repeat bound must be an integer literal or u64 constant")
}

func emitRepeat(out []byte, nextToken, peekToken func() Token, state *compilerState, source string) ([]byte, error) {
	repeatStackOffset := state.stackOffset
	bound, err := repeatBound(nextToken(), state, source)
	if err != nil {
		return nil, err
	}
	indexName := ""
	if peekToken().Type == AS || peekToken().Type == IDENT && peekToken().Literal(source) == "as" {
		nextToken()
		index := nextToken()
		if index.Type != IDENT {
			return nil, errors.New("expected index name after 'as'")
		}
		indexName = index.Literal(source)
	}
	if nextToken().Type != LBRACE {
		return nil, errors.New("expected '{' after repeat bound")
	}
	counterRegister := -1
	for _, candidate := range []int{regRBX, regR15} {
		pinned := false
		for _, register := range state.pinnedRegisters {
			if register == candidate {
				pinned = true
				break
			}
		}
		if !pinned {
			counterRegister = candidate
			break
		}
	}
	remainingOffset := 0
	if counterRegister < 0 {
		remainingOffset, err = state.allocateHiddenStackSlot()
		if err != nil {
			return nil, err
		}
		out = emitMovImm64ToReg(out, regRAX, bound)
		out = emitMovRegToStack(out, regRAX, remainingOffset)
	} else {
		out = emitPushReg(out, counterRegister)
		out = emitMovImm64ToReg(out, counterRegister, bound)
	}
	indexOffset := 0
	if indexName != "" {
		indexOffset, err = state.declareTypedAndAlloc(indexName, typeLayout{name: "u64", size: 8})
		if err != nil {
			return nil, err
		}
		out = emitMovImm64ToReg(out, regRAX, 0)
		out = emitMovRegToStack(out, regRAX, indexOffset)
	}
	repeatBodyStackOffset := state.stackOffset
	var repeatLocals []string
	loopStart := len(out)
	var exitBranch int
	if counterRegister >= 0 {
		out = emitTestRegister(out, counterRegister)
		out, exitBranch = emitRel32Branch(out, 0x0F, 0x84)
	} else {
		out = emitMovStackToReg(out, regRAX, remainingOffset)
		out = emitMovImm64ToReg(out, regRCX, 0)
		out = emitCmpRegToReg(out, regRCX, regRAX)
		out, exitBranch = emitRel32Branch(out, 0x0F, 0x84)
	}
	for {
		token := nextToken()
		if token.Type == RBRACE {
			break
		}
		if token.Type == EOF {
			return nil, errors.New("unclosed '{' in repeat block")
		}
		if token.Type == LET {
			var local string
			out, local, err = emitBlockLocalDeclaration(out, nextToken, peekToken, state, repeatLocals, source)
			if err != nil {
				return nil, err
			}
			repeatLocals = append(repeatLocals, local)
			continue
		}
		if token.Type == LBRACE {
			out, err = emitUntilBody(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == IDENT && token.Literal(source) == "print" {
			out, err = emitPrintCall(out, nextToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == IDENT && token.Literal(source) == "file" && peekToken().Type == DOT {
			out, _, err = emitFileIOChain(out, nextToken, peekToken, state, source)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type == IDENT && token.Literal(source) == "assert" {
			out, err = emitAssertStatement(out, nextToken, peekToken, state, source, nil, token.Start)
			if err != nil {
				return nil, err
			}
			continue
		}
		if token.Type != IDENT {
			return nil, errors.New("repeat body supports print, file pipelines, and integer assignment")
		}
		name := token.Literal(source)
		offset, err := state.getStackOffset(name)
		if err != nil {
			return nil, err
		}
		operator := nextToken()
		valueToken := nextToken()
		targetType, err := state.getType(name)
		if err != nil {
			return nil, err
		}
		literal := valueToken.Type == INT
		var value uint64
		if literal {
			value, err = parseIntegerLiteral(valueToken.Literal(source))
			if err != nil || !integerFitsType(value, targetType) {
				return nil, errors.New("repeat assignment does not fit variable type")
			}
		} else if valueToken.Type == IDENT {
			sourceType, err := state.getType(valueToken.Literal(source))
			if err != nil {
				return nil, err
			}
			if sourceType.name != targetType.name {
				return nil, errors.New("implicit repeat assignment conversion is forbidden")
			}
		} else {
			return nil, errors.New("repeat assignment expects an integer or typed variable")
		}
		switch operator.Type {
		case ASSIGN:
			if literal {
				out = emitMovImm64ToReg(out, regRAX, value)
			} else {
				out, err = emitLoadValue(out, valueToken, regRAX, state, source)
				if err != nil {
					return nil, err
				}
			}
		case PLUS_ASSIGN, MINUS_ASSIGN:
			out = emitMovStackToReg(out, regRAX, offset)
			if literal && operator.Type == PLUS_ASSIGN {
				out = emitAddImm64ToReg(out, regRAX, value)
			} else if literal {
				out = emitSubImm64ToReg(out, regRAX, value)
			} else {
				out, err = emitLoadValue(out, valueToken, regRDX, state, source)
				if err != nil {
					return nil, err
				}
				if operator.Type == PLUS_ASSIGN {
					out = emitAddRegToReg(out, regRDX, regRAX)
				} else {
					out = emitSubRegToReg(out, regRDX, regRAX)
				}
			}
		default:
			return nil, errors.New("repeat assignment requires '=', '+=', or '-='")
		}
		out = emitStoreLocal(out, state, name, regRAX, offset)
	}
	cleanupBlockLocals(state, repeatLocals, repeatBodyStackOffset)
	if indexName != "" {
		out = emitMovStackToReg(out, regRAX, indexOffset)
		out = emitAddImm64ToReg(out, regRAX, 1)
		out = emitStoreLocal(out, state, indexName, regRAX, indexOffset)
	}
	var loopBranch int
	if counterRegister >= 0 {
		out = emitDecRegister(out, counterRegister)
		out, loopBranch = emitRel32Branch(out, 0x0F, 0x85)
		patchRel32(out, loopBranch, loopStart)
		patchRel32(out, exitBranch, len(out))
		out = emitPopReg(out, counterRegister)
	} else {
		out = emitMovStackToReg(out, regRCX, remainingOffset)
		out = append(out, 0x48, 0xFF, 0xC9)
		out = emitMovRegToStack(out, regRCX, remainingOffset)
		out = append(out, 0x48, 0x85, 0xC9)
		out, loopBranch = emitRel32Branch(out, 0x0F, 0x85)
		patchRel32(out, loopBranch, loopStart)
		patchRel32(out, exitBranch, len(out))
	}
	if indexName != "" {
		state.undeclareLocal(indexName)
	}
	state.stackOffset = repeatStackOffset
	return out, nil
}
