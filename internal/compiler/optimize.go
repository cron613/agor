package compiler

import (
	"math"

	"agor/internal/bytecode"
)

// optimizeChunk runs constant folding and LC/LL fusion over chunk.Code,
// then compacts away every OpNop the two left behind (repatching every
// jump target to match), and recurses into every function constant's own
// chunk (a compiled program's function bodies live as *bytecode.FunctionProto
// entries in the top-level chunk's constant pool, never nested more than
// one level since Agor disallows nested func declarations).
//
// foldConstants and fuseLocalOps are each provably safe on their own terms
// (see their doc comments) and leave OpNop padding instead of actually
// removing instructions, specifically so neither one has to repatch jump
// targets itself. compactNops is what finally removes that padding and
// does the one repatching pass both of them deferred -- see its doc
// comment for why that's still safe.
func optimizeChunk(c *bytecode.Chunk) {
	// A nested constant expression like `(1 + 2) * (3 + 4)` needs more than
	// one pass: the first pass folds each `+` into a CONST followed by
	// OpNop padding, and only *then* are the two folded CONSTs adjacent
	// enough (with NOPs skipped, see nextReal) for the second pass to fold
	// the `*` too. Loop until a pass folds nothing further; each pass only
	// shrinks the live instruction count or leaves it the same, so this
	// always terminates.
	for foldConstants(c) {
	}
	// fuseLocalOps runs after folding reaches a fixed point so a pattern
	// like `1 + 2` (already a single CONST by then) is never mistaken for
	// one it isn't; it only ever replaces a LOAD_LOCAL-headed window with
	// one of its own superinstructions, which can't expose a *new*
	// constant-foldable pattern, so one pass suffices (see its doc comment).
	fuseLocalOps(c)
	// Only now, with every OpNop the two passes above produced already in
	// place, is it safe to compact them all away in one shot and repatch
	// every jump target at once.
	compactNops(c)
	for _, k := range c.Constants {
		if proto, ok := k.(*bytecode.FunctionProto); ok {
			optimizeChunk(proto.Chunk)
		}
	}
}

// fuseLocalOps collapses "LOAD_LOCAL; CONST; <op>" and "LOAD_LOCAL;
// LOAD_LOCAL; <op>" -- for op in {ADD, SUB, MUL, LT, GT, LE, GE} -- into one
// of bytecode's LC/LL superinstructions (see their doc comment in
// internal/bytecode/opcode.go). This is safe by the same invariant
// foldConstants already relies on: internal/compiler never emits a jump
// target in the *middle* of a single expression's instruction sequence
// (jump targets only ever land at statement/block boundaries), so a window
// of three instructions the compiler emitted back-to-back for one
// expression can never be entered partway through -- replacing it in place
// (same positions, so no jump target elsewhere needs repatching) can only
// change what happens if entered at its first instruction, which is exactly
// what's being replaced.
//
// Unlike foldConstants this only needs one pass: the two instructions a
// fusion consumes are turned into OpNop, which never starts a new LC/LL
// window (OpNop isn't OpLoadLocal), and the fused instruction's own result
// still ends up on the stack exactly where the unfused sequence would have
// left it, so a *following* window (e.g. the outer `+` in `(a+b)+c`) is
// completely unaffected and still matches or doesn't on its own terms.
func fuseLocalOps(c *bytecode.Chunk) {
	code := c.Code
	for i := 0; i+2 < len(code); i++ {
		if code[i].Op != bytecode.OpLoadLocal {
			continue
		}
		j, k := i+1, i+2
		localA := code[i].A
		if !bytecode.FitsAB(localA) {
			continue
		}

		switch code[j].Op {
		case bytecode.OpConst:
			op, ok := fusedLC(code[k].Op)
			if !ok || !bytecode.FitsAB(code[j].A) {
				continue
			}
			code[i] = bytecode.Instruction{Op: op, A: bytecode.PackAB(localA, code[j].A), Line: code[i].Line}
			code[j] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[j].Line}
			code[k] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[k].Line}
		case bytecode.OpLoadLocal:
			op, ok := fusedLL(code[k].Op)
			if !ok || !bytecode.FitsAB(code[j].A) {
				continue
			}
			code[i] = bytecode.Instruction{Op: op, A: bytecode.PackAB(localA, code[j].A), Line: code[i].Line}
			code[j] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[j].Line}
			code[k] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[k].Line}
		}
	}
}

func fusedLC(op bytecode.Op) (bytecode.Op, bool) {
	switch op {
	case bytecode.OpAdd:
		return bytecode.OpAddLC, true
	case bytecode.OpSub:
		return bytecode.OpSubLC, true
	case bytecode.OpMul:
		return bytecode.OpMulLC, true
	case bytecode.OpLt:
		return bytecode.OpLtLC, true
	case bytecode.OpGt:
		return bytecode.OpGtLC, true
	case bytecode.OpLe:
		return bytecode.OpLeLC, true
	case bytecode.OpGe:
		return bytecode.OpGeLC, true
	}
	return 0, false
}

func fusedLL(op bytecode.Op) (bytecode.Op, bool) {
	switch op {
	case bytecode.OpAdd:
		return bytecode.OpAddLL, true
	case bytecode.OpSub:
		return bytecode.OpSubLL, true
	case bytecode.OpMul:
		return bytecode.OpMulLL, true
	case bytecode.OpLt:
		return bytecode.OpLtLL, true
	case bytecode.OpGt:
		return bytecode.OpGtLL, true
	case bytecode.OpLe:
		return bytecode.OpLeLL, true
	case bytecode.OpGe:
		return bytecode.OpGeLL, true
	}
	return 0, false
}

// jumpTargetOps is every opcode whose A is an absolute index into
// Chunk.Code rather than a constant/local/global/name/argument-count index
// -- exactly the ones compactNops must rewrite, and the only ones it's
// allowed to.
func isJumpTargetOp(op bytecode.Op) bool {
	switch op {
	case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfFalseOrPop, bytecode.OpJumpIfTrueOrPop, bytecode.OpForIter:
		return true
	}
	return false
}

// compactNops removes every OpNop foldConstants/fuseLocalOps left behind
// and repatches every jump target (isJumpTargetOp) to match the shrunk
// Code slice.
//
// This is the one place in the optimizer that actually changes instruction
// *positions*, so it's the one place that has to repatch jumps -- but the
// repatch itself can't get a target wrong: a jump that targeted some old
// index i is rewritten to wherever the *nearest live instruction at or
// after i* ends up. For a real jump target (always the first instruction
// of some expression/block -- never a folded/fused window's OpNop padding,
// by the same compiler invariant foldConstants and fuseLocalOps already
// rely on) that's simply that instruction's new index. If a target ever
// did land on what's now an OpNop, this still does the right thing: "jump
// to a no-op" and "jump to whatever comes right after it" are the same
// behavior, which is exactly what mapping it to the next live instruction
// produces.
func compactNops(c *bytecode.Chunk) {
	old := c.Code
	live := make([]bool, len(old))
	newIndex := make([]int32, len(old)+1)
	n := int32(0)
	for i, instr := range old {
		if instr.Op != bytecode.OpNop {
			live[i] = true
			newIndex[i] = n
			n++
		}
	}
	if n == int32(len(old)) {
		return // nothing to compact
	}
	newIndex[len(old)] = n
	next := n
	for i := len(old) - 1; i >= 0; i-- {
		if live[i] {
			next = newIndex[i]
		} else {
			newIndex[i] = next
		}
	}

	newCode := make([]bytecode.Instruction, 0, n)
	for i, instr := range old {
		if !live[i] {
			continue
		}
		if isJumpTargetOp(instr.Op) {
			instr.A = newIndex[instr.A]
		}
		newCode = append(newCode, instr)
	}
	c.Code = newCode
}

// nextReal returns the index of the next non-OpNop instruction at or after
// i, or -1 if there isn't one.
func nextReal(code []bytecode.Instruction, i int) int {
	for i < len(code) {
		if code[i].Op != bytecode.OpNop {
			return i
		}
		i++
	}
	return -1
}

func foldConstants(c *bytecode.Chunk) bool {
	code := c.Code
	changed := false
	for i := 0; i < len(code); i++ {
		if code[i].Op != bytecode.OpConst {
			if code[i].Op == bytecode.OpTrue || code[i].Op == bytecode.OpFalse {
				// TRUE/FALSE, NOT (NOT's operand skips NOPs the same as
				// the CONST cases below, for the same nested-fold reason)
				if j := nextReal(code, i+1); j >= 0 && code[j].Op == bytecode.OpNot {
					replaceWithBool(code, i, j, code[i].Op == bytecode.OpFalse)
					changed = true
				}
			}
			continue
		}

		j := nextReal(code, i+1)
		if j < 0 {
			continue
		}
		if code[j].Op == bytecode.OpConst {
			k := nextReal(code, j+1)
			if k < 0 {
				continue
			}
			a := c.Constants[code[i].A]
			b := c.Constants[code[j].A]
			if folded, ok := foldBinary(code[k].Op, a, b); ok {
				replaceWithConst(c, code, i, k, folded)
				changed = true
				continue
			}
			if result, ok := foldCompare(code[k].Op, a, b); ok {
				replaceWithBool(code, i, k, result)
				changed = true
				continue
			}
		} else if code[j].Op == bytecode.OpNeg {
			if negated, ok := foldNeg(c.Constants[code[i].A]); ok {
				idx := c.AddConstant(negated)
				code[i] = bytecode.Instruction{Op: bytecode.OpConst, A: idx, Line: code[i].Line}
				code[j] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[j].Line}
				changed = true
			}
		}
	}
	return changed
}

// replaceWithConst overwrites code[first..last] (inclusive; last may be
// well past first+2 if earlier folds left OpNop gaps in between — see
// nextReal) with a single CONST for folded at first, OpNop for the rest.
func replaceWithConst(c *bytecode.Chunk, code []bytecode.Instruction, first, last int, folded any) {
	idx := c.AddConstant(folded)
	code[first] = bytecode.Instruction{Op: bytecode.OpConst, A: idx, Line: code[first].Line}
	for p := first + 1; p <= last; p++ {
		code[p] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[p].Line}
	}
}

// replaceWithBool overwrites code[first..last] (inclusive, same OpNop-gap
// note as replaceWithConst) with TRUE/FALSE at first, OpNop for the rest.
func replaceWithBool(code []bytecode.Instruction, first, last int, v bool) {
	op := bytecode.OpFalse
	if v {
		op = bytecode.OpTrue
	}
	code[first] = bytecode.Instruction{Op: op, Line: code[first].Line}
	for p := first + 1; p <= last; p++ {
		code[p] = bytecode.Instruction{Op: bytecode.OpNop, Line: code[p].Line}
	}
}

func foldBinary(op bytecode.Op, a, b any) (any, bool) {
	switch op {
	case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod:
	default:
		return nil, false
	}

	if op == bytecode.OpAdd {
		if as, ok := a.(string); ok {
			if bs, ok := b.(string); ok {
				return as + bs, true
			}
			return nil, false
		}
	}

	if ai, ok := a.(int64); ok {
		if bi, ok := b.(int64); ok {
			return foldIntArith(op, ai, bi)
		}
	}

	af, aok := asFloatConst(a)
	bf, bok := asFloatConst(b)
	if aok && bok {
		switch op {
		case bytecode.OpAdd:
			return af + bf, true
		case bytecode.OpSub:
			return af - bf, true
		case bytecode.OpMul:
			return af * bf, true
		case bytecode.OpDiv:
			if bf == 0 {
				return nil, false // let the runtime error, same as it would today
			}
			return af / bf, true
		case bytecode.OpMod:
			if bf == 0 {
				return nil, false
			}
			return af - bf*float64(int64(af/bf)), true
		}
	}
	return nil, false
}

// foldIntArith mirrors internal/vm's intArith exactly (overflow checks
// included) so a folded expression can never behave differently from the
// same expression evaluated at runtime. An operation that would fail at
// runtime (overflow, division/modulo by zero) is simply left unfolded, so
// it still fails there, with the same error and line number as before.
func foldIntArith(op bytecode.Op, ai, bi int64) (any, bool) {
	switch op {
	case bytecode.OpAdd:
		r := ai + bi
		if ((ai ^ r) & (bi ^ r)) < 0 {
			return nil, false
		}
		return r, true
	case bytecode.OpSub:
		r := ai - bi
		if ((ai ^ bi) & (ai ^ r)) < 0 {
			return nil, false
		}
		return r, true
	case bytecode.OpMul:
		r := ai * bi
		if ai != 0 && bi != 0 && (r/bi != ai || (ai == -1 && bi == math.MinInt64)) {
			return nil, false
		}
		return r, true
	case bytecode.OpDiv:
		if bi == 0 {
			return nil, false
		}
		if ai == math.MinInt64 && bi == -1 {
			return nil, false
		}
		if ai%bi == 0 {
			return ai / bi, true
		}
		return float64(ai) / float64(bi), true
	case bytecode.OpMod:
		if bi == 0 {
			return nil, false
		}
		return ai % bi, true
	}
	return nil, false
}

func asFloatConst(v any) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func foldCompare(op bytecode.Op, a, b any) (bool, bool) {
	switch op {
	case bytecode.OpEq:
		return constEqual(a, b), true
	case bytecode.OpNeq:
		return !constEqual(a, b), true
	case bytecode.OpLt, bytecode.OpGt, bytecode.OpLe, bytecode.OpGe:
		if af, aok := asFloatConst(a); aok {
			if bf, bok := asFloatConst(b); bok {
				return compareFloat(op, af, bf), true
			}
		}
		if as, ok := a.(string); ok {
			if bs, ok := b.(string); ok {
				return compareString(op, as, bs), true
			}
		}
	}
	return false, false
}

func compareFloat(op bytecode.Op, af, bf float64) bool {
	switch op {
	case bytecode.OpLt:
		return af < bf
	case bytecode.OpGt:
		return af > bf
	case bytecode.OpLe:
		return af <= bf
	default: // OpGe
		return af >= bf
	}
}

func compareString(op bytecode.Op, as, bs string) bool {
	switch op {
	case bytecode.OpLt:
		return as < bs
	case bytecode.OpGt:
		return as > bs
	case bytecode.OpLe:
		return as <= bs
	default: // OpGe
		return as >= bs
	}
}

func constEqual(a, b any) bool {
	switch x := a.(type) {
	case int64:
		switch y := b.(type) {
		case int64:
			return x == y
		case float64:
			return float64(x) == y
		}
		return false
	case float64:
		switch y := b.(type) {
		case int64:
			return x == float64(y)
		case float64:
			return x == y
		}
		return false
	default:
		return a == b
	}
}

// foldNeg mirrors the VM's OpNeg exactly. The most-negative integer cannot
// be negated as an int64, so it is intentionally left for the runtime to
// report its ordinary integer-overflow error.
func foldNeg(a any) (any, bool) {
	switch x := a.(type) {
	case int64:
		if x == math.MinInt64 {
			return nil, false
		}
		return -x, true
	case float64:
		return -x, true
	}
	return nil, false
}
