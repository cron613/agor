// Package bytecode defines Agor's instruction set and the Chunk container
// that the compiler emits and the VM executes. A Chunk is also what gets
// serialized to a .agorc file for the "compile ahead of time, run later"
// execution path.
package bytecode

type Op byte

const (
	OpConst Op = iota // A = index into Constants
	OpNone            // push none
	OpTrue            // push true
	OpFalse           // push false
	OpPop             // discard top of stack
	OpDup             // duplicate top of stack

	OpLoadGlobal  // A = index into Names; push globals[name]
	OpStoreGlobal // A = index into Names; globals[name] = pop()
	OpLoadLocal   // A = local slot; push frame.locals[A]
	OpStoreLocal  // A = local slot; frame.locals[A] = pop()

	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot
	OpEq
	OpNeq
	OpLt
	OpGt
	OpLe
	OpGe

	OpJump             // A = absolute instruction index
	OpJumpIfFalse      // pop; if falsy jump to A
	OpJumpIfFalseOrPop // if falsy jump to A (value stays); else pop
	OpJumpIfTrueOrPop  // if truthy jump to A (value stays); else pop

	OpBuildList // A = element count, popped in order, pushed as *List
	OpBuildDict // A = entry count (key,value pairs), pushed as *Dict
	OpGetIndex  // pop index, pop container; push container[index]
	OpSetIndex  // pop value, pop index, pop container; container[index]=value
	OpGetAttr   // A = index into Names; pop object; push attribute/bound-method

	OpCall  // A = argument count
	OpSpawn // A = argument count; like OpCall but runs the call concurrently and pushes a *Task instead of its result
	OpReturn // A = number of enclosing `for` loops' iterators to discard from the stack on the way out -- see internal/compiler's loopCtx.isFor doc comment

	OpMakeFunction // A = index into Constants (a *FunctionProto)

	OpGetIter // pop iterable; push an iterator value
	OpForIter // peek iterator; if exhausted jump to A, else push next value

	OpHalt

	// OpNop does nothing but advance past itself. It exists as padding: the
	// compiler's constant-folding pass (internal/compiler/optimize.go)
	// collapses a multi-instruction constant expression into one CONST/
	// TRUE/FALSE plus OpNops, keeping the instruction count — and so every
	// absolute jump target elsewhere in the chunk — unchanged.
	OpNop
	OpMakeClosure // A = FunctionProto constant; pops captured local values in proto capture order
	OpDeclareGlobal
	OpDeclareLocal

	// The LC/LL families below are superinstructions: the compiler's
	// fuseLocalOps pass (internal/compiler/optimize.go) collapses the very
	// common "LOAD_LOCAL; CONST; <op>" (LC) and "LOAD_LOCAL; LOAD_LOCAL;
	// <op>" (LL) three-instruction sequences into one, cutting both the
	// VM's per-instruction dispatch overhead and two stack push/pops per
	// occurrence. A fits both operand indices into A via PackAB -- see its
	// doc comment -- so the wire format (Instruction is unchanged) and the
	// serialized .agorc format need no version bump. Each one computes
	// *exactly* what its unfused three-instruction form would (same
	// overflow checks, same type dispatch, same error on type mismatch) --
	// internal/vm's execFused reuses the same intArith/binaryArith/
	// intCompare/compare helpers the unfused opcodes use, just with
	// operands fetched from locals/constants directly instead of the stack.
	// They are declared after every opcode that already shipped (including
	// OpMakeClosure/OpDeclareGlobal/OpDeclareLocal above), so adding them
	// never renumbers a value an existing .agorc was compiled against.
	OpAddLC
	OpSubLC
	OpMulLC
	OpLtLC
	OpGtLC
	OpLeLC
	OpGeLC

	OpAddLL
	OpSubLL
	OpMulLL
	OpLtLL
	OpGtLL
	OpLeLL
	OpGeLL
)

var opNames = map[Op]string{
	OpConst: "CONST", OpNone: "NONE", OpTrue: "TRUE", OpFalse: "FALSE",
	OpPop: "POP", OpDup: "DUP",
	OpLoadGlobal: "LOAD_GLOBAL", OpStoreGlobal: "STORE_GLOBAL",
	OpLoadLocal: "LOAD_LOCAL", OpStoreLocal: "STORE_LOCAL",
	OpAdd: "ADD", OpSub: "SUB", OpMul: "MUL", OpDiv: "DIV", OpMod: "MOD",
	OpNeg: "NEG", OpNot: "NOT",
	OpEq: "EQ", OpNeq: "NEQ", OpLt: "LT", OpGt: "GT", OpLe: "LE", OpGe: "GE",
	OpJump: "JUMP", OpJumpIfFalse: "JUMP_IF_FALSE",
	OpJumpIfFalseOrPop: "JUMP_IF_FALSE_OR_POP", OpJumpIfTrueOrPop: "JUMP_IF_TRUE_OR_POP",
	OpBuildList: "BUILD_LIST", OpBuildDict: "BUILD_DICT",
	OpGetIndex: "GET_INDEX", OpSetIndex: "SET_INDEX", OpGetAttr: "GET_ATTR",
	OpCall: "CALL", OpSpawn: "SPAWN", OpReturn: "RETURN", OpMakeFunction: "MAKE_FUNCTION",
	OpGetIter: "GET_ITER", OpForIter: "FOR_ITER", OpHalt: "HALT",
	OpNop: "NOP", OpMakeClosure: "MAKE_CLOSURE", OpDeclareGlobal:"DECLARE_GLOBAL", OpDeclareLocal:"DECLARE_LOCAL",
	OpAddLC: "ADD_LC", OpSubLC: "SUB_LC", OpMulLC: "MUL_LC",
	OpLtLC: "LT_LC", OpGtLC: "GT_LC", OpLeLC: "LE_LC", OpGeLC: "GE_LC",
	OpAddLL: "ADD_LL", OpSubLL: "SUB_LL", OpMulLL: "MUL_LL",
	OpLtLL: "LT_LL", OpGtLL: "GT_LL", OpLeLL: "LE_LL", OpGeLL: "GE_LL",
}

func (op Op) String() string {
	if n, ok := opNames[op]; ok {
		return n
	}
	return "UNKNOWN"
}

// PackAB packs two small non-negative indices (a local slot and a constant
// pool index, or two local slots) into a single Instruction.A so the LC/LL
// superinstructions (see their doc comment above) don't need a second
// operand field. Each half gets 16 bits, so both lo and hi must fit in
// uint16 (0..65535) -- callers (internal/compiler's fuseLocalOps) check
// this and simply skip fusing when it doesn't hold, which is always safe,
// just unoptimized.
func PackAB(lo, hi int32) int32 {
	return int32((uint32(lo) & 0xFFFF) | (uint32(hi)&0xFFFF)<<16)
}

// UnpackAB reverses PackAB.
func UnpackAB(a int32) (lo, hi int32) {
	u := uint32(a)
	return int32(u & 0xFFFF), int32((u >> 16) & 0xFFFF)
}

// FitsAB reports whether v can round-trip through PackAB/UnpackAB.
func FitsAB(v int32) bool { return v >= 0 && v <= 0xFFFF }

// Instruction is one bytecode instruction. A is a generic operand whose
// meaning depends on Op (see comments above). Line is the source line,
// kept for runtime error messages.
type Instruction struct {
	Op   Op
	A    int32
	Line int32
}
