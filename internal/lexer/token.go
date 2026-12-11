package lexer

// TokenType identifies the kind of lexical token.
type TokenType int

const (
	EOF TokenType = iota
	NEWLINE
	INDENT
	DEDENT

	IDENT
	INT
	FLOAT
	STRING

	// keywords
	FUNC
	IF
	ELIF
	ELSE
	WHILE
	FOR
	IN
	RETURN
	TRUE
	FALSE
	NONE
	AND
	OR
	NOT
	BREAK
	CONTINUE
	SPAWN
	MEMO
	PROC
	LAMBDA

	// operators / punctuation
	PLUS
	MINUS
	STAR
	SLASH
	PERCENT
	ASSIGN
	EQ
	NEQ
	LT
	GT
	LE
	GE
	LPAREN
	RPAREN
	LBRACKET
	RBRACKET
	LBRACE
	RBRACE
	COMMA
	COLON
	DOT
	STATIC
	DYNAMIC
	BITAND
	BITOR
	BITXOR
	BITNOT
	SHL
	SHR
)

var tokenNames = map[TokenType]string{
 BITAND:"&", BITOR:"|", BITXOR:"^", BITNOT:"~", SHL:"<<", SHR:">>",
	EOF:      "EOF",
	NEWLINE:  "NEWLINE",
	INDENT:   "INDENT",
	DEDENT:   "DEDENT",
	IDENT:    "IDENT",
	INT:      "INT",
	FLOAT:    "FLOAT",
	STRING:   "STRING",
	FUNC:     "FUNC",
	IF:       "IF",
	ELIF:     "ELIF",
	ELSE:     "ELSE",
	WHILE:    "WHILE",
	FOR:      "FOR",
	IN:       "IN",
	RETURN:   "RETURN",
	TRUE:     "TRUE",
	FALSE:    "FALSE",
	NONE:     "NONE",
	AND:      "AND",
	OR:       "OR",
	NOT:      "NOT",
	BREAK:    "BREAK",
	CONTINUE: "CONTINUE",
	SPAWN:    "SPAWN",
	MEMO:     "MEMO",
	PROC:     "PROC",
	LAMBDA:   "LAMBDA",
	PLUS:     "PLUS",
	MINUS:    "MINUS",
	STAR:     "STAR",
	SLASH:    "SLASH",
	PERCENT:  "PERCENT",
	ASSIGN:   "ASSIGN",
	EQ:       "EQ",
	NEQ:      "NEQ",
	LT:       "LT",
	GT:       "GT",
	LE:       "LE",
	GE:       "GE",
	LPAREN:   "LPAREN",
	RPAREN:   "RPAREN",
	LBRACKET: "LBRACKET",
	RBRACKET: "RBRACKET",
	LBRACE:   "LBRACE",
	RBRACE:   "RBRACE",
	COMMA:    "COMMA",
	COLON:    "COLON",
	DOT:      "DOT",
	STATIC: "STATIC", DYNAMIC: "DYNAMIC",
}

func (t TokenType) String() string {
	if n, ok := tokenNames[t]; ok {
		return n
	}
	return "UNKNOWN"
}

var keywords = map[string]TokenType{
	"func":     FUNC,
	"if":       IF,
	"elif":     ELIF,
	"else":     ELSE,
	"while":    WHILE,
	"for":      FOR,
	"in":       IN,
	"return":   RETURN,
	"true":     TRUE,
	"false":    FALSE,
	"none":     NONE,
	"and":      AND,
	"or":       OR,
	"not":      NOT,
	"break":    BREAK,
	"continue": CONTINUE,
	"spawn":    SPAWN,
	"memo":     MEMO,
	"proc":     PROC,
	"lambda":   LAMBDA,
	"static": STATIC, "dynamic": DYNAMIC,
}

// LookupIdent returns the keyword TokenType for an identifier, or IDENT.
func LookupIdent(ident string) TokenType {
	if tok, ok := keywords[ident]; ok {
		return tok
	}
	return IDENT
}

// IsKeyword reports whether t is a reserved word.
func IsKeyword(t TokenType) bool {
	for _, tok := range keywords {
		if tok == t {
			return true
		}
	}
	return false
}

// Token is a single lexical token with its source position.
type Token struct {
	Type    TokenType
	Literal string
	Line    int
	Col     int
}
