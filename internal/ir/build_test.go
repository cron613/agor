package ir_test

import (
	"strings"
	"testing"

	"agor/internal/ir"
	"agor/internal/parser"
)

func build(t *testing.T, src string) *ir.Module {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	mod, err := ir.Build(prog)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return mod
}

// returnedValues lists the operand of every Ret terminator in fn, so a test
// can assert what a function actually returns.
func returnedValues(fn *ir.Function) []ir.Value {
	var out []ir.Value
	for _, blk := range fn.Blocks {
		if r, ok := blk.Term.(*ir.Ret); ok {
			out = append(out, r.Value)
		}
	}
	return out
}

func findByOp(fn *ir.Function, op ir.Op) []*ir.Instruction {
	var out []*ir.Instruction
	for _, blk := range fn.Blocks {
		for _, instr := range blk.Instrs {
			if instr.Op == op {
				out = append(out, instr)
			}
		}
	}
	return out
}

// TestIndependentArithmetic is the project roadmap's own worked example:
//
//	a = x + y
//	b = p + q
//	c = a * b
//
// %1 (the first ADD) and %2 (the second ADD) must be reported independent of
// each other, and %3 (the MUL) must depend on both.
func TestIndependentArithmetic(t *testing.T) {
	// Local variables (inside a function) are the ones this package tracks
	// as SSA values -- see internal/ir's package doc. Top-level names are
	// globals, which this package deliberately does not thread through the
	// dependency graph (see TestGlobalLoadsAreNotAliased below), so the
	// roadmap's own worked example needs a function body to exercise the
	// data-dependency machinery it's actually meant to test.
	mod := build(t, "func f(x, y, p, q):\n    a = x + y\n    b = p + q\n    c = a * b\n    return c\n")
	fn := mod.Functions[0]
	adds := findByOp(fn, ir.OpAdd)
	muls := findByOp(fn, ir.OpMul)
	if len(adds) != 2 {
		t.Fatalf("want 2 ADD instructions, got %d", len(adds))
	}
	if len(muls) != 1 {
		t.Fatalf("want 1 MUL instruction, got %d", len(muls))
	}
	add1, add2, mul := adds[0], adds[1], muls[0]

	dg := ir.BuildDepGraph(fn)
	if !dg.Independent(add1, add2) {
		t.Errorf("the two ADDs should be independent")
	}
	if !dg.DependsOn(mul, add1) {
		t.Errorf("MUL should depend on the first ADD")
	}
	if !dg.DependsOn(mul, add2) {
		t.Errorf("MUL should depend on the second ADD")
	}
	if dg.Independent(mul, add1) || dg.Independent(mul, add2) {
		t.Errorf("MUL should not be reported independent of either ADD")
	}
}

func TestIndependentGroups(t *testing.T) {
	mod := build(t, "func f(x, y, p, q):\n    a = x + y\n    b = p + q\n    c = a * b\n    return c\n")
	fn := mod.Functions[0]
	dg := ir.BuildDepGraph(fn)
	groups := dg.IndependentGroups(fn.Entry)
	addGroups := groups[ir.OpAdd]
	if len(addGroups) != 1 || len(addGroups[0]) != 2 {
		t.Fatalf("want the two independent ADDs batched into one group of 2, got %v", addGroups)
	}
}

// TestGlobalLoadsAreNotAliased documents a deliberate Phase 1 limitation:
// unlike locals, globals are not SSA-tracked (see internal/ir's package
// doc), so two reads of the same global after a store each get their own
// OpLoadGlobal instead of reusing one SSA value. This is conservative, not
// wrong -- a concurrent `spawn` could change a global between two reads
// (see internal/vm's globalsMu) -- but it does mean the dependency graph
// can't see "through" a global the way it can through a local.
func TestGlobalLoadsAreNotAliased(t *testing.T) {
	mod := build(t, "a = 1\nb = a + 1\nc = a + 2\n")
	loads := findByOp(mod.TopLevel, ir.OpLoadGlobal)
	if len(loads) != 2 {
		t.Fatalf("want 2 separate OpLoadGlobal for `a`, got %d:\n%s", len(loads), ir.Dump(mod.TopLevel))
	}
}

// TestIfMergePhi checks that a local reassigned differently on each branch
// of an if/else gets a Phi at the merge point, and that the value read after
// the if resolves to that Phi rather than to either branch's own value.
func TestIfMergePhi(t *testing.T) {
	mod := build(t, "func f(n):\n    if n < 0:\n        x = 1\n    else:\n        x = 2\n    return x\n")
	if len(mod.Functions) != 1 {
		t.Fatalf("want 1 function, got %d", len(mod.Functions))
	}
	fn := mod.Functions[0]
	phis := findByOp(fn, ir.OpPhi)
	if len(phis) != 1 {
		t.Fatalf("want 1 Phi at the if-merge, got %d:\n%s", len(phis), ir.Dump(fn))
	}

	var ret *ir.Ret
	for _, blk := range fn.Blocks {
		if r, ok := blk.Term.(*ir.Ret); ok && r.Value != ir.Undef {
			ret = r
		}
	}
	if ret == nil {
		t.Fatalf("expected a `return x` with a value:\n%s", ir.Dump(fn))
	}
	if ret.Value != phis[0].Result {
		t.Errorf("return should read the merge Phi's result (%v), got %v", phis[0].Result, ret.Value)
	}
}

// TestWhileLoopPhi checks that a while loop whose body reassigns a local
// (the classic counter-increment pattern) gets a header Phi whose two
// operands are the pre-loop value and the latch (end-of-body) value.
func TestWhileLoopPhi(t *testing.T) {
	mod := build(t, "func f(n):\n    i = 0\n    while i < n:\n        i = i + 1\n    return i\n")
	fn := mod.Functions[0]
	phis := findByOp(fn, ir.OpPhi)
	if len(phis) != 1 {
		t.Fatalf("want 1 header Phi for `i`, got %d:\n%s", len(phis), ir.Dump(fn))
	}
	phi := phis[0]
	if len(phi.Args) != 2 {
		t.Fatalf("header Phi should have exactly 2 operands (preheader, latch), got %d", len(phi.Args))
	}
	if phi.Args[0] == ir.Undef {
		t.Errorf("preheader operand should be the i=0 constant's value, not Undef")
	}
	if phi.Args[1] == ir.Undef {
		t.Errorf("latch operand should be the loop body's final `i`, not Undef")
	}
	if phi.Args[0] == phi.Args[1] {
		t.Errorf("preheader and latch operands should differ (i changes across the backedge)")
	}

	var forBranches, branches int
	for _, blk := range fn.Blocks {
		switch blk.Term.(type) {
		case *ir.Branch:
			branches++
		case *ir.ForBranch:
			forBranches++
		}
	}
	if branches == 0 {
		t.Errorf("expected at least one Branch terminator for the while condition")
	}
}

// TestForLoopStructure checks a `for x in range(...)` loop builds a
// ForBranch header and an OpForIterValue binding at the top of the body.
func TestForLoopStructure(t *testing.T) {
	mod := build(t, "func f(n):\n    total = 0\n    for i in range(n):\n        total = total + i\n    return total\n")
	fn := mod.Functions[0]

	foundForBranch := false
	for _, blk := range fn.Blocks {
		if _, ok := blk.Term.(*ir.ForBranch); ok {
			foundForBranch = true
		}
	}
	if !foundForBranch {
		t.Fatalf("expected a ForBranch terminator:\n%s", ir.Dump(fn))
	}
	if n := len(findByOp(fn, ir.OpForIterValue)); n != 1 {
		t.Fatalf("want 1 OpForIterValue, got %d", n)
	}
	if n := len(findByOp(fn, ir.OpGetIter)); n != 1 {
		t.Fatalf("want 1 OpGetIter, got %d", n)
	}
	// Both `i` (the loop's own binding) and `total` (reassigned in the body)
	// need a header Phi: every iteration writes i without an AssignStmt in
	// the body, so only a phi can carry it across the backedge.
	if n := len(findByOp(fn, ir.OpPhi)); n != 2 {
		t.Fatalf("want 2 header Phis (`i` and `total`), got %d:\n%s", n, ir.Dump(fn))
	}
}

// TestForLoopBindingPhi is the P2 finding from PR #1's Codex review: the
// for-loop binding variable must be part of the header phi set, otherwise
// the backedge's binding never reaches the header and a read after normal
// loop exhaustion sees the pre-loop definition -- `for i in [1, 2]: print(i)`
// followed by `return i` used to lower to `RET undef`.
func TestForLoopBindingPhi(t *testing.T) {
	mod := build(t, "func f():\n    for i in [1, 2]:\n        print(i)\n    return i\n")
	fn := mod.Functions[0]
	phis := findByOp(fn, ir.OpPhi)
	if len(phis) != 1 {
		t.Fatalf("want 1 header Phi for `i`, got %d:\n%s", len(phis), ir.Dump(fn))
	}
	binds := findByOp(fn, ir.OpForIterValue)
	if len(binds) != 1 {
		t.Fatalf("want 1 OpForIterValue, got %d", len(binds))
	}
	phi := phis[0]
	if phi.Args[0] != ir.Undef {
		t.Errorf("preheader operand should be Undef (i is first bound inside the loop), got %v", phi.Args[0])
	}
	if phi.Args[1] != binds[0].Result {
		t.Errorf("latch operand should be the body's FOR_ITER_VALUE binding %v, got %v", binds[0].Result, phi.Args[1])
	}
	// The loop-exit block's RET comes first; the trailing `RET undef` is the
	// implicit fall-through return every function gets.
	if got := returnedValues(fn); len(got) == 0 || got[0] != phi.Result {
		t.Errorf("`return i` must return the header Phi %v, got %v:\n%s", phi.Result, got, ir.Dump(fn))
	}

	// Same for a name that *is* initialized before the loop: the phi has to
	// take the pre-loop definition on the preheader edge and the binding on
	// the backedge, so the exit no longer returns the stale initial value.
	mod = build(t, "func g():\n    i = 99\n    for i in [1, 2]:\n        print(i)\n    return i\n")
	fn = mod.Functions[0]
	phis = findByOp(fn, ir.OpPhi)
	if len(phis) != 1 {
		t.Fatalf("want 1 header Phi for `i`, got %d:\n%s", len(phis), ir.Dump(fn))
	}
	binds = findByOp(fn, ir.OpForIterValue)
	phi = phis[0]
	stale := ir.Undef
	for _, c := range findByOp(fn, ir.OpConst) {
		if iv, ok := c.Imm.(int64); ok && iv == 99 {
			stale = c.Result
		}
	}
	if stale == ir.Undef {
		t.Fatalf("expected the `i = 99` CONST:\n%s", ir.Dump(fn))
	}
	if phi.Args[0] != stale {
		t.Errorf("preheader operand should be the `i = 99` value %v, got %v:\n%s", stale, phi.Args[0], ir.Dump(fn))
	}
	if phi.Args[0] == phi.Args[1] {
		t.Errorf("preheader and latch operands should differ (i changes across the backedge)")
	}
	if phi.Args[1] != binds[0].Result {
		t.Errorf("latch operand should be the body's FOR_ITER_VALUE binding %v, got %v", binds[0].Result, phi.Args[1])
	}
	// The loop-exit block's RET comes first; the trailing `RET undef` is the
	// implicit fall-through return every function gets.
	if got := returnedValues(fn); len(got) == 0 || got[0] != phi.Result {
		t.Errorf("`return i` must return the header Phi %v, got %v:\n%s", phi.Result, got, ir.Dump(fn))
	}
}

// TestRecursiveCall checks a recursive function (fib) builds an if/return
// structure with two self-calls and that the dependency graph connects the
// final ADD to both CALLs.
func TestRecursiveCall(t *testing.T) {
	mod := build(t, "func fib(n):\n    if n < 2:\n        return n\n    return fib(n - 1) + fib(n - 2)\nfib(10)\n")
	if len(mod.Functions) != 1 || mod.Functions[0].Name != "fib" {
		t.Fatalf("expected one function named fib, got %+v", mod.Functions)
	}
	fn := mod.Functions[0]
	calls := findByOp(fn, ir.OpCall)
	if len(calls) != 2 {
		t.Fatalf("want 2 recursive calls, got %d:\n%s", len(calls), ir.Dump(fn))
	}
	adds := findByOp(fn, ir.OpAdd)
	if len(adds) != 1 {
		t.Fatalf("want 1 ADD combining the two calls, got %d", len(adds))
	}
	dg := ir.BuildDepGraph(fn)
	if !dg.DependsOn(adds[0], calls[0]) || !dg.DependsOn(adds[0], calls[1]) {
		t.Errorf("the final ADD should depend on both recursive calls")
	}

	// The top-level script's own call to fib(10) must show up as a CALL
	// against an OpLoadGlobal("fib"), not duplicated into fib's own body.
	topCalls := findByOp(mod.TopLevel, ir.OpCall)
	if len(topCalls) != 1 {
		t.Fatalf("want 1 top-level call, got %d", len(topCalls))
	}
}

// TestBreakContinue exercises a while loop using both break and continue,
// just checking it builds without error and produces a sane, non-empty
// dump -- Phase 1 doesn't need more than structural sanity here.
func TestBreakContinue(t *testing.T) {
	mod := build(t, "func f(n):\n    i = 0\n    total = 0\n    while i < n:\n        i = i + 1\n        if i == 2:\n            continue\n        if i == 5:\n            break\n        total = total + i\n    return total\n")
	fn := mod.Functions[0]
	dump := ir.Dump(fn)
	if !strings.Contains(dump, "RET") {
		t.Fatalf("expected a RET terminator somewhere:\n%s", dump)
	}
}

func TestDumpFormat(t *testing.T) {
	mod := build(t, "a = 1 + 2\n")
	dump := ir.Dump(mod.TopLevel)
	if !strings.Contains(dump, "= ADD") {
		t.Fatalf("expected an '= ADD' instruction in dump, got:\n%s", dump)
	}
}
