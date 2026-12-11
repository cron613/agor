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
	// n is not a compile-time constant; nothing here should fold.
	chunk := compileSrc(t, "func f(n):\n    return n - 1\nprint(f(5))\n")
	found := false
	for _, k := range chunk.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			if !hasOp(liveOps(proto.Chunk), bytecode.OpSub) {
				t.Fatal("expected `n - 1` (n is a variable) to NOT be folded")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("expected to find f's FunctionProto in the constant pool")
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

func TestOptimizerRecursesIntoNestedLambdaPrototypes(t *testing.T) {
	chunk := compileSrc(t, "f = lambda x: lambda y: (2 + 3) * x * y\\n")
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
