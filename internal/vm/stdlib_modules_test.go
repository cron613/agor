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

func TestMathAndStatisticsModules(t *testing.T) {
	src := `print(math.sqrt(81))
print(math.floor(3.9), math.ceil(3.1))
print(math.pi > 3)
print(math.factorial(5), math.gcd(18, 24), math.lcm(4, 6))
print(statistics.mean([1, 2, 3, 4]))
print(statistics.median([9, 1, 5, 3]))
print(statistics.pvariance([1, 2, 3, 4]))
print(statistics.variance([1, 2, 3, 4]))
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	want := "9.0\n3 4\ntrue\n120 6 12\n2.5\n4.0\n1.25\n1.6666666666666667\n"
	if got := out.String(); got != want {
		t.Fatalf("unexpected output\ngot:  %q\nwant: %q", got, want)
	}
}

func TestMathModuleArgumentValidation(t *testing.T) {
	src := "print(math.sqrt(-1))\nprint(math.factorial(-2))\n"
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	err = v.Run(chunk)
	if err == nil || !strings.Contains(err.Error(), "factorial") {
		t.Fatalf("expected factorial argument error, got %v", err)
	}
}
