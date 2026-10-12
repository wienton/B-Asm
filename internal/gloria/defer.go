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

type deferredScope struct {
	blocks [][]Token
}

func appendDeferredBlocks(tokens []Token, scopes []deferredScope) []Token {
	for scopeIndex := len(scopes) - 1; scopeIndex >= 0; scopeIndex-- {
		for blockIndex := len(scopes[scopeIndex].blocks) - 1; blockIndex >= 0; blockIndex-- {
			for _, token := range scopes[scopeIndex].blocks[blockIndex] {
				token.Synthetic = true
				tokens = append(tokens, token)
			}
		}
	}
	return tokens
}

func expandDeferredBlocks(tokens []Token, source string) ([]Token, error) {
	var expanded []Token
	scopes := []deferredScope{{}}
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		if token.Type == DEFER {
			if index+1 >= len(tokens) {
				return nil, errors.New("defer requires a block or expression")
			}
			index++
			if tokens[index].Type == LBRACE {
				var body []Token
				blockDepth := 1
				for index++; index < len(tokens) && blockDepth > 0; index++ {
					current := tokens[index]
					switch current.Type {
					case LBRACE:
						blockDepth++
					case RBRACE:
						blockDepth--
					}
					if blockDepth > 0 {
						body = append(body, current)
					}
				}
				if blockDepth != 0 {
					return nil, errors.New("unclosed defer block")
				}
				scopes[len(scopes)-1].blocks = append(scopes[len(scopes)-1].blocks, body)
				index--
				continue
			}
			line := lineAt(source, tokens[index].Start)
			var expression []Token
			for index < len(tokens) && tokens[index].Type != RBRACE && lineAt(source, tokens[index].Start) == line {
				expression = append(expression, tokens[index])
				index++
			}
			if len(expression) == 0 {
				return nil, errors.New("defer requires a non-empty expression")
			}
			scopes[len(scopes)-1].blocks = append(scopes[len(scopes)-1].blocks, expression)
			index--
			continue
		}
		if token.Type == RETURN {
			expanded = appendDeferredBlocks(expanded, scopes)
		}
		if token.Type == LBRACE {
			scopes = append(scopes, deferredScope{})
		}
		if token.Type == RBRACE && len(scopes) > 1 {
			expanded = appendDeferredBlocks(expanded, scopes[len(scopes)-1:])
			scopes = scopes[:len(scopes)-1]
		}
		expanded = append(expanded, token)
	}
	expanded = appendDeferredBlocks(expanded, scopes[:1])
	return expanded, nil
}

func lineAt(source string, offset int) int {
	line := 1
	for index := 0; index < offset && index < len(source); index++ {
		if source[index] == '\n' {
			line++
		}
	}
	return line
}
