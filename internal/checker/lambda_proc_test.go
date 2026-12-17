package checker

import (
	"testing"

	"agor/internal/parser"
)

func TestCheckProcAndLambdaScopes(t *testing.T) {
	src := `proc combine(left, right):
    result = left + right
    result

func make_scale(factor):
    return lambda value: value * factor

scale = make_scale(3)
print(combine(1, 2), scale(4))
`
	program, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	if issues := Check(program); len(issues) != 0 {
		t.Fatalf("unexpected checker issues: %+v", issues)
	}
}

func TestCheckLambdaReportsUndefinedFreeName(t *testing.T) {
	program, err := parser.Parse("f = lambda value: value + missing_name\n")
	if err != nil { t.Fatalf("parse error: %v", err) }
	issues := Check(program)
	if len(issues) != 1 || issues[0].Msg != "undefined name 'missing_name'" {
		t.Fatalf("expected undefined lambda free name, got %+v", issues)
	}
}
