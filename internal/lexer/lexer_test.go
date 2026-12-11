package lexer

import "testing"

func typesOf(toks []Token) []TokenType {
	out := make([]TokenType, len(toks))
	for i, t := range toks {
		out[i] = t.Type
	}
	return out
}

func assertTypes(t *testing.T, src string, want []TokenType) {
	t.Helper()
	toks, err := Tokenize(src)
	if err != nil {
		t.Fatalf("Tokenize(%q) error: %v", src, err)
	}
	got := typesOf(toks)
	if len(got) != len(want) {
		t.Fatalf("Tokenize(%q) = %v, want %v", src, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Tokenize(%q)[%d] = %v, want %v (full: %v)", src, i, got[i], want[i], got)
		}
	}
}

func TestSimpleAssignment(t *testing.T) {
	assertTypes(t, "x = 1 + 2\n", []TokenType{IDENT, ASSIGN, INT, PLUS, INT, NEWLINE, EOF})
}

func TestIndentation(t *testing.T) {
	src := "if x:\n    y = 1\n    z = 2\nw = 3\n"
	assertTypes(t, src, []TokenType{
		IF, IDENT, COLON, NEWLINE,
		INDENT,
		IDENT, ASSIGN, INT, NEWLINE,
		IDENT, ASSIGN, INT, NEWLINE,
		DEDENT,
		IDENT, ASSIGN, INT, NEWLINE,
		EOF,
	})
}

func TestNestedIndentDedent(t *testing.T) {
	src := "if a:\n    if b:\n        c = 1\n    d = 2\n"
	assertTypes(t, src, []TokenType{
		IF, IDENT, COLON, NEWLINE,
		INDENT,
		IF, IDENT, COLON, NEWLINE,
		INDENT,
		IDENT, ASSIGN, INT, NEWLINE,
		DEDENT,
		IDENT, ASSIGN, INT, NEWLINE,
		DEDENT,
		EOF,
	})
}

func TestBlankLinesAndComments(t *testing.T) {
	src := "x = 1\n\n# comment\n\ny = 2\n"
	assertTypes(t, src, []TokenType{IDENT, ASSIGN, INT, NEWLINE, IDENT, ASSIGN, INT, NEWLINE, EOF})
}

func TestStringEscapes(t *testing.T) {
	toks, err := Tokenize(`s = "hi\n"` + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if toks[2].Type != STRING || toks[2].Literal != "hi\n" {
		t.Fatalf("got %+v", toks[2])
	}
}

func TestParenSpansNewline(t *testing.T) {
	src := "x = [1,\n2,\n3]\n"
	assertTypes(t, src, []TokenType{
		IDENT, ASSIGN, LBRACKET, INT, COMMA, INT, COMMA, INT, RBRACKET, NEWLINE, EOF,
	})
}

func TestKeywordsAndOperators(t *testing.T) {
	src := "func f(n):\n    if n <= 1 and not false:\n        return n\n"
	assertTypes(t, src, []TokenType{
		FUNC, IDENT, LPAREN, IDENT, RPAREN, COLON, NEWLINE,
		INDENT,
		IF, IDENT, LE, INT, AND, NOT, FALSE, COLON, NEWLINE,
		INDENT,
		RETURN, IDENT, NEWLINE,
		DEDENT, DEDENT,
		EOF,
	})
}

func TestProcAndLambdaKeywords(t *testing.T) {
	assertTypes(t, "proc total(x):\\n    x\\nf = lambda y: y * 2\\n", []TokenType{
		PROC, IDENT, LPAREN, IDENT, RPAREN, COLON, NEWLINE,
		INDENT, IDENT, NEWLINE, DEDENT,
		IDENT, ASSIGN, LAMBDA, IDENT, COLON, IDENT, STAR, INT, NEWLINE, EOF,
	})
}

func TestInconsistentIndentError(t *testing.T) {
	src := "if a:\n   x = 1\n  y = 2\n"
	if _, err := Tokenize(src); err == nil {
		t.Fatal("expected error for inconsistent indentation")
	}
}
