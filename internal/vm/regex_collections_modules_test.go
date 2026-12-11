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

func TestRegexModule(t *testing.T) {
	src := `found = re.search("[0-9]+", "order-123-ready")
print(found["match"], found["start"], found["end"])
print(re.match("order", "order-123")["match"])
print(re.findall("[a-z]+", "one 22 two"))
print(re.sub("[0-9]+", "#", "item42"))
print(re.split(",", "a,b,c"))
print(re.search("z+", "abc") == none)
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	want := `123 6 9\norder\n["one", "two"]\nitem#\n["a", "b", "c"]\ntrue\n`
	if got := out.String(); got != want { t.Fatalf("unexpected output\ngot: %q\nwant: %q", got, want) }
}

func TestCollectionsModule(t *testing.T) {
	src := `counts = collections.Counter(["red", "blue", "red"])
print(counts.get("red"), counts.get("blue"), counts.get("green", 0))
queue = collections.deque([1, 2])
queue.push(3)
print(queue.pop(), queue)
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	want := "2 1 0\n3 [1, 2]\n"
	if got := out.String(); got != want { t.Fatalf("unexpected output\ngot: %q\nwant: %q", got, want) }
}
