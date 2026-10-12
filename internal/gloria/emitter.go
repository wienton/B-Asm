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
	"math"
	"strconv"
	"strings"
)

type FunctionProto struct {
	Name            string
	Offset          int
	ExternalAddress uintptr
	External        bool
	Args            []string
	ArgTypes        []typeLayout
	ReturnTypes     []typeLayout
	Visibility      SymbolVisibility
	Inline          bool
	BodyTokens      []Token
}

type Relocation struct {
	CallInstructionOffset int
	TargetFuncName        string
	IsAddress             bool
}

type FuncAST struct {
	name         string
	args         []string
	argTokens    []Token
	argTypes     []typeLayout
	returnTypes  []typeLayout
	bodyTokens   []Token
	structs      map[string]typeLayout
	constants    map[string]constantValue
	visibility   SymbolVisibility
	inline       bool
	external     bool
	boundsChecks bool
	filename     string
}

type typeTokenReader struct {
	next    func() Token
	pending []Token
}

func (reader *typeTokenReader) nextToken() Token {
	if len(reader.pending) != 0 {
		token := reader.pending[0]
		reader.pending = reader.pending[1:]
		return token
	}
	token := reader.next()
	if token.Type == SHIFT_RIGHT {
		second := token
		second.Type = GT
		second.Start++
		first := token
		first.Type = GT
		first.End--
		reader.pending = append(reader.pending, second)
		return first
	}
	return token
}

func (reader *typeTokenReader) unread(token Token) {
	reader.pending = append([]Token{token}, reader.pending...)
}

func parseTypeName(nextToken func() Token, source string) (string, error) {
	return parseTypeNameReader(&typeTokenReader{next: nextToken}, source)
}

func parseTypeNameReader(reader *typeTokenReader, source string) (string, error) {
	token := reader.nextToken()
	if token.Type != IDENT && token.Type != VECTOR && token.Type != HASHMAP && token.Type != ARENA {
		return "", errors.New("expected type name")
	}
	name := token.Literal(source)
	if name == "Map" {
		if reader.nextToken().Type != LT {
			return "", errors.New("Map requires key and value types")
		}
		keyType, err := parseTypeNameReader(reader, source)
		if err != nil {
			return "", err
		}
		if reader.nextToken().Type != COMMA {
			return "", errors.New("Map requires a comma between key and value types")
		}
		valueType, err := parseTypeNameReader(reader, source)
		if err != nil {
			return "", err
		}
		if reader.nextToken().Type != GT {
			return "", errors.New("expected '>' after Map types")
		}
		return "Map<" + keyType + "," + valueType + ">", nil
	}
	if token.Type == VECTOR {
		if reader.nextToken().Type != LT {
			return "", errors.New("Vector requires an element type")
		}
		elementType, err := parseTypeNameReader(reader, source)
		if err != nil || elementType != "u8" {
			return "", errors.New("only Vector<u8> is supported")
		}
		if reader.nextToken().Type != GT {
			return "", errors.New("expected '>' after Vector element type")
		}
		return "Vector<u8>", nil
	}
	if name == "fixed_ptr" {
		if reader.nextToken().Type != LT {
			return "", errors.New("expected '<' after fixed_ptr")
		}
		address := reader.nextToken()
		if address.Type != INT {
			return "", errors.New("fixed_ptr requires an integer address")
		}
		if reader.nextToken().Type != GT {
			return "", errors.New("expected '>' after fixed_ptr address")
		}
		return "fixed_ptr<" + address.Literal(source) + ">", nil
	}
	if name == "fn_ptr" {
		if reader.nextToken().Type != LT {
			return "", errors.New("expected '<' after fn_ptr")
		}
		var arguments []string
		for {
			first := reader.nextToken()
			if first.Type == ARROW {
				break
			}
			reader.unread(first)
			argument, err := parseTypeNameReader(reader, source)
			if err != nil {
				return "", err
			}
			arguments = append(arguments, argument)
			delimiter := reader.nextToken()
			if delimiter.Type == ARROW {
				break
			}
			if delimiter.Type != COMMA {
				return "", errors.New("expected ',' or '->' in fn_ptr signature")
			}
		}
		result, err := parseTypeNameReader(reader, source)
		if err != nil {
			return "", err
		}
		if reader.nextToken().Type != GT {
			return "", errors.New("expected '>' after fn_ptr signature")
		}
		return "fn_ptr<" + strings.Join(arguments, ",") + "->" + result + ">", nil
	}
	if name != "ptr" {
		return name, nil
	}
	if reader.nextToken().Type != LT {
		return "", errors.New("expected '<' after ptr")
	}
	elementType, err := parseTypeNameReader(reader, source)
	if err != nil {
		return "", err
	}
	if reader.nextToken().Type != GT {
		return "", errors.New("expected '>' after pointer type")
	}
	return "ptr<" + elementType + ">", nil
}

func parseStructDeclaration(lexer *Lexer, source string, structs map[string]typeLayout, packed ...bool) (typeLayout, error) {
	nameToken := lexer.NextToken()
	if nameToken.Type != IDENT && nameToken.Type != VECTOR && nameToken.Type != HASHMAP && nameToken.Type != ARENA {
		return typeLayout{}, errors.New("expected struct name")
	}
	name := nameToken.Literal(source)
	if _, exists := structs[name]; exists {
		return typeLayout{}, errors.New("duplicate struct: " + name)
	}
	if lexer.NextToken().Type != LBRACE {
		return typeLayout{}, errors.New("expected '{' after struct name")
	}
	var fields []structField
	for {
		fieldName := lexer.NextToken()
		if fieldName.Type == RBRACE {
			break
		}
		if fieldName.Type != IDENT {
			return typeLayout{}, errors.New("expected struct field name")
		}
		if lexer.NextToken().Type != COLON {
			return typeLayout{}, errors.New("expected ':' after struct field name")
		}
		fieldType, err := parseTypeName(lexer.NextToken, source)
		if err != nil {
			return typeLayout{}, err
		}
		fields = append(fields, structField{name: fieldName.Literal(source), typeOf: fieldType})
		next := lexer.NextToken()
		if next.Type == RBRACE {
			break
		}
		if next.Type != COMMA {
			return typeLayout{}, errors.New("expected ',' or '}' after struct field")
		}
	}
	return defineStructLayout(name, fields, structs, packed...)
}

func emit(src string, symbols *ModuleSymbols, externalRelocations *[]ExternalRelocation, options ...CompilerOptions) (output []byte, resultErr error) {
	compilerOptions := CompilerOptions{}
	if len(options) != 0 {
		compilerOptions = options[0]
	}
	if compilerOptions.Filename == "" {
		compilerOptions.Filename = "<input>"
	}
	if err := validateLexical(src, compilerOptions.Filename); err != nil {
		return nil, err
	}
	l := NewLexerWithFilename(src, compilerOptions.Filename)
	defer func() {
		if resultErr == nil {
			return
		}
		if _, alreadyLocated := resultErr.(*DiagnosticError); alreadyLocated {
			return
		}
		if _, multipleDiagnostics := resultErr.(diagnosticErrors); multipleDiagnostics {
			return
		}
		resultErr = makeDiagnostic(src, compilerOptions.Filename, diagnosticCategory(resultErr), l.lastTokenStart, resultErr.Error())
	}()

	funcTable := make(map[string]FunctionProto)
	structs := make(map[string]typeLayout)
	globalConstants := make(map[string]constantValue)
	var funcDecls []FuncAST
	visibility := VisibilityPublic
	scopeOpen := false

	for {
		tok := l.NextToken()
		if tok.Type == EOF {
			if scopeOpen {
				return nil, errors.New("unclosed visibility block")
			}
			break
		}
		if tok.Type == MODULE || tok.Type == USE {
			return nil, errors.New("module imports require EmitFile")
		}
		if tok.Type == IDENT && (tok.Literal(src) == "public" || tok.Literal(src) == "private") {
			if scopeOpen {
				return nil, errors.New("visibility blocks cannot be nested")
			}
			if l.NextToken().Type != LBRACE {
				return nil, errors.New("expected '{' after visibility specifier")
			}
			scopeOpen = true
			visibility = VisibilityPublic
			if tok.Literal(src) == "private" {
				visibility = VisibilityPrivate
			}
			continue
		}
		if tok.Type == RBRACE && scopeOpen {
			scopeOpen = false
			visibility = VisibilityPublic
			continue
		}
		external := false
		if tok.Type == IDENT && tok.Literal(src) == "extern" {
			external = true
			tok = l.NextToken()
			if tok.Type != FN {
				return nil, errors.New("expected 'fn' after extern")
			}
		}
		inline := false
		if tok.Type == IDENT && tok.Literal(src) == "inline" {
			if l.NextToken().Type != FN {
				return nil, errors.New("expected 'fn' after inline")
			}
			inline = true
			tok.Type = FN
		}
		packedStruct := false
		if tok.Type == ATREG && tok.Literal(src) == "@packed" {
			if l.NextToken().Type != STRUCT {
				return nil, errors.New("@packed must precede a struct declaration")
			}
			packedStruct = true
			tok.Type = STRUCT
		}
		if tok.Type == STRUCT {
			layout, err := parseStructDeclaration(l, src, structs, packedStruct)
			if err != nil {
				return nil, err
			}
			layout.visibility = visibility
			structs[layout.name] = layout
			if symbols != nil && visibility == VisibilityPublic {
				symbols.Types[layout.name] = layout.size
			}
			continue
		}
		if tok.Type == ENUM {
			layout, variants, err := parseEnumDeclaration(l, src, structs)
			if err != nil {
				return nil, err
			}
			layout.visibility = visibility
			structs[layout.name] = layout
			for name, value := range variants {
				if _, exists := globalConstants[name]; exists {
					return nil, errors.New("enum constant redeclared: " + name)
				}
				globalConstants[name] = value
				if symbols != nil && visibility == VisibilityPublic {
					symbols.Constants[name] = value.value
					symbols.ConstantTypes[name] = value.typeOf.name
				}
			}
			if symbols != nil && visibility == VisibilityPublic {
				symbols.Types[layout.name] = layout.size
			}
			continue
		}
		if tok.Type == CONST {
			nameToken := l.NextToken()
			if nameToken.Type != IDENT {
				return nil, errors.New("expected global constant name")
			}
			name := nameToken.Literal(src)
			constantType := typeLayout{name: "u64", size: 8}
			next := l.NextToken()
			if next.Type == COLON {
				typeName, err := parseTypeName(l.NextToken, src)
				if err != nil {
					return nil, err
				}
				var ok bool
				constantType, ok = resolveTypeLayout(typeName, structs)
				if !ok || constantType.fields != nil {
					return nil, errors.New("global constant requires a scalar type")
				}
				next = l.NextToken()
			}
			if next.Type != ASSIGN {
				return nil, errors.New("expected '=' after global constant name")
			}
			valueToken := l.NextToken()
			if valueToken.Type != INT {
				return nil, errors.New("global constants must be integer literals")
			}
			value, err := parseIntegerLiteral(valueToken.Literal(src))
			if err != nil || !integerFitsType(value, constantType) {
				return nil, errors.New("global constant literal does not fit type " + constantType.name)
			}
			if _, exists := globalConstants[name]; exists {
				return nil, errors.New("global constant redeclared: " + name)
			}
			globalConstants[name] = constantValue{value: value, typeOf: constantType}
			if symbols != nil && visibility == VisibilityPublic {
				symbols.Constants[name] = value
				symbols.ConstantTypes[name] = constantType.name
			}
			continue
		}

		if tok.Type == FN {
			nameTok := l.NextToken()
			var name string
			if nameTok.Type == LPAREN {
				ownerTok := l.NextToken()
				if ownerTok.Type != IDENT && ownerTok.Type != VECTOR && ownerTok.Type != HASHMAP && ownerTok.Type != ARENA {
					return nil, errors.New("expected associated type in function declaration")
				}
				if l.NextToken().Type != RPAREN {
					return nil, errors.New("expected associated type in function declaration")
				}
				methodTok := l.NextToken()
				if methodTok.Type != IDENT {
					return nil, errors.New("expected associated function name")
				}
				name = ownerTok.Literal(src) + "." + methodTok.Literal(src)
			} else if nameTok.Type == IDENT {
				name = nameTok.Literal(src)
			} else {
				return nil, errors.New("expected function name")
			}
			if name == "main" && inline {
				return nil, errors.New("main cannot be declared inline")
			}

			if l.NextToken().Type != LPAREN {
				return nil, errors.New("expected (")
			}

			var args []string
			var argTokens []Token
			var argTypes []typeLayout
			for {
				t := l.NextToken()
				if t.Type == RPAREN {
					break
				}
				if t.Type != IDENT {
					return nil, errors.New("expected argument name or ')'")
				}
				args = append(args, t.Literal(src))
				argTokens = append(argTokens, t)
				argType := typeLayout{name: "u64", size: 8}
				next := l.NextToken()
				if next.Type == COLON {
					typeName, err := parseTypeName(l.NextToken, src)
					if err != nil {
						return nil, err
					}
					var ok bool
					argType, ok = resolveTypeLayout(typeName, structs)
					if !ok {
						return nil, errors.New("unknown argument type: " + typeName)
					}
					next = l.NextToken()
				}
				argTypes = append(argTypes, argType)
				if next.Type == RPAREN {
					break
				}
				if next.Type != COMMA {
					return nil, errors.New("expected ',' or ')' after function argument")
				}
			}
			argumentRegisters := 0
			for _, argumentType := range argTypes {
				argumentRegisters++
				if argumentType.isString {
					argumentRegisters++
				}
			}
			if argumentRegisters > len(abiArgRegs) {
				return nil, errors.New("Gloria function arguments exceed the System V register limit")
			}

			var returnTypes []typeLayout
			headerEnd := l.NextToken()
			if headerEnd.Type == ARROW {
				firstReturn := l.NextToken()
				if firstReturn.Type == LPAREN {
					for {
						typeName, err := parseTypeName(l.NextToken, src)
						if err != nil {
							return nil, err
						}
						returnType, ok := resolveTypeLayout(typeName, structs)
						if !ok {
							return nil, errors.New("unknown function return type: " + typeName)
						}
						returnTypes = append(returnTypes, returnType)
						delimiter := l.NextToken()
						if delimiter.Type == RPAREN {
							break
						}
						if delimiter.Type != COMMA {
							return nil, errors.New("expected ',' or ')' in function return type")
						}
					}
				} else {
					reader := &typeTokenReader{next: l.NextToken, pending: []Token{firstReturn}}
					typeName, err := parseTypeNameReader(reader, src)
					if err != nil {
						return nil, err
					}
					returnType, ok := resolveTypeLayout(typeName, structs)
					if !ok {
						return nil, errors.New("unknown function return type: " + typeName)
					}
					returnTypes = append(returnTypes, returnType)
				}
				headerEnd = l.NextToken()
			}
			if external {
				if headerEnd.Type != SEMICOLON {
					return nil, errors.New("extern function declarations must end with ';'")
				}
				funcDecls = append(funcDecls, FuncAST{
					name:        name,
					args:        args,
					argTokens:   argTokens,
					argTypes:    argTypes,
					returnTypes: returnTypes,
					visibility:  visibility,
					external:    true,
					filename:    compilerOptions.Filename,
				})
				continue
			}
			if headerEnd.Type != LBRACE {
				return nil, errors.New("expected '{' after function signature")
			}

			var body []Token
			braceCount := 1
			for {
				t := l.NextToken()
				if t.Type == EOF {
					return nil, errors.New("unexpected EOF inside function body")
				}
				if t.Type == LBRACE {
					braceCount++
				}
				if t.Type == RBRACE {
					braceCount--
					if braceCount == 0 {
						break
					}
				}
				body = append(body, t)
			}

			funcDecls = append(funcDecls, FuncAST{
				name:        name,
				args:        args,
				argTokens:   argTokens,
				argTypes:    argTypes,
				returnTypes: returnTypes,
				bodyTokens:  body,
				visibility:  visibility,
				inline:      inline,
				filename:    compilerOptions.Filename,
			})
			continue
		}
		literal := tok.Literal(src)
		if literal == "" {
			literal = tok.Type.String()
		}
		return nil, makeDiagnostic(src, compilerOptions.Filename, "Syntax", tok.Start, "unexpected token '"+literal+"'; expected a declaration")
	}
	for i := range funcDecls {
		funcDecls[i].structs = structs
		funcDecls[i].constants = make(map[string]constantValue, len(globalConstants))
		for name, value := range globalConstants {
			funcDecls[i].constants[name] = value
		}
		if _, exists := funcTable[funcDecls[i].name]; exists {
			return nil, errors.New("duplicate function: " + funcDecls[i].name)
		}
		addressTaken := functionAddressTaken(funcDecls, funcDecls[i].name, src)
		if funcDecls[i].inline && addressTaken {
			return nil, errors.New("inline function address cannot be taken: " + funcDecls[i].name)
		}
		funcTable[funcDecls[i].name] = FunctionProto{
			Name:            funcDecls[i].name,
			ExternalAddress: compilerOptions.ExternalSymbols[funcDecls[i].name],
			External:        funcDecls[i].external,
			Args:            funcDecls[i].args,
			ArgTypes:        funcDecls[i].argTypes,
			ReturnTypes:     funcDecls[i].returnTypes,
			Visibility:      funcDecls[i].visibility,
			Inline:          !funcDecls[i].external && !isCollectionIntrinsic(funcDecls[i].name) && (funcDecls[i].inline || (funcDecls[i].name != "main" && len(funcDecls[i].returnTypes) == 0 && !addressTaken && isInlineExpression(funcDecls[i].bodyTokens))),
			BodyTokens:      funcDecls[i].bodyTokens,
		}
		if funcDecls[i].external && funcTable[funcDecls[i].name].ExternalAddress == 0 && externalRelocations == nil {
			return nil, errors.New("external function address not supplied: " + funcDecls[i].name)
		}
	}
	if symbols == nil {
		reachable := reachableFunctions(funcDecls, funcTable, src)
		live := funcDecls[:0]
		for _, declaration := range funcDecls {
			if reachable[declaration.name] || declaration.inline {
				live = append(live, declaration)
			}
		}
		funcDecls = live
	}

	out := make([]byte, 0, 512)

	out = append(out, 0xE9, 0x00, 0x00, 0x00, 0x00)

	var relocations []Relocation
	var compileErrors diagnosticErrors
	stringPool := newStaticStringPool()

	for _, decl := range funcDecls {
		if decl.external {
			continue
		}
		if funcTable[decl.name].Inline && symbols == nil {
			continue
		}
		proto := FunctionProto{
			Name:        decl.name,
			Offset:      len(out),
			Args:        decl.args,
			ArgTypes:    decl.argTypes,
			ReturnTypes: decl.returnTypes,
			Visibility:  decl.visibility,
			Inline:      funcTable[decl.name].Inline,
			BodyTokens:  decl.bodyTokens,
		}
		funcTable[decl.name] = proto
		if symbols != nil && decl.visibility == VisibilityPublic {
			symbols.Functions[decl.name] = proto.Offset
		}

		funcBytes, funcRelocs, err := CompileFunc(decl, src, funcTable, stringPool, compilerOptions)
		if err != nil {
			compileErrors = append(compileErrors, err)
			continue
		}

		for _, r := range funcRelocs {
			r.CallInstructionOffset += proto.Offset
			relocations = append(relocations, r)
		}

		out = append(out, funcBytes...)
	}
	if len(compileErrors) != 0 {
		return nil, compileErrors
	}
	out = stringPool.appendData(out)

	mainFunc, ok := funcTable["main"]
	if !ok {
		return nil, errors.New("gloria: main function not found")
	}
	jmpTarget := int32(mainFunc.Offset - 5)
	out[1] = byte(jmpTarget & 0xFF)
	out[2] = byte((jmpTarget >> 8) & 0xFF)
	out[3] = byte((jmpTarget >> 16) & 0xFF)
	out[4] = byte((jmpTarget >> 24) & 0xFF)

	for _, reloc := range relocations {
		target, ok := funcTable[reloc.TargetFuncName]
		if !ok {
			return nil, errors.New("gloria: undefined function call: " + reloc.TargetFuncName)
		}
		if target.External {
			if externalRelocations == nil {
				return nil, errors.New("external function address not supplied: " + reloc.TargetFuncName)
			}
			*externalRelocations = append(*externalRelocations, ExternalRelocation{
				CallInstructionOffset: reloc.CallInstructionOffset,
				Symbol:                reloc.TargetFuncName,
				IsAddress:             reloc.IsAddress,
			})
			continue
		}

		if reloc.IsAddress {
			addressDisplacement := int32(target.Offset - (reloc.CallInstructionOffset + 7))
			out[reloc.CallInstructionOffset+3] = byte(addressDisplacement)
			out[reloc.CallInstructionOffset+4] = byte(addressDisplacement >> 8)
			out[reloc.CallInstructionOffset+5] = byte(addressDisplacement >> 16)
			out[reloc.CallInstructionOffset+6] = byte(addressDisplacement >> 24)
		} else {
			callTarget := int32(target.Offset - (reloc.CallInstructionOffset + 5))
			out[reloc.CallInstructionOffset+1] = byte(callTarget & 0xFF)
			out[reloc.CallInstructionOffset+2] = byte((callTarget >> 8) & 0xFF)
			out[reloc.CallInstructionOffset+3] = byte((callTarget >> 16) & 0xFF)
			out[reloc.CallInstructionOffset+4] = byte((callTarget >> 24) & 0xFF)
		}
	}

	return out, nil
}

func parseBuiltinArgs(nextToken func() Token, src string) ([]string, error) {
	var args []string
	for {
		argTok := nextToken()
		if argTok.Type == RPAREN || argTok.Type == EOF {
			break
		}
		if argTok.Type == COMMA {
			continue
		}
		if argTok.Type != IDENT && argTok.Type != INT && argTok.Type != VECTOR && argTok.Type != HASHMAP {
			return nil, errors.New("expected identifier or integer inside call")
		}
		args = append(args, argTok.Literal(src))
		next := nextToken()
		if next.Type == RPAREN {
			break
		}
		if next.Type == COMMA {
			continue
		}
		return nil, errors.New("expected ',' or ')' after argument")
	}
	return args, nil
}

func parseIntegerLiteral(value string) (uint64, error) {
	if len(value) > 2 && value[0] == '0' && (value[1] == 'x' || value[1] == 'X') {
		return strconv.ParseUint(value[2:], 16, 64)
	}
	return strconv.ParseUint(value, 10, 64)
}

func integerFitsType(value uint64, valueType typeLayout) bool {
	if valueType.isFixedPointer {
		return value == valueType.fixedAddress
	}
	if valueType.enumBase != "" {
		valueType.name = valueType.enumBase
	}
	switch valueType.name {
	case "u8":
		return value <= 0xff
	case "u16":
		return value <= 0xffff
	case "u32":
		return value <= 0xffffffff
	case "f32":
		return value <= 0xffffffff
	case "bool":
		return value <= 1
	case "u64":
		return true
	default:
		return valueType.pointerTo != "" && value != 0
	}
}

func emitInlineOpcodes(nextToken func() Token, source string) ([]byte, error) {
	opening := nextToken().Type
	closing := TokenType(EOF)
	switch opening {
	case LPAREN:
		closing = RPAREN
	case LBRACE:
		closing = RBRACE
	default:
		return nil, errors.New("expected '(' or '{' after asm/raw")
	}
	var opcodes []byte
	for {
		token := nextToken()
		if token.Type == closing {
			break
		}
		if token.Type != INT {
			return nil, errors.New("asm expects byte integer literals")
		}
		value, err := parseIntegerLiteral(token.Literal(source))
		if err != nil || value > 0xff {
			return nil, errors.New("asm opcode must be in range 0..255")
		}
		opcodes = append(opcodes, byte(value))
		next := nextToken()
		if next.Type == closing {
			break
		}
		if next.Type != COMMA {
			return nil, errors.New("expected ',' or closing delimiter after asm/raw opcode")
		}
	}
	if len(opcodes) == 0 {
		return nil, errors.New("asm requires at least one opcode")
	}
	return opcodes, nil
}

func emitPokeCall(out []byte, nextToken func() Token, source string, state *compilerState) ([]byte, error) {
	if nextToken().Type != LPAREN {
		return nil, errors.New("expected '(' after poke")
	}
	args, err := parseBuiltinArgs(nextToken, source)
	if err != nil {
		return nil, err
	}
	if len(args) != 2 {
		return nil, errors.New("poke expects exactly 2 arguments: poke(address, value)")
	}
	addressType, err := state.getType(args[0])
	if err != nil {
		return nil, errors.New("poke address must be a declared ptr<T>")
	}
	if addressType.pointerTo == "" {
		return nil, errors.New("poke address must have ptr<T> type")
	}
	elementType, ok := resolveTypeLayout(addressType.pointerTo, state.structs)
	if !ok || elementType.fields != nil {
		return nil, errors.New("poke requires a pointer to a scalar type")
	}
	if value, parseErr := parseIntegerLiteral(args[1]); parseErr == nil {
		if !integerFitsType(value, elementType) {
			return nil, errors.New("poke value does not fit pointer element type")
		}
	} else if constant, exists := state.getConstant(args[1]); exists {
		if constant.typeOf.name != elementType.name || !integerFitsType(constant.value, elementType) {
			return nil, errors.New("poke constant type does not match pointer element type")
		}
	} else {
		argumentType, err := state.getType(args[1])
		if err != nil {
			return nil, err
		}
		if argumentType.name != elementType.name && !(argumentType.isFunctionPointer && elementType.name == "u64") {
			return nil, errors.New("poke value type does not match pointer element type")
		}
	}
	for index, arg := range args {
		if value, parseErr := parseIntegerLiteral(arg); parseErr == nil {
			out = emitMovImm64ToReg(out, abiArgRegs[index], value)
			continue
		}
		if constant, exists := state.getConstant(arg); exists {
			out = emitMovImm64ToReg(out, abiArgRegs[index], constant.value)
			continue
		}
		offset, err := state.getStackOffset(arg)
		if err != nil {
			return nil, err
		}
		out = emitMovStackToReg(out, abiArgRegs[index], offset)
	}
	if state.activeRegion != "" {
		out, err = emitRegionBoundsCheck(out, state, elementType.size)
		if err != nil {
			return nil, err
		}
		if value, parseErr := parseIntegerLiteral(args[1]); parseErr == nil {
			out = emitMovImm64ToReg(out, regRSI, value)
		} else if constant, exists := state.getConstant(args[1]); exists {
			out = emitMovImm64ToReg(out, regRSI, constant.value)
		} else {
			offset, offsetErr := state.getStackOffset(args[1])
			if offsetErr != nil {
				return nil, offsetErr
			}
			out = emitMovStackToReg(out, regRSI, offset)
		}
	}
	switch {
	case elementType.name == "u8" || elementType.name == "bool":
		out = append(out, 0x40, 0x88, 0x37)
	case elementType.name == "u16":
		out = append(out, 0x66, 0x89, 0x37)
	case elementType.name == "u32" || elementType.name == "f32":
		out = append(out, 0x89, 0x37)
	case elementType.name == "u64" || elementType.pointerTo != "":
		out = append(out, 0x48, 0x89, 0x37)
	default:
		return nil, errors.New("unsupported poke element type: " + elementType.name)
	}
	return out, nil
}

func emitPointerLoad(out []byte, pointerName string, state *compilerState) ([]byte, typeLayout, error) {
	if pointerName == "null" {
		return nil, typeLayout{}, errors.New("cannot dereference a null pointer")
	}
	pointerType, err := state.getType(pointerName)
	if err != nil {
		return nil, typeLayout{}, err
	}
	if pointerType.pointerTo == "" && !pointerType.isString {
		return nil, typeLayout{}, errors.New("dereference requires a ptr<T> value")
	}
	elementName := pointerType.pointerTo
	if pointerType.isString {
		elementName = "u8"
	}
	elementType, ok := resolveTypeLayout(elementName, state.structs)
	if !ok || elementType.fields != nil {
		return nil, typeLayout{}, errors.New("dereference requires a pointer to a scalar type")
	}
	offset, err := state.getStackOffset(pointerName)
	if err != nil {
		return nil, typeLayout{}, err
	}
	out = emitMovStackToReg(out, abiArgRegs[0], offset)
	if state.activeRegion != "" {
		out, err = emitRegionBoundsCheck(out, state, elementType.size)
		if err != nil {
			return nil, typeLayout{}, err
		}
	}
	switch {
	case elementType.name == "u8" || elementType.name == "bool":
		out = append(out, 0x0F, 0xB6, 0x07)
	case elementType.name == "u16":
		out = append(out, 0x0F, 0xB7, 0x07)
	case elementType.name == "u32" || elementType.name == "f32":
		out = append(out, 0x8B, 0x07)
	case elementType.name == "u64" || elementType.pointerTo != "":
		out = append(out, 0x48, 0x8B, 0x07)
	default:
		return nil, typeLayout{}, errors.New("unsupported dereference type: " + elementType.name)
	}
	return out, elementType, nil
}

func emitRegionBoundsCheck(out []byte, state *compilerState, width int) ([]byte, error) {
	if state.activeRegion == "" {
		return out, nil
	}
	out = emitMovImm64ToReg(out, regR9, uint64(width))
	return emitRegionRuntimeBoundsCheck(out, state)
}

func emitRegionRuntimeBoundsCheck(out []byte, state *compilerState) ([]byte, error) {
	if state.activeRegion == "" {
		return out, nil
	}
	arenaOffset, err := state.getStackOffset(state.activeRegion)
	if err != nil {
		return nil, err
	}
	arenaType, err := state.getType(state.activeRegion)
	if err != nil || arenaType.pointerTo != "Arena" {
		return nil, errors.New("region handle must have type ptr<Arena>")
	}
	arenaLayout, exists := state.structs["Arena"]
	if !exists {
		return nil, errors.New("Arena type must be imported before using a memory region")
	}
	baseField, hasBase := findStructField(arenaLayout, "base_ptr")
	capacityField, hasCapacity := findStructField(arenaLayout, "capacity")
	if !hasBase || !hasCapacity {
		return nil, errors.New("Arena layout requires base_ptr and capacity fields")
	}
	out = emitMovStackToReg(out, regRCX, arenaOffset)
	out = emitTestRegister(out, regRCX)
	var nullArena int
	out, nullArena = emitRel32Branch(out, 0x0F, 0x84)
	out = emitCollectionLoad(out, regRSI, regRCX, int32(baseField.offset))
	out = emitCollectionLoad(out, regRDX, regRCX, int32(capacityField.offset))
	out = emitMovRegToReg(out, regRSI, regRAX)
	out = emitAddRegToReg(out, regRDX, regRAX)
	var regionEndOverflow int
	out, regionEndOverflow = emitRel32Branch(out, 0x0F, 0x82)
	out = emitCmpRegToReg(out, regRSI, regRDI)
	var belowBase int
	out, belowBase = emitRel32Branch(out, 0x0F, 0x82)
	out = emitMovRegToReg(out, regRDI, regR11)
	out = emitAddRegToReg(out, regR9, regR11)
	var overflow int
	out, overflow = emitRel32Branch(out, 0x0F, 0x82)
	out = emitCmpRegToReg(out, regRAX, regR11)
	var aboveLimit int
	out, aboveLimit = emitRel32Branch(out, 0x0F, 0x87)
	var done int
	out, done = emitRel32Branch(out, 0xE9)
	violation := len(out)
	out = emitMovImm64ToReg(out, regRDI, 101)
	out = emitMovImm64ToReg(out, regRAX, 231)
	out = append(out, 0x0F, 0x05, 0x0F, 0x0B)
	end := len(out)
	patchRel32(out, belowBase, violation)
	patchRel32(out, overflow, violation)
	patchRel32(out, aboveLimit, violation)
	patchRel32(out, nullArena, violation)
	patchRel32(out, regionEndOverflow, violation)
	patchRel32(out, done, end)
	return out, nil
}

func emitLoadValue(out []byte, tok Token, reg int, state *compilerState, src string) ([]byte, error) {
	switch tok.Type {
	case INT:
		v, err := parseIntegerLiteral(tok.Literal(src))
		if err != nil {
			return nil, errors.New("invalid integer literal")
		}
		return emitMovImm64ToReg(out, reg, v), nil
	case IDENT:
		if tok.Literal(src) == "peek" {
			return nil, errors.New("peek must be handled as a builtin call")
		}
		if pinnedReg, pinned := state.pinnedVariables[tok.Literal(src)]; pinned {
			return emitMovRegToReg(out, pinnedReg, reg), nil
		}
		if value, exists := state.getConstant(tok.Literal(src)); exists {
			return emitMovImm64ToReg(out, reg, value.value), nil
		}
		offset, err := state.getStackOffset(tok.Literal(src))
		if err != nil {
			return nil, err
		}
		return emitLoadLocal(out, state, tok.Literal(src), reg, offset), nil
	default:
		return nil, errors.New("expected integer or variable")
	}
}

func emitBinaryOp(out []byte, op TokenType, rhs Token, lhsType typeLayout, state *compilerState, src string) ([]byte, error) {
	if rhs.Type != INT && rhs.Type != IDENT {
		return nil, errors.New("expected integer or variable after operator")
	}
	if rhs.Type == INT && lhsType.name == "u8" {
		value, err := parseIntegerLiteral(rhs.Literal(src))
		if err != nil || value > 0xff {
			return nil, errors.New("u8 arithmetic literal must fit in one byte")
		}
		if op == PLUS {
			out = emitAddImm8ToReg(out, regRAX, byte(value))
		} else {
			out = emitSubImm8ToReg(out, regRAX, byte(value))
		}
		return emitMovzxByteRegToReg(out, regRAX, regRAX), nil
	}
	out, err := emitLoadValue(out, rhs, regRCX, state, src)
	if err != nil {
		return nil, err
	}
	if rhs.Type == IDENT {
		if rhsType, typeErr := state.getType(rhs.Literal(src)); typeErr == nil && lhsType.name == "u8" && rhsType.name != "u8" {
			return nil, errors.New("u8 arithmetic requires u8 operands")
		}
	}
	if lhsType.name == "u8" {
		if op == PLUS {
			out = emitAddReg8ToReg8(out, regRCX, regRAX)
		} else {
			out = emitSubReg8ToReg8(out, regRCX, regRAX)
		}
		return emitMovzxByteRegToReg(out, regRAX, regRAX), nil
	}
	if op == PLUS {
		return emitAddRegToReg(out, regRCX, regRAX), nil
	}
	return emitSubRegToReg(out, regRCX, regRAX), nil
}

func emitPointerArithmetic(out []byte, pointerName string, op TokenType, rhs Token, targetType typeLayout, state *compilerState, src string) ([]byte, error) {
	pointerType, err := state.getType(pointerName)
	if err != nil {
		return nil, err
	}
	if pointerType.pointerTo == "" || pointerType.name != targetType.name {
		return nil, errors.New("pointer arithmetic result type does not match destination")
	}
	elementType, ok := resolveTypeLayout(pointerType.pointerTo, state.structs)
	if !ok || elementType.size <= 0 {
		return nil, errors.New("pointer arithmetic requires a sized pointee type")
	}
	pointerOffset, err := state.getStackOffset(pointerName)
	if err != nil {
		return nil, err
	}
	out = emitMovStackToReg(out, 0, pointerOffset)
	switch rhs.Type {
	case INT:
		value, err := parseIntegerLiteral(rhs.Literal(src))
		if err != nil {
			return nil, errors.New("invalid pointer offset")
		}
		out = emitMovImm64ToReg(out, 1, value)
	case IDENT:
		offsetType, err := state.getType(rhs.Literal(src))
		if err != nil {
			return nil, err
		}
		if offsetType.name != "u8" && offsetType.name != "u16" && offsetType.name != "u32" && offsetType.name != "u64" {
			return nil, errors.New("pointer offset must be an integer")
		}
		offset, err := state.getStackOffset(rhs.Literal(src))
		if err != nil {
			return nil, err
		}
		out = emitMovStackToReg(out, 1, offset)
	default:
		return nil, errors.New("pointer offset must be an integer")
	}
	if elementType.size > 0x7fffffff {
		return nil, errors.New("pointee type is too large for pointer arithmetic")
	}
	stride := int32(elementType.size)
	out = append(out, 0x48, 0x69, 0xC9, byte(stride), byte(stride>>8), byte(stride>>16), byte(stride>>24))
	if op == MINUS {
		out = append(out, 0x48, 0xF7, 0xD9)
	}
	out = emitAddRegToReg(out, 1, 0)
	return out, nil
}

func emitCondition(out []byte, lhsTok, rhsTok Token, state *compilerState, src string) ([]byte, error) {
	var err error
	out, err = emitLoadValue(out, lhsTok, 0, state, src)
	if err != nil {
		return nil, err
	}
	out, err = emitLoadValue(out, rhsTok, 1, state, src)
	if err != nil {
		return nil, err
	}
	return emitCmpRegToReg(out, 1, 0), nil
}

type arithmeticExpression struct {
	token         Token
	operator      TokenType
	operatorToken Token
	left, right   *arithmeticExpression
	castType      *typeLayout
}

func arithmeticPrecedence(operator TokenType) int {
	switch operator {
	case PIPE:
		return 1
	case CARET:
		return 2
	case AMP:
		return 3
	case SHIFT_LEFT, SHIFT_RIGHT:
		return 4
	case PLUS, MINUS:
		return 5
	case STAR, SLASH, PERCENT:
		return 6
	default:
		return 0
	}
}

func parseArithmeticExpression(first Token, nextToken func() Token, peekToken func() Token, state *compilerState, src string) (*arithmeticExpression, error) {
	var parseAtPrecedence func(int) (*arithmeticExpression, error)
	var parsePrimary func() (*arithmeticExpression, error)
	parsePrimary = func() (*arithmeticExpression, error) {
		token := first
		first = Token{}
		if token.Type == TokenType(0) {
			token = nextToken()
		}
		var expression *arithmeticExpression
		if token.Type == TILDE {
			operand, err := parsePrimary()
			if err != nil {
				return nil, err
			}
			expression = &arithmeticExpression{operator: TILDE, right: operand}
		} else if token.Type == LPAREN {
			parsed, err := parseAtPrecedence(1)
			if err != nil {
				return nil, err
			}
			if nextToken().Type != RPAREN {
				return nil, errors.New("expected ')' after arithmetic expression")
			}
			expression = parsed
		} else if token.Type == INT || token.Type == FLOAT || token.Type == IDENT {
			expression = &arithmeticExpression{token: token}
		} else {
			return nil, errors.New("expected a numeric value in arithmetic expression")
		}
		if peekToken().Type == AS {
			nextToken()
			typeName, err := parseTypeName(nextToken, src)
			if err != nil {
				return nil, err
			}
			castType, ok := resolveTypeLayout(typeName, state.structs)
			if !ok {
				return nil, errors.New("unknown cast target type: " + typeName)
			}
			expression.castType = &castType
		}
		return expression, nil
	}
	parseAtPrecedence = func(minimum int) (*arithmeticExpression, error) {
		left, err := parsePrimary()
		if err != nil {
			return nil, err
		}
		for precedence := arithmeticPrecedence(peekToken().Type); precedence >= minimum && precedence != 0; precedence = arithmeticPrecedence(peekToken().Type) {
			operatorToken := nextToken()
			right, err := parseAtPrecedence(precedence + 1)
			if err != nil {
				return nil, err
			}
			left = &arithmeticExpression{operator: operatorToken.Type, operatorToken: operatorToken, left: left, right: right}
		}
		return left, nil
	}
	return parseAtPrecedence(1)
}

func arithmeticTypeCompatible(expression *arithmeticExpression, actual, expected typeLayout, src string) bool {
	if actual.name == expected.name {
		return true
	}
	if expression != nil && expression.operator == TokenType(0) && expression.token.Type == INT && expected.name != "f32" {
		value, err := parseIntegerLiteral(expression.token.Literal(src))
		return err == nil && integerFitsType(value, expected)
	}
	return false
}

func isArithmeticType(value typeLayout) bool {
	if value.enumBase != "" {
		return true
	}
	switch value.name {
	case "u8", "u16", "u32", "u64", "f32":
		return true
	default:
		return false
	}
}

func isIntegerArithmeticType(value typeLayout) bool {
	if value.enumBase != "" {
		return true
	}
	switch value.name {
	case "u8", "u16", "u32", "u64", "bool":
		return true
	default:
		return false
	}
}

func integerCastLayout(value typeLayout) (typeLayout, bool) {
	if value.enumBase != "" {
		value.name = value.enumBase
	}
	switch value.name {
	case "u8", "u16", "u32", "u64":
		return value, true
	default:
		return typeLayout{}, false
	}
}

func emitExplicitCast(out []byte, sourceType, targetType typeLayout, unsafeContext bool) ([]byte, typeLayout, error) {
	if sourceType.name == targetType.name {
		return out, targetType, nil
	}
	if sourceType.pointerTo != "" && targetType.pointerTo != "" {
		if !unsafeContext {
			return nil, typeLayout{}, errors.New("pointer casts require an unsafe block")
		}
		return out, targetType, nil
	}
	sourceInteger, sourceIsInteger := integerCastLayout(sourceType)
	targetInteger, targetIsInteger := integerCastLayout(targetType)
	if sourceIsInteger && targetIsInteger {
		return normalizeIntegerResult(out, targetInteger), targetType, nil
	}
	if sourceIsInteger && targetType.name == "f32" {
		if sourceInteger.name == "u64" {
			return nil, typeLayout{}, errors.New("u64 to f32 casts are not supported")
		}
		return append(out, 0xF3, 0x48, 0x0F, 0x2A, 0xC0), targetType, nil
	}
	if sourceType.name == "f32" && targetIsInteger {
		if targetInteger.name == "u64" {
			return nil, typeLayout{}, errors.New("f32 to u64 casts are not supported")
		}
		out = append(out, 0xF3, 0x0F, 0x2C, 0xC0)
		return normalizeIntegerResult(out, targetInteger), targetType, nil
	}
	return nil, typeLayout{}, errors.New("unsupported explicit cast from " + sourceType.name + " to " + targetType.name)
}

func isNumericArithmeticStart(first Token, state *compilerState, src string) bool {
	if first.Type == INT || first.Type == FLOAT || first.Type == TILDE {
		return true
	}
	if first.Type != IDENT {
		return false
	}
	name := first.Literal(src)
	if valueType, err := state.getType(name); err == nil {
		return isArithmeticType(valueType)
	}
	if constant, exists := state.getConstant(name); exists {
		return isArithmeticType(constant.typeOf)
	}
	return false
}

func normalizeIntegerResult(out []byte, valueType typeLayout) []byte {
	switch valueType.name {
	case "u8":
		return emitMovzxByteRegToReg(out, regRAX, regRAX)
	case "u16":
		return append(out, 0x0F, 0xB7, 0xC0)
	case "u32":
		return append(out, 0x89, 0xC0)
	default:
		return out
	}
}

type foldedArithmeticValue struct {
	typeOf typeLayout
	value  uint64
	float  float32
}

func foldArithmeticExpression(expression *arithmeticExpression, state *compilerState, source string) (foldedArithmeticValue, bool, error) {
	if expression == nil || expression.castType != nil {
		return foldedArithmeticValue{}, false, nil
	}
	if expression.operator == TokenType(0) {
		switch expression.token.Type {
		case INT:
			value, err := parseIntegerLiteral(expression.token.Literal(source))
			if err != nil {
				return foldedArithmeticValue{}, false, err
			}
			return foldedArithmeticValue{typeOf: typeLayout{name: "u64", size: 8}, value: value}, true, nil
		case FLOAT:
			value, err := strconv.ParseFloat(expression.token.Literal(source), 32)
			if err != nil {
				return foldedArithmeticValue{}, false, err
			}
			return foldedArithmeticValue{typeOf: typeLayout{name: "f32", size: 4, alignment: 4}, float: float32(value)}, true, nil
		case IDENT:
			constant, exists := state.getConstant(expression.token.Literal(source))
			if !exists {
				return foldedArithmeticValue{}, false, nil
			}
			if constant.typeOf.name == "f32" {
				return foldedArithmeticValue{typeOf: constant.typeOf, float: math.Float32frombits(uint32(constant.value))}, true, nil
			}
			return foldedArithmeticValue{typeOf: constant.typeOf, value: constant.value}, true, nil
		default:
			return foldedArithmeticValue{}, false, nil
		}
	}
	if expression.operator == TILDE {
		operand, folded, err := foldArithmeticExpression(expression.right, state, source)
		if err != nil || !folded || !isIntegerArithmeticType(operand.typeOf) {
			return foldedArithmeticValue{}, false, err
		}
		operand.value = ^operand.value
		return operand, true, nil
	}
	left, leftFolded, err := foldArithmeticExpression(expression.left, state, source)
	if err != nil || !leftFolded {
		return foldedArithmeticValue{}, false, err
	}
	right, rightFolded, err := foldArithmeticExpression(expression.right, state, source)
	if err != nil || !rightFolded {
		return foldedArithmeticValue{}, false, err
	}
	if left.typeOf.name == "f32" || right.typeOf.name == "f32" {
		if left.typeOf.name != "f32" || right.typeOf.name != "f32" {
			return foldedArithmeticValue{}, false, nil
		}
		switch expression.operator {
		case PLUS:
			left.float += right.float
		case MINUS:
			left.float -= right.float
		case STAR:
			left.float *= right.float
		case SLASH:
			left.float /= right.float
		case PERCENT:
			left.float = float32(math.Mod(float64(left.float), float64(right.float)))
		default:
			return foldedArithmeticValue{}, false, nil
		}
		return left, true, nil
	}
	if !isIntegerArithmeticType(left.typeOf) || !isIntegerArithmeticType(right.typeOf) {
		return foldedArithmeticValue{}, false, nil
	}
	switch expression.operator {
	case PLUS:
		left.value += right.value
	case MINUS:
		left.value -= right.value
	case STAR:
		left.value *= right.value
	case SLASH:
		if right.value == 0 {
			return foldedArithmeticValue{}, false, errors.New("division by zero in arithmetic expression")
		}
		left.value /= right.value
	case PERCENT:
		if right.value == 0 {
			return foldedArithmeticValue{}, false, errors.New("division by zero in arithmetic expression")
		}
		left.value %= right.value
	case AMP:
		left.value &= right.value
	case PIPE:
		left.value |= right.value
	case CARET:
		left.value ^= right.value
	case SHIFT_LEFT:
		left.value <<= right.value & 63
	case SHIFT_RIGHT:
		left.value >>= right.value & 63
	default:
		return foldedArithmeticValue{}, false, nil
	}
	return left, true, nil
}

func emitArithmeticExpression(out []byte, expression *arithmeticExpression, state *compilerState, src string, unsafeContext bool) ([]byte, typeLayout, error) {
	if expression.operator == SLASH || expression.operator == PERCENT {
		divisor, folded, err := foldArithmeticExpression(expression.right, state, src)
		if err != nil {
			return nil, typeLayout{}, err
		}
		if folded && isIntegerArithmeticType(divisor.typeOf) && divisor.value == 0 {
			return nil, typeLayout{}, makeDiagnostic(src, state.filename, "Semantic", expression.operatorToken.Start, "division by zero in arithmetic expression")
		}
	}
	if folded, ok, err := foldArithmeticExpression(expression, state, src); err != nil {
		return nil, typeLayout{}, err
	} else if ok {
		if folded.typeOf.name == "f32" {
			bits := math.Float32bits(folded.float)
			out = append(out, 0xB8, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24), 0x66, 0x0F, 0x6E, 0xC0)
			return out, folded.typeOf, nil
		}
		out = emitMovImm64ToReg(out, regRAX, folded.value)
		return normalizeIntegerResult(out, folded.typeOf), folded.typeOf, nil
	}
	if expression.operator == TILDE {
		out, valueType, err := emitArithmeticExpression(out, expression.right, state, src, unsafeContext)
		if err != nil {
			return nil, typeLayout{}, err
		}
		if !isIntegerArithmeticType(valueType) {
			return nil, typeLayout{}, errors.New("bitwise complement requires an integer operand")
		}
		out = append(out, 0x48, 0xF7, 0xD0)
		return normalizeIntegerResult(out, valueType), valueType, nil
	}
	if expression.operator == TokenType(0) {
		var valueType typeLayout
		if expression.token.Type == INT {
			value, err := parseIntegerLiteral(expression.token.Literal(src))
			if err != nil {
				return nil, typeLayout{}, errors.New("invalid integer literal")
			}
			out = emitMovImm64ToReg(out, regRAX, value)
			valueType = typeLayout{name: "u64", size: 8}
		} else if expression.token.Type == FLOAT {
			value, err := strconv.ParseFloat(expression.token.Literal(src), 32)
			if err != nil {
				return nil, typeLayout{}, errors.New("invalid floating-point literal")
			}
			bits := math.Float32bits(float32(value))
			out = append(out, 0xB8, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24), 0x66, 0x0F, 0x6E, 0xC0)
			valueType = typeLayout{name: "f32", size: 4, alignment: 4}
		} else {
			name := expression.token.Literal(src)
			var err error
			valueType, err = state.getType(name)
			if err != nil {
				if constant, exists := state.getConstant(name); exists {
					valueType = constant.typeOf
				} else {
					return nil, typeLayout{}, err
				}
			}
			if valueType.name == "f32" {
				offset, err := state.getStackOffset(name)
				if err != nil {
					return nil, typeLayout{}, err
				}
				out = emitMovStackToXmm(out, 0, offset)
			} else {
				out, err = emitLoadValue(out, expression.token, regRAX, state, src)
				if err != nil {
					return nil, typeLayout{}, err
				}
			}
		}
		if expression.castType != nil {
			return emitExplicitCast(out, valueType, *expression.castType, unsafeContext)
		}
		if !isArithmeticType(valueType) {
			return nil, typeLayout{}, errors.New("arithmetic requires numeric operands")
		}
		return out, valueType, nil
	}

	var err error
	var leftType typeLayout
	leftOut, leftType, err := emitArithmeticExpression(out, expression.left, state, src, unsafeContext)
	if err != nil {
		return nil, typeLayout{}, err
	}
	if !isArithmeticType(leftType) {
		return nil, typeLayout{}, errors.New("arithmetic requires numeric operands")
	}
	if leftType.name == "f32" {
		leftOut = append(leftOut, 0x48, 0x83, 0xEC, 0x08, 0xF3, 0x0F, 0x11, 0x04, 0x24)
	} else {
		leftOut = append(leftOut, 0x50)
	}
	rightOut, rightType, err := emitArithmeticExpression(leftOut, expression.right, state, src, unsafeContext)
	if err != nil {
		return nil, typeLayout{}, err
	}
	if !arithmeticTypeCompatible(expression.right, rightType, leftType, src) {
		if state.strict {
			return nil, typeLayout{}, makeDiagnostic(src, state.filename, "Semantic", expression.operatorToken.Start, "strict mode forbids implicit numeric promotion")
		}
		if !arithmeticTypeCompatible(expression.left, leftType, rightType, src) {
			if leftType.enumBase == "" && rightType.enumBase == "" {
				return nil, typeLayout{}, errors.New("arithmetic operands must have matching numeric types")
			}
		}
		if rightType.size > leftType.size {
			leftType = rightType
		}
	}
	if expression.operator == AMP || expression.operator == PIPE || expression.operator == CARET || expression.operator == SHIFT_LEFT || expression.operator == SHIFT_RIGHT {
		if !isIntegerArithmeticType(leftType) || !isIntegerArithmeticType(rightType) {
			return nil, typeLayout{}, errors.New("bitwise operators require integer operands")
		}
	}
	if leftType.name == "f32" {
		rightOut = append(rightOut, 0x0F, 0x28, 0xC8)
		if expression.operator == PERCENT {
			rightOut = append(rightOut, 0xF3, 0x0F, 0x11, 0x4C, 0x24, 0x04, 0xD9, 0x44, 0x24, 0x04, 0xD9, 0x04, 0x24, 0xD9, 0xF8, 0xDF, 0xE0, 0x9E, 0x7A, 0xF9, 0xDD, 0xD9, 0xD9, 0x1C, 0x24, 0xF3, 0x0F, 0x10, 0x04, 0x24, 0x48, 0x83, 0xC4, 0x08)
			return rightOut, leftType, nil
		}
		rightOut = append(rightOut, 0xF3, 0x0F, 0x10, 0x04, 0x24, 0x48, 0x83, 0xC4, 0x08)
		switch expression.operator {
		case PLUS:
			rightOut = append(rightOut, 0xF3, 0x0F, 0x58, 0xC1)
		case MINUS:
			rightOut = append(rightOut, 0xF3, 0x0F, 0x5C, 0xC1)
		case STAR:
			rightOut = append(rightOut, 0xF3, 0x0F, 0x59, 0xC1)
		case SLASH:
			rightOut = append(rightOut, 0xF3, 0x0F, 0x5E, 0xC1)
		}
		return rightOut, leftType, nil
	}

	rightOut = append(rightOut, 0x48, 0x89, 0xC1, 0x58)
	switch expression.operator {
	case PLUS:
		rightOut = emitAddRegToReg(rightOut, regRCX, regRAX)
	case MINUS:
		rightOut = emitSubRegToReg(rightOut, regRCX, regRAX)
	case STAR:
		rightOut = append(rightOut, 0x48, 0x0F, 0xAF, 0xC1)
	case AMP:
		rightOut = append(rightOut, 0x48, 0x21, 0xC8)
	case PIPE:
		rightOut = append(rightOut, 0x48, 0x09, 0xC8)
	case CARET:
		rightOut = append(rightOut, 0x48, 0x31, 0xC8)
	case SHIFT_LEFT:
		rightOut = append(rightOut, 0x48, 0xD3, 0xE0)
	case SHIFT_RIGHT:
		rightOut = append(rightOut, 0x48, 0xD3, 0xE8)
	case SLASH, PERCENT:
		rightOut = append(rightOut, 0x48, 0x31, 0xD2, 0x48, 0xF7, 0xF1)
		if expression.operator == PERCENT {
			rightOut = append(rightOut, 0x48, 0x89, 0xD0)
		}
	}
	return normalizeIntegerResult(rightOut, leftType), leftType, nil
}

func compileArithmeticExpression(out []byte, first Token, nextToken func() Token, peekToken func() Token, state *compilerState, src string, unsafeContext bool) ([]byte, typeLayout, error) {
	expression, err := parseArithmeticExpression(first, nextToken, peekToken, state, src)
	if err != nil {
		return nil, typeLayout{}, err
	}
	return emitArithmeticExpression(out, expression, state, src, unsafeContext)
}

func emitBuiltinCall(out []byte, name string, args []string, state *compilerState) ([]byte, error) {
	switch name {
	case "syscall":
		if len(args) == 0 || len(args) > 7 {
			return nil, errors.New("syscall expects a number and up to 6 arguments")
		}
		syscallArgRegs := [...]int{regRDI, regRSI, regRDX, 10, regR8, regR9}
		for index, arg := range args {
			reg := regRAX
			if index > 0 {
				reg = syscallArgRegs[index-1]
			}
			if value, err := parseIntegerLiteral(arg); err == nil {
				out = emitMovImm64ToReg(out, reg, value)
				continue
			}
			offset, err := state.getStackOffset(arg)
			if err != nil {
				return nil, err
			}
			out = emitMovStackToReg(out, reg, offset)
		}
		out = append(out, 0x0F, 0x05)
		return out, nil
	case "out8":
		if len(args) != 2 {
			return nil, errors.New("out8 expects exactly 2 arguments")
		}
		for i, arg := range args {
			if v, err := strconv.ParseUint(arg, 10, 64); err == nil {
				if i == 0 {
					if v > 0xFFFF {
						return nil, errors.New("out8 port immediate out of range")
					}
					out = emitMovImm16ToReg(out, 2, uint16(v))
				} else {
					if v > 0xFF {
						return nil, errors.New("out8 data immediate out of range")
					}
					out = emitMovImm8ToReg(out, 0, byte(v))
				}
			} else {
				offset, err := state.getStackOffset(arg)
				if err != nil {
					return nil, err
				}
				if i == 0 {
					out = emitMovStackToReg(out, 2, offset)
				} else {
					out = emitMovStackToReg(out, 0, offset)
				}
			}
		}
		out = append(out, 0xEE)
		return out, nil
	case "in8":
		if len(args) != 1 {
			return nil, errors.New("in8 expects exactly 1 argument")
		}
		if v, err := strconv.ParseUint(args[0], 10, 64); err == nil {
			if v > 0xFFFF {
				return nil, errors.New("in8 port immediate out of range")
			}
			out = emitMovImm16ToReg(out, 2, uint16(v))
		} else {
			offset, err := state.getStackOffset(args[0])
			if err != nil {
				return nil, err
			}
			out = emitMovStackToReg(out, 2, offset)
		}
		out = append(out, 0xEC)
		out = append(out, 0x48, 0x0F, 0xB6, 0xC0)
		return out, nil
	}
	return out, nil
}

func emitBlockLocalDeclaration(out []byte, nextToken, peekToken func() Token, state *compilerState, scopeLocals []string, source string) ([]byte, string, error) {
	nameToken := nextToken()
	isMutable := nameToken.Type == MUT
	if isMutable {
		nameToken = nextToken()
	}
	if nameToken.Type != IDENT {
		return nil, "", errors.New("expected variable name after let")
	}
	name := nameToken.Literal(source)
	for _, local := range scopeLocals {
		if local == name {
			return nil, "", errors.New("variable '" + name + "' redeclared")
		}
	}
	declaredType := typeLayout{name: "u64", size: 8}
	explicitType := false
	next := nextToken()
	if next.Type == COLON {
		typeName, err := parseTypeName(nextToken, source)
		if err != nil {
			return nil, "", err
		}
		var ok bool
		declaredType, ok = resolveTypeLayout(typeName, state.structs)
		if !ok {
			return nil, "", errors.New("unknown local type: " + typeName)
		}
		explicitType = true
		next = nextToken()
	}
	if next.Type != ASSIGN {
		return nil, "", errors.New("expected '=' after variable name")
	}
	right := nextToken()
	var resultType typeLayout
	var err error
	var literal uint64
	var sourceOffset int
	copyValue := false
	isStringOperand := right.Type == STRING
	if right.Type == IDENT {
		if valueType, typeErr := state.getType(right.Literal(source)); typeErr == nil && valueType.isString {
			isStringOperand = true
		}
	}
	if isStringOperand && peekToken().Type == PLUS {
		resultType = typeLayout{name: "str", size: 16, alignment: 8, isString: true}
		if explicitType && !declaredType.isString {
			return nil, "", errors.New("string concatenation requires a str destination")
		}
		out, err = emitStringConcat(out, right, nextToken, peekToken, state, source)
		if err != nil {
			return nil, "", err
		}
	} else if right.Type == INT {
		value, err := parseIntegerLiteral(right.Literal(source))
		if err != nil {
			return nil, "", err
		}
		literal = value
		resultType = typeLayout{name: "u64", size: 8}
	} else if right.Type == IDENT {
		var err error
		resultType, err = state.getType(right.Literal(source))
		if err != nil {
			return nil, "", err
		}
		sourceOffset, err = state.getStackOffset(right.Literal(source))
		if err != nil {
			return nil, "", err
		}
		copyValue = true
	} else if right.Type == FLOAT || right.Type == LPAREN || arithmeticPrecedence(peekToken().Type) != 0 && isNumericArithmeticStart(right, state, source) {
		var err error
		out, resultType, err = compileArithmeticExpression(out, right, nextToken, peekToken, state, source, false)
		if err != nil {
			return nil, "", err
		}
	} else {
		return nil, "", errors.New("block local initializer must be an integer, numeric expression, or local variable")
	}
	if explicitType {
		if declaredType.name != resultType.name || right.Type == INT && !integerFitsType(literal, declaredType) {
			return nil, "", errors.New("block local initializer does not match its declared type")
		}
	} else {
		declaredType = resultType
	}
	state.shadowLocal(name)
	offset, err := state.declareTypedAndAlloc(name, declaredType)
	if err != nil {
		return nil, "", err
	}
	state.mutable[name] = isMutable
	if copyValue {
		if resultType.name != declaredType.name && !compatibleMapHandles(resultType, declaredType) {
			return nil, "", errors.New("implicit local type conversion is forbidden")
		}
		out = emitCopyStackRange(out, offset, sourceOffset, declaredType.size)
		if origin, exists := state.pointerOrigins[right.Literal(source)]; exists {
			state.pointerOrigins[name] = origin
		}
	} else if resultType.isString {
		out = emitMovRegToStack(out, regRAX, offset)
		out = emitMovRegToStack(out, regRDX, offset+8)
	} else if resultType.name == "f32" {
		out = emitMovXmmToStack(out, 0, offset)
	} else {
		out = emitMovImm64ToReg(out, regRAX, literal)
		out = emitStoreLocal(out, state, name, regRAX, offset)
	}
	return out, name, nil
}

func cleanupBlockLocals(state *compilerState, names []string, stackOffset int) {
	for index := len(names) - 1; index >= 0; index-- {
		state.undeclareLocal(names[index])
	}
	state.stackOffset = stackOffset
}

func CompileFunc(f FuncAST, src string, funcTable map[string]FunctionProto, stringPool *staticStringPool, options ...CompilerOptions) ([]byte, []Relocation, error) {
	if len(options) != 0 && options[0].Warnings != nil && !isCollectionIntrinsic(f.name) {
		*options[0].Warnings = append(*options[0].Warnings, collectLocalWarnings(f.bodyTokens, src, f.filename, f.argTokens)...)
	}
	var diagnostics diagnosticErrors
	for attempt := 0; attempt <= len(f.bodyTokens); attempt++ {
		compiled, relocations, err := compileFuncOnce(f, src, funcTable, stringPool, options...)
		if err == nil {
			if len(diagnostics) != 0 {
				return nil, nil, diagnostics
			}
			return compiled, relocations, nil
		}
		diagnostics = append(diagnostics, err)
		located, ok := err.(*DiagnosticError)
		if !ok {
			break
		}
		recovered, ok := recoverFunctionBody(f.bodyTokens, src, located)
		if !ok || len(recovered) >= len(f.bodyTokens) {
			break
		}
		f.bodyTokens = recovered
	}
	if len(diagnostics) == 1 {
		return nil, nil, diagnostics[0]
	}
	return nil, nil, diagnostics
}

func compileFuncOnce(f FuncAST, src string, funcTable map[string]FunctionProto, stringPool *staticStringPool, options ...CompilerOptions) (compiled []byte, compiledRelocations []Relocation, compileErr error) {
	diagnosticOffset := 0
	if len(f.bodyTokens) != 0 {
		diagnosticOffset = f.bodyTokens[0].Start
	}
	defer func() {
		if compileErr == nil {
			return
		}
		if _, alreadyLocated := compileErr.(*DiagnosticError); alreadyLocated {
			return
		}
		compileErr = makeDiagnostic(src, f.filename, diagnosticCategory(compileErr), diagnosticOffset, compileErr.Error())
	}()
	f.boundsChecks = true
	if code, relocs, handled, err := compileCollectionFunction(f); handled || err != nil {
		return code, relocs, err
	}
	deferredBody, err := expandDeferredBlocks(f.bodyTokens, src)
	if err != nil {
		return nil, nil, err
	}
	f.bodyTokens = deferredBody
	allocation, err := collectRegisterHints(f.bodyTokens, src)
	if err != nil {
		return nil, nil, err
	}
	if len(f.args) != 0 && len(allocation.variables) != len(allocation.ordered) {
		return nil, nil, errors.New("volatile register pins cannot be used in functions with arguments")
	}
	state := newCompilerState(f.structs)
	state.filename = f.filename
	state.functionName = f.name
	if len(options) != 0 {
		state.disablePeephole = options[0].DisablePeephole
		state.disableAssertions = options[0].DisableAssertions
		state.strict = options[0].Strict
	}
	state.pinnedVariables = allocation.variables
	state.pinnedRegisters = allocation.ordered
	for name, value := range f.constants {
		state.constants[name] = value
	}
	state.staticStringBase = funcTable[f.name].Offset
	state.staticPool = stringPool
	for _, token := range f.bodyTokens {
		if token.Type == FIBER || token.Type == YIELD {
			if len(state.pinnedRegisters) != 0 {
				return nil, nil, errors.New("fibers cannot be combined with pinned registers")
			}
			state.fiberEnabled = true
			state.fiberSchedulerOffset, err = state.allocateHiddenStackSlot()
			if err != nil {
				return nil, nil, err
			}
			state.fiberStackPoolOffset, err = state.allocateHiddenStackSlot()
			if err != nil {
				return nil, nil, err
			}
			break
		}
	}
	if len(f.returnTypes) == 1 && f.returnTypes[0].fields != nil && abiValueUsesMemory(f.returnTypes[0], state.structs) {
		state.structReturnOffset, err = state.allocateHiddenStackSlot()
		if err != nil {
			return nil, nil, err
		}
	}
	out := make([]byte, 0, 128)
	var relocs []Relocation
	state.pendingRelocations = &relocs

	out, err = EmitPrologue(out, state, f.args, f.argTypes)
	if err != nil {
		return nil, nil, err
	}
	if state.fiberEnabled {
		out = emitInitializeFiberScheduler(out, state)
	}
	state.functionBodyOffset = len(out)

	tokIdx := 0
	nextToken := func() Token {
		if tokIdx >= len(f.bodyTokens) {
			return Token{Type: EOF}
		}
		t := f.bodyTokens[tokIdx]
		tokIdx++
		diagnosticOffset = t.Start
		return t
	}

	peekToken := func() Token {
		if tokIdx >= len(f.bodyTokens) {
			return Token{Type: EOF}
		}
		return f.bodyTokens[tokIdx]
	}
	finishFunction := func() ([]byte, []Relocation, error) {
		for tokIdx < len(f.bodyTokens) {
			token := f.bodyTokens[tokIdx]
			tokIdx++
			if token.Type == SEMICOLON || token.Type == RBRACE || token.Synthetic {
				continue
			}
			literal := token.Literal(src)
			if literal == "" {
				literal = token.Type.String()
			}
			return nil, nil, makeDiagnostic(src, f.filename, "Syntax", token.Start, "unexpected token '"+literal+"' after return")
		}
		return finalizeFunction(out, state), relocs, nil
	}
	unsafeDepth := 0
	unsafeScopes := make([][]string, 0, 1)
	unsafeStackOffsets := make([]int, 0, 1)
	trackUnsafeDeclaration := func(name string) {
		if len(unsafeScopes) != 0 {
			last := len(unsafeScopes) - 1
			unsafeScopes[last] = append(unsafeScopes[last], name)
		}
	}
	shadowUnsafeDeclaration := func(name string) error {
		if unsafeDepth == 0 || !state.declared[name] {
			return nil
		}
		for _, local := range unsafeScopes[len(unsafeScopes)-1] {
			if local == name {
				return errors.New("variable '" + name + "' redeclared")
			}
		}
		state.shadowLocal(name)
		return nil
	}

	for {
		t := nextToken()
		if t.Type == EOF {
			break
		}
		if t.Type == SEMICOLON {
			continue
		}
		if t.Type == REGION {
			regionToken := nextToken()
			if regionToken.Type != IDENT {
				return nil, nil, errors.New("region requires an Arena variable")
			}
			regionName := regionToken.Literal(src)
			regionType, typeErr := state.getType(regionName)
			if typeErr != nil || regionType.pointerTo != "Arena" {
				return nil, nil, errors.New("region variable must have type ptr<Arena>")
			}
			if nextToken().Type != LBRACE {
				return nil, nil, errors.New("expected '{' after region handle")
			}
			state.regionStack = append(state.regionStack, state.activeRegion)
			state.activeRegion = regionName
			continue
		}
		if t.Type == RBRACE && len(state.regionStack) != 0 {
			state.activeRegion = state.regionStack[len(state.regionStack)-1]
			state.regionStack = state.regionStack[:len(state.regionStack)-1]
			continue
		}
		if t.Type == LBRACE {
			out, err = emitUntilBody(out, nextToken, peekToken, state, src, bodyCallContext{functions: funcTable, stringPool: stringPool})
			if err != nil {
				return nil, nil, err
			}
			continue
		}
		if t.Type == UNSAFE {
			if nextToken().Type != LBRACE {
				return nil, nil, errors.New("expected '{' after unsafe")
			}
			unsafeDepth++
			unsafeScopes = append(unsafeScopes, nil)
			unsafeStackOffsets = append(unsafeStackOffsets, state.stackOffset)
			continue
		}
		if t.Type == ATREG && t.Literal(src) == "@asm" {
			out, err = emitRegisterMappedASM(out, nextToken, peekToken, state, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}
		if t.Type == RBRACE && unsafeDepth > 0 {
			unsafeDepth--
			declarations := unsafeScopes[len(unsafeScopes)-1]
			unsafeScopes = unsafeScopes[:len(unsafeScopes)-1]
			for declarationIndex := len(declarations) - 1; declarationIndex >= 0; declarationIndex-- {
				state.undeclareLocal(declarations[declarationIndex])
			}
			state.stackOffset = unsafeStackOffsets[len(unsafeStackOffsets)-1]
			unsafeStackOffsets = unsafeStackOffsets[:len(unsafeStackOffsets)-1]
			continue
		}
		if t.Type == IDENT && (t.Literal(src) == "asm" || t.Literal(src) == "raw") {
			if unsafeDepth == 0 {
				return nil, nil, errors.New("asm/raw is only allowed inside unsafe blocks")
			}
			opcodes, err := emitInlineOpcodes(nextToken, src)
			if err != nil {
				return nil, nil, err
			}
			out = append(out, opcodes...)
			continue
		}
		if t.Type == CONST {
			nameToken := nextToken()
			if nameToken.Type != IDENT {
				return nil, nil, errors.New("expected constant name")
			}
			name := nameToken.Literal(src)
			constantType := typeLayout{name: "u64", size: 8}
			next := nextToken()
			if next.Type == COLON {
				typeName, err := parseTypeName(nextToken, src)
				if err != nil {
					return nil, nil, err
				}
				var ok bool
				constantType, ok = resolveTypeLayout(typeName, f.structs)
				if !ok || constantType.fields != nil {
					return nil, nil, errors.New("constant requires a scalar type")
				}
				next = nextToken()
			}
			if next.Type != ASSIGN {
				return nil, nil, errors.New("expected '=' after constant name")
			}
			valueToken := nextToken()
			if valueToken.Type != INT {
				return nil, nil, errors.New("constant values must be integer literals")
			}
			value, err := parseIntegerLiteral(valueToken.Literal(src))
			if err != nil || !integerFitsType(value, constantType) {
				return nil, nil, errors.New("constant literal does not fit type " + constantType.name)
			}
			if err := state.declareConstant(name, value, constantType); err != nil {
				return nil, nil, err
			}
			trackUnsafeDeclaration(name)
			continue
		}

		if t.Type == LET {
			nameTok := nextToken()
			isMutable := nameTok.Type == MUT
			if isMutable {
				nameTok = nextToken()
			}
			if nameTok.Type == LPAREN {
				firstName := nextToken()
				if firstName.Type != IDENT || nextToken().Type != COMMA {
					return nil, nil, errors.New("tuple destructuring requires two local names")
				}
				secondName := nextToken()
				if secondName.Type != IDENT || nextToken().Type != RPAREN || nextToken().Type != ASSIGN {
					return nil, nil, errors.New("expected '(first, second) = function_call'")
				}
				calleeToken := nextToken()
				if calleeToken.Type != IDENT {
					return nil, nil, errors.New("tuple destructuring requires a function call")
				}
				callArguments, callErr := parseFunctionCallArguments(nextToken, src, nil)
				if callErr != nil {
					return nil, nil, callErr
				}
				callee, exists := funcTable[calleeToken.Literal(src)]
				if !exists || len(callee.ReturnTypes) != 2 {
					return nil, nil, errors.New("destructuring requires a function with two return values")
				}
				if callee.ReturnTypes[0].isString || (callee.ReturnTypes[1].name != "str" && callee.ReturnTypes[1].size > 8) {
					return nil, nil, errors.New("tuple return layout is unsupported")
				}
				firstOffset, err := state.declareTypedAndAlloc(firstName.Literal(src), callee.ReturnTypes[0])
				if err != nil {
					return nil, nil, err
				}
				secondOffset, err := state.declareTypedAndAlloc(secondName.Literal(src), callee.ReturnTypes[1])
				if err != nil {
					return nil, nil, err
				}
				state.mutable[firstName.Literal(src)] = isMutable
				state.mutable[secondName.Literal(src)] = isMutable
				trackUnsafeDeclaration(firstName.Literal(src))
				trackUnsafeDeclaration(secondName.Literal(src))
				var callRelocs []Relocation
				out, callRelocs, err = emitResolvedFunctionCall(out, callee.Name, callArguments, state, funcTable, stringPool, src)
				if err != nil {
					return nil, nil, err
				}
				relocs = append(relocs, callRelocs...)
				out = emitMovRegToStack(out, regRAX, firstOffset)
				out = emitMovRegToStack(out, regRDX, secondOffset)
				if callee.ReturnTypes[1].isString {
					out = emitMovRegToStack(out, regRCX, secondOffset+8)
				}
				continue
			}
			hintToken := Token{}
			if nameTok.Type == ATREG {
				hintToken = nameTok
				nameTok = nextToken()
			}
			if nameTok.Type != IDENT {
				return nil, nil, errors.New("expected variable name after let")
			}
			name := nameTok.Literal(src)
			pinnedReg, isPinned := state.pinnedVariables[name]
			if isPinned != (hintToken.Type == ATREG) {
				return nil, nil, errors.New("register hint declaration is inconsistent")
			}
			if isPinned {
				hintedReg, err := resolvePinnedRegister(hintToken.Literal(src))
				if err != nil || hintedReg != pinnedReg {
					return nil, nil, errors.New("register hint allocation mismatch")
				}
			}
			declaredType := typeLayout{name: "u64", size: 8}
			explicitType := false
			next := nextToken()
			if next.Type == COLON {
				typeName, err := parseTypeName(nextToken, src)
				if err != nil {
					return nil, nil, err
				}
				var ok bool
				declaredType, ok = resolveTypeLayout(typeName, f.structs)
				if !ok {
					return nil, nil, errors.New("unknown local type: " + typeName)
				}
				explicitType = true
				next = nextToken()
			}
			if next.Type != ASSIGN {
				return nil, nil, errors.New("expected '=' after variable name")
			}
			if !explicitType && peekToken().Type == STRING {
				declaredType, _ = resolveTypeLayout("str", f.structs)
			} else if !explicitType && peekToken().Type == IDENT {
				if valueType, typeErr := state.getType(peekToken().Literal(src)); typeErr == nil && valueType.isString {
					declaredType = valueType
				}
			}

			if err := shadowUnsafeDeclaration(name); err != nil {
				return nil, nil, err
			}
			offset, err := state.declareTypedAndAlloc(name, declaredType)
			if err != nil {
				return nil, nil, err
			}
			state.mutable[name] = isMutable
			trackUnsafeDeclaration(name)

			rhs := nextToken()
			isStringOperand := rhs.Type == STRING
			if rhs.Type == IDENT {
				if valueType, typeErr := state.getType(rhs.Literal(src)); typeErr == nil && valueType.isString {
					isStringOperand = true
				}
			}
			if isStringOperand && peekToken().Type == PLUS {
				if !declaredType.isString {
					return nil, nil, errors.New("string concatenation requires a str destination")
				}
				out, err = emitStringConcat(out, rhs, nextToken, peekToken, state, src)
				if err != nil {
					return nil, nil, err
				}
				state.setType(name, declaredType)
				out = emitMovRegToStack(out, regRAX, offset)
				out = emitMovRegToStack(out, regRDX, offset+8)
			} else if rhs.Type == FLOAT || rhs.Type == LPAREN || peekToken().Type == AS || arithmeticPrecedence(peekToken().Type) != 0 && isNumericArithmeticStart(rhs, state, src) {
				var resultType typeLayout
				out, resultType, err = compileArithmeticExpression(out, rhs, nextToken, peekToken, state, src, unsafeDepth > 0)
				if err != nil {
					return nil, nil, err
				}
				if explicitType && declaredType.name != resultType.name {
					return nil, nil, errors.New("arithmetic result type does not match local type")
				}
				if !explicitType {
					declaredType = resultType
					state.setType(name, resultType)
				}
				if resultType.name == "f32" {
					out = emitMovXmmToStack(out, 0, offset)
				} else {
					out = emitStoreLocal(out, state, name, regRAX, offset)
				}
			} else if rhs.Type == COMPTIME {
				value, err := evaluateComptime(nextToken, src)
				if err != nil {
					return nil, nil, err
				}
				if !integerFitsType(value, declaredType) {
					return nil, nil, errors.New("comptime result does not fit type " + declaredType.name)
				}
				out = emitMovImm64ToReg(out, regRAX, value)
				out = emitStoreLocal(out, state, name, regRAX, offset)
			} else if rhs.Type == IDENT && rhs.Literal(src) == "file" && peekToken().Type == DOT {
				var result fileIOResult
				out, result, err = emitFileIOChain(out, nextToken, peekToken, state, src)
				if err != nil {
					return nil, nil, err
				}
				if explicitType && declaredType.name != result.typeOf.name {
					return nil, nil, errors.New("file pipeline result does not match local type")
				}
				state.setType(name, result.typeOf)
				out = emitStoreLocal(out, state, name, regRAX, offset)
				if result.hasLength {
					lengthOffset, err := state.allocateHiddenStackSlot()
					if err != nil {
						return nil, nil, err
					}
					state.sliceLengths[name] = lengthOffset
					out = emitMovRegToStack(out, regRDX, lengthOffset)
				}
			} else if rhs.Type == IDENT && rhs.Literal(src) == "syscall" {
				if nextToken().Type != LPAREN {
					return nil, nil, errors.New("expected '(' after syscall")
				}
				args, callErr := parseBuiltinArgs(nextToken, src)
				if callErr != nil {
					return nil, nil, callErr
				}
				out, err = emitBuiltinCall(out, "syscall", args, state)
				if err != nil {
					return nil, nil, err
				}
				out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, src)
				if err != nil {
					return nil, nil, err
				}
				out = emitStoreLocal(out, state, name, regRAX, offset)
			} else if rhs.Type == IDENT && peekToken().Type == LBRACKET {
				sourceName := rhs.Literal(src)
				sourceType, typeErr := state.getType(sourceName)
				if typeErr != nil {
					return nil, nil, typeErr
				}
				if !sourceType.isString {
					return nil, nil, errors.New("slicing currently requires a str value")
				}
				nextToken()
				startToken := nextToken()
				if startToken.Type != INT && startToken.Type != IDENT {
					return nil, nil, errors.New("str slice start must be a u64 value")
				}
				if nextToken().Type != RANGE {
					return nil, nil, errors.New("expected '..' in str slice")
				}
				endToken := nextToken()
				if endToken.Type != INT && endToken.Type != IDENT {
					return nil, nil, errors.New("str slice end must be a u64 value")
				}
				if nextToken().Type != RBRACKET {
					return nil, nil, errors.New("expected ']' after str slice")
				}
				if explicitType && !declaredType.isString {
					return nil, nil, errors.New("str slice requires a str destination")
				}
				state.setType(name, typeLayout{name: "str", size: 16, alignment: 8, isString: true})
				sourceOffset, err := state.getStackOffset(sourceName)
				if err != nil {
					return nil, nil, err
				}
				for _, indexToken := range []Token{startToken, endToken} {
					if indexToken.Type == INT {
						if _, err := parseIntegerLiteral(indexToken.Literal(src)); err != nil {
							return nil, nil, errors.New("invalid integer in str slice")
						}
						continue
					}
					indexType, err := state.getType(indexToken.Literal(src))
					if err != nil || indexType.name != "u64" {
						return nil, nil, errors.New("str slice bounds must have type u64")
					}
				}
				out, err = emitLoadValue(out, startToken, regR10, state, src)
				if err != nil {
					return nil, nil, err
				}
				out, err = emitLoadValue(out, endToken, regR11, state, src)
				if err != nil {
					return nil, nil, err
				}
				out = emitMovStackToReg(out, regRCX, sourceOffset+8)
				out = emitCmpRegToReg(out, regRCX, regR10)
				var invalidStart int
				out, invalidStart = emitRel32Branch(out, 0x0F, 0x87)
				out = emitCmpRegToReg(out, regRCX, regR11)
				var invalidEnd int
				out, invalidEnd = emitRel32Branch(out, 0x0F, 0x87)
				out = emitCmpRegToReg(out, regR11, regR10)
				var invalidOrder int
				out, invalidOrder = emitRel32Branch(out, 0x0F, 0x87)
				out = emitMovStackToReg(out, regRAX, sourceOffset)
				out = emitAddRegToReg(out, regR10, regRAX)
				out = emitMovRegToReg(out, regR11, regRDX)
				out = emitSubRegToReg(out, regR10, regRDX)
				var sliceReady int
				out, sliceReady = emitRel32Branch(out, 0xE9)
				invalidSlice := len(out)
				out = append(out, 0x31, 0xC0, 0x31, 0xD2)
				sliceReadyLabel := len(out)
				out = emitMovRegToStack(out, regRAX, offset)
				out = emitMovRegToStack(out, regRDX, offset+8)
				patchRel32(out, invalidStart, invalidSlice)
				patchRel32(out, invalidEnd, invalidSlice)
				patchRel32(out, invalidOrder, invalidSlice)
				patchRel32(out, sliceReady, sliceReadyLabel)
			} else if rhs.Type == IDENT && peekToken().Type == DOT && state.declared[rhs.Literal(src)] && state.varTypes[rhs.Literal(src)].fields != nil {
				nextToken()
				member := nextToken()
				if member.Type != IDENT {
					return nil, nil, errors.New("expected struct field after '.'")
				}
				sourceType := state.varTypes[rhs.Literal(src)]
				field, exists := findStructField(sourceType, member.Literal(src))
				if !exists || field.size > 16 || field.typeOf != declaredType.name {
					return nil, nil, errors.New("struct field read requires a matching scalar or str local")
				}
				sourceOffset, err := state.getStackOffset(rhs.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				out = emitCopyStackRange(out, offset, sourceOffset+field.offset, field.size)
			} else if rhs.Type == IDENT && ((peekToken().Type == LPAREN && funcTable[rhs.Literal(src)].Name != "") || (peekToken().Type == DOT && state.declared[rhs.Literal(src)])) {
				functionName := rhs.Literal(src)
				var receiver *Token
				var receiverType typeLayout
				if peekToken().Type == DOT {
					nextToken()
					method := nextToken()
					if method.Type != IDENT {
						return nil, nil, errors.New("expected method name after '.'")
					}
					receiver = &rhs
					receiverType, err = state.getType(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					if receiverType.isString && method.Literal(src) == "len" {
						if peekToken().Type == LPAREN {
							return nil, nil, errors.New("str.len is a property, not a method")
						}
						if explicitType && declaredType.name != "u64" {
							return nil, nil, errors.New("str.len has type u64")
						}
						sourceOffset, err := state.getStackOffset(rhs.Literal(src))
						if err != nil {
							return nil, nil, err
						}
						state.setType(name, typeLayout{name: "u64", size: 8})
						out = emitMovStackToReg(out, regRAX, sourceOffset+8)
						out = emitStoreLocal(out, state, name, regRAX, offset)
						continue
					}
					if receiverType.isString && method.Literal(src) == "data" {
						if declaredType.name != "ptr<u8>" {
							return nil, nil, errors.New("str.data has type ptr<u8>")
						}
						sourceOffset, err := state.getStackOffset(rhs.Literal(src))
						if err != nil {
							return nil, nil, err
						}
						out = emitMovStackToReg(out, regRAX, sourceOffset)
						out = emitStoreLocal(out, state, name, regRAX, offset)
						continue
					}
					owner := collectionMethodOwner(receiverType)
					functionName = owner + "." + method.Literal(src)
				}
				arguments, callErr := parseFunctionCallArguments(nextToken, src, nil)
				if callErr != nil {
					return nil, nil, callErr
				}
				callee, exists := funcTable[functionName]
				if !exists {
					return nil, nil, errors.New("undefined function call: " + functionName)
				}
				if receiver != nil && len(callee.ArgTypes) == len(arguments)+1 && callee.ArgTypes[0].name == receiverType.name {
					arguments = append([]Token{*receiver}, arguments...)
				}
				largeStructReturn := len(callee.ReturnTypes) == 1 && callee.ReturnTypes[0].fields != nil && abiValueUsesMemory(callee.ReturnTypes[0], state.structs)
				smallStructReturn := len(callee.ReturnTypes) == 1 && callee.ReturnTypes[0].fields != nil && !abiValueUsesMemory(callee.ReturnTypes[0], state.structs)
				if largeStructReturn && declaredType.name != callee.ReturnTypes[0].name {
					return nil, nil, errors.New("large struct return type does not match destination local")
				}
				var callRelocs []Relocation
				if largeStructReturn {
					out, callRelocs, callErr = emitCollectionCallResult(out, functionName, name, arguments, declaredType, explicitType, state, funcTable, stringPool, src, offset)
				} else {
					out, callRelocs, callErr = emitCollectionCallResult(out, functionName, name, arguments, declaredType, explicitType, state, funcTable, stringPool, src)
				}
				if callErr != nil {
					return nil, nil, callErr
				}
				relocs = append(relocs, callRelocs...)
				if smallStructReturn {
					classes, memory := classifyABIValue(callee.ReturnTypes[0], state.structs)
					if memory {
						return nil, nil, errors.New("small struct return has invalid ABI classification")
					}
					returnRegisters := []int{regRAX, regRDX}
					registerIndex := 0
					sseRegisterIndex := 0
					for classIndex, class := range classes {
						switch class {
						case abiIntegerClass:
							if registerIndex >= len(returnRegisters) {
								return nil, nil, errors.New("small struct return exceeds System V integer return registers")
							}
							out = emitMovRegToStack(out, returnRegisters[registerIndex], offset+classIndex*8)
							registerIndex++
						case abiSSEClass:
							out = emitMovXmmToStack(out, sseRegisterIndex, offset+classIndex*8)
							sseRegisterIndex++
						default:
							return nil, nil, errors.New("small struct return has unsupported System V register class")
						}
					}
				} else if len(callee.ReturnTypes) == 1 && callee.ReturnTypes[0].name == "f32" {
					out = emitMovXmmToStack(out, 0, offset)
				} else if !largeStructReturn {
					out = emitStoreLocal(out, state, name, regRAX, offset)
				}
				if returns, exists := funcTable[functionName]; exists && len(returns.ReturnTypes) == 1 && returns.ReturnTypes[0].isString {
					if !declaredType.isString {
						return nil, nil, errors.New("str-returning function requires a str local")
					}
					out = emitMovRegToStack(out, regRDX, offset+8)
				}
			} else if rhs.Type == AMP {
				functionToken := nextToken()
				if functionToken.Type != IDENT {
					return nil, nil, errors.New("function address requires a function name")
				}
				functionName := functionToken.Literal(src)
				function, exists := funcTable[functionName]
				if !exists {
					return nil, nil, errors.New("unknown function address: " + functionName)
				}
				if !declaredType.isFunctionPointer {
					return nil, nil, errors.New("function address requires fn_ptr type")
				}
				if len(function.ArgTypes) != len(declaredType.functionArgs) {
					return nil, nil, errors.New("function pointer signature does not match target")
				}
				for index, argumentType := range function.ArgTypes {
					if argumentType.name != declaredType.functionArgs[index].name {
						return nil, nil, errors.New("function pointer argument signature mismatch")
					}
				}
				addressOffset := len(out)
				out = append(out, 0x48, 0x8D, 0x05, 0, 0, 0, 0)
				relocs = append(relocs, Relocation{CallInstructionOffset: addressOffset, TargetFuncName: functionName, IsAddress: true})
				state.setType(name, declaredType)
				out = emitStoreLocal(out, state, name, regRAX, offset)
			} else if rhs.Type == IDENT && peekToken().Type == DOT {
				nextToken()
				variant := nextToken()
				if variant.Type != IDENT {
					return nil, nil, errors.New("expected enum variant after '.'")
				}
				qualified := Token{Type: IDENT, Start: rhs.Start, End: variant.End}
				constant, exists := state.getConstant(qualified.Literal(src))
				if !exists {
					return nil, nil, errors.New("unknown enum constant: " + qualified.Literal(src))
				}
				if explicitType && declaredType.name != constant.typeOf.name {
					return nil, nil, errors.New("enum constant type does not match local type")
				}
				state.setType(name, constant.typeOf)
				out = emitMovImm64ToReg(out, regRAX, constant.value)
				out = emitStoreLocal(out, state, name, regRAX, offset)
			} else if rhs.Type == STRING {
				if explicitType && declaredType.isString {
					state.setType(name, declaredType)
					out = emitStaticStringAddress(out, state, rhs.Literal(src))
					out = emitMovRegToStack(out, regRAX, offset)
					out = emitMovImm64ToReg(out, regRDX, uint64(len(parseStringLiteral(rhs.Literal(src)))))
					out = emitMovRegToStack(out, regRDX, offset+8)
					continue
				}
				if declaredType.isString {
					state.setType(name, declaredType)
					out = emitStaticStringAddress(out, state, rhs.Literal(src))
					out = emitMovRegToStack(out, regRAX, offset)
					out = emitMovImm64ToReg(out, regRDX, uint64(len(parseStringLiteral(rhs.Literal(src)))))
					out = emitMovRegToStack(out, regRDX, offset+8)
					continue
				}
				stringType, _ := resolveTypeLayout("ptr<u8>", f.structs)
				if explicitType && declaredType.name != stringType.name {
					return nil, nil, errors.New("string literals have type str or ptr<u8>")
				}
				state.setType(name, stringType)
				out = emitStaticStringAddress(out, state, rhs.Literal(src))
				out = emitStoreLocal(out, state, name, 0, offset)
				lengthOffset, lengthErr := state.allocateHiddenStackSlot()
				if lengthErr != nil {
					return nil, nil, lengthErr
				}
				state.sliceLengths[name] = lengthOffset
				out = emitMovImm64ToReg(out, regRAX, uint64(len(parseStringLiteral(rhs.Literal(src)))))
				out = emitMovRegToStack(out, regRAX, lengthOffset)
			} else if rhs.Type == INT {
				v, err := parseIntegerLiteral(rhs.Literal(src))
				if declaredType.fields != nil {
					if err != nil || v != 0 {
						return nil, nil, errors.New("struct locals must be zero-initialized with 0")
					}
					out = emitZeroStackRange(out, offset, declaredType.size)
					continue
				}
				if err != nil || !integerFitsType(v, declaredType) {
					return nil, nil, errors.New("integer literal does not fit type " + declaredType.name)
				}
				if declaredType.size == 1 {
					out = emitMovImm8ToReg(out, regRAX, byte(v))
				} else {
					out = emitMovImm64ToReg(out, regRAX, v)
				}
				out = emitStoreLocal(out, state, name, 0, offset)
			} else if rhs.Type == IDENT && rhs.Literal(src) == "null" {
				return nil, nil, errors.New("null pointers are not supported; use a non-null ptr<T>")
			} else if rhs.Type == IDENT && (rhs.Literal(src) == "sizeof" || rhs.Literal(src) == "offsetof") {
				builtin := rhs.Literal(src)
				if nextToken().Type != LPAREN {
					return nil, nil, errors.New("expected '(' after " + builtin)
				}
				args, err := parseBuiltinArgs(nextToken, src)
				if err != nil {
					return nil, nil, err
				}
				var value int
				if builtin == "sizeof" {
					if len(args) != 1 {
						return nil, nil, errors.New("sizeof expects one type name")
					}
					layout, ok := resolveTypeLayout(args[0], f.structs)
					if !ok {
						return nil, nil, errors.New("unknown type in sizeof: " + args[0])
					}
					value = layout.size
				} else {
					if len(args) != 2 {
						return nil, nil, errors.New("offsetof expects a type and field name")
					}
					layout, ok := f.structs[args[0]]
					if !ok {
						return nil, nil, errors.New("unknown struct in offsetof: " + args[0])
					}
					found := false
					for _, field := range layout.fields {
						if field.name == args[1] {
							value = field.offset
							found = true
							break
						}
					}
					if !found {
						return nil, nil, errors.New("unknown field in offsetof: " + args[1])
					}
				}
				out = emitMovImm64ToReg(out, 0, uint64(value))
				out = emitStoreLocal(out, state, name, 0, offset)
			} else if rhs.Type == IDENT && (rhs.Literal(src) == "peek" || rhs.Literal(src) == "deref") {
				if unsafeDepth == 0 {
					return nil, nil, errors.New("dereference is only allowed inside unsafe blocks")
				}
				if nextToken().Type != LPAREN {
					return nil, nil, errors.New("expected '(' after dereference")
				}
				address := nextToken()
				if address.Type != IDENT {
					return nil, nil, errors.New("dereference requires a typed pointer variable")
				}
				if nextToken().Type != RPAREN {
					return nil, nil, errors.New("expected ')' after pointer")
				}
				var valueType typeLayout
				out, valueType, err = emitPointerLoad(out, address.Literal(src), state)
				if err != nil {
					return nil, nil, err
				}
				if explicitType && declaredType.name != valueType.name {
					return nil, nil, errors.New("dereference result type does not match local type")
				}
				if !explicitType {
					state.setType(name, valueType)
				}
				out = emitStoreLocal(out, state, name, 0, offset)
			} else if rhs.Type == IDENT && rhs.Literal(src) == "in8" {
				if nextToken().Type != LPAREN {
					return nil, nil, errors.New("expected '(' after in8")
				}
				args, err := parseBuiltinArgs(nextToken, src)
				if err != nil {
					return nil, nil, err
				}
				out, err = emitBuiltinCall(out, "in8", args, state)
				if err != nil {
					return nil, nil, err
				}
				if explicitType && declaredType.name != "u8" {
					return nil, nil, errors.New("in8 result type is u8")
				}
				if !explicitType {
					state.setType(name, typeLayout{name: "u8", size: 1})
				}
				out = emitStoreLocal(out, state, name, 0, offset)
			} else if rhs.Type == IDENT {
				if rhs.Literal(src) == "ptr_cast" {
					if nextToken().Type != LPAREN {
						return nil, nil, errors.New("expected '(' after ptr_cast")
					}
					args, err := parseBuiltinArgs(nextToken, src)
					if err != nil || len(args) != 1 || declaredType.pointerTo == "" {
						return nil, nil, errors.New("ptr_cast expects one pointer and a ptr<T> destination")
					}
					sourceType, err := state.getType(args[0])
					if err != nil || sourceType.pointerTo == "" {
						return nil, nil, errors.New("ptr_cast source must have ptr<T> type")
					}
					sourceOffset, err := state.getStackOffset(args[0])
					if err != nil {
						return nil, nil, err
					}
					out = emitLoadLocal(out, state, args[0], regRAX, sourceOffset)
					out = emitStoreLocal(out, state, name, regRAX, offset)
					if origin, exists := state.pointerOrigins[args[0]]; exists {
						state.pointerOrigins[name] = origin
					}
					continue
				}
				if rhs.Literal(src) == "addr_of" {
					if nextToken().Type != LPAREN {
						return nil, nil, errors.New("expected '(' after addr_of")
					}
					args, err := parseBuiltinArgs(nextToken, src)
					if err != nil || (len(args) != 1 && len(args) != 2) {
						return nil, nil, errors.New("addr_of expects a local or a local and field name")
					}
					if declaredType.pointerTo == "" {
						return nil, nil, errors.New("addr_of result requires ptr<T>")
					}
					baseType, err := state.getType(args[0])
					if err != nil {
						return nil, nil, err
					}
					baseOffset, err := state.getStackOffset(args[0])
					if err != nil {
						return nil, nil, err
					}
					addressOffset := baseOffset
					if len(args) == 2 {
						field, exists := findStructField(baseType, args[1])
						if !exists || field.typeOf != declaredType.pointerTo {
							return nil, nil, errors.New("addr_of field type does not match ptr<T>")
						}
						addressOffset += field.offset
					} else if baseType.name != declaredType.pointerTo {
						return nil, nil, errors.New("addr_of local type does not match ptr<T>")
					}
					out = emitLeaRbpOffset(out, regRAX, addressOffset)
					out = emitStoreLocal(out, state, name, regRAX, offset)
					state.pointerOrigins[name] = args[0]
					continue
				}
				if constant, exists := state.getConstant(rhs.Literal(src)); exists {
					if explicitType && constant.typeOf.name != declaredType.name {
						return nil, nil, errors.New("implicit local type conversion is forbidden")
					}
					if !explicitType {
						state.setType(name, constant.typeOf)
					}
					out = emitMovImm64ToReg(out, 0, constant.value)
					out = emitStoreLocal(out, state, name, 0, offset)
					continue
				}
				sourceType, err := state.getType(rhs.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				if sourceType.pointerTo != "" && (peekToken().Type == PLUS || peekToken().Type == MINUS) {
					op := nextToken().Type
					rhsOffset := nextToken()
					if declaredType.name != sourceType.name {
						return nil, nil, errors.New("implicit local type conversion is forbidden")
					}
					out, err = emitPointerArithmetic(out, rhs.Literal(src), op, rhsOffset, declaredType, state, src)
					if err != nil {
						return nil, nil, err
					}
					out = emitStoreLocal(out, state, name, 0, offset)
					if origin, exists := state.pointerOrigins[rhs.Literal(src)]; exists {
						state.pointerOrigins[name] = origin
					}
					continue
				}
				if sourceType.fields != nil || declaredType.fields != nil {
					if sourceType.name != declaredType.name || sourceType.fields == nil || declaredType.fields == nil {
						return nil, nil, errors.New("struct value copy requires matching struct types")
					}
					sourceOffset, err := state.getStackOffset(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					out = emitCopyStackRange(out, offset, sourceOffset, declaredType.size)
					continue
				}
				if sourceType.name != declaredType.name && !(sourceType.isString && declaredType.name == "ptr<u8>") && !compatibleMapHandles(sourceType, declaredType) {
					return nil, nil, errors.New("implicit local type conversion is forbidden")
				}
				sourceOffset, err := state.getStackOffset(rhs.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				out = emitMovStackToReg(out, 0, sourceOffset)
				out = emitStoreLocal(out, state, name, 0, offset)
				if sourceType.pointerTo != "" {
					if origin, exists := state.pointerOrigins[rhs.Literal(src)]; exists {
						state.pointerOrigins[name] = origin
					}
				}
				if sourceType.isString && declaredType.isString {
					out = emitMovStackToReg(out, regRDX, sourceOffset+8)
					out = emitMovRegToStack(out, regRDX, offset+8)
				}
			} else {
				return nil, nil, errors.New("let only supports immediate integers or peek() on RHS")
			}
			continue
		}

		if t.Type == IF {
			condition, parseErr := parseLogicalExpression(nextToken, peekToken, src)
			if parseErr != nil {
				return nil, nil, parseErr
			}
			if nextToken().Type != LBRACE {
				return nil, nil, errors.New("expected '{' after 'if' condition")
			}
			out, err = emitLogicalExpression(out, condition, state, funcTable, stringPool, src)
			if err != nil {
				return nil, nil, err
			}
			out = emitTestRegister(out, regRAX)
			patchIdx, updatedOut := emitCondJmp(out, 0x74)
			out = updatedOut

			bodyStart := len(out)
			ifStackOffset := state.stackOffset
			var ifLocals []string

			for {
				bodyTok := nextToken()
				if bodyTok.Type == EOF {
					return nil, nil, makeDiagnostic(src, f.filename, "Syntax", bodyTok.Start, "unclosed '{' in if block")
				}
				if bodyTok.Type == RBRACE {
					cleanupBlockLocals(state, ifLocals, ifStackOffset)
					break
				}
				if bodyTok.Type == SEMICOLON {
					continue
				}
				if bodyTok.Type == LET {
					var local string
					out, local, err = emitBlockLocalDeclaration(out, nextToken, peekToken, state, ifLocals, src)
					if err != nil {
						return nil, nil, err
					}
					ifLocals = append(ifLocals, local)
					continue
				}
				if bodyTok.Type == LBRACE {
					out, err = emitUntilBody(out, nextToken, peekToken, state, src, bodyCallContext{functions: funcTable, stringPool: stringPool})
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == WHILE {
					out, err = emitWhileLoop(out, nextToken, peekToken, state, src, bodyCallContext{functions: funcTable, stringPool: stringPool})
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == BREAK || bodyTok.Type == CONTINUE {
					out, err = emitLoopControlJump(out, state, bodyTok.Type)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == RETURN {
					value := nextToken()
					if value.Type == INT {
						integer, err := parseIntegerLiteral(value.Literal(src))
						if err != nil {
							return nil, nil, makeDiagnostic(src, f.filename, "Syntax", value.Start, "invalid integer return value")
						}
						out = emitMovImm64ToReg(out, regRAX, integer)
					} else if value.Type == IDENT {
						out, err = emitLoadValue(out, value, regRAX, state, src)
						if err != nil {
							return nil, nil, err
						}
					} else {
						return nil, nil, makeDiagnostic(src, f.filename, "Syntax", value.Start, "expected return value")
					}
					out = EmitEpilogue(out, state.pinnedRegisters...)
					continue
				}
				if bodyTok.Type == UNSAFE {
					return nil, nil, errors.New("unsafe blocks must start at function scope")
				}
				if bodyTok.Type == FIBER {
					out, err = emitFiberBlock(out, nextToken, state, funcTable, stringPool, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == YIELD {
					if !state.fiberEnabled {
						return nil, nil, errors.New("yield requires a fiber-enabled function")
					}
					out = emitYield(out, state)
					continue
				}
				if bodyTok.Type == FOR {
					out, err = emitForUntil(out, nextToken, peekToken, state, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == IDENT && bodyTok.Literal(src) == "file" && peekToken().Type == DOT {
					out, _, err = emitFileIOChain(out, nextToken, peekToken, state, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == IDENT && (bodyTok.Literal(src) == "asm" || bodyTok.Literal(src) == "raw") {
					if unsafeDepth == 0 {
						return nil, nil, errors.New("asm/raw is only allowed inside unsafe blocks")
					}
					opcodes, err := emitInlineOpcodes(nextToken, src)
					if err != nil {
						return nil, nil, err
					}
					out = append(out, opcodes...)
					continue
				}

				if bodyTok.Type == IDENT {
					name := bodyTok.Literal(src)
					if name == "assert" {
						out, err = emitAssertStatement(out, nextToken, peekToken, state, src, funcTable, bodyTok.Start)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					if name == "print" {
						out, err = emitPrintCall(out, nextToken, state, src)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					if name == "out8" || name == "in8" || name == "syscall" {
						if name == "syscall" && unsafeDepth == 0 {
							return nil, nil, errors.New("syscall is only allowed inside unsafe blocks")
						}
						if nextToken().Type != LPAREN {
							return nil, nil, errors.New("expected '(' after " + name)
						}
						args, err := parseBuiltinArgs(nextToken, src)
						if err != nil {
							return nil, nil, err
						}
						out, err = emitBuiltinCall(out, name, args, state)
						if err != nil {
							return nil, nil, err
						}
						out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, src)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					offset, err := state.getStackOffset(name)
					if err != nil {
						return nil, nil, err
					}
					assignOp := nextToken()
					if assignOp.Type == ASSIGN {
						if err := state.requireMutable(name); err != nil {
							return nil, nil, err
						}
						rhs := nextToken()
						if rhs.Type == INT {
							v, _ := strconv.ParseUint(rhs.Literal(src), 10, 64)
							out = emitMovImm64ToReg(out, 0, v)
							out = emitStoreLocal(out, state, name, 0, offset)
						}
					} else if assignOp.Type == PLUS_ASSIGN || assignOp.Type == MINUS_ASSIGN {
						if err := state.requireMutable(name); err != nil {
							return nil, nil, err
						}
						rhs := nextToken()
						if rhs.Type == INT {
							v, _ := strconv.ParseUint(rhs.Literal(src), 10, 64)
							out = emitMovStackToReg(out, 0, offset)
							if assignOp.Type == PLUS_ASSIGN {
								out = emitAddImm64ToReg(out, 0, v)
							} else {
								out = emitSubImm64ToReg(out, 0, v)
							}
							out = emitStoreLocal(out, state, name, 0, offset)
						}
					}
					continue
				}
				literal := bodyTok.Literal(src)
				if literal == "" {
					literal = bodyTok.Type.String()
				}
				return nil, nil, makeDiagnostic(src, f.filename, "Syntax", bodyTok.Start, "unexpected token '"+literal+"' in if block")
			}

			bodyLen := len(out) - bodyStart
			if peekToken().Type == IDENT && peekToken().Literal(src) == "else" {
				if bodyLen+2 > 127 {
					return nil, nil, errors.New("body of 'if' is too large for short jump (max 125 bytes with else)")
				}
				out = append(out, 0xEB, 0x00)
				jumpOverElse := len(out) - 1
				out[patchIdx] = byte(bodyLen + 2)
				nextToken()
				if nextToken().Type != LBRACE {
					return nil, nil, errors.New("expected '{' after else")
				}
				elseStart := len(out)
				elseStackOffset := state.stackOffset
				var elseLocals []string
				for {
					bodyTok := nextToken()
					if bodyTok.Type == RBRACE {
						cleanupBlockLocals(state, elseLocals, elseStackOffset)
						break
					}
					if bodyTok.Type == EOF {
						return nil, nil, makeDiagnostic(src, f.filename, "Syntax", bodyTok.Start, "unclosed '{' in else block")
					}
					if bodyTok.Type == SEMICOLON {
						continue
					}
					if bodyTok.Type == LET {
						var local string
						out, local, err = emitBlockLocalDeclaration(out, nextToken, peekToken, state, elseLocals, src)
						if err != nil {
							return nil, nil, err
						}
						elseLocals = append(elseLocals, local)
						continue
					}
					if bodyTok.Type == LBRACE {
						out, err = emitUntilBody(out, nextToken, peekToken, state, src, bodyCallContext{functions: funcTable, stringPool: stringPool})
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					if bodyTok.Type == BREAK || bodyTok.Type == CONTINUE {
						out, err = emitLoopControlJump(out, state, bodyTok.Type)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					if bodyTok.Type == RETURN {
						value := nextToken()
						if value.Type == INT {
							integer, err := parseIntegerLiteral(value.Literal(src))
							if err != nil {
								return nil, nil, makeDiagnostic(src, f.filename, "Syntax", value.Start, "invalid integer return value")
							}
							out = emitMovImm64ToReg(out, regRAX, integer)
						} else if value.Type == IDENT {
							out, err = emitLoadValue(out, value, regRAX, state, src)
							if err != nil {
								return nil, nil, err
							}
						} else {
							return nil, nil, makeDiagnostic(src, f.filename, "Syntax", value.Start, "expected return value")
						}
						out = EmitEpilogue(out, state.pinnedRegisters...)
						continue
					}
					if bodyTok.Type != IDENT {
						literal := bodyTok.Literal(src)
						if literal == "" {
							literal = bodyTok.Type.String()
						}
						return nil, nil, makeDiagnostic(src, f.filename, "Syntax", bodyTok.Start, "unexpected token '"+literal+"' in else block")
					}
					name := bodyTok.Literal(src)
					if name == "assert" {
						out, err = emitAssertStatement(out, nextToken, peekToken, state, src, funcTable, bodyTok.Start)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					offset, err := state.getStackOffset(name)
					if err != nil {
						return nil, nil, err
					}
					assignOp := nextToken()
					if assignOp.Type == ASSIGN {
						if err := state.requireMutable(name); err != nil {
							return nil, nil, err
						}
						rhs := nextToken()
						if rhs.Type != INT {
							return nil, nil, errors.New("else assignment requires an integer literal")
						}
						value, err := parseIntegerLiteral(rhs.Literal(src))
						if err != nil {
							return nil, nil, errors.New("invalid integer literal in else assignment")
						}
						valueType, err := state.getType(name)
						if err != nil || !integerFitsType(value, valueType) {
							return nil, nil, errors.New("else assignment literal does not fit variable type")
						}
						out = emitMovImm64ToReg(out, 0, value)
						out = emitStoreLocal(out, state, name, 0, offset)
					} else {
						return nil, nil, errors.New("else block currently supports direct assignments only")
					}
				}
				elseLen := len(out) - elseStart
				if elseLen > 127 {
					return nil, nil, errors.New("else body is too large for short jump (max 127 bytes)")
				}
				out[jumpOverElse] = byte(elseLen)
			} else {
				if bodyLen > 127 {
					return nil, nil, errors.New("body of 'if' is too large for short jump (max 127 bytes)")
				}
				out[patchIdx] = byte(bodyLen)
			}
			continue
		}

		if t.Type == REPEAT {
			out, err = emitRepeat(out, nextToken, peekToken, state, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == FOR {
			out, err = emitForUntil(out, nextToken, peekToken, state, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == FIBER {
			out, err = emitFiberBlock(out, nextToken, state, funcTable, stringPool, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == YIELD {
			if !state.fiberEnabled {
				return nil, nil, errors.New("yield requires a fiber-enabled function")
			}
			out = emitYield(out, state)
			continue
		}

		if t.Type == WHILE {
			firstConditionToken := nextToken()
			condition, err := parseLogicalExpressionFrom(firstConditionToken, nextToken, peekToken, src)
			if err != nil {
				return nil, nil, err
			}
			if nextToken().Type != LBRACE {
				return nil, nil, errors.New("expected '{' after while condition")
			}

			loopStartOffset := len(out)
			out, err = emitLogicalExpression(out, condition, state, funcTable, stringPool, src)
			if err != nil {
				return nil, nil, err
			}
			out = emitTestRegister(out, regRAX)

			jzOffsetInCode := len(out)
			out = append(out, 0x0F, 0x84, 0x00, 0x00, 0x00, 0x00)

			loopContext := &loopControl{}
			state.loopStack = append(state.loopStack, loopContext)
			whileStackOffset := state.stackOffset
			var whileLocals []string
			for {
				bodyTok := nextToken()
				if bodyTok.Type == EOF {
					return nil, nil, makeDiagnostic(src, f.filename, "Syntax", bodyTok.Start, "unclosed '{' in while loop")
				}
				if bodyTok.Type == RBRACE {
					cleanupBlockLocals(state, whileLocals, whileStackOffset)
					break
				}
				if bodyTok.Type == SEMICOLON {
					continue
				}
				if bodyTok.Type == LET {
					var local string
					out, local, err = emitBlockLocalDeclaration(out, nextToken, peekToken, state, whileLocals, src)
					if err != nil {
						return nil, nil, err
					}
					whileLocals = append(whileLocals, local)
					continue
				}
				if bodyTok.Type == LBRACE {
					out, err = emitUntilBody(out, nextToken, peekToken, state, src, bodyCallContext{functions: funcTable, stringPool: stringPool})
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == WHILE {
					out, err = emitWhileLoop(out, nextToken, peekToken, state, src, bodyCallContext{functions: funcTable, stringPool: stringPool})
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == BREAK || bodyTok.Type == CONTINUE {
					out, err = emitLoopControlJump(out, state, bodyTok.Type)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == RETURN {
					value := nextToken()
					if value.Type == INT {
						integer, err := parseIntegerLiteral(value.Literal(src))
						if err != nil {
							return nil, nil, makeDiagnostic(src, f.filename, "Syntax", value.Start, "invalid integer return value")
						}
						out = emitMovImm64ToReg(out, regRAX, integer)
					} else if value.Type == IDENT {
						out, err = emitLoadValue(out, value, regRAX, state, src)
						if err != nil {
							return nil, nil, err
						}
					} else {
						return nil, nil, makeDiagnostic(src, f.filename, "Syntax", value.Start, "expected return value")
					}
					out = EmitEpilogue(out, state.pinnedRegisters...)
					continue
				}
				if bodyTok.Type == UNSAFE {
					return nil, nil, errors.New("unsafe blocks must start at function scope")
				}
				if bodyTok.Type == FIBER {
					out, err = emitFiberBlock(out, nextToken, state, funcTable, stringPool, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == YIELD {
					if !state.fiberEnabled {
						return nil, nil, errors.New("yield requires a fiber-enabled function")
					}
					out = emitYield(out, state)
					continue
				}
				if bodyTok.Type == FOR {
					out, err = emitForUntil(out, nextToken, peekToken, state, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == IDENT && bodyTok.Literal(src) == "file" && peekToken().Type == DOT {
					out, _, err = emitFileIOChain(out, nextToken, peekToken, state, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}
				if bodyTok.Type == IDENT && (bodyTok.Literal(src) == "asm" || bodyTok.Literal(src) == "raw") {
					if unsafeDepth == 0 {
						return nil, nil, errors.New("asm/raw is only allowed inside unsafe blocks")
					}
					opcodes, err := emitInlineOpcodes(nextToken, src)
					if err != nil {
						return nil, nil, err
					}
					out = append(out, opcodes...)
					continue
				}

				if bodyTok.Type == IDENT && bodyTok.Literal(src) == "print" {
					var err error
					out, err = emitPrintCall(out, nextToken, state, src)
					if err != nil {
						return nil, nil, err
					}
					continue
				}

				if bodyTok.Type == IDENT {
					name := bodyTok.Literal(src)
					if name == "assert" {
						out, err = emitAssertStatement(out, nextToken, peekToken, state, src, funcTable, bodyTok.Start)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					if name == "out8" || name == "in8" || name == "syscall" {
						if name == "syscall" && unsafeDepth == 0 {
							return nil, nil, errors.New("syscall is only allowed inside unsafe blocks")
						}
						if nextToken().Type != LPAREN {
							return nil, nil, errors.New("expected '(' after " + name)
						}
						args, err := parseBuiltinArgs(nextToken, src)
						if err != nil {
							return nil, nil, err
						}
						out, err = emitBuiltinCall(out, name, args, state)
						if err != nil {
							return nil, nil, err
						}
						out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, src)
						if err != nil {
							return nil, nil, err
						}
						continue
					}
					offset, err := state.getStackOffset(name)
					if err != nil {
						return nil, nil, err
					}

					assignOp := nextToken()
					if assignOp.Type == ASSIGN {
						if err := state.requireMutable(name); err != nil {
							return nil, nil, err
						}
						rhs := nextToken()
						if rhs.Type == INT {
							v, _ := strconv.ParseUint(rhs.Literal(src), 10, 64)
							out = emitMovImm64ToReg(out, 0, v)
							out = emitStoreLocal(out, state, name, 0, offset)
						} else if rhs.Type == IDENT && rhs.Literal(src) == "in8" {
							if nextToken().Type != LPAREN {
								return nil, nil, errors.New("expected '(' after in8")
							}
							args, err := parseBuiltinArgs(nextToken, src)
							if err != nil {
								return nil, nil, err
							}
							out, err = emitBuiltinCall(out, "in8", args, state)
							if err != nil {
								return nil, nil, err
							}
							out = emitStoreLocal(out, state, name, 0, offset)
						} else if rhs.Type == IDENT && rhs.Literal(src) == "syscall" {
							if nextToken().Type != LPAREN {
								return nil, nil, errors.New("expected '(' after syscall")
							}
							args, err := parseBuiltinArgs(nextToken, src)
							if err != nil {
								return nil, nil, err
							}
							out, err = emitBuiltinCall(out, "syscall", args, state)
							if err != nil {
								return nil, nil, err
							}
							out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, src)
							if err != nil {
								return nil, nil, err
							}
							out = emitStoreLocal(out, state, name, regRAX, offset)
						} else if rhs.Type == IDENT && peekToken().Type == LPAREN {
							functionName := rhs.Literal(src)
							callee, exists := funcTable[functionName]
							if !exists || len(callee.ReturnTypes) != 1 || callee.ReturnTypes[0].name != state.varTypes[name].name {
								return nil, nil, errors.New("while assignment call must return the destination type")
							}
							arguments, err := parseFunctionCallArguments(nextToken, src, nil)
							if err != nil {
								return nil, nil, err
							}
							var callRelocs []Relocation
							out, callRelocs, err = emitResolvedFunctionCall(out, functionName, arguments, state, funcTable, stringPool, src)
							if err != nil {
								return nil, nil, err
							}
							relocs = append(relocs, callRelocs...)
							out = emitStoreLocal(out, state, name, regRAX, offset)
						}
					} else if assignOp.Type == PLUS_ASSIGN || assignOp.Type == MINUS_ASSIGN {
						if err := state.requireMutable(name); err != nil {
							return nil, nil, err
						}
						rhs := nextToken()
						if rhs.Type == INT {
							v, _ := strconv.ParseUint(rhs.Literal(src), 10, 64)
							out = emitMovStackToReg(out, 0, offset)
							if assignOp.Type == PLUS_ASSIGN {
								out = emitAddImm64ToReg(out, 0, v)
							} else {
								out = emitSubImm64ToReg(out, 0, v)
							}
							out = emitStoreLocal(out, state, name, 0, offset)
						}
					}
					continue
				}
				literal := bodyTok.Literal(src)
				if literal == "" {
					literal = bodyTok.Type.String()
				}
				return nil, nil, makeDiagnostic(src, f.filename, "Syntax", bodyTok.Start, "unexpected token '"+literal+"' in while loop")
			}

			out = append(out, 0xE9)
			jmpAddrOffset := len(out)
			out = append(out, 0x00, 0x00, 0x00, 0x00)

			currentLen := len(out)
			dispBack := int32(loopStartOffset - currentLen)
			out[jmpAddrOffset] = byte(dispBack)
			out[jmpAddrOffset+1] = byte(dispBack >> 8)
			out[jmpAddrOffset+2] = byte(dispBack >> 16)
			out[jmpAddrOffset+3] = byte(dispBack >> 24)

			loopEndOffset := len(out)
			dispForward := int32(loopEndOffset - (jzOffsetInCode + 6))
			out[jzOffsetInCode+2] = byte(dispForward)
			out[jzOffsetInCode+3] = byte(dispForward >> 8)
			out[jzOffsetInCode+4] = byte(dispForward >> 16)
			out[jzOffsetInCode+5] = byte(dispForward >> 24)
			patchLoopControl(out, loopContext, loopEndOffset, loopStartOffset)
			state.loopStack = state.loopStack[:len(state.loopStack)-1]

			continue
		}

		if t.Type == IDENT && t.Literal(src) == "print" {
			var err error
			out, err = emitPrintCall(out, nextToken, state, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}
		if t.Type == IDENT && t.Literal(src) == "assert" {
			out, err = emitAssertStatement(out, nextToken, peekToken, state, src, funcTable, t.Start)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == IDENT && t.Literal(src) == "file" && peekToken().Type == DOT {
			var err error
			out, _, err = emitFileIOChain(out, nextToken, peekToken, state, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == IDENT && (t.Literal(src) == "out8" || t.Literal(src) == "in8" || t.Literal(src) == "syscall") {
			name := t.Literal(src)
			if name == "syscall" && unsafeDepth == 0 {
				return nil, nil, errors.New("syscall is only allowed inside unsafe blocks")
			}
			if nextToken().Type != LPAREN {
				return nil, nil, errors.New("expected '(' after " + name)
			}
			args, err := parseBuiltinArgs(nextToken, src)
			if err != nil {
				return nil, nil, err
			}
			out, err = emitBuiltinCall(out, name, args, state)
			if err != nil {
				return nil, nil, err
			}
			out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, src)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == IDENT && t.Literal(src) == "poke" {
			if unsafeDepth == 0 {
				return nil, nil, errors.New("poke is only allowed inside unsafe blocks")
			}
			out, err = emitPokeCall(out, nextToken, src, state)
			if err != nil {
				return nil, nil, err
			}
			continue
		}

		if t.Type == IDENT && peekToken().Type == DOT && state.declared[t.Literal(src)] {
			receiverType, typeErr := state.getType(t.Literal(src))
			if typeErr != nil {
				return nil, nil, typeErr
			}
			nextToken()
			method := nextToken()
			if method.Type != IDENT {
				return nil, nil, errors.New("expected method name after '.'")
			}
			if receiverType.fields != nil {
				field, exists := findStructField(receiverType, method.Literal(src))
				if !exists {
					return nil, nil, errors.New("unknown struct field: " + method.Literal(src))
				}
				fieldOffset, err := state.getStackOffset(t.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				operation := nextToken()
				if operation.Type != ASSIGN && operation.Type != PLUS_ASSIGN && operation.Type != MINUS_ASSIGN {
					return nil, nil, errors.New("struct field access requires an assignment in statement position")
				}
				if err := state.requireMutable(t.Literal(src)); err != nil {
					return nil, nil, err
				}
				fieldAddress := fieldOffset + field.offset
				if operation.Type != ASSIGN {
					if field.typeOf != "u64" {
						return nil, nil, errors.New("compound struct field assignment currently requires u64")
					}
					out = emitMovStackToReg(out, regRAX, fieldAddress)
				}
				rhs := nextToken()
				if rhs.Type == IDENT && operation.Type == ASSIGN {
					rhsType, err := state.getType(rhs.Literal(src))
					if err != nil || rhsType.name != field.typeOf {
						return nil, nil, errors.New("struct field assignment requires a matching typed local")
					}
					rhsOffset, err := state.getStackOffset(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					out = emitCopyStackRange(out, fieldAddress, rhsOffset, field.size)
					continue
				}
				if rhs.Type != INT {
					return nil, nil, errors.New("struct field assignment requires an integer literal")
				}
				value, err := parseIntegerLiteral(rhs.Literal(src))
				if err != nil || !integerFitsType(value, typeLayout{name: field.typeOf, size: field.size}) {
					return nil, nil, errors.New("struct field assignment literal does not fit field type")
				}
				if operation.Type == ASSIGN {
					out = emitMovImm64ToReg(out, regRAX, value)
				} else if operation.Type == PLUS_ASSIGN {
					out = emitAddImm64ToReg(out, regRAX, value)
				} else {
					out = emitSubImm64ToReg(out, regRAX, value)
				}
				out = emitMovRegToStack(out, regRAX, fieldAddress)
				continue
			}
			owner := collectionMethodOwner(receiverType)
			functionName := owner + "." + method.Literal(src)
			arguments, callErr := parseFunctionCallArguments(nextToken, src, nil)
			if callErr != nil {
				return nil, nil, callErr
			}
			callee, exists := funcTable[functionName]
			if !exists {
				return nil, nil, errors.New("undefined function call: " + functionName)
			}
			if len(callee.ArgTypes) == len(arguments)+1 && callee.ArgTypes[0].name == receiverType.name {
				arguments = append([]Token{t}, arguments...)
			}
			var callRelocs []Relocation
			out, callRelocs, callErr = emitResolvedFunctionCall(out, functionName, arguments, state, funcTable, stringPool, src)
			if callErr != nil {
				return nil, nil, callErr
			}
			relocs = append(relocs, callRelocs...)
			continue
		}

		if t.Type == IDENT {
			name := t.Literal(src)
			offset, err := state.getStackOffset(name)
			if err != nil {
				return nil, nil, err
			}
			targetType, err := state.getType(name)
			if err != nil {
				return nil, nil, err
			}

			op := nextToken()
			if op.Type == ASSIGN {
				if err := state.requireMutable(name); err != nil {
					return nil, nil, err
				}
				rhs := nextToken()
				if rhs.Type == FLOAT || rhs.Type == LPAREN || peekToken().Type == AS || arithmeticPrecedence(peekToken().Type) != 0 && isNumericArithmeticStart(rhs, state, src) {
					var resultType typeLayout
					out, resultType, err = compileArithmeticExpression(out, rhs, nextToken, peekToken, state, src, unsafeDepth > 0)
					if err != nil {
						return nil, nil, err
					}
					if resultType.name != targetType.name {
						return nil, nil, errors.New("arithmetic result type does not match assignment target")
					}
					if resultType.name == "f32" {
						out = emitMovXmmToStack(out, 0, offset)
					} else {
						out = emitStoreLocal(out, state, name, regRAX, offset)
					}
				} else if rhs.Type == INT {
					v, err := parseIntegerLiteral(rhs.Literal(src))
					if err != nil || !integerFitsType(v, targetType) {
						return nil, nil, errors.New("integer assignment does not fit type " + targetType.name)
					}
					if targetType.size == 1 {
						out = emitMovImm8ToReg(out, regRAX, byte(v))
					} else {
						out = emitMovImm64ToReg(out, regRAX, v)
					}
					out = emitStoreLocal(out, state, name, 0, offset)
				} else if rhs.Type == IDENT && rhs.Literal(src) == "syscall" {
					if nextToken().Type != LPAREN {
						return nil, nil, errors.New("expected '(' after syscall")
					}
					args, err := parseBuiltinArgs(nextToken, src)
					if err != nil {
						return nil, nil, err
					}
					out, err = emitBuiltinCall(out, "syscall", args, state)
					if err != nil {
						return nil, nil, err
					}
					out, err = emitOptionalIOErrorHandler(out, nextToken, peekToken, state, src)
					if err != nil {
						return nil, nil, err
					}
					out = emitStoreLocal(out, state, name, regRAX, offset)
				} else if rhs.Type == IDENT && rhs.Literal(src) == "in8" {
					if targetType.name != "u8" {
						return nil, nil, errors.New("in8 result type is u8")
					}
					if nextToken().Type != LPAREN {
						return nil, nil, errors.New("expected '(' after in8")
					}
					args, err := parseBuiltinArgs(nextToken, src)
					if err != nil {
						return nil, nil, err
					}
					out, err = emitBuiltinCall(out, "in8", args, state)
					if err != nil {
						return nil, nil, err
					}

					out = emitStoreLocal(out, state, name, 0, offset)

				} else if rhs.Type == IDENT && (rhs.Literal(src) == "peek" || rhs.Literal(src) == "deref") {
					if unsafeDepth == 0 {
						return nil, nil, errors.New("dereference is only allowed inside unsafe blocks")
					}
					if nextToken().Type != LPAREN {
						return nil, nil, errors.New("expected '(' after dereference")
					}
					address := nextToken()
					if address.Type != IDENT || nextToken().Type != RPAREN {
						return nil, nil, errors.New("dereference requires one typed pointer argument")
					}
					var valueType typeLayout
					out, valueType, err = emitPointerLoad(out, address.Literal(src), state)
					if err != nil {
						return nil, nil, err
					}
					if targetType.name != valueType.name {
						return nil, nil, errors.New("dereference result type does not match destination")
					}
					out = emitStoreLocal(out, state, name, 0, offset)
				} else if rhs.Type == IDENT {
					sourceType, err := state.getType(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					if sourceType.name != targetType.name {
						return nil, nil, errors.New("implicit assignment conversion is forbidden")
					}
					rhsOffset, err := state.getStackOffset(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					out = emitLoadLocal(out, state, rhs.Literal(src), regRAX, rhsOffset)
					out = emitStoreLocal(out, state, name, regRAX, offset)
					if targetType.pointerTo != "" {
						if origin, exists := state.pointerOrigins[rhs.Literal(src)]; exists {
							state.pointerOrigins[name] = origin
						} else {
							delete(state.pointerOrigins, name)
						}
					}
				}
			} else if op.Type == PLUS_ASSIGN || op.Type == MINUS_ASSIGN {
				if err := state.requireMutable(name); err != nil {
					return nil, nil, err
				}
				rhs := nextToken()
				if rhs.Type == INT {
					v, err := parseIntegerLiteral(rhs.Literal(src))
					if err != nil || !integerFitsType(v, targetType) {
						return nil, nil, errors.New("arithmetic literal does not fit type " + targetType.name)
					}
					out = emitLoadLocal(out, state, name, regRAX, offset)
					if targetType.size == 1 {
						if op.Type == PLUS_ASSIGN {
							out = emitAddImm8ToReg(out, regRAX, byte(v))
						} else {
							out = emitSubImm8ToReg(out, regRAX, byte(v))
						}
						out = emitMovzxByteRegToReg(out, regRAX, regRAX)
					} else if op.Type == PLUS_ASSIGN {
						out = emitAddImm64ToReg(out, regRAX, v)
					} else {
						out = emitSubImm64ToReg(out, regRAX, v)
					}
					out = emitStoreLocal(out, state, name, regRAX, offset)
				} else if rhs.Type == IDENT {
					rhsType, err := state.getType(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					if rhsType.name != targetType.name {
						return nil, nil, errors.New("implicit arithmetic conversion is forbidden")
					}
					rOffset, err := state.getStackOffset(rhs.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					out = emitLoadLocal(out, state, name, regRAX, offset)
					out = emitLoadLocal(out, state, rhs.Literal(src), regRCX, rOffset)
					if targetType.size == 1 {
						if op.Type == PLUS_ASSIGN {
							out = emitAddReg8ToReg8(out, regRCX, regRAX)
						} else {
							out = emitSubReg8ToReg8(out, regRCX, regRAX)
						}
						out = emitMovzxByteRegToReg(out, regRAX, regRAX)
					} else if op.Type == PLUS_ASSIGN {
						out = emitAddRegToReg(out, regRCX, regRAX)
					} else {
						out = emitSubRegToReg(out, regRCX, regRAX)
					}
					out = emitStoreLocal(out, state, name, regRAX, offset)
				}
			}
			continue
		}

		if t.Type == RETURN {
			nxt := nextToken()
			if nxt.Type == IDENT && nxt.Literal(src) == f.name && peekToken().Type == LPAREN {
				if len(f.returnTypes) != 1 || f.returnTypes[0].isString || f.returnTypes[0].fields != nil || f.returnTypes[0].pointerTo == "" && f.returnTypes[0].name != "f32" && !isIntegerArithmeticType(f.returnTypes[0]) {
					return nil, nil, errors.New("tail-call optimization requires one scalar or pointer return value")
				}
				arguments, callErr := parseFunctionCallArguments(nextToken, src, nil)
				if callErr != nil || len(arguments) != len(f.args) || len(arguments) > len(abiArgRegs) {
					return nil, nil, errors.New("self tail call argument count is invalid")
				}
			integerRegister := 0
			sseRegister := 0
				for index, argument := range arguments {
					expected := f.argTypes[index]
					if expected.isString || expected.fields != nil || argument.Type != IDENT && argument.Type != INT {
						return nil, nil, errors.New("self tail calls require scalar integer, f32, or pointer arguments")
					}
					if expected.name == "f32" {
						if argument.Type != IDENT {
							return nil, nil, errors.New("f32 tail-call arguments require f32 locals")
						}
						actual, typeErr := state.getType(argument.Literal(src))
						if typeErr != nil || actual.name != "f32" || sseRegister >= 8 {
							return nil, nil, errors.New("tail-call f32 argument type mismatch")
						}
						offset, offsetErr := state.getStackOffset(argument.Literal(src))
						if offsetErr != nil {
							return nil, nil, offsetErr
						}
						out = emitMovStackToXmm(out, sseRegister, offset)
						sseRegister++
						continue
					}
					if argument.Type == INT {
						value, parseErr := parseIntegerLiteral(argument.Literal(src))
						if parseErr != nil || !integerFitsType(value, expected) {
							return nil, nil, errors.New("tail-call integer argument does not fit parameter type")
						}
					} else if constant, exists := state.getConstant(argument.Literal(src)); exists {
						if constant.typeOf.name != expected.name {
							return nil, nil, errors.New("tail-call argument type mismatch")
						}
					} else if actual, typeErr := state.getType(argument.Literal(src)); typeErr != nil || actual.name != expected.name {
						return nil, nil, errors.New("tail-call argument type mismatch")
					}
					if integerRegister >= len(abiArgRegs) {
						return nil, nil, errors.New("tail-call arguments exceed System V integer registers")
					}
					out, err = emitLoadValue(out, argument, abiArgRegs[integerRegister], state, src)
					if err != nil {
						return nil, nil, err
					}
					integerRegister++
				}
				integerRegister = 0
				sseRegister = 0
				for index, argumentName := range f.args {
					if f.argTypes[index].name == "f32" {
						out = emitMovXmmToStack(out, sseRegister, state.vars[argumentName])
						sseRegister++
					} else {
						out = emitMovRegToStack(out, abiArgRegs[integerRegister], state.vars[argumentName])
						integerRegister++
					}
				}
				var restart int
				out, restart = emitRel32Branch(out, 0xE9)
				patchRel32(out, restart, state.functionBodyOffset)
				continue
			}
			if nxt.Type == FLOAT || nxt.Type == LPAREN || nxt.Type == TILDE || peekToken().Type == AS || arithmeticPrecedence(peekToken().Type) != 0 && isNumericArithmeticStart(nxt, state, src) {
				if len(f.returnTypes) != 1 {
					if len(f.returnTypes) != 0 {
						return nil, nil, errors.New("arithmetic return expression requires one declared return type")
					}
				}
				var resultType typeLayout
				out, resultType, err = compileArithmeticExpression(out, nxt, nextToken, peekToken, state, src, unsafeDepth > 0)
				if err != nil {
					return nil, nil, err
				}
				if len(f.returnTypes) == 1 && resultType.name != f.returnTypes[0].name {
					return nil, nil, errors.New("arithmetic return type does not match function return type")
				}
				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}
			if len(f.returnTypes) == 1 && f.returnTypes[0].isString && peekToken().Type == COMMA {
				if nxt.Type != IDENT {
					return nil, nil, errors.New("str return requires a pointer local and a length")
				}
				pointerType, err := state.getType(nxt.Literal(src))
				if err != nil || (pointerType.pointerTo != "u8" && !pointerType.isString) {
					return nil, nil, errors.New("str return pointer must be ptr<u8> or str")
				}
				out, err = emitLoadValue(out, nxt, regRAX, state, src)
				if err != nil {
					return nil, nil, err
				}
				nextToken()
				length := nextToken()
				if length.Type == INT {
					value, parseErr := parseIntegerLiteral(length.Literal(src))
					if parseErr != nil {
						return nil, nil, errors.New("invalid str return length")
					}
					out = emitMovImm64ToReg(out, regRDX, value)
				} else if length.Type == IDENT {
					lengthType, typeErr := state.getType(length.Literal(src))
					if typeErr != nil || lengthType.name != "u64" {
						return nil, nil, errors.New("str return length must have type u64")
					}
					out, err = emitLoadValue(out, length, regRDX, state, src)
					if err != nil {
						return nil, nil, err
					}
				} else {
					return nil, nil, errors.New("str return requires a u64 length")
				}
				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}
			if len(f.returnTypes) == 1 && f.returnTypes[0].name == "f32" {
				if nxt.Type != IDENT {
					return nil, nil, errors.New("f32 return requires an f32 local")
				}
				sourceType, err := state.getType(nxt.Literal(src))
				if err != nil || sourceType.name != "f32" {
					return nil, nil, errors.New("f32 return value does not match function return type")
				}
				sourceOffset, err := state.getStackOffset(nxt.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				out = emitMovStackToXmm(out, 0, sourceOffset)
				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}
			if len(f.returnTypes) == 1 && f.returnTypes[0].fields != nil && !abiValueUsesMemory(f.returnTypes[0], state.structs) {
				if nxt.Type != IDENT {
					return nil, nil, errors.New("small struct return requires a struct local")
				}
				sourceType, err := state.getType(nxt.Literal(src))
				if err != nil || sourceType.name != f.returnTypes[0].name || sourceType.fields == nil {
					return nil, nil, errors.New("small struct return value does not match function return type")
				}
				sourceOffset, err := state.getStackOffset(nxt.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				classes, memory := classifyABIValue(sourceType, state.structs)
				if memory {
					return nil, nil, errors.New("small struct return has invalid ABI classification")
				}
				returnRegisters := []int{regRAX, regRDX}
				registerIndex := 0
				sseRegisterIndex := 0
				for classIndex, class := range classes {
					switch class {
					case abiIntegerClass:
						if registerIndex >= len(returnRegisters) {
							return nil, nil, errors.New("small struct return exceeds System V integer return registers")
						}
						out = emitMovStackToReg(out, returnRegisters[registerIndex], sourceOffset+classIndex*8)
						registerIndex++
					case abiSSEClass:
						out = emitMovStackToXmm(out, sseRegisterIndex, sourceOffset+classIndex*8)
						sseRegisterIndex++
					default:
						return nil, nil, errors.New("small struct return has unsupported System V register class")
					}
				}
				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}
			if len(f.returnTypes) == 1 && f.returnTypes[0].fields != nil && abiValueUsesMemory(f.returnTypes[0], state.structs) {
				if nxt.Type != IDENT {
					return nil, nil, errors.New("large struct return requires a struct local")
				}
				sourceType, err := state.getType(nxt.Literal(src))
				if err != nil || sourceType.name != f.returnTypes[0].name || sourceType.fields == nil {
					return nil, nil, errors.New("large struct return value does not match function return type")
				}
				sourceOffset, err := state.getStackOffset(nxt.Literal(src))
				if err != nil {
					return nil, nil, err
				}
				out = emitMovStackToReg(out, regRDI, state.structReturnOffset)
				out = emitCopyStackToBaseRange(out, regRDI, 0, sourceOffset, sourceType.size)
				out = emitMovRegToReg(out, regRDI, regRAX)
				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}
			if len(f.returnTypes) == 2 && peekToken().Type == COMMA {
				if f.returnTypes[0].isString || (f.returnTypes[1].name != "str" && f.returnTypes[1].size > 8) {
					return nil, nil, errors.New("tuple return layout is unsupported")
				}
				if nxt.Type == INT {
					value, err := parseIntegerLiteral(nxt.Literal(src))
					if err != nil || !integerFitsType(value, f.returnTypes[0]) {
						return nil, nil, errors.New("first tuple return value does not match its declared type")
					}
					out = emitMovImm64ToReg(out, regRAX, value)
				} else if nxt.Type == IDENT {
					valueType, err := state.getType(nxt.Literal(src))
					if err != nil || valueType.name != f.returnTypes[0].name {
						return nil, nil, errors.New("first tuple return value does not match its declared type")
					}
					out, err = emitLoadValue(out, nxt, regRAX, state, src)
					if err != nil {
						return nil, nil, err
					}
				} else {
					return nil, nil, errors.New("unsupported first tuple return value")
				}
				nextToken()
				second := nextToken()
				if f.returnTypes[1].isString {
					if second.Type == STRING {
						out = emitMovRegToReg(out, regRAX, regR10)
						out = emitStaticStringAddress(out, state, second.Literal(src))
						out = emitMovRegToReg(out, regRAX, regRDX)
						out = emitMovImm64ToReg(out, regRCX, uint64(len(parseStringLiteral(second.Literal(src)))))
						out = emitMovRegToReg(out, regR10, regRAX)
					} else if second.Type == IDENT {
						valueType, err := state.getType(second.Literal(src))
						if err != nil || !valueType.isString {
							return nil, nil, errors.New("second tuple return value must be str")
						}
						offset, err := state.getStackOffset(second.Literal(src))
						if err != nil {
							return nil, nil, err
						}
						out = emitMovStackToReg(out, regRDX, offset)
						out = emitMovStackToReg(out, regRCX, offset+8)
					} else {
						return nil, nil, errors.New("second tuple return value must be str")
					}
				} else if second.Type == INT {
					value, err := parseIntegerLiteral(second.Literal(src))
					if err != nil || !integerFitsType(value, f.returnTypes[1]) {
						return nil, nil, errors.New("second tuple return value does not match its declared type")
					}
					out = emitMovImm64ToReg(out, regRDX, value)
				} else if second.Type == IDENT {
					valueType, err := state.getType(second.Literal(src))
					if err != nil || valueType.name != f.returnTypes[1].name {
						return nil, nil, errors.New("second tuple return value does not match its declared type")
					}
					out, err = emitLoadValue(out, second, regRDX, state, src)
					if err != nil {
						return nil, nil, err
					}
				} else {
					return nil, nil, errors.New("unsupported second tuple return value")
				}
				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}

			if nxt.Type == IDENT && (peekToken().Type == LPAREN || peekToken().Type == DOT) {
				calledFuncName := nxt.Literal(src)
				var receiver *Token
				var receiverType typeLayout
				if peekToken().Type == DOT {
					nextToken()
					methodName := nextToken()
					if methodName.Type != IDENT {
						return nil, nil, errors.New("expected method name after '.'")
					}
					receiverType, err = state.getType(calledFuncName)
					if err != nil {
						return nil, nil, err
					}
					receiver = &nxt
					ownerName := collectionMethodOwner(receiverType)
					calledFuncName = ownerName + "." + methodName.Literal(src)
				}
				var callArgs []Token

				if calledFuncName == "out8" || calledFuncName == "in8" || calledFuncName == "syscall" {
					if calledFuncName == "syscall" && unsafeDepth == 0 {
						return nil, nil, errors.New("syscall is only allowed inside unsafe blocks")
					}
					nextToken()
					args, err := parseBuiltinArgs(nextToken, src)
					if err != nil {
						return nil, nil, err
					}
					out, err = emitBuiltinCall(out, calledFuncName, args, state)
					if err != nil {
						return nil, nil, err
					}
					out = EmitEpilogue(out, state.pinnedRegisters...)
					return finishFunction()
				}

				if calledFuncName == "poke" {
					if unsafeDepth == 0 {
						return nil, nil, errors.New("poke is only allowed inside unsafe blocks")
					}
					out, err = emitPokeCall(out, nextToken, src, state)
					if err != nil {
						return nil, nil, err
					}
					out = EmitEpilogue(out, state.pinnedRegisters...)
					return finishFunction()

				}
				if nextToken().Type != LPAREN {
					return nil, nil, errors.New("expected '(' after function name")
				}
				for {
					argTok := nextToken()
					if argTok.Type == RPAREN {
						break
					}
					if argTok.Type != IDENT && argTok.Type != INT {
						return nil, nil, errors.New("function arguments must be typed variables or integer literals")
					}
					callArgs = append(callArgs, argTok)
					next := nextToken()
					if next.Type == RPAREN {
						break
					}
					if next.Type != COMMA {
						return nil, nil, errors.New("expected ',' or ')' after function argument")
					}
				}
				if receiver != nil {
					if callee, exists := funcTable[calledFuncName]; exists && len(callee.ArgTypes) == len(callArgs)+1 && (callee.ArgTypes[0].name == receiverType.name || compatibleMapHandles(callee.ArgTypes[0], receiverType)) {
						callArgs = append([]Token{*receiver}, callArgs...)
					}
				}
				if pointerType, err := state.getType(calledFuncName); err == nil && pointerType.isFunctionPointer {
					if len(callArgs) != len(pointerType.functionArgs) {
						return nil, nil, errors.New("function pointer argument count mismatch")
					}
					for index, argument := range callArgs {
						expectedType := pointerType.functionArgs[index]
						if argument.Type == INT {
							value, err := parseIntegerLiteral(argument.Literal(src))
							if err != nil || !integerFitsType(value, expectedType) {
								return nil, nil, errors.New("function pointer integer argument does not fit parameter type")
							}
							out = emitMovImm64ToReg(out, abiArgRegs[index], value)
							continue
						}
						actualType, err := state.getType(argument.Literal(src))
						if err != nil {
							return nil, nil, err
						}
						if actualType.name != expectedType.name {
							return nil, nil, errors.New("function pointer argument type mismatch")
						}
						out, err = emitLoadValue(out, argument, abiArgRegs[index], state, src)
						if err != nil {
							return nil, nil, err
						}
					}
					out, err = emitLoadValue(out, nxt, regR11, state, src)
					if err != nil {
						return nil, nil, err
					}
					out = append(out, 0x41, 0xFF, 0xD3)
					out = EmitEpilogue(out, state.pinnedRegisters...)
					return finishFunction()
				}
				callee, exists := funcTable[calledFuncName]
				if !exists {
					return nil, nil, errors.New("undefined function call: " + calledFuncName)
				}
				if len(callArgs) != len(callee.ArgTypes) {
					return nil, nil, errors.New("function argument count mismatch: " + calledFuncName)
				}
				if callee.Inline {
					for index, argument := range callArgs {
						expectedType := callee.ArgTypes[index]
						if argument.Type == INT {
							value, err := parseIntegerLiteral(argument.Literal(src))
							if err != nil || !integerFitsType(value, expectedType) {
								return nil, nil, errors.New("inline integer argument does not fit parameter type")
							}
							continue
						}
						actualType, err := state.getType(argument.Literal(src))
						if err != nil {
							return nil, nil, err
						}
						if actualType.name != expectedType.name {
							return nil, nil, errors.New("implicit inline argument conversion is forbidden")
						}
					}
					out, err = emitInlineFunction(out, callee, callArgs, state, src)
					if err != nil {
						return nil, nil, err
					}
					out = EmitEpilogue(out, state.pinnedRegisters...)
					return finishFunction()
				}

				registerIndex := 0
				for i, argument := range callArgs {
					expectedType := callee.ArgTypes[i]
					if argument.Type == STRING {
						if !expectedType.isString && expectedType.name != "ptr<u8>" {
							return nil, nil, errors.New("string call argument requires str or ptr<u8>")
						}
						out = emitStaticStringAddress(out, state, argument.Literal(src))
						out = emitMovRegToReg(out, regRAX, abiArgRegs[registerIndex])
						registerIndex++
						if expectedType.isString {
							out = emitMovImm64ToReg(out, abiArgRegs[registerIndex], uint64(len(parseStringLiteral(argument.Literal(src)))))
							registerIndex++
						}
						continue
					}
					if argument.Type == INT {
						value, err := parseIntegerLiteral(argument.Literal(src))
						if err != nil || !integerFitsType(value, expectedType) {
							return nil, nil, errors.New("integer call argument does not fit parameter type")
						}
						out = emitMovImm64ToReg(out, abiArgRegs[registerIndex], value)
						registerIndex++
						continue
					}
					argumentName := argument.Literal(src)
					if constant, exists := state.getConstant(argumentName); exists {
						if constant.typeOf.name != expectedType.name {
							return nil, nil, errors.New("implicit function argument conversion is forbidden")
						}
						out = emitMovImm64ToReg(out, abiArgRegs[registerIndex], constant.value)
						registerIndex++
						continue
					}
					argumentType, err := state.getType(argumentName)
					if err != nil {
						return nil, nil, err
					}
					if argumentType.name != expectedType.name {
						return nil, nil, errors.New("implicit function argument conversion is forbidden")
					}
					offset, err := state.getStackOffset(argumentName)
					if err != nil {
						return nil, nil, err
					}
					out = emitLoadLocal(out, state, argumentName, abiArgRegs[registerIndex], offset)
					registerIndex++
					if expectedType.isString {
						if !argumentType.isString {
							return nil, nil, errors.New("function argument type mismatch: " + argumentName)
						}
						out = emitMovStackToReg(out, abiArgRegs[registerIndex], offset+8)
						registerIndex++
					}
				}

				if callee.ExternalAddress != 0 {
					out = emitMovImm64ToReg(out, regR11, uint64(callee.ExternalAddress))
					out = append(out, 0x41, 0xFF, 0xD3)
				} else {
					callInstOffset := len(out)
					out = append(out, 0xE8, 0x00, 0x00, 0x00, 0x00)
					relocs = append(relocs, Relocation{
						CallInstructionOffset: callInstOffset,
						TargetFuncName:        calledFuncName,
					})
				}

				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}

			if nxt.Type == IDENT && (peekToken().Type == PLUS || peekToken().Type == MINUS) {
				lhsToken := nxt
				opTok := nextToken()

				rhsTok := nextToken()
				if rhsTok.Type != IDENT && rhsTok.Type != INT {
					return nil, nil, errors.New("expected variable or integer after operator in return")
				}

				out, err = emitLoadValue(out, lhsToken, 0, state, src)
				if err != nil {
					return nil, nil, err
				}
				lhsType, typeErr := state.getType(lhsToken.Literal(src))
				if typeErr != nil {
					if constant, exists := state.getConstant(lhsToken.Literal(src)); exists {
						lhsType = constant.typeOf
						typeErr = nil
					}
				}
				if typeErr != nil {
					return nil, nil, typeErr
				}
				out, err = emitBinaryOp(out, opTok.Type, rhsTok, lhsType, state, src)
				if err != nil {
					return nil, nil, err
				}

				out = EmitEpilogue(out, state.pinnedRegisters...)
				return finishFunction()
			}

			if nxt.Type == IDENT {
				if origin, pointsToLocal := state.pointerOrigins[nxt.Literal(src)]; pointsToLocal {
					return nil, nil, errors.New("cannot return pointer to stack local '" + origin + "'")
				}
				if len(f.returnTypes) == 1 && f.returnTypes[0].isString {
					valueType, err := state.getType(nxt.Literal(src))
					if err != nil || !valueType.isString {
						return nil, nil, errors.New("str return requires a str value")
					}
					offset, err := state.getStackOffset(nxt.Literal(src))
					if err != nil {
						return nil, nil, err
					}
					out = emitMovStackToReg(out, regRAX, offset)
					out = emitMovStackToReg(out, regRDX, offset+8)
				} else {
					out, err = emitLoadValue(out, nxt, regRAX, state, src)
					if err != nil {
						return nil, nil, err
					}
				}
			} else if nxt.Type == INT {
				v, err := parseIntegerLiteral(nxt.Literal(src))
				if err != nil {
					return nil, nil, errors.New("invalid integer literal")
				}
				out = emitMovImm64ToReg(out, 0, v)
			} else if nxt.Type == STRING {
				if len(f.returnTypes) != 1 || !f.returnTypes[0].isString {
					return nil, nil, errors.New("string return literal requires a str return type")
				}
				out = emitStaticStringAddress(out, state, nxt.Literal(src))
				out = emitMovRegToReg(out, regRAX, regR10)
				out = emitMovImm64ToReg(out, regRDX, uint64(len(parseStringLiteral(nxt.Literal(src)))))
				out = emitMovRegToReg(out, regR10, regRAX)
			}

			out = EmitEpilogue(out, state.pinnedRegisters...)
			return finishFunction()
		}
		literal := t.Literal(src)
		if literal == "" {
			literal = t.Type.String()
		}
		return nil, nil, makeDiagnostic(src, f.filename, "Syntax", t.Start, "unexpected token '"+literal+"'")
	}
	if unsafeDepth != 0 {
		return nil, nil, errors.New("unclosed unsafe block")
	}

	out = EmitEpilogue(out, state.pinnedRegisters...)
	return finalizeFunction(out, state), relocs, nil
}
