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
	"strconv"
	"strings"
)

var keywords = map[string]TokenType{
	"fn":     FN,
	"let":    LET,
	"return": RETURN,
	"reg":    REG,
	"if":     IF,
	"while":  WHILE,
}

type Lexer struct {
	input          string
	filename       string
	pos            int
	readPos        int
	ch             byte
	lastTokenStart int
	bracketDepth   int
	err            error
}

func NewLexer(input string) *Lexer {
	return NewLexerWithFilename(input, "<input>")
}

func NewLexerWithFilename(input, filename string) *Lexer {
	if filename == "" {
		filename = "<input>"
	}
	l := &Lexer{input: input, filename: filename}
	l.readChar()
	return l
}

type DiagnosticError struct {
	Category string
	Filename string
	Line     int
	Column   int
	Message  string
	Snippet  string
}

func (diagnostic *DiagnosticError) Error() string {
	return "[" + diagnostic.Category + " Error] " + diagnostic.Filename + ":" + strconv.Itoa(diagnostic.Line) + ":" + strconv.Itoa(diagnostic.Column) + ": " + diagnostic.Message + "\n" + diagnostic.Snippet + "\n" + strings.Repeat(" ", diagnostic.Column-1) + "^"
}

func makeDiagnostic(source, filename, category string, offset int, message string) error {
	if offset < 0 {
		offset = 0
	}
	if offset > len(source) {
		offset = len(source)
	}
	line := 1
	lineStart := 0
	for index := 0; index < offset; index++ {
		if source[index] == '\n' {
			line++
			lineStart = index + 1
		}
	}
	lineEnd := strings.IndexByte(source[lineStart:], '\n')
	if lineEnd < 0 {
		lineEnd = len(source)
	} else {
		lineEnd += lineStart
	}
	if filename == "" {
		filename = "<input>"
	}
	return &DiagnosticError{
		Category: category,
		Filename: filename,
		Line:     line,
		Column:   offset - lineStart + 1,
		Message:  message,
		Snippet:  source[lineStart:lineEnd],
	}
}

func diagnosticCategory(err error) string {
	message := strings.ToLower(err.Error())
	for _, keyword := range []string{"variable", "type", "argument", "immutable", "constant", "pointer", "assignment", "arithmetic", "numeric", "division by zero", "cast", "redeclared", "unknown", "undefined", "conversion", "does not fit", "not declared", "function argument", "function pointer", "undefined function", "unknown function"} {
		if strings.Contains(message, keyword) {
			return "Semantic"
		}
	}
	return "Syntax"
}

func (lexer *Lexer) Err() error {
	return lexer.err
}

func (lexer *Lexer) setError(offset int, message string) {
	if lexer.err == nil {
		lexer.err = makeDiagnostic(lexer.input, lexer.filename, "Lexical", offset, message)
	}
}

func validateLexical(source, filename string) error {
	for offset := 0; offset < len(source); offset++ {
		if source[offset] == 0 {
			return makeDiagnostic(source, filename, "Lexical", offset, "unexpected NUL byte")
		}
	}
	lexer := NewLexerWithFilename(source, filename)
	for {
		token := lexer.NextToken()
		if err := lexer.Err(); err != nil {
			return err
		}
		if token.Type == EOF {
			return nil
		}
	}
}

func (l *Lexer) scanIdentifier() (int, int) {
	start := l.pos
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}

	return start, l.pos
}

func (l *Lexer) readChar() {
	if l.readPos >= len(l.input) {
		l.ch = 0
	} else {
		l.ch = l.input[l.readPos]
	}
	l.pos = l.readPos
	l.readPos++
}

func (l *Lexer) peekChar() byte {
	if l.readPos >= len(l.input) {
		return 0
	}
	return l.input[l.readPos]
}

func (l *Lexer) scanNumber() (int, int) {
	start := l.pos
	if l.ch == '0' && (l.peekChar() == 'x' || l.peekChar() == 'X') {
		l.readChar()
		l.readChar()
		digitStart := l.pos
		for isHexDigit(l.ch) {
			l.readChar()
		}
		if l.pos == digitStart {
			l.setError(start, "hexadecimal integer requires at least one digit")
		}
		return start, l.pos
	}

	for isDigit(l.ch) {
		l.readChar()
	}
	if l.ch == '.' && l.peekChar() != '.' {
		l.readChar()
		if !isDigit(l.ch) {
			l.setError(start, "floating-point literal requires digits after the decimal point")
		}
		for isDigit(l.ch) {
			l.readChar()
		}
	}
	if isLetter(l.ch) {
		l.setError(start, "invalid character after integer literal")
		for isLetter(l.ch) || isDigit(l.ch) {
			l.readChar()
		}
	}
	return start, l.pos
}

func isHexDigit(ch byte) bool {
	return isDigit(ch) || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F'
}

func (l *Lexer) scanAtReg() (int, int) {
	start := l.pos
	l.readChar()
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}

	return start, l.pos
}

func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

func (l *Lexer) skipComment() {
	for l.ch != '\n' && l.ch != '\r' && l.ch != 0 {
		l.readChar()
	}
}

func (l *Lexer) readIdentifier() string {
	start := l.pos
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[start:l.pos]
}

func (l *Lexer) readNumber() string {
	start := l.pos
	for isDigit(l.ch) {
		l.readChar()
	}
	return l.input[start:l.pos]
}

func (l *Lexer) readAtReg() string {
	start := l.pos
	l.readChar()
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[start:l.pos]
}

func isLetter(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func lookupIdent(lit string) TokenType {
	switch lit {
	case "fn":
		return FN
	case "let":
		return LET
	case "mut":
		return MUT
	case "comptime":
		return COMPTIME
	case "use":
		return USE
	case "as":
		return AS
	case "const":
		return CONST
	case "return":
		return RETURN
	case "reg":
		return REG
	case "if":
		return IF
	case "while":
		return WHILE
	case "repeat":
		return REPEAT
	case "unsafe":
		return UNSAFE
	case "region":
		return REGION
	case "struct":
		return STRUCT
	case "enum":
		return ENUM
	case "module":
		return MODULE
	case "Vector":
		return VECTOR
	case "HashMap":
		return HASHMAP
	case "for":
		return FOR
	case "in":
		return IN
	case "until":
		return UNTIL
	case "fiber":
		return FIBER
	case "yield":
		return YIELD
	case "Arena":
		return ARENA
	case "defer":
		return DEFER
	case "break":
		return BREAK
	case "continue":
		return CONTINUE
	}

	return IDENT
}

func (l *Lexer) NextToken() Token {
	token := l.nextToken()
	if token.Type != EOF {
		l.lastTokenStart = token.Start
	}
	if token.Type == LBRACKET {
		l.bracketDepth++
	} else if token.Type == RBRACKET && l.bracketDepth > 0 {
		l.bracketDepth--
	}
	return token
}

func (l *Lexer) nextToken() Token {
	for {
		l.skipWhitespace()
		if l.ch == '/' && l.peekChar() == '*' {
			commentStart := l.pos
			l.readChar()
			l.readChar()
			for l.ch != 0 && !(l.ch == '*' && l.peekChar() == '/') {
				l.readChar()
			}
			if l.ch == 0 {
				l.setError(commentStart, "unclosed block comment")
				return Token{Type: EOF, Start: l.pos, End: l.pos}
			}
			l.readChar()
			l.readChar()
			continue
		}

		if l.ch == '/' && l.peekChar() == '/' {
			l.skipComment()
			continue
		}
		break
	}

	var tok Token
	tok.Start = l.pos

	switch l.ch {
	case '+':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = PLUS_ASSIGN
			l.readChar()
		} else {
			tok.Type = PLUS
			l.readChar()
		}
	case '"':
		tok.Type = STRING
		stringStart := l.pos
		tok.Start = stringStart + 1
		l.readChar()
		for l.ch != '"' && l.ch != 0 && l.ch != '\n' && l.ch != '\r' {
			l.readChar()
		}
		tok.End = l.pos
		if l.ch == '"' {
			l.readChar()
		} else {
			tok.Type = ILLEGAL
			l.setError(stringStart, "unclosed string literal")
		}
		return tok
	case '-':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = MINUS_ASSIGN
			l.readChar()
		} else if l.peekChar() == '>' {
			tok.Type = ARROW
			l.readChar()
			l.readChar()
		} else {
			tok.Type = MINUS
			l.readChar()
		}
	case '=':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = EQ
			l.readChar()
		} else {
			tok.Type = ASSIGN
			l.readChar()
		}
	case '!':
		if l.peekChar() == '=' {
			tok.Type = NE
			l.readChar()
			l.readChar()
		} else {
			tok.Type = BANG
			l.readChar()
		}
	case '&':
		if l.peekChar() == '&' {
			tok.Type = LOGICAL_AND
			l.readChar()
			l.readChar()
		} else {
			tok.Type = AMP
			l.readChar()
		}
	case '|':
		if l.peekChar() == '|' {
			tok.Type = LOGICAL_OR
			l.readChar()
			l.readChar()
		} else if l.peekChar() == '?' {
			tok.Type = PIPE_QUESTION
			l.readChar()
			l.readChar()
		} else {
			tok.Type = PIPE
			l.readChar()
		}
	case '/':
		tok.Type = SLASH
		l.readChar()
	case '{':
		tok.Type = LBRACE
		l.readChar()
	case '}':
		tok.Type = RBRACE
		l.readChar()
	case '(':
		tok.Type = LPAREN
		l.readChar()
	case ')':
		tok.Type = RPAREN
		l.readChar()
	case '<':
		if l.peekChar() == '=' {
			tok.Type = LE
			l.readChar()
			l.readChar()
		} else if l.peekChar() == '<' {
			tok.Type = SHIFT_LEFT
			l.readChar()
			l.readChar()
		} else {
			tok.Type = LT
			l.readChar()
		}
	case '>':
		if l.peekChar() == '=' {
			tok.Type = GE
			l.readChar()
			l.readChar()
		} else if l.peekChar() == '>' {
			tok.Type = SHIFT_RIGHT
			l.readChar()
			l.readChar()
		} else {
			tok.Type = GT
			l.readChar()
		}
	case '@':
		start, end := l.scanAtReg()
		if end == start+1 {
			l.setError(start, "'@' must be followed by a name")
			return Token{Type: ILLEGAL, Start: start, End: end}
		}
		return Token{Type: ATREG, Start: start, End: end}
	case ',':
		tok.Type = COMMA
		l.readChar()
	case '.':
		if l.peekChar() == '.' {
			tok.Type = RANGE
			if l.bracketDepth == 0 {
				l.setError(l.pos, "range '..' is only valid inside a slice")
			}
			l.readChar()
			l.readChar()
		} else {
			tok.Type = DOT
			l.readChar()
		}
	case '[':
		tok.Type = LBRACKET
		l.readChar()
	case ']':
		tok.Type = RBRACKET
		l.readChar()
	case ';':
		tok.Type = SEMICOLON
		l.readChar()
	case ':':
		tok.Type = COLON
		l.readChar()
	case '*':
		tok.Type = STAR
		l.readChar()
	case '%':
		tok.Type = PERCENT
		l.readChar()
	case '^':
		tok.Type = CARET
		l.readChar()
	case '~':
		tok.Type = TILDE
		l.readChar()
	case 0:
		tok.Type = EOF
		tok.Start = l.pos
		tok.End = l.pos
	default:
		if isLetter(l.ch) {
			start, end := l.scanIdentifier()
			lit := l.input[start:end]
			tok.Type = lookupIdent(lit)
			tok.Start = start
			tok.End = end
			return tok
		} else if isDigit(l.ch) {
			start, end := l.scanNumber()
			tok.Type = INT
			if strings.IndexByte(l.input[start:end], '.') >= 0 {
				tok.Type = FLOAT
			}
			tok.Start = start
			tok.End = end
			return tok
		} else {
			tok.Type = ILLEGAL
			l.setError(l.pos, "unexpected character "+strconv.Quote(string(l.ch)))
			l.readChar()
		}
	}

	tok.End = l.pos
	return tok
}
