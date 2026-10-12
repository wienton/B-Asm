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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type moduleLoader struct {
	visiting map[string]bool
	loaded   map[string]bool
}

type moduleImport struct {
	path  string
	alias string
}

func EmitFile(path string) ([]byte, error) {
	return EmitFileWithOptions(path, CompilerOptions{})
}

func EmitObjectFile(path string) ([]byte, error) {
	return EmitObjectFileWithOptions(path, CompilerOptions{})
}

func EmitObjectFileWithOptions(path string, options CompilerOptions) ([]byte, error) {
	entry, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if options.Filename == "" {
		options.Filename = entry
	}
	loader := moduleLoader{visiting: make(map[string]bool), loaded: make(map[string]bool)}
	source, err := loader.load(entry, entry)
	if err != nil {
		return nil, err
	}
	return EmitObjectWithOptions(source, options)
}

func EmitObjectWithOptions(source string, options CompilerOptions) ([]byte, error) {
	var relocations []ExternalRelocation
	code, err := emitWithExternalRelocations(source, options, &relocations)
	if err != nil {
		return nil, err
	}
	return BuildLinuxAMD64Object(code, relocations)
}

func EmitFileWithOptions(path string, options CompilerOptions) ([]byte, error) {
	entry, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if options.Filename == "" {
		options.Filename = entry
	}
	loader := moduleLoader{visiting: make(map[string]bool), loaded: make(map[string]bool)}
	source, err := loader.load(entry, entry)
	if err != nil {
		return nil, err
	}
	return EmitWithOptions(source, options)
}

func (loader *moduleLoader) load(path, entry string) (string, error) {
	path, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	if loader.visiting[path] {
		return "", fmt.Errorf("module import cycle at %s", path)
	}
	if loader.loaded[path] {
		return "", nil
	}
	sourceBytes, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read module %s: %w", path, err)
	}
	source := string(sourceBytes)
	imports, source, err := extractModuleImports(source)
	if err != nil {
		return "", fmt.Errorf("parse module %s: %w", path, err)
	}
	loader.visiting[path] = true
	var combined strings.Builder
	aliases := make(map[string]string)
	for _, imported := range imports {
		resolvedPath := imported.path
		if !filepath.IsAbs(resolvedPath) {
			resolvedPath = filepath.Join(filepath.Dir(path), resolvedPath)
		}
		importedSource, err := loader.load(resolvedPath, entry)
		if err != nil {
			delete(loader.visiting, path)
			return "", err
		}
		if imported.alias != "" {
			prefix := imported.alias + "__"
			aliases[imported.alias] = prefix
			importedSource = namespaceModuleSymbols(importedSource, prefix)
		}
		combined.WriteString(importedSource)
		combined.WriteByte('\n')
	}
	if path != entry {
		source = manglePrivateSymbols(source, path)
	}
	source = rewriteQualifiedFunctions(source, aliases)
	combined.WriteString(source)
	delete(loader.visiting, path)
	loader.loaded[path] = true
	return combined.String(), nil
}

func extractModuleImports(source string) ([]moduleImport, string, error) {
	lexer := NewLexer(source)
	depth := 0
	var imports []moduleImport
	masked := []byte(source)
	for {
		token := lexer.NextToken()
		if token.Type == EOF {
			break
		}
		if token.Type == MODULE {
			if depth != 0 {
				return nil, "", errors.New("module declarations are only allowed at file scope")
			}
			pathToken := lexer.NextToken()
			if pathToken.Type != STRING {
				return nil, "", errors.New("module declaration expects a quoted path")
			}
			imports = append(imports, moduleImport{path: pathToken.Literal(source)})
			start := token.Start
			end := pathToken.End + 1
			if end > len(masked) {
				return nil, "", errors.New("invalid module path span")
			}
			for index := start; index < end; index++ {
				if masked[index] != '\n' && masked[index] != '\r' {
					masked[index] = ' '
				}
			}
			continue
		}
		if token.Type == IDENT && token.Literal(source) == "import" {
			if depth != 0 {
				return nil, "", errors.New("import declarations are only allowed at file scope")
			}
			pathToken := lexer.NextToken()
			if pathToken.Type != STRING {
				return nil, "", errors.New("import declaration expects a quoted path")
			}
			lineEnd := token.Start
			for lineEnd < len(source) && source[lineEnd] != '\n' && source[lineEnd] != '\r' {
				lineEnd++
			}
			fields := strings.Fields(source[token.Start:lineEnd])
			if len(fields) != 2 && len(fields) != 4 || len(fields) == 4 && fields[2] != "as" {
				return nil, "", errors.New("import syntax is 'import \"path.glo\" [as alias]'")
			}
			alias := ""
			if len(fields) == 4 {
				alias = fields[3]
			} else {
				alias = strings.TrimSuffix(filepath.Base(pathToken.Literal(source)), filepath.Ext(pathToken.Literal(source)))
			}
			if !isModuleIdentifier(alias) {
				return nil, "", errors.New("invalid import namespace")
			}
			imports = append(imports, moduleImport{path: pathToken.Literal(source), alias: alias})
			for index := token.Start; index < lineEnd; index++ {
				if masked[index] != '\n' && masked[index] != '\r' {
					masked[index] = ' '
				}
			}
			continue
		}
		if token.Type == USE {
			if depth != 0 {
				return nil, "", errors.New("use declarations are only allowed at file scope")
			}
			lineEnd := token.Start
			for lineEnd < len(source) && source[lineEnd] != '\n' && source[lineEnd] != '\r' {
				lineEnd++
			}
			fields := strings.Fields(source[token.Start:lineEnd])
			if len(fields) != 2 && len(fields) != 4 {
				return nil, "", errors.New("use syntax is 'use dotted.path [as alias]'")
			}
			if fields[0] != "use" || (len(fields) == 4 && fields[2] != "as") {
				return nil, "", errors.New("invalid use declaration")
			}
			components := strings.Split(fields[1], ".")
			for _, component := range components {
				if component == "" || !isModuleIdentifier(component) {
					return nil, "", errors.New("invalid dotted module path")
				}
			}
			if len(fields) == 4 && !isModuleIdentifier(fields[3]) {
				return nil, "", errors.New("invalid module alias")
			}
			importPath := filepath.Join(components...)
			if filepath.Ext(importPath) == "" {
				importPath += ".glo"
			}
			imports = append(imports, moduleImport{path: importPath})
			for index := token.Start; index < lineEnd; index++ {
				if masked[index] != '\n' && masked[index] != '\r' {
					masked[index] = ' '
				}
			}
			continue
		}
		switch token.Type {
		case LBRACE:
			depth++
		case RBRACE:
			depth--
			if depth < 0 {
				return nil, "", errors.New("unmatched closing brace")
			}
		}
	}
	return imports, string(masked), nil
}

func namespaceModuleSymbols(source, prefix string) string {
	lexer := NewLexer(source)
	var tokens []Token
	for token := lexer.NextToken(); token.Type != EOF; token = lexer.NextToken() {
		tokens = append(tokens, token)
	}
	functions := make(map[string]string)
	types := make(map[string]string)
	constants := make(map[string]string)
	for index := 0; index+1 < len(tokens); index++ {
		if tokens[index].Type == FN && tokens[index+1].Type == IDENT {
			name := tokens[index+1].Literal(source)
			functions[name] = prefix + name
		}
		switch tokens[index].Type {
		case STRUCT, ENUM:
			if tokens[index+1].Type == IDENT {
				name := tokens[index+1].Literal(source)
				types[name] = prefix + name
			}
		case CONST:
			if tokens[index+1].Type == IDENT {
				name := tokens[index+1].Literal(source)
				constants[name] = prefix + name
			}
		}
	}
	var rewritten strings.Builder
	cursor := 0
	for index, token := range tokens {
		if token.Type != IDENT {
			continue
		}
		name := token.Literal(source)
		replacement := ""
		declaration := index > 0 && (tokens[index-1].Type == FN || tokens[index-1].Type == STRUCT || tokens[index-1].Type == ENUM || tokens[index-1].Type == CONST)
		if mapped, exists := functions[name]; exists && (declaration || index+1 < len(tokens) && tokens[index+1].Type == LPAREN) {
			replacement = mapped
		} else if mapped, exists := types[name]; exists && (declaration || isImportedTypeUse(tokens, index, source)) {
			replacement = mapped
		} else if mapped, exists := constants[name]; exists && (declaration || isImportedConstantUse(tokens, index)) {
			replacement = mapped
		}
		if replacement == "" {
			continue
		}
		rewritten.WriteString(source[cursor:token.Start])
		rewritten.WriteString(replacement)
		cursor = token.End
	}
	if cursor == 0 {
		return source
	}
	rewritten.WriteString(source[cursor:])
	return rewritten.String()
}

func isImportedTypeUse(tokens []Token, index int, source string) bool {
	previous := TokenType(0)
	if index > 0 {
		previous = tokens[index-1].Type
	}
	if previous == COLON || previous == LT || previous == ARROW || previous == COMMA {
		return true
	}
	return index > 1 && previous == LPAREN && tokens[index-2].Type == IDENT && (tokens[index-2].Literal(source) == "sizeof" || tokens[index-2].Literal(source) == "offsetof")
}

func isImportedConstantUse(tokens []Token, index int) bool {
	if index > 0 && tokens[index-1].Type == DOT {
		return false
	}
	return index == 0 || tokens[index-1].Type != LET
}

func rewriteQualifiedFunctions(source string, aliases map[string]string) string {
	if len(aliases) == 0 {
		return source
	}
	lexer := NewLexer(source)
	var tokens []Token
	for token := lexer.NextToken(); token.Type != EOF; token = lexer.NextToken() {
		tokens = append(tokens, token)
	}
	var rewritten strings.Builder
	cursor := 0
	for index := 0; index+3 < len(tokens); index++ {
		alias := tokens[index]
		prefix, exists := aliases[alias.Literal(source)]
		if alias.Type != IDENT || !exists || tokens[index+1].Type != COLON || tokens[index+2].Type != COLON || tokens[index+3].Type != IDENT {
			continue
		}
		name := tokens[index+3]
		rewritten.WriteString(source[cursor:alias.Start])
		rewritten.WriteString(prefix)
		rewritten.WriteString(name.Literal(source))
		cursor = name.End
		index += 3
	}
	if cursor == 0 {
		return source
	}
	rewritten.WriteString(source[cursor:])
	return rewritten.String()
}

func rewriteFunctionIdentifiers(source string, tokens []Token, symbols map[string]string) string {
	var rewritten strings.Builder
	cursor := 0
	for index, token := range tokens {
		if token.Type != IDENT {
			continue
		}
		replacement, exists := symbols[token.Literal(source)]
		if !exists {
			continue
		}
		declaration := index > 0 && tokens[index-1].Type == FN
		call := index+1 < len(tokens) && tokens[index+1].Type == LPAREN
		if !declaration && !call {
			continue
		}
		rewritten.WriteString(source[cursor:token.Start])
		rewritten.WriteString(replacement)
		cursor = token.End
	}
	if cursor == 0 {
		return source
	}
	rewritten.WriteString(source[cursor:])
	return rewritten.String()
}

func isModuleIdentifier(value string) bool {
	if value == "" || !isLetter(value[0]) {
		return false
	}
	for index := 1; index < len(value); index++ {
		if !isLetter(value[index]) && !isDigit(value[index]) {
			return false
		}
	}
	return true
}

func manglePrivateSymbols(source, modulePath string) string {
	lexer := NewLexer(source)
	var tokens []Token
	for token := lexer.NextToken(); token.Type != EOF; token = lexer.NextToken() {
		tokens = append(tokens, token)
	}
	moduleHash := sha256.Sum256([]byte(modulePath))
	prefix := "__fzpriv_" + hex.EncodeToString(moduleHash[:4]) + "_"
	symbols := make(map[string]string)
	for index := 0; index+1 < len(tokens); index++ {
		if tokens[index].Type != IDENT || tokens[index].Literal(source) != "private" || tokens[index+1].Type != LBRACE {
			continue
		}
		depth := 1
		for scan := index + 2; scan < len(tokens) && depth > 0; scan++ {
			token := tokens[scan]
			if depth == 1 {
				var nameToken Token
				switch token.Type {
				case FN, STRUCT, ENUM, CONST:
					if scan+1 < len(tokens) {
						nameToken = tokens[scan+1]
						if token.Type == FN && nameToken.Type == LPAREN && scan+4 < len(tokens) {
							nameToken = tokens[scan+4]
						}
					}
				}
				if nameToken.Type == IDENT {
					name := nameToken.Literal(source)
					symbols[name] = prefix + name
				}
			}
			switch token.Type {
			case LBRACE:
				depth++
			case RBRACE:
				depth--
			}
		}
	}
	if len(symbols) == 0 {
		return source
	}
	var rewritten strings.Builder
	cursor := 0
	for _, token := range tokens {
		if token.Type != IDENT {
			continue
		}
		replacement, ok := symbols[token.Literal(source)]
		if !ok {
			continue
		}
		rewritten.WriteString(source[cursor:token.Start])
		rewritten.WriteString(replacement)
		cursor = token.End
	}
	rewritten.WriteString(source[cursor:])
	return rewritten.String()
}
