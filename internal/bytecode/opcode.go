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
	OpReturn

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
 OpBitAnd
 OpBitOr
 OpBitXor
 OpBitNot
 OpShl
 OpShr
)

var opNames = map[Op]string{
 OpBitAnd:"BIT_AND",OpBitOr:"BIT_OR",OpBitXor:"BIT_XOR",OpBitNot:"BIT_NOT",OpShl:"SHL",OpShr:"SHR",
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
}

func (op Op) String() string {
	if n, ok := opNames[op]; ok {
		return n
	}
	return "UNKNOWN"
}

// Instruction is one bytecode instruction. A is a generic operand whose
// meaning depends on Op (see comments above). Line is the source line,
// kept for runtime error messages.
type Instruction struct {
	Op   Op
	A    int32
	Line int32
}
