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

func TestJSONModuleRoundTrip(t *testing.T) {
	src := `data = json.loads("{\"name\":\"Agor\",\"count\":3,\"items\":[true,null,2.5]}")
print(data["name"], data["count"])
print(json.dumps(data))
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	want := "Agor 3\n{\"name\":\"Agor\",\"count\":3,\"items\":[true,null,2.5]}\n"
	if got := out.String(); got != want {
		t.Fatalf("unexpected output\ngot:  %q\nwant: %q", got, want)
	}
}

func TestJSONRejectsUnsupportedValuesAndTrailingInput(t *testing.T) {
	for _, src := range []string{
		"x = json.dumps(range(3))\n",
		"x = json.loads(\"{} {}\")\n",
	} {
		prog, err := parser.Parse(src)
		if err != nil { t.Fatalf("parse error: %v", err) }
		chunk, err := compiler.Compile(prog)
		if err != nil { t.Fatalf("compile error: %v", err) }
		v := vm.New()
		builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
		if err := v.Run(chunk); err == nil {
			t.Fatalf("expected JSON error for %q", src)
		}
	}
}
