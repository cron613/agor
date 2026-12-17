package ir

// Op is the IR's operation kind. It deliberately mirrors internal/bytecode's
// Op set closely (see internal/bytecode/opcode.go) rather than inventing a
// parallel vocabulary, so a later lowering pass from IR to bytecode (Phase 2)
// doesn't have to reconcile two different models of "what ADD means."
type Op int

const (
	OpConst Op = iota
	OpLoadGlobal
	OpStoreGlobal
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
	OpBuildList
	OpBuildDict
	OpGetIndex
	OpSetIndex
	OpGetAttr
	OpCall
	OpSpawn
	OpMakeFunction
	OpGetIter
	// OpForIterValue extracts this iteration's element from an iterator
	// Value (built by OpGetIter). It lives at the top of a for-loop's Body
	// block; the loop's continue/exhaustion check itself is the enclosing
	// block's ForBranch terminator (see block.go) -- together the two mirror
	// bytecode's single OpForIter instruction, which conflates both.
	OpForIterValue
	// OpPhi merges values coming from different predecessor blocks -- either
	// an explicit named variable (if/while/for merges, see build.go's
	// mergeDefs) or an anonymous one (short-circuit and/or, see
	// buildShortCircuit).
	OpPhi
	// OpParam binds one of a function's declared parameters to its initial
	// SSA value.
	OpParam
)

// Instruction is Agor IR's unit of computation. Each field below maps
// directly to one bullet in the project roadmap's IR section:
//
//	연산 종류                -> Op
//	피연산자                 -> Args, Imm
//	결과 식별자               -> Result
//	자료형 / 자료형 확정 여부    -> Type / TypeOK
//	변수 슬롯                -> Imm (global name) for OpLoadGlobal/OpStoreGlobal;
//	                           local variables have no slot at this layer --
//	                           they're tracked as SSA values directly (see
//	                           build.go's defs map), matching how real SSA
//	                           elides loads/stores of non-aliased locals.
//	제어 흐름                -> a block's position in Function.Blocks plus its Term
//	데이터 의존성             -> Args (walked by depgraph.go)
//	메모리 의존성 / 부작용      -> SideEffect (global stores, list/dict/attr
//	                           mutation, calls, spawns)
//	예외 발생 가능성           -> MayPanic
//	순수성                  -> Pure
//	연산 비용 추정치          -> Cost
//	벡터화 가능성             -> Vectorizable
//	일괄 처리 가능성           -> Batchable
//	미분 가능성               -> Differentiable
//	원본 소스 위치            -> Line, Col
type Instruction struct {
	Result Value // Undef if this instruction produces no value (e.g. StoreGlobal, SetIndex)
	Op     Op
	Args   []Value // operand value ids -- the data-dependency edges depgraph.go walks
	Imm    any     // immediate operand: literal, global/attr name, ...; meaning depends on Op

	Type    Type
	TypeOK  bool    // true once Type is confirmed rather than just a conservative default
	NumKind NumKind // reserved for Phase 2+; always NumDefault in Phase 1

	Pure           bool
	SideEffect     bool
	MayPanic       bool
	Cost           int
	Vectorizable   bool
	Batchable      bool
	Differentiable bool

	Line, Col int
}
