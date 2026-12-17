package vm_test

import (
	"bytes"
	"strings"
	"testing"

	"agor/internal/builtins"
	"agor/internal/compiler"
	"agor/internal/parser"
	"agor/internal/vm"
)

func TestStringAndItertoolsModules(t *testing.T) {
	src := `print(string.digits)
print(string.ascii_lowercase)
print(itertools.chain([1, 2], "ab"))
print(itertools.repeat("x", 3))
print(itertools.combinations([1, 2, 3], 2))
print(itertools.permutations([1, 2], 2))
print(itertools.product([1, 2], ["a", "b"]))
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	want := "0123456789\nabcdefghijklmnopqrstuvwxyz\n[1, 2, \"a\", \"b\"]\n[\"x\", \"x\", \"x\"]\n[[1, 2], [1, 3], [2, 3]]\n[[1, 2], [2, 1]]\n[[1, \"a\"], [1, \"b\"], [2, \"a\"], [2, \"b\"]]\n"
	if got := out.String(); got != want { t.Fatalf("unexpected output\ngot: %q\nwant: %q", got, want) }
}

func TestItertoolsMaterializationLimit(t *testing.T) {
	src := "itertools.permutations(range(10))\n"
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	if err := v.Run(chunk); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected materialization limit error, got %v", err)
	}
}
