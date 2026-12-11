package vm_test

import (
	"bytes"
	"strings"
	"testing"

	"agor/internal/builtins"\n\t"agor/internal/bytecode"
	"agor/internal/compiler"
	"agor/internal/parser"
	"agor/internal/vm"
)

func runSrc(t *testing.T, src string) string {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil {
		t.Fatalf("runtime error: %v", err)
	}
	return out.String()
}

func expectOutput(t *testing.T, src, want string) {
	t.Helper()
	got := runSrc(t, src)
	if got != want {
		t.Fatalf("src:\n%s\ngot:\n%q\nwant:\n%q", src, got, want)
	}
}

func TestLambdaClosureSurvivesBytecodeSerialization(t *testing.T) {
	src := `func make_adder(base):
    return lambda value: base + value

add = make_adder(40)
print(add(2))
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var encoded bytes.Buffer
	if err := chunk.Write(&encoded); err != nil { t.Fatalf("serialize bytecode: %v", err) }
	loaded, err := bytecode.Read(&encoded)
	if err != nil { t.Fatalf("deserialize bytecode: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(loaded); err != nil { t.Fatalf("run loaded bytecode: %v", err) }
	if got, want := out.String(), "42\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestProcAndLambdaBytecodeMetadata(t *testing.T) {
	prog, err := parser.Parse("proc add(x):\n    x + 1\nf = lambda y: y * 2\n")
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var procFound, lambdaFound, closureOpcode bool
	for _, value := range chunk.Constants {
		if proto, ok := value.(*bytecode.FunctionProto); ok && proto.Kind == bytecode.FunctionKindProc {
			procFound = true
			for _, instr := range proto.Chunk.Code {
				if instr.Op == bytecode.OpReturn { break }
			}
		}
		if proto, ok := value.(*bytecode.FunctionProto); ok && proto.Kind == bytecode.FunctionKindLambda {
			lambdaFound = true
		}
	}
	for _, instr := range chunk.Code {
		if instr.Op == bytecode.OpMakeClosure { closureOpcode = true }
	}
	if !procFound || !lambdaFound || !closureOpcode {
		t.Fatalf("missing bytecode metadata: proc=%v lambda=%v make_closure=%v", procFound, lambdaFound, closureOpcode)
	}
}

func TestArithmeticAndPrecedence(t *testing.T) {
	expectOutput(t, "print(1 + 2 * 3)\n", "7\n")
	expectOutput(t, "print(10 / 4)\n", "2.5\n")
	expectOutput(t, "print(10 / 5)\n", "2\n")
	expectOutput(t, "print(7 % 3)\n", "1\n")
	expectOutput(t, "print(-5 + 2)\n", "-3\n")
}

func TestIntegerOverflowIsAlwaysRuntimeError(t *testing.T) {
	for _, src := range []string{
		"x = -9223372036854775807 - 1\nprint(-x)\n",
		"x = -9223372036854775807 - 1\nprint(x / -1)\n",
	} {
		prog, err := parser.Parse(src)
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		chunk, err := compiler.Compile(prog)
		if err != nil {
			t.Fatalf("compile error: %v", err)
		}
		v := vm.New()
		builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
		err = v.Run(chunk)
		if err == nil || !strings.Contains(err.Error(), "integer overflow") {
			t.Fatalf("expected integer overflow for %q, got %v", src, err)
		}
	}
}

func TestNativeRangeAggregations(t *testing.T) {
	expectOutput(t, "print(sum(range(1000000000)))\nprint(sum(range(9, -1, -2)))\nprint(min(range(9, -1, -2)), max(range(9, -1, -2)))\n", "499999999500000000\n25\n1 9\n")
}

func TestClockStopwatchNeedsNoUserVariable(t *testing.T) {
	expectOutput(t, "clock_start()\nprint(type(clock_stop()))\n", "float\n")
}

func TestClockStopwatchRequiresStart(t *testing.T) {
	prog, err := parser.Parse("clock_stop()\n")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	err = v.Run(chunk)
	if err == nil || !strings.Contains(err.Error(), "before clock_start") {
		t.Fatalf("expected missing-start error, got %v", err)
	}
}

func TestStringConcatAndComparison(t *testing.T) {
	expectOutput(t, `print("a" + "b")`+"\n", "ab\n")
	expectOutput(t, "print(1 < 2 and 2 < 3)\n", "true\n")
	expectOutput(t, "print(1 > 2 or 3 == 3)\n", "true\n")
	expectOutput(t, "print(not false)\n", "true\n")
}

func TestIfElifElse(t *testing.T) {
	src := `
x = 5
if x < 3:
    print("small")
elif x < 10:
    print("medium")
else:
    print("large")
`
	expectOutput(t, src, "medium\n")
}

func TestWhileBreakContinue(t *testing.T) {
	src := `
i = 0
while i < 10:
    i = i + 1
    if i == 3:
        continue
    if i == 6:
        break
    print(i)
`
	expectOutput(t, src, "1\n2\n4\n5\n")
}

func TestForRangeAndList(t *testing.T) {
	src := `
total = 0
for i in range(5):
    total = total + i
print(total)
`
	expectOutput(t, src, "10\n")
}

func TestRecursiveFunction(t *testing.T) {
	src := `
func fact(n):
    if n <= 1:
        return 1
    return n * fact(n - 1)
print(fact(6))
`
	expectOutput(t, src, "720\n")
}

func TestFunctionLocalsDoNotLeakToGlobal(t *testing.T) {
	src := `
x = 1
func f():
    x = 99
    return x
print(f())
print(x)
`
	expectOutput(t, src, "99\n1\n")
}

func TestListAndDictOperations(t *testing.T) {
	src := `
xs = [1, 2, 3]
xs.push(4)
print(xs)
print(xs.pop())
print(xs)
d = {"a": 1}
d.set("b", 2)
print(d.get("a"), d.get("z", -1))
`
	expectOutput(t, src, "[1, 2, 3, 4]\n4\n[1, 2, 3]\n1 -1\n")
}

func TestIndexingAndNegativeIndex(t *testing.T) {
	src := `
xs = [10, 20, 30]
print(xs[0], xs[-1])
xs[1] = 99
print(xs)
`
	expectOutput(t, src, "10 30\n[10, 99, 30]\n")
}

func TestRuntimeErrorHasLine(t *testing.T) {
	prog, err := parser.Parse("x = 1\ny = x + \"a\"\n")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	err = v.Run(chunk)
	if err == nil {
		t.Fatal("expected runtime error")
	}
	rte, ok := err.(*vm.RuntimeError)
	if !ok {
		t.Fatalf("expected *vm.RuntimeError, got %T", err)
	}
	if rte.Line != 2 {
		t.Fatalf("expected error on line 2, got %d", rte.Line)
	}
}

func TestUndefinedNameError(t *testing.T) {
	prog, _ := parser.Parse("print(nope)\n")
	chunk, _ := compiler.Compile(prog)
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	if err := v.Run(chunk); err == nil {
		t.Fatal("expected undefined name error")
	}
}
