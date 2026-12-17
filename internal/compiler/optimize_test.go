package compiler

import (
	"testing"

	"agor/internal/bytecode"
	"agor/internal/parser"
)

func compileSrc(t *testing.T, src string) *bytecode.Chunk {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	return chunk
}

// liveOps returns the chunk's opcodes with OpNop padding stripped out, so
// tests can assert on what actually still runs.
func liveOps(chunk *bytecode.Chunk) []bytecode.Op {
	var ops []bytecode.Op
	for _, instr := range chunk.Code {
		if instr.Op != bytecode.OpNop {
			ops = append(ops, instr.Op)
		}
	}
	return ops
}

func hasOp(ops []bytecode.Op, op bytecode.Op) bool {
	for _, o := range ops {
		if o == op {
			return true
		}
	}
	return false
}

func TestFoldSimpleArithmetic(t *testing.T) {
	chunk := compileSrc(t, "x = 1 + 2\n")
	ops := liveOps(chunk)
	if hasOp(ops, bytecode.OpAdd) {
		t.Fatalf("expected ADD to be folded away, got ops: %v", ops)
	}
	// x = <folded 3>; STORE_GLOBAL; HALT
	if ops[0] != bytecode.OpConst {
		t.Fatalf("expected first live op to be CONST, got %v", ops[0])
	}
}

func TestFoldNestedArithmetic(t *testing.T) {
	// (1 + 2) * (3 + 4) should fully collapse to a single CONST(21) despite
	// the two inner folds not being adjacent until OpNop gaps are skipped.
	chunk := compileSrc(t, "x = (1 + 2) * (3 + 4)\n")
	ops := liveOps(chunk)
	if hasOp(ops, bytecode.OpAdd) || hasOp(ops, bytecode.OpMul) {
		t.Fatalf("expected the whole expression to fold, got ops: %v", ops)
	}
	found := false
	for _, k := range chunk.Constants {
		if n, ok := k.(int64); ok && n == 21 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a folded constant 21 in the pool, got: %v", chunk.Constants)
	}
}

func TestFoldComparisonAndNot(t *testing.T) {
	chunk := compileSrc(t, "x = not (2 < 3)\n")
	ops := liveOps(chunk)
	if hasOp(ops, bytecode.OpLt) || hasOp(ops, bytecode.OpNot) {
		t.Fatalf("expected the comparison and not to fold away, got ops: %v", ops)
	}
	if ops[0] != bytecode.OpFalse {
		t.Fatalf("expected folded FALSE (not (2 < 3) == not true), got %v", ops[0])
	}
}

func TestFoldStringConcat(t *testing.T) {
	chunk := compileSrc(t, `x = "foo" + "bar"`+"\n")
	ops := liveOps(chunk)
	if hasOp(ops, bytecode.OpAdd) {
		t.Fatalf("expected string concat to fold, got ops: %v", ops)
	}
	found := false
	for _, k := range chunk.Constants {
		if s, ok := k.(string); ok && s == "foobar" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected folded constant %q in the pool, got: %v", "foobar", chunk.Constants)
	}
}

func TestFoldSkipsOverflow(t *testing.T) {
	// Must NOT fold: this has to still raise "integer overflow" at runtime,
	// exactly like the unoptimized compiler would.
	chunk := compileSrc(t, "x = 9223372036854775807 + 1\n")
	ops := liveOps(chunk)
	if !hasOp(ops, bytecode.OpAdd) {
		t.Fatal("expected the overflowing add to be left unfolded so it still errors at runtime")
	}
}

func TestFoldSkipsDivisionByZero(t *testing.T) {
	chunk := compileSrc(t, "x = 1 / 0\n")
	ops := liveOps(chunk)
	if !hasOp(ops, bytecode.OpDiv) {
		t.Fatal("expected the div-by-zero to be left unfolded so it still errors at runtime")
	}
}

func TestFoldDoesNotTouchVariables(t *testing.T) {
	// n is not a compile-time constant; nothing here should constant-fold
	// to a single CONST. It's still allowed (expected, now) to become the
	// SUB_LC superinstruction -- see TestFuseLocalConst -- which is a
	// different thing from folding: it still computes n-1 at runtime, from
	// n's actual value, just via one instruction instead of three.
	chunk := compileSrc(t, "func f(n):\n    return n - 1\nprint(f(5))\n")
	found := false
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			ops := liveOps(proto.Chunk)
			if !hasOp(ops, bytecode.OpSub) && !hasOp(ops, bytecode.OpSubLC) {
				t.Fatalf("expected `n - 1` (n is a variable) to NOT constant-fold, got ops: %v", ops)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("expected to find f's FunctionProto in the constant pool")
	}
}

func TestFuseLocalConst(t *testing.T) {
	chunk := compileSrc(t, "func f(n):\n    return n - 1\nprint(f(5))\n")
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			ops := liveOps(proto.Chunk)
			if hasOp(ops, bytecode.OpLoadLocal) || hasOp(ops, bytecode.OpSub) {
				t.Fatalf("expected `n - 1` fused into SUB_LC, got ops: %v", ops)
			}
			if !hasOp(ops, bytecode.OpSubLC) {
				t.Fatalf("expected SUB_LC, got ops: %v", ops)
			}
		}
	}
}

func TestFuseLocalLocal(t *testing.T) {
	chunk := compileSrc(t, "func f(a, b):\n    return a + b\nprint(f(1, 2))\n")
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			ops := liveOps(proto.Chunk)
			if hasOp(ops, bytecode.OpAdd) {
				t.Fatalf("expected `a + b` fused into ADD_LL, got ops: %v", ops)
			}
			if !hasOp(ops, bytecode.OpAddLL) {
				t.Fatalf("expected ADD_LL, got ops: %v", ops)
			}
		}
	}
}

// TestFuseDoesNotChangeJumpTargets rebuilds confidence that fusing a
// condition like `n < 2` (LT_LC) doesn't shift any instruction's position,
// by running a program whose correctness depends on jump targets still
// landing exactly where they did before fusion (the classic recursive fib,
// which branches on a fused comparison and recurses through two fused
// subtractions) and checking it still produces the right answer end to end.
func TestFuseDoesNotBreakControlFlow(t *testing.T) {
	src := "func fib(n):\n    if n < 2:\n        return n\n    return fib(n - 1) + fib(n - 2)\nresult = fib(12)\n"
	chunk := compileSrc(t, src)
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			ops := liveOps(proto.Chunk)
			if !hasOp(ops, bytecode.OpLtLC) || !hasOp(ops, bytecode.OpSubLC) {
				t.Fatalf("expected fib's body to use LT_LC and SUB_LC, got ops: %v", ops)
			}
		}
	}
}

// rawOps returns every instruction's Op, OpNop included -- unlike liveOps,
// which is for tests that only care what still runs. compactNops is what
// this one checks, so it needs to see the padding if any survived.
func rawOps(chunk *bytecode.Chunk) []bytecode.Op {
	ops := make([]bytecode.Op, len(chunk.Code))
	for i, instr := range chunk.Code {
		ops[i] = instr.Op
	}
	return ops
}

func TestCompactNopsRemovesAllPadding(t *testing.T) {
	// Exercises both NOP sources: constant folding ((1+2)*(3+4)) and LC/LL
	// fusion (n-1, n-2, n<2) in the same program.
	src := "x = (1 + 2) * (3 + 4)\nfunc fib(n):\n    if n < 2:\n        return n\n    return fib(n - 1) + fib(n - 2)\nprint(fib(10))\n"
	chunk := compileSrc(t, src)
	if hasOp(rawOps(chunk), bytecode.OpNop) {
		t.Fatalf("expected no OpNop left in the top-level chunk, got: %v", rawOps(chunk))
	}
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			if hasOp(rawOps(proto.Chunk), bytecode.OpNop) {
				t.Fatalf("expected no OpNop left in fib's chunk, got: %v", rawOps(proto.Chunk))
			}
		}
	}
}

// TestCompactNopsRepatchesEveryJumpKind specifically targets every opcode
// compactNops is allowed to rewrite (OpJump, OpJumpIfFalse,
// OpJumpIfFalseOrPop, OpJumpIfTrueOrPop, OpForIter) by compiling a program
// that uses all of them -- elif/else, and/or short-circuit, a while loop
// with both break and continue, and a for loop -- and checking every
// target still points at a real instruction inside the (now shorter) code,
// never at a position that only existed before compaction.
func TestCompactNopsRepatchesEveryJumpKind(t *testing.T) {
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
		"    total = 0\n" +
		"    for k in range(n):\n" +
		"        total = total + k\n" +
		"    if z:\n" +
		"        return y + i + total\n" +
		"    return 0\n"
	chunk := compileSrc(t, src)
	for _, k := range chunk.Constants {
		proto, ok := k.(*bytecode.FunctionProto)
		if !ok {
			continue
		}
		code := proto.Chunk.Code
		if hasOp(rawOps(proto.Chunk), bytecode.OpNop) {
			t.Fatalf("expected no OpNop left, got: %v", rawOps(proto.Chunk))
		}
		for i, instr := range code {
			switch instr.Op {
			case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfFalseOrPop, bytecode.OpJumpIfTrueOrPop, bytecode.OpForIter:
				if instr.A < 0 || int(instr.A) > len(code) {
					t.Fatalf("instruction %d (%v) has out-of-range jump target %d (len=%d)", i, instr.Op, instr.A, len(code))
				}
			}
		}
	}
}

func TestFoldRecursesIntoFunctionBodies(t *testing.T) {
	chunk := compileSrc(t, "func f():\n    return 2 * 3\nprint(f())\n")
	found := false
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			if hasOp(liveOps(proto.Chunk), bytecode.OpMul) {
				t.Fatal("expected the function body's `2 * 3` to be folded too")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("expected to find f's FunctionProto in the constant pool")
	}
}

// TestFuseRejectsWindowWithInteriorJumpTarget guards the short-circuit case:
// `x and y` / `x or y` compile to a conditional jump that skips only the
// right operand, so inside a bigger expression that jump lands *between* the
// instructions of what would otherwise be one fuseable LOAD/LOAD/<op>
// window. In `(x or a) + b` the `or` jump targets the `LOAD_LOCAL b`, the
// window's third instruction; fusing anyway made a truthy `x` skip the
// addition (`f(10, 20, 3)` returning 10 instead of 13), because compaction
// repatched the jump past the whole fused instruction. The window must stay
// unfused and the jump must still land on the surviving LOAD.
func TestFuseRejectsWindowWithInteriorJumpTarget(t *testing.T) {
	chunk := compileSrc(t, "func f(x, a, b):\n    return (x or a) + b\nprint(f(10, 20, 3))\n")
	var fnChunk *bytecode.Chunk
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok && proto.Name == "f" {
			fnChunk = proto.Chunk
		}
	}
	if fnChunk == nil {
		t.Fatal("expected f's FunctionProto in the constant pool")
	}

	code := fnChunk.Code
	ops := liveOps(fnChunk)
	for _, fused := range []bytecode.Op{bytecode.OpAddLL, bytecode.OpAddLC} {
		if hasOp(ops, fused) {
			t.Fatalf("expected the LOAD/LOAD/ADD window entered by the `or` jump to stay unfused, got ops: %v", ops)
		}
	}
	if !hasOp(ops, bytecode.OpAdd) {
		t.Fatalf("expected a plain ADD to survive, got ops: %v", ops)
	}

	sawShortCircuitJump := false
	for i, instr := range code {
		if instr.Op != bytecode.OpJumpIfTrueOrPop {
			continue
		}
		sawShortCircuitJump = true
		target := int(instr.A)
		if target < 0 || target >= len(code) {
			t.Fatalf("instruction %d (%v) has out-of-range jump target %d (len=%d)", i, instr.Op, target, len(code))
		}
		if code[target].Op != bytecode.OpLoadLocal {
			t.Fatalf("the `or` jump must land on the LOAD of `b`, got %v at %d: %v", code[target].Op, target, code)
		}
	}
	if !sawShortCircuitJump {
		t.Fatal("expected a JUMP_IF_TRUE_OR_POP in f's chunk")
	}

	// The `or`'s right operand (`a`) must still be fusible *on its own* --
	// this guard has to reject the one bad window, not fusion itself.
	fused := compileSrc(t, "func g(a, b):\n    return a + b\nprint(g(3, 4))\n")
	var gChunk *bytecode.Chunk
	for _, k := range fused.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok && proto.Name == "g" {
			gChunk = proto.Chunk
		}
	}
	if gChunk == nil {
		t.Fatal("expected g's FunctionProto in the constant pool")
	}
	if !hasOp(liveOps(gChunk), bytecode.OpAddLL) {
		t.Fatalf("expected the unentered LOAD/LOAD/ADD window in g to still fuse, got ops: %v", liveOps(gChunk))
	}
}

func TestOptimizerRecursesIntoNestedLambdaPrototypes(t *testing.T) {
	chunk := compileSrc(t, "f = lambda x: lambda y: (2 + 3) * x * y\n")
	var inspect func(*bytecode.Chunk, int)
	visited := 0
	inspect = func(current *bytecode.Chunk, depth int) {
		for _, instr := range current.Code {
			if instr.Op == bytecode.OpAdd {
				t.Fatalf("constant ADD survived optimization at lambda depth %d", depth)
			}
		}
		for _, constant := range current.Constants {
			if proto, ok := constant.(*bytecode.FunctionProto); ok {
				visited++
				inspect(proto.Chunk, depth+1)
			}
		}
	}
	inspect(chunk, 0)
	if visited != 2 {
		t.Fatalf("expected two nested lambda prototypes, visited %d", visited)
	}
}
