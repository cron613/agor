// Package lexer turns Agor source text into a token stream.
//
// Agor uses Python-style significant indentation: blocks are opened with a
// trailing ':' and delimited by indentation rather than braces. This lexer
// synthesizes INDENT/DEDENT/NEWLINE tokens the same way Python's tokenizer
// does, so the parser can stay a plain recursive-descent parser.
package lexer

import (
	"fmt"
	"strings"
)

// Error is a lexical error with source position.
type Error struct {
	Line, Col int
	Msg       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d:%d: %s", e.Line, e.Col, e.Msg)
}

type Lexer struct {
	src         []rune
	pos         int
	line        int
	col         int
	parenDepth  int
	indents     []int
	atLineStart bool
	tokens      []Token
}

// New creates a Lexer over the given source text.
func New(src string) *Lexer {
	return &Lexer{
		src:         []rune(strings.ReplaceAll(src, "\r\n", "\n")),
		line:        1,
		col:         1,
		indents:     []int{0},
		atLineStart: true,
	}
}

// Tokenize scans the whole input and returns the token stream, ending in EOF.
func Tokenize(src string) ([]Token, error) {
	l := New(src)
	return l.run()
}

func (l *Lexer) eof() bool { return l.pos >= len(l.src) }

func (l *Lexer) peek() rune {
	if l.eof() {
		return 0
	}
	return l.src[l.pos]
}

func (l *Lexer) peekAt(off int) rune {
	if l.pos+off >= len(l.src) {
		return 0
	}
	return l.src[l.pos+off]
}

func (l *Lexer) advance() rune {
	r := l.src[l.pos]
	l.pos++
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r
}

func (l *Lexer) emit(t TokenType, lit string, line, col int) {
	l.tokens = append(l.tokens, Token{Type: t, Literal: lit, Line: line, Col: col})
}

func (l *Lexer) lastEmitted() TokenType {
	if len(l.tokens) == 0 {
		return NEWLINE // treat start-of-file like start-of-line
	}
	return l.tokens[len(l.tokens)-1].Type
}

func (l *Lexer) run() ([]Token, error) {
	for {
		if l.atLineStart && l.parenDepth == 0 {
			blank, err := l.handleIndent()
			if err != nil {
				return nil, err
			}
			if blank {
				continue
			}
		}
		if l.eof() {
			break
		}
		if err := l.scanToken(); err != nil {
			return nil, err
		}
	}

	if l.lastEmitted() != NEWLINE {
		l.emit(NEWLINE, "", l.line, l.col)
	}
	for i := len(l.indents) - 1; i > 0; i-- {
		l.emit(DEDENT, "", l.line, l.col)
	}
	l.emit(EOF, "", l.line, l.col)
	return l.tokens, nil
}

// handleIndent measures leading whitespace of a new logical line and emits
// INDENT/DEDENT tokens accordingly. It returns blank=true for lines that
// contain nothing but whitespace/comment, which the caller should skip
// without treating as a logical line.
func (l *Lexer) handleIndent() (blank bool, err error) {
	l.atLineStart = false
	width := 0
	for {
		switch l.peek() {
		case ' ':
			width++
			l.advance()
			continue
		case '\t':
			width += 8 - (width % 8)
			l.advance()
			continue
		}
		break
	}

	if l.eof() {
		return true, nil
	}
	if l.peek() == '\n' {
		l.advance()
		l.atLineStart = true
		return true, nil
	}
	if l.peek() == '#' {
		for !l.eof() && l.peek() != '\n' {
			l.advance()
		}
		if !l.eof() {
			l.advance()
		}
		l.atLineStart = true
		return true, nil
	}

	cur := l.indents[len(l.indents)-1]
	if width > cur {
		l.indents = append(l.indents, width)
		l.emit(INDENT, "", l.line, 1)
	} else if width < cur {
		for len(l.indents) > 1 && l.indents[len(l.indents)-1] > width {
			l.indents = l.indents[:len(l.indents)-1]
			l.emit(DEDENT, "", l.line, 1)
		}
		if l.indents[len(l.indents)-1] != width {
			return false, &Error{l.line, 1, "들여쓰기 칸 수가 앞뒤 줄과 맞지 않아요. 같은 블록은 같은 만큼 들여써야 해요"}
		}
	}
	return false, nil
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }
func isAlpha(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127
}
func isAlnum(r rune) bool { return isAlpha(r) || isDigit(r) }

func (l *Lexer) scanToken() error {
	r := l.peek()

	switch {
	case r == ' ' || r == '\t':
		l.advance()
		return nil
	case r == '\n':
		startLine, startCol := l.line, l.col
		l.advance()
		if l.parenDepth > 0 {
			return nil
		}
		l.atLineStart = true
		if l.lastEmitted() != NEWLINE {
			l.emit(NEWLINE, "", startLine, startCol)
		}
		return nil
	case r == '#':
		for !l.eof() && l.peek() != '\n' {
			l.advance()
		}
		return nil
	case isDigit(r):
		return l.scanNumber()
	case r == '"' || r == '\'':
		return l.scanString(r)
	case isAlpha(r):
		return l.scanIdent()
	}

	line, col := l.line, l.col
	two := string(r) + string(l.peekAt(1))
	switch two {
 case "<<",">>":
 l.advance();l.advance();t:=SHL;if two==">>"{t=SHR};l.emit(t,two,line,col);return nil
	case "==":
		l.advance()
		l.advance()
		l.emit(EQ, two, line, col)
		return nil
	case "!=":
		l.advance()
		l.advance()
		l.emit(NEQ, two, line, col)
		return nil
	case "<=":
		l.advance()
		l.advance()
		l.emit(LE, two, line, col)
		return nil
	case ">=":
		l.advance()
		l.advance()
		l.emit(GE, two, line, col)
		return nil
	}

	single := map[rune]TokenType{
 '&':BITAND,'|':BITOR,'^':BITXOR,'~':BITNOT,
		'+': PLUS, '-': MINUS, '*': STAR, '/': SLASH, '%': PERCENT,
		'=': ASSIGN, '<': LT, '>': GT,
		',': COMMA, ':': COLON, '.': DOT,
	}
	if t, ok := single[r]; ok {
		l.advance()
		l.emit(t, string(r), line, col)
		return nil
	}

	switch r {
	case '(':
		l.advance()
		l.parenDepth++
		l.emit(LPAREN, "(", line, col)
		return nil
	case ')':
		l.advance()
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		l.emit(RPAREN, ")", line, col)
		return nil
	case '[':
		l.advance()
		l.parenDepth++
		l.emit(LBRACKET, "[", line, col)
		return nil
	case ']':
		l.advance()
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		l.emit(RBRACKET, "]", line, col)
		return nil
	case '{':
		l.advance()
		l.parenDepth++
		l.emit(LBRACE, "{", line, col)
		return nil
	case '}':
		l.advance()
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		l.emit(RBRACE, "}", line, col)
		return nil
	}

	l.advance()
	return &Error{line, col, fmt.Sprintf("unexpected character %q", r)}
}

func (l *Lexer) scanNumber() error {
	line, col := l.line, l.col
	var sb strings.Builder
	isFloat := false
 if l.peek()=='0' && strings.ContainsRune("xXbBoO",l.peekAt(1)) && l.peekAt(1)!=0 {sb.WriteRune(l.advance());sb.WriteRune(l.advance());for isAlnum(l.peek()){sb.WriteRune(l.advance())};l.emit(INT,sb.String(),line,col);return nil}
	for isDigit(l.peek()) {
		sb.WriteRune(l.advance())
	}
	if l.peek() == '.' && isDigit(l.peekAt(1)) {
		isFloat = true
		sb.WriteRune(l.advance())
		for isDigit(l.peek()) {
			sb.WriteRune(l.advance())
		}
	}
	if isFloat {
		l.emit(FLOAT, sb.String(), line, col)
	} else {
		l.emit(INT, sb.String(), line, col)
	}
	return nil
}

func (l *Lexer) scanString(quote rune) error {
	line, col := l.line, l.col
	l.advance() // opening quote
	var sb strings.Builder
	for {
		if l.eof() {
			return &Error{line, col, "unterminated string literal"}
		}
		r := l.peek()
		if r == quote {
			l.advance()
			break
		}
		if r == '\n' {
			return &Error{line, col, "unterminated string literal"}
		}
		if r == '\\' {
			l.advance()
			esc := l.advance()
			switch esc {
			case 'n':
				sb.WriteRune('\n')
			case 't':
				sb.WriteRune('\t')
			case 'r':
				sb.WriteRune('\r')
			case '\\':
				sb.WriteRune('\\')
			case '"':
				sb.WriteRune('"')
			case '\'':
				sb.WriteRune('\'')
			default:
				sb.WriteRune(esc)
			}
			continue
		}
		sb.WriteRune(l.advance())
	}
	l.emit(STRING, sb.String(), line, col)
	return nil
}

func (l *Lexer) scanIdent() error {
	line, col := l.line, l.col
	var sb strings.Builder
	for isAlnum(l.peek()) {
		sb.WriteRune(l.advance())
	}
	word := sb.String()
	l.emit(LookupIdent(word), word, line, col)
	return nil
}
