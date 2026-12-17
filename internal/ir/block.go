package ir

// Term is a basic block's terminator: exactly one of Jump, Branch,
// ForBranch, or Ret.
type Term interface{ isTerm() }

// Jump is an unconditional edge to Target.
type Jump struct{ Target *BasicBlock }

// Branch is a two-way conditional edge, used for if/while/elif/and/or.
type Branch struct {
	Cond        Value
	True, False *BasicBlock
}

// ForBranch is the terminator for a `for` loop's header: it both checks
// whether Iter has another element and branches on the result, mirroring
// bytecode's OpForIter (internal/bytecode/opcode.go), which conflates the
// same two things into one instruction. The per-iteration value itself is
// produced by an OpForIterValue instruction at the start of Body -- see
// build.go's buildFor.
type ForBranch struct {
	Iter       Value
	Body, Exit *BasicBlock
}

// Ret returns from the enclosing Function. Value is Undef for a bare
// `return`.
type Ret struct{ Value Value }

func (*Jump) isTerm()      {}
func (*Branch) isTerm()    {}
func (*ForBranch) isTerm() {}
func (*Ret) isTerm()       {}

// BasicBlock is a straight-line run of Instructions ending in exactly one
// Term. Preds/Succs are filled in by the builder (see build.go's connect)
// as edges are created, rather than recomputed from Term, so a block whose
// Term is still nil mid-construction doesn't need special-casing.
type BasicBlock struct {
	ID     int
	Instrs []*Instruction
	Preds  []*BasicBlock
	Succs  []*BasicBlock
	Term   Term
}

func connect(from, to *BasicBlock) {
	from.Succs = append(from.Succs, to)
	to.Preds = append(to.Preds, from)
}

// Function is one Agor function body, or the top-level script, lowered to
// IR. Agor functions can't nest (internal/compiler.compileFuncDecl rejects
// that), so a Module's Functions are always flat.
type Function struct {
	Name       string
	Params     []string
	IsTopLevel bool
	Memo       bool
	Blocks     []*BasicBlock
	Entry      *BasicBlock
	NumValues  int

	Line, Col int
}

func (f *Function) newBlock() *BasicBlock {
	b := &BasicBlock{ID: len(f.Blocks)}
	f.Blocks = append(f.Blocks, b)
	return b
}

func (f *Function) newValue() Value {
	v := Value(f.NumValues)
	f.NumValues++
	return v
}

// Module is a whole program's IR: the top-level script plus one Function
// per top-level `func` declaration.
type Module struct {
	TopLevel  *Function
	Functions []*Function
}
