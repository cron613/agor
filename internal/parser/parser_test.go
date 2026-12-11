package parser

import (
	"testing"

	"agor/internal/ast"
)

func mustParse(t *testing.T, src string) *ast.Program {
	t.Helper()
	prog, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q) error: %v", src, err)
	}
	return prog
}

func TestParseAssignAndExpr(t *testing.T) {
	prog := mustParse(t, "x = 1 + 2 * 3\n")
	if len(prog.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(prog.Statements))
	}
	as, ok := prog.Statements[0].(*ast.AssignStmt)
	if !ok {
		t.Fatalf("expected AssignStmt, got %T", prog.Statements[0])
	}
	bin, ok := as.Value.(*ast.BinaryExpr)
	if !ok || bin.Op != "+" {
		t.Fatalf("expected top-level +, got %#v", as.Value)
	}
	rhs, ok := bin.Right.(*ast.BinaryExpr)
	if !ok || rhs.Op != "*" {
		t.Fatalf("expected * to bind tighter than +, got %#v", bin.Right)
	}
}

func TestParseIfElifElse(t *testing.T) {
	src := "if a:\n    x = 1\nelif b:\n    x = 2\nelse:\n    x = 3\n"
	prog := mustParse(t, src)
	ifs, ok := prog.Statements[0].(*ast.IfStmt)
	if !ok {
		t.Fatalf("expected IfStmt, got %T", prog.Statements[0])
	}
	if len(ifs.Elifs) != 1 {
		t.Fatalf("expected 1 elif, got %d", len(ifs.Elifs))
	}
	if ifs.Else == nil {
		t.Fatal("expected else branch")
	}
}

func TestParseFuncAndCall(t *testing.T) {
	src := "func add(a, b):\n    return a + b\n\nresult = add(1, 2)\n"
	prog := mustParse(t, src)
	fd, ok := prog.Statements[0].(*ast.FuncDecl)
	if !ok {
		t.Fatalf("expected FuncDecl, got %T", prog.Statements[0])
	}
	if fd.Name != "add" || len(fd.Params) != 2 {
		t.Fatalf("unexpected FuncDecl: %+v", fd)
	}
	as, ok := prog.Statements[1].(*ast.AssignStmt)
	if !ok {
		t.Fatalf("expected AssignStmt, got %T", prog.Statements[1])
	}
	call, ok := as.Value.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		t.Fatalf("expected 2-arg call, got %#v", as.Value)
	}
}

func TestParseSpawn(t *testing.T) {
	prog := mustParse(t, "t = spawn add(1, 2)\n")
	as, ok := prog.Statements[0].(*ast.AssignStmt)
	if !ok {
		t.Fatalf("expected AssignStmt, got %T", prog.Statements[0])
	}
	sp, ok := as.Value.(*ast.SpawnExpr)
	if !ok {
		t.Fatalf("expected SpawnExpr, got %T", as.Value)
	}
	if callee, ok := sp.Call.Callee.(*ast.Ident); !ok || callee.Name != "add" || len(sp.Call.Args) != 2 {
		t.Fatalf("unexpected spawned call: %#v", sp.Call)
	}
}

func TestParseSpawnRequiresCall(t *testing.T) {
	if _, err := Parse("t = spawn (1 + 2)\n"); err == nil {
		t.Fatal("expected a parse error: spawn must be followed by a call")
	}
}

func TestParseWhileForBreakContinue(t *testing.T) {
	src := "while true:\n    break\nfor i in range(3):\n    continue\n"
	prog := mustParse(t, src)
	if _, ok := prog.Statements[0].(*ast.WhileStmt); !ok {
		t.Fatalf("expected WhileStmt, got %T", prog.Statements[0])
	}
	ws := prog.Statements[0].(*ast.WhileStmt)
	if _, ok := ws.Body[0].(*ast.BreakStmt); !ok {
		t.Fatalf("expected BreakStmt, got %T", ws.Body[0])
	}
	fs, ok := prog.Statements[1].(*ast.ForStmt)
	if !ok {
		t.Fatalf("expected ForStmt, got %T", prog.Statements[1])
	}
	if _, ok := fs.Body[0].(*ast.ContinueStmt); !ok {
		t.Fatalf("expected ContinueStmt, got %T", fs.Body[0])
	}
}

func TestParseListDictIndexAttr(t *testing.T) {
	src := `xs = [1, 2, 3]
d = {"a": 1, "b": 2}
v = xs[0]
w = d["a"]
xs.push(4)
`
	prog := mustParse(t, src)
	if len(prog.Statements) != 5 {
		t.Fatalf("expected 5 statements, got %d", len(prog.Statements))
	}
	xs := prog.Statements[0].(*ast.AssignStmt).Value.(*ast.ListLit)
	if len(xs.Elements) != 3 {
		t.Fatalf("expected 3 list elements, got %d", len(xs.Elements))
	}
	d := prog.Statements[1].(*ast.AssignStmt).Value.(*ast.DictLit)
	if len(d.Entries) != 2 {
		t.Fatalf("expected 2 dict entries, got %d", len(d.Entries))
	}
	push := prog.Statements[4].(*ast.ExprStmt).X.(*ast.CallExpr)
	attr := push.Callee.(*ast.AttrExpr)
	if attr.Name != "push" {
		t.Fatalf("expected attr push, got %s", attr.Name)
	}
}

func TestParseKeywordAsMemberName(t *testing.T) {
	prog := mustParse(t, "b = adaptive(1)\nb.static(\"int\")\nb.dynamic()\n")
	call := prog.Statements[1].(*ast.ExprStmt).X.(*ast.CallExpr)
	if attr := call.Callee.(*ast.AttrExpr); attr.Name != "static" {
		t.Fatalf("expected attr static, got %s", attr.Name)
	}
	call = prog.Statements[2].(*ast.ExprStmt).X.(*ast.CallExpr)
	if attr := call.Callee.(*ast.AttrExpr); attr.Name != "dynamic" {
		t.Fatalf("expected attr dynamic, got %s", attr.Name)
	}
}

func TestParseErrorPropagatesPosition(t *testing.T) {
	_, err := Parse("x = \n")
	if err == nil {
		t.Fatal("expected parse error")
	}
}
