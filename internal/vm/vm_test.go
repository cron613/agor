package vm_test

import (
	"bytes"
	"strings"
	"testing"

	"agor/internal/builtins"
	"agor/internal/bytecode"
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

// TestFusedSuperinstructionsMatchUnfusedSemantics exercises
// internal/compiler's LC/LL fusion (see optimize.go's fuseLocalOps and
// internal/bytecode/opcode.go's doc comment on OpAddLC et al.) end to end
// through the real VM, not just at the opcode level: recursion (so a fused
// LT_LC branch condition and two fused SUB_LC argument expressions must
// still land every jump correctly), local-local fusion, mixed int/float
// operands (which must still go through binaryArith's slow path, not the
// int64 fast path), and the error cases a fused instruction must still
// raise exactly like its unfused form would.
func TestFusedSuperinstructionsMatchUnfusedSemantics(t *testing.T) {
	expectOutput(t, "func fib(n):\n    if n < 2:\n        return n\n    return fib(n - 1) + fib(n - 2)\nprint(fib(12))\n", "144\n")
	expectOutput(t, "func f(a, b):\n    return a + b\nprint(f(3, 4))\n", "7\n")
	expectOutput(t, "func f(a, b):\n    return a < b\nprint(f(3, 4))\nprint(f(4, 3))\n", "true\nfalse\n")
	expectOutput(t, "func f(n):\n    return n + 1.5\nprint(f(2))\n", "3.5\n")
	expectOutput(t, "func f(a, b):\n    return a * b\nprint(f(2.5, 4))\n", "10.0\n")

	// Must still raise the same runtime error a fused SUB_LC's unfused form
	// would (the fused path reuses intArith unchanged -- see execFused).
	// -9223372036854775807-1 folds (at the call site) to the exactly
	// representable math.MinInt64; passing that in as n is what makes `n -
	// 1` overflow *inside* f's own fused SUB_LC.
	prog, err := parser.Parse("func f(n):\n    return n - 1\nprint(f(-9223372036854775807 - 1))\n")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	if err := v.Run(chunk); err == nil || !strings.Contains(err.Error(), "integer overflow") {
		t.Fatalf("expected integer overflow through the fused SUB_LC path, got %v", err)
	}
}

// TestCompactNopsRepatchesControlFlowEndToEnd runs a function that uses
// every jump-target opcode compactNops is allowed to rewrite (elif/else,
// `and` short-circuit, a while loop with both continue and break, a for
// loop) -- all over *local* variables so LC fusion is also in play -- and
// checks the hand-traced result, not just that the jump targets land
// in-range (see internal/compiler's TestCompactNopsRepatchesEveryJumpKind
// for that structural check). For n=6: the if/elif/else picks the else
// branch (y=3); the while loop adds i to y on every iteration except i=2
// (continue, skipped) and stops at i=5 (break, before y is updated that
// iteration) -- y=3+1+3+4=11, i=5; the for loop sums range(6) -- total=15.
func TestCompactNopsRepatchesControlFlowEndToEnd(t *testing.T) {
	src := "func f(n):\n" +
		"    if n < 2:\n" +
		"        y = 1\n" +
		"    elif n < 4:\n" +
		"        y = 2\n" +
		"    else:\n" +
		"        y = 3\n" +
		"    z = n > 0 and n < 100\n" +
		"    i = 0\n" +
		"    while i < n:\n" +
		"        i = i + 1\n" +
		"        if i == 2:\n" +
		"            continue\n" +
		"        if i == 5:\n" +
		"            break\n" +
		"        y = y + i\n" +
		"    total = 0\n" +
		"    for k in range(n):\n" +
		"        total = total + k\n" +
		"    print(y)\n" +
		"    print(z)\n" +
		"    print(i)\n" +
		"    print(total)\n" +
		"    return 0\n" +
		"f(6)\n"
	expectOutput(t, src, "11\ntrue\n5\n15\n")
}

// TestMaxCallDepthExceeded guards the doCall fast-path/memo-path split
// (internal/vm's callFunction/callMemoized) and pre-sizing vm.frames to
// MaxCallDepth capacity (New/newChild): unbounded recursion must still be
// caught as a catchable RuntimeError at the same depth limit, never a Go
// stack overflow, regardless of how the frame slice is pre-allocated.
func TestMaxCallDepthExceeded(t *testing.T) {
	src := "func rec(n):\n    return rec(n + 1)\nrec(0)\n"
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
	if err := v.Run(chunk); err == nil || !strings.Contains(err.Error(), "maximum recursion depth exceeded") {
		t.Fatalf("expected max recursion depth error, got %v", err)
	}
}

// TestReturnInsideForLoopDoesNotLeakIterator guards a bug found while
// stress-testing a metacircular-interpreter prototype written in Agor
// (predates this session's optimizer work -- reproduced against the
// pre-session VM too): a `for` loop's iterator sits on the operand stack
// for the loop's whole duration (pushed once by OpGetIter, popped only when
// the loop exits normally through its own trailing OpPop -- see
// internal/compiler's compileFor). `return` from inside the loop body exits
// straight through OpReturn instead, bypassing that cleanup, so the
// iterator was permanently left behind -- one leaked stack slot per call.
// See internal/compiler's loopCtx.isFor and OpReturn's doc comment for the
// fix (OpReturn's operand now carries how many enclosing `for` loops to
// discard). A single leak doesn't show up immediately; calling enough
// times in a row is what exposes the cumulative stack misalignment.
func TestReturnInsideForLoopDoesNotLeakIterator(t *testing.T) {
	src := `
func f(x):
    for i in range(3):
        if i == 1:
            return x
    return -1

print(f(10))
print(f(20))
print(f(30))
print(f(40))
print(f(50))
`
	expectOutput(t, src, "10\n20\n30\n40\n50\n")
}

func TestReturnInsideNestedForLoopsDiscardsBothIterators(t *testing.T) {
	src := `
func f(x):
    for i in range(2):
        for j in range(2):
            if j == 1:
                return x
    return -1

print(f(1))
print(f(2))
print(f(3))
`
	expectOutput(t, src, "1\n2\n3\n")
}

func TestReturnInsideForInsideWhileOnlyDiscardsForIterator(t *testing.T) {
	src := `
func f(x):
    n = 0
    while n < 3:
        for i in range(3):
            if i == 1:
                return x
        n = n + 1
    return -1

print(f(100))
print(f(200))
print(f(300))
`
	expectOutput(t, src, "100\n200\n300\n")
}

// TestBreakInsideForLoopStillCleansUpIterator is a regression guard in the
// other direction: `break` already worked before this fix (it jumps
// straight to the loop's own exit, which already runs the trailing OpPop),
// so the `return` fix must not change that.
func TestBreakInsideForLoopStillCleansUpIterator(t *testing.T) {
	src := `
func f():
    total = 0
    for i in range(5):
        if i == 2:
            break
        total = total + i
    return total

print(f())
print(f())
print(f())
`
	expectOutput(t, src, "1\n1\n1\n")
}

// TestShortCircuitOperandOfArithmeticNotFusedAway guards the P1 finding from
// PR #1's Codex review: `and`/`or` emit a jump that skips only their right
// operand, so when a short-circuit is an operand of a larger expression that
// jump lands in the middle of what the optimizer would otherwise fold or
// fuse (see internal/compiler's interiorIsJumpTarget). Fusing it made a
// truthy left operand skip the surrounding arithmetic entirely --
// `f(10, 20, 3)` returned 10 instead of 13.
func TestShortCircuitOperandOfArithmeticNotFusedAway(t *testing.T) {
	// LOAD_LOCAL/LOAD_LOCAL/ADD window entered by the `or`/`and` jump.
	expectOutput(t, "func f(x, a, b):\n    return (x or a) + b\nprint(f(10, 20, 3))\nprint(f(0, 20, 3))\n", "13\n23\n")
	expectOutput(t, "func f(x, a, b):\n    return (x and a) + b\nprint(f(5, 20, 3))\nprint(f(0, 20, 3))\n", "23\n3\n")
	// Same hazard for the folding pass: LOAD_LOCAL/CONST/CONST/ADD, where the
	// two constants are what folding would have merged.
	expectOutput(t, "func f(x):\n    return (x or 1) + 2\nprint(f(10))\nprint(f(0))\n", "12\n3\n")
	expectOutput(t, "func f(x):\n    return (x and 1) + 2\nprint(f(5))\nprint(f(0))\n", "3\n2\n")
	// A short-circuit under a comparison: the jump then targets the right
	// operand's LOAD in the middle of a LOAD/LOAD/<cmp> window.
	expectOutput(t, "func f(x, a, b):\n    return (x or a) > b\nprint(f(10, 20, 3))\nprint(f(0, 20, 3))\n", "true\ntrue\n")
	expectOutput(t, "func f(x, a, b):\n    return (x or a) < b\nprint(f(10, 20, 3))\nprint(f(0, 20, 3))\n", "false\nfalse\n")
}
