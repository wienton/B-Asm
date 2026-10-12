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

func evaluateComptime(nextToken func() Token, source string) (uint64, error) {
	first := nextToken()
	if first.Type == IDENT && first.Literal(source) == "fnv1a" {
		if nextToken().Type != LPAREN {
			return 0, errors.New("comptime fnv1a expects a string argument")
		}
		value := nextToken()
		if value.Type != STRING || nextToken().Type != RPAREN {
			return 0, errors.New("comptime fnv1a expects one string literal")
		}
		hash := uint64(14695981039346656037)
		for _, character := range parseStringLiteral(value.Literal(source)) {
			hash ^= uint64(character)
			hash *= 1099511628211
		}
		return hash, nil
	}
	if first.Type == LBRACE {
		value := nextToken()
		if value.Type != INT {
			return 0, errors.New("comptime block requires an integer literal")
		}
		result, err := parseIntegerLiteral(value.Literal(source))
		if err != nil {
			return 0, errors.New("invalid comptime integer")
		}
		operator := nextToken()
		if operator.Type == RBRACE {
			return result, nil
		}
		right := nextToken()
		if right.Type != INT {
			return 0, errors.New("comptime binary expression requires integer literals")
		}
		operand, err := parseIntegerLiteral(right.Literal(source))
		if err != nil {
			return 0, errors.New("invalid comptime integer")
		}
		switch operator.Type {
		case PLUS:
			result += operand
		case MINUS:
			result -= operand
		case STAR:
			result *= operand
		case SLASH:
			if operand == 0 {
				return 0, errors.New("comptime division by zero")
			}
			result /= operand
		default:
			return 0, errors.New("unsupported comptime binary operator")
		}
		if nextToken().Type != RBRACE {
			return 0, errors.New("comptime block currently accepts one binary operation")
		}
		return result, nil
	}
	return 0, errors.New("comptime supports fnv1a(string) or an integer block")
}
