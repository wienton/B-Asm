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
	"strings"
)

type diagnosticErrors []error

func (diagnostics diagnosticErrors) Error() string {
	messages := make([]string, len(diagnostics))
	for index, diagnostic := range diagnostics {
		messages[index] = diagnostic.Error()
	}
	return strings.Join(messages, "\n")
}

func (diagnostics diagnosticErrors) Unwrap() []error {
	return []error(diagnostics)
}

func recoverFunctionBody(tokens []Token, source string, diagnostic *DiagnosticError) ([]Token, bool) {
	offset := 0
	line := 1
	for offset < len(source) && line < diagnostic.Line {
		if source[offset] == '\n' {
			line++
		}
		offset++
	}
	offset += diagnostic.Column - 1
	if offset > len(source) {
		offset = len(source)
	}
	errorIndex := -1
	for index, token := range tokens {
		if token.End > offset || token.Start >= offset {
			errorIndex = index
			break
		}
	}
	if errorIndex < 0 {
		return nil, false
	}
	start := 0
	for index := errorIndex - 1; index >= 0; index-- {
		switch tokens[index].Type {
		case SEMICOLON, LBRACE, RBRACE:
			start = index + 1
			index = -1
		}
	}
	braceDepth := 0
	parenDepth := 0
	bracketDepth := 0
	end := len(tokens)
	for index := errorIndex; index < len(tokens); index++ {
		switch tokens[index].Type {
		case LBRACE:
			braceDepth++
		case RBRACE:
			if braceDepth == 0 && parenDepth == 0 && bracketDepth == 0 || braceDepth == 1 && parenDepth == 0 && bracketDepth == 0 {
				end = index
				index = len(tokens)
				continue
			}
			braceDepth--
		case LPAREN:
			parenDepth++
		case RPAREN:
			if parenDepth > 0 {
				parenDepth--
			}
		case LBRACKET:
			bracketDepth++
		case RBRACKET:
			if bracketDepth > 0 {
				bracketDepth--
			}
		case SEMICOLON:
			if braceDepth == 0 && parenDepth == 0 && bracketDepth == 0 {
				end = index
				index = len(tokens)
			}
		}
	}
	if end == start {
		end++
	}
	recovered := make([]Token, 0, len(tokens)-(end-start))
	recovered = append(recovered, tokens[:start]...)
	recovered = append(recovered, tokens[end:]...)
	return recovered, true
}

type ModuleSymbols struct {
	Functions     map[string]int
	Types         map[string]int
	Constants     map[string]uint64
	ConstantTypes map[string]string
}

type CompilerOptions struct {
	EnableBoundsChecks bool
	DisablePeephole    bool
	DisableAssertions  bool
	Strict             bool
	Filename           string
	Warnings           *[]CompilerWarning
	ExternalSymbols    map[string]uintptr
}

type CompilerWarning struct {
	Filename string
	Line     int
	Column   int
	Message  string
}

func (warning CompilerWarning) Error() string {
	return "[Warning] " + warning.Filename + ":" + strconv.Itoa(warning.Line) + ":" + strconv.Itoa(warning.Column) + ": " + warning.Message
}

func collectLocalWarnings(tokens []Token, source, filename string, argumentTokens []Token) []CompilerWarning {
	type localBinding struct {
		name  string
		token Token
		used  bool
	}
	type localScope struct {
		bindings map[string]*localBinding
		locals   []*localBinding
	}
	scopes := []localScope{{bindings: make(map[string]*localBinding)}}
	declaredTokens := make(map[int]bool)
	var warnings []CompilerWarning
	addBindingToken := func(token Token, tokenIndex int) {
		if token.Type != IDENT {
			return
		}
		name := token.Literal(source)
		if tokenIndex >= 0 {
			declaredTokens[tokenIndex] = true
		}
		for scopeIndex := len(scopes) - 2; scopeIndex >= 0; scopeIndex-- {
			if _, exists := scopes[scopeIndex].bindings[name]; exists {
				diagnostic := makeDiagnostic(source, filename, "Warning", token.Start, "variable '"+name+"' shadows a parent-scope declaration").(*DiagnosticError)
				warnings = append(warnings, CompilerWarning{Filename: filename, Line: diagnostic.Line, Column: diagnostic.Column, Message: diagnostic.Message})
				break
			}
		}
		binding := &localBinding{name: name, token: token}
		scopes[len(scopes)-1].bindings[name] = binding
		scopes[len(scopes)-1].locals = append(scopes[len(scopes)-1].locals, binding)
	}
	addBinding := func(index int) {
		if index >= len(tokens) || tokens[index].Type != IDENT {
			return
		}
		addBindingToken(tokens[index], index)
	}
	for _, token := range argumentTokens {
		addBindingToken(token, -1)
	}
	closeScope := func(scope *localScope) {
		for _, binding := range scope.locals {
			if binding.used {
				continue
			}
			diagnostic := makeDiagnostic(source, filename, "Warning", binding.token.Start, "variable '"+binding.name+"' is declared but never read").(*DiagnosticError)
			warnings = append(warnings, CompilerWarning{Filename: filename, Line: diagnostic.Line, Column: diagnostic.Column, Message: diagnostic.Message})
		}
	}
	for index, token := range tokens {
		switch token.Type {
		case LBRACE:
			scopes = append(scopes, localScope{bindings: make(map[string]*localBinding)})
			continue
		case RBRACE:
			if len(scopes) > 1 {
				closeScope(&scopes[len(scopes)-1])
				scopes = scopes[:len(scopes)-1]
			}
			continue
		case LET:
			nameIndex := index + 1
			if nameIndex < len(tokens) && tokens[nameIndex].Type == MUT {
				nameIndex++
			}
			if nameIndex < len(tokens) && tokens[nameIndex].Type == ATREG {
				nameIndex++
			}
			if nameIndex < len(tokens) && tokens[nameIndex].Type == LPAREN {
				addBinding(nameIndex + 1)
				if nameIndex+3 < len(tokens) {
					addBinding(nameIndex + 3)
				}
			} else {
				addBinding(nameIndex)
			}
			continue
		}
		if token.Type != IDENT || declaredTokens[index] || index > 0 && tokens[index-1].Type == DOT {
			continue
		}
		if index+1 < len(tokens) && tokens[index+1].Type == ASSIGN {
			continue
		}
		name := token.Literal(source)
		for scopeIndex := len(scopes) - 1; scopeIndex >= 0; scopeIndex-- {
			if binding, exists := scopes[scopeIndex].bindings[name]; exists {
				binding.used = true
				break
			}
		}
	}
	for scopeIndex := len(scopes) - 1; scopeIndex >= 0; scopeIndex-- {
		closeScope(&scopes[scopeIndex])
	}
	return warnings
}

func Emit(src string) ([]byte, error) {
	return EmitWithOptions(src, CompilerOptions{})
}

func EmitWithOptions(src string, options CompilerOptions) ([]byte, error) {
	return emitWithExternalRelocations(src, options, nil)
}

func emitWithExternalRelocations(src string, options CompilerOptions, externalRelocations *[]ExternalRelocation) ([]byte, error) {
	if options.Filename == "" {
		options.Filename = "<input>"
	}
	if !options.Strict {
		return emit(src, nil, externalRelocations, options)
	}
	var strictWarnings []CompilerWarning
	callerWarnings := options.Warnings
	options.Warnings = &strictWarnings
	code, err := emit(src, nil, externalRelocations, options)
	if callerWarnings != nil {
		*callerWarnings = append(*callerWarnings, strictWarnings...)
	}
	if err != nil {
		return nil, err
	}
	if len(strictWarnings) != 0 {
		errorsFound := make(diagnosticErrors, len(strictWarnings))
		for index, warning := range strictWarnings {
			errorsFound[index] = errors.New(warning.Error())
		}
		return nil, errorsFound
	}
	return code, nil
}

func EmitWithWarnings(src string) ([]byte, []CompilerWarning, error) {
	var warnings []CompilerWarning
	code, err := EmitWithOptions(src, CompilerOptions{Warnings: &warnings})
	return code, warnings, err
}

func EmitModule(src string) ([]byte, ModuleSymbols, error) {
	symbols := ModuleSymbols{
		Functions:     make(map[string]int),
		Types:         make(map[string]int),
		Constants:     make(map[string]uint64),
		ConstantTypes: make(map[string]string),
	}
	code, err := emit(src, &symbols, nil, CompilerOptions{})
	if err != nil {
		return nil, ModuleSymbols{}, err
	}
	return code, symbols, nil
}
