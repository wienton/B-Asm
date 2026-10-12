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

func reachableFunctions(declarations []FuncAST, functions map[string]FunctionProto, source string) map[string]bool {
	byName := make(map[string]FuncAST, len(declarations))
	for _, declaration := range declarations {
		byName[declaration.name] = declaration
	}
	reachable := make(map[string]bool, len(declarations))
	queue := []string{"main"}
	for len(queue) != 0 {
		name := queue[0]
		queue = queue[1:]
		if reachable[name] {
			continue
		}
		declaration, exists := byName[name]
		if !exists {
			continue
		}
		reachable[name] = true
		for index, token := range declaration.bodyTokens {
			if token.Type == AMP && index+1 < len(declaration.bodyTokens) {
				addressed := declaration.bodyTokens[index+1]
				addressedName := addressed.Literal(source)
				if addressed.Type == IDENT {
					if _, exists := functions[addressedName]; exists && !reachable[addressedName] {
						queue = append(queue, addressedName)
					}
				}
			}
			if token.Type != IDENT || index+1 >= len(declaration.bodyTokens) {
				continue
			}
			next := declaration.bodyTokens[index+1]
			candidate := token.Literal(source)
			if next.Type == LPAREN {
				if _, exists := functions[candidate]; exists && !reachable[candidate] {
					queue = append(queue, candidate)
				}
				continue
			}
			if next.Type == DOT && index+3 < len(declaration.bodyTokens) {
				method := declaration.bodyTokens[index+2]
				call := declaration.bodyTokens[index+3]
				if method.Type != IDENT || call.Type != LPAREN {
					continue
				}
				for functionName := range functions {
					methodName := method.Literal(source)
					if len(functionName) > len(methodName) && functionName[len(functionName)-len(methodName)-1:] == "."+methodName && !reachable[functionName] {
						queue = append(queue, functionName)
					}
				}
			}
		}
	}
	return reachable
}
