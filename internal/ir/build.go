package ir

import (
	"fmt"
	"maps"
	"sort"

	"agor/internal/ast"
)

// Error reports a problem building IR, in the same shape as
// internal/compiler.Error so callers can format it the same way.
type Error struct {
	Line, Col int
	Msg       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d:%d: %s", e.Line, e.Col, e.Msg)
}

// Build lowers a parsed Agor program into an ir.Module. It never touches
// internal/compiler, internal/bytecode, or internal/vm -- see the package
// doc in types.go.
func Build(prog *ast.Program) (*Module, error) {
	mod := &Module{}
	top := &Function{Name: "<main>", IsTopLevel: true}
	b := &builder{fn: top, defs: map[string]Value{}}
	b.cur = top.newBlock()
	top.Entry = b.cur

	for _, s := range prog.Statements {
		if fd, ok := s.(*ast.FuncDecl); ok {
			fn, err := buildFunction(fd)
			if err != nil {
				return nil, err
			}
			mod.Functions = append(mod.Functions, fn)
			if err := b.emitFuncDeclBinding(fd); err != nil {
				return nil, err
			}
			continue
		}
		if err := b.buildStmt(s); err != nil {
			return nil, err
		}
	}
	b.finish()
	mod.TopLevel = top
	return mod, nil
}

func buildFunction(fd *ast.FuncDecl) (*Function, error) {
	locals, err := collectLocals(fd.Params, fd.Body)
	if err != nil {
		return nil, err
	}
	fn := &Function{Name: fd.Name, Params: fd.Params, Memo: fd.Memo}
	fn.Line, fn.Col = fd.Pos()

	b := &builder{fn: fn, locals: locals, defs: map[string]Value{}}
	b.cur = fn.newBlock()
	fn.Entry = b.cur

	for _, p := range fd.Params {
		v := fn.newValue()
		b.emit(&Instruction{Result: v, Op: OpParam, Imm: p, Pure: true, Line: fn.Line, Col: fn.Col})
		b.defs[p] = v
	}
	for _, s := range fd.Body {
		if err := b.buildStmt(s); err != nil {
			return nil, err
		}
	}
	b.finish()
	return fn, nil
}

// ---- builder ----

type loopCtx struct {
	exit, latch *BasicBlock
	exitDefs    []map[string]Value
	latchDefs   []map[string]Value
}

type builder struct {
	fn        *Function
	cur       *BasicBlock
	locals    map[string]int32 // nil => global/top-level scope, same rule as internal/compiler.Compiler
	defs      map[string]Value // current SSA value for each local name, flowing as we build
	loopStack []*loopCtx
}

func (b *builder) isLocal(name string) bool {
	if b.locals == nil {
		return false
	}
	_, ok := b.locals[name]
	return ok
}

func (b *builder) defVal(name string) Value {
	if v, ok := b.defs[name]; ok {
		return v
	}
	return Undef
}

func (b *builder) newValue() Value { return b.fn.newValue() }

func (b *builder) emit(instr *Instruction) Value {
	b.cur.Instrs = append(b.cur.Instrs, instr)
	return instr.Result
}

// jumpTo closes the current block with an unconditional edge to target (a
// no-op if the block is already terminated, e.g. a `break` right after an
// unreachable `return`) and opens a fresh block for whatever source code
// follows.
func (b *builder) jumpTo(target *BasicBlock) {
	if b.cur.Term == nil {
		b.cur.Term = &Jump{Target: target}
		connect(b.cur, target)
	}
	b.cur = b.fn.newBlock()
}

func (b *builder) ret(v Value) {
	if b.cur.Term == nil {
		b.cur.Term = &Ret{Value: v}
	}
	b.cur = b.fn.newBlock()
}

func (b *builder) finish() {
	if b.cur.Term == nil {
		b.cur.Term = &Ret{Value: Undef}
	}
}

func cloneDefs(m map[string]Value) map[string]Value {
	out := make(map[string]Value, len(m))
	maps.Copy(out, m)
	return out
}

// mergeDefs inserts a Phi into merge for every name whose value differs
// across incoming defsList snapshots (or is missing on some of them), and
// otherwise just carries the one common value forward. Callers are
// responsible for wiring up Preds/Succs (connect) before calling this.
func mergeDefs(fn *Function, merge *BasicBlock, defsList []map[string]Value) map[string]Value {
	out := map[string]Value{}
	if len(defsList) == 0 {
		return out
	}
	if len(defsList) == 1 {
		return cloneDefs(defsList[0])
	}
	names := map[string]bool{}
	for _, d := range defsList {
		for k := range d {
			names[k] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)

	for _, name := range sorted {
		vals := make([]Value, len(defsList))
		same := true
		for i, d := range defsList {
			v, ok := d[name]
			if !ok {
				v = Undef
			}
			vals[i] = v
			if i > 0 && v != vals[0] {
				same = false
			}
		}
		if same {
			out[name] = vals[0]
			continue
		}
		v := fn.newValue()
		merge.Instrs = append(merge.Instrs, &Instruction{Result: v, Op: OpPhi, Args: vals, Pure: true})
		out[name] = v
	}
	return out
}

// assignedNames collects every name directly assigned (AssignStmt to an
// Ident, or a `for` loop variable) anywhere in stmts, recursing into nested
// if/while/for -- the same prescan shape as internal/compiler.collectLocals,
// but scoped to one block of statements instead of a whole function body,
// since here it's only used to decide which names need a loop-header Phi.
func assignedNames(stmts []ast.Stmt) []string {
	seen := map[string]bool{}
	var order []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			order = append(order, name)
		}
	}
	var walk func([]ast.Stmt)
	walk = func(stmts []ast.Stmt) {
		for _, s := range stmts {
			switch st := s.(type) {
			case *ast.AssignStmt:
				if id, ok := st.Target.(*ast.Ident); ok {
					add(id.Name)
				}
			case *ast.ForStmt:
				add(st.Var)
				walk(st.Body)
			case *ast.IfStmt:
				walk(st.Then)
				for _, e := range st.Elifs {
					walk(e.Body)
				}
				walk(st.Else)
			case *ast.WhileStmt:
				walk(st.Body)
			}
		}
	}
	walk(stmts)
	return order
}

// loopHeaderNames is assignedNames(st.Body) plus a for loop's own binding
// variable, which every iteration assigns without an AssignStmt in the body.
// The binding goes first so phi order stays deterministic; a body that also
// assigns the same name explicitly doesn't add it twice.
func loopHeaderNames(iterVar string, body []ast.Stmt) []string {
	bodyNames := assignedNames(body)
	out := make([]string, 0, len(bodyNames)+1)
	out = append(out, iterVar)
	for _, name := range bodyNames {
		if name != iterVar {
			out = append(out, name)
		}
	}
	return out
}

func (b *builder) filterLocal(names []string) []string {
	var out []string
	for _, n := range names {
		if b.isLocal(n) {
			out = append(out, n)
		}
	}
	return out
}

// buildLoopHeaderPhis creates one Phi per name in names, with its
// preheader-edge operand set from preDefs and its backedge (latch) operand
// left as Undef until the loop body is built (see buildWhile/buildFor) --
// the standard "incomplete phi" trick for single-entry loops, viable here
// because Agor's structured control flow guarantees a loop has exactly two
// predecessors once built: the preheader and the latch.
func buildLoopHeaderPhis(fn *Function, header *BasicBlock, names []string, preDefs map[string]Value) (map[string]Value, map[string]*Instruction) {
	out := map[string]Value{}
	phis := map[string]*Instruction{}
	for _, name := range names {
		pre := Undef
		if v, ok := preDefs[name]; ok {
			pre = v
		}
		v := fn.newValue()
		instr := &Instruction{Result: v, Op: OpPhi, Args: []Value{pre, Undef}, Pure: true}
		header.Instrs = append(header.Instrs, instr)
		out[name] = v
		phis[name] = instr
	}
	for name, v := range preDefs {
		if _, ok := out[name]; !ok {
			out[name] = v
		}
	}
	return out, phis
}

// ---- local-variable prescan ----
//
// Ported from internal/compiler.collectLocals (unexported there) so this
// package's local/global resolution rule can never silently drift from the
// compiler's.
func collectLocals(params []string, body []ast.Stmt) (map[string]int32, error) {
	locals := map[string]int32{}
	next := int32(0)
	add := func(name string) {
		if _, ok := locals[name]; !ok {
			locals[name] = next
			next++
		}
	}
	for _, p := range params {
		add(p)
	}

	var walkStmts func([]ast.Stmt) error
	walkStmts = func(stmts []ast.Stmt) error {
		for _, s := range stmts {
			switch st := s.(type) {
			case *ast.AssignStmt:
				if id, ok := st.Target.(*ast.Ident); ok {
					add(id.Name)
				}
			case *ast.ForStmt:
				add(st.Var)
				if err := walkStmts(st.Body); err != nil {
					return err
				}
			case *ast.IfStmt:
				if err := walkStmts(st.Then); err != nil {
					return err
				}
				for _, elif := range st.Elifs {
					if err := walkStmts(elif.Body); err != nil {
						return err
					}
				}
				if err := walkStmts(st.Else); err != nil {
					return err
				}
			case *ast.WhileStmt:
				if err := walkStmts(st.Body); err != nil {
					return err
				}
			case *ast.FuncDecl:
				line, col := st.Pos()
				return &Error{line, col, "nested function definitions are not supported"}
			}
		}
		return nil
	}
	if err := walkStmts(body); err != nil {
		return nil, err
	}
	return locals, nil
}

// ---- statements ----

func (b *builder) emitFuncDeclBinding(fd *ast.FuncDecl) error {
	line, col := fd.Pos()
	r := b.newValue()
	b.emit(&Instruction{Result: r, Op: OpMakeFunction, Imm: fd.Name, Pure: true, Line: line, Col: col})
	b.emit(&Instruction{Result: Undef, Op: OpStoreGlobal, Args: []Value{r}, Imm: fd.Name, SideEffect: true, Line: line, Col: col})
	return nil
}

func (b *builder) buildStmt(s ast.Stmt) error {
	switch st := s.(type) {
	case *ast.ExprStmt:
		_, err := b.buildExpr(st.X)
		return err

	case *ast.AssignStmt:
		return b.buildAssign(st)

	case *ast.FuncDecl:
		line, col := st.Pos()
		return &Error{line, col, "nested function definitions are not supported"}

	case *ast.ReturnStmt:
		v := Undef
		if st.Value != nil {
			vv, err := b.buildExpr(st.Value)
			if err != nil {
				return err
			}
			v = vv
		}
		b.ret(v)
		return nil

	case *ast.IfStmt:
		return b.buildIf(st)

	case *ast.WhileStmt:
		return b.buildWhile(st)

	case *ast.ForStmt:
		return b.buildFor(st)

	case *ast.BreakStmt:
		line, col := st.Pos()
		if len(b.loopStack) == 0 {
			return &Error{line, col, "'break' outside loop"}
		}
		lc := b.loopStack[len(b.loopStack)-1]
		lc.exitDefs = append(lc.exitDefs, cloneDefs(b.defs))
		b.jumpTo(lc.exit)
		return nil

	case *ast.ContinueStmt:
		line, col := st.Pos()
		if len(b.loopStack) == 0 {
			return &Error{line, col, "'continue' outside loop"}
		}
		lc := b.loopStack[len(b.loopStack)-1]
		lc.latchDefs = append(lc.latchDefs, cloneDefs(b.defs))
		b.jumpTo(lc.latch)
		return nil
	}
	line, col := s.Pos()
	return &Error{line, col, fmt.Sprintf("unsupported statement %T", s)}
}

func (b *builder) buildAssign(st *ast.AssignStmt) error {
	line, col := st.Pos()
	switch target := st.Target.(type) {
	case *ast.Ident:
		v, err := b.buildExpr(st.Value)
		if err != nil {
			return err
		}
		if b.isLocal(target.Name) {
			b.defs[target.Name] = v
		} else {
			b.emit(&Instruction{Result: Undef, Op: OpStoreGlobal, Args: []Value{v}, Imm: target.Name, SideEffect: true, Line: line, Col: col})
		}
		return nil
	case *ast.IndexExpr:
		xv, err := b.buildExpr(target.X)
		if err != nil {
			return err
		}
		iv, err := b.buildExpr(target.Index)
		if err != nil {
			return err
		}
		vv, err := b.buildExpr(st.Value)
		if err != nil {
			return err
		}
		b.emit(&Instruction{Result: Undef, Op: OpSetIndex, Args: []Value{xv, iv, vv}, SideEffect: true, MayPanic: true, Line: line, Col: col})
		return nil
	default:
		return &Error{line, col, "invalid assignment target"}
	}
}

// buildIf and buildElseChain mirror internal/compiler.compileIf's elif
// handling, but each elif level gets its own merge block (nested) rather
// than one flat N-way merge -- more blocks than the bytecode compiler's flat
// jump-patching produces, but structurally simpler to build correctly here.
func (b *builder) buildIf(st *ast.IfStmt) error {
	condVal, err := b.buildExpr(st.Cond)
	if err != nil {
		return err
	}
	condEnd := b.cur
	preDefs := cloneDefs(b.defs)

	thenBlock := b.fn.newBlock()
	elseEntry := b.fn.newBlock()
	condEnd.Term = &Branch{Cond: condVal, True: thenBlock, False: elseEntry}
	connect(condEnd, thenBlock)
	connect(condEnd, elseEntry)

	b.cur = thenBlock
	b.defs = cloneDefs(preDefs)
	for _, s := range st.Then {
		if err := b.buildStmt(s); err != nil {
			return err
		}
	}
	thenEnd, thenDefs := b.cur, b.defs

	b.cur = elseEntry
	b.defs = cloneDefs(preDefs)
	if err := b.buildElseChain(st.Elifs, st.Else); err != nil {
		return err
	}
	elseEnd, elseDefs := b.cur, b.defs

	return b.mergeBranches(thenEnd, thenDefs, elseEnd, elseDefs)
}

func (b *builder) buildElseChain(elifs []ast.ElifClause, els []ast.Stmt) error {
	if len(elifs) == 0 {
		for _, s := range els {
			if err := b.buildStmt(s); err != nil {
				return err
			}
		}
		return nil
	}
	first := elifs[0]
	condVal, err := b.buildExpr(first.Cond)
	if err != nil {
		return err
	}
	condEnd := b.cur
	preDefs := cloneDefs(b.defs)

	thenBlock := b.fn.newBlock()
	elseEntry := b.fn.newBlock()
	condEnd.Term = &Branch{Cond: condVal, True: thenBlock, False: elseEntry}
	connect(condEnd, thenBlock)
	connect(condEnd, elseEntry)

	b.cur = thenBlock
	b.defs = cloneDefs(preDefs)
	for _, s := range first.Body {
		if err := b.buildStmt(s); err != nil {
			return err
		}
	}
	thenEnd, thenDefs := b.cur, b.defs

	b.cur = elseEntry
	b.defs = cloneDefs(preDefs)
	if err := b.buildElseChain(elifs[1:], els); err != nil {
		return err
	}
	elseEnd, elseDefs := b.cur, b.defs

	return b.mergeBranches(thenEnd, thenDefs, elseEnd, elseDefs)
}

// mergeBranches joins two branch ends (either of which may already be
// terminated by a return/break/continue, in which case it contributes no
// predecessor) into a fresh merge block.
func (b *builder) mergeBranches(thenEnd *BasicBlock, thenDefs map[string]Value, elseEnd *BasicBlock, elseDefs map[string]Value) error {
	merge := b.fn.newBlock()
	var defsList []map[string]Value
	if thenEnd.Term == nil {
		thenEnd.Term = &Jump{Target: merge}
		connect(thenEnd, merge)
		defsList = append(defsList, thenDefs)
	}
	if elseEnd.Term == nil {
		elseEnd.Term = &Jump{Target: merge}
		connect(elseEnd, merge)
		defsList = append(defsList, elseDefs)
	}
	b.cur = merge
	b.defs = mergeDefs(b.fn, merge, defsList)
	return nil
}

func (b *builder) buildWhile(st *ast.WhileStmt) error {
	preheaderDefs := cloneDefs(b.defs)
	preheader := b.cur
	header := b.fn.newBlock()
	preheader.Term = &Jump{Target: header}
	connect(preheader, header)
	b.cur = header

	assigned := b.filterLocal(assignedNames(st.Body))
	headerDefs, phis := buildLoopHeaderPhis(b.fn, header, assigned, preheaderDefs)
	b.defs = headerDefs

	condVal, err := b.buildExpr(st.Cond)
	if err != nil {
		return err
	}
	condEnd := b.cur
	headerDefsAtBranch := b.defs

	body := b.fn.newBlock()
	latch := b.fn.newBlock()
	exit := b.fn.newBlock()
	condEnd.Term = &Branch{Cond: condVal, True: body, False: exit}
	connect(condEnd, body)
	connect(condEnd, exit)

	lc := &loopCtx{exit: exit, latch: latch}
	b.loopStack = append(b.loopStack, lc)

	b.cur = body
	b.defs = cloneDefs(headerDefs)
	for _, s := range st.Body {
		if err := b.buildStmt(s); err != nil {
			return err
		}
	}
	if b.cur.Term == nil {
		lc.latchDefs = append(lc.latchDefs, b.defs)
		b.cur.Term = &Jump{Target: latch}
		connect(b.cur, latch)
	}

	b.loopStack = b.loopStack[:len(b.loopStack)-1]

	latchDefs := mergeDefs(b.fn, latch, lc.latchDefs)
	latch.Term = &Jump{Target: header}
	connect(latch, header)
	for name, phi := range phis {
		if v, ok := latchDefs[name]; ok {
			phi.Args[1] = v
		}
	}

	exitDefsList := append([]map[string]Value{headerDefsAtBranch}, lc.exitDefs...)
	exitDefs := mergeDefs(b.fn, exit, exitDefsList)

	b.cur = exit
	b.defs = exitDefs
	return nil
}

func (b *builder) buildFor(st *ast.ForStmt) error {
	iterSrc, err := b.buildExpr(st.Iter)
	if err != nil {
		return err
	}
	iterObj := b.newValue()
	b.emit(&Instruction{Result: iterObj, Op: OpGetIter, Args: []Value{iterSrc}, MayPanic: true})

	preheaderDefs := cloneDefs(b.defs)
	preheader := b.cur
	header := b.fn.newBlock()
	preheader.Term = &Jump{Target: header}
	connect(preheader, header)
	b.cur = header

	// The loop's own binding (st.Var) is written on every iteration even
	// though it never appears as an AssignStmt in st.Body, so it needs a
	// header phi like any other name the body writes: without one, no phi
	// carries its binding across the backedge and a read after the loop (or
	// after normal exhaustion) still sees the pre-loop definition, or Undef.
	assigned := b.filterLocal(loopHeaderNames(st.Var, st.Body))
	headerDefs, phis := buildLoopHeaderPhis(b.fn, header, assigned, preheaderDefs)
	b.defs = headerDefs

	body := b.fn.newBlock()
	latch := b.fn.newBlock()
	exit := b.fn.newBlock()
	header.Term = &ForBranch{Iter: iterObj, Body: body, Exit: exit}
	connect(header, body)
	connect(header, exit)

	lc := &loopCtx{exit: exit, latch: latch}
	b.loopStack = append(b.loopStack, lc)

	b.cur = body
	b.defs = cloneDefs(headerDefs)
	bindVal := b.newValue()
	b.emit(&Instruction{Result: bindVal, Op: OpForIterValue, Args: []Value{iterObj}, SideEffect: true})
	if b.isLocal(st.Var) {
		b.defs[st.Var] = bindVal
	} else {
		b.emit(&Instruction{Result: Undef, Op: OpStoreGlobal, Args: []Value{bindVal}, Imm: st.Var, SideEffect: true})
	}

	for _, s := range st.Body {
		if err := b.buildStmt(s); err != nil {
			return err
		}
	}
	if b.cur.Term == nil {
		lc.latchDefs = append(lc.latchDefs, b.defs)
		b.cur.Term = &Jump{Target: latch}
		connect(b.cur, latch)
	}

	b.loopStack = b.loopStack[:len(b.loopStack)-1]

	latchDefs := mergeDefs(b.fn, latch, lc.latchDefs)
	latch.Term = &Jump{Target: header}
	connect(latch, header)
	for name, phi := range phis {
		if v, ok := latchDefs[name]; ok {
			phi.Args[1] = v
		}
	}

	exitDefsList := append([]map[string]Value{headerDefs}, lc.exitDefs...)
	exitDefs := mergeDefs(b.fn, exit, exitDefsList)

	b.cur = exit
	b.defs = exitDefs
	return nil
}

// ---- expressions ----

var binOps = map[string]Op{
	"+": OpAdd, "-": OpSub, "*": OpMul, "/": OpDiv, "%": OpMod,
	"==": OpEq, "!=": OpNeq, "<": OpLt, ">": OpGt, "<=": OpLe, ">=": OpGe,
}

func setArithMeta(instr *Instruction, op Op) {
	switch op {
	case OpAdd, OpSub, OpMul:
		instr.Vectorizable = true
		instr.Batchable = true
		instr.Differentiable = true
	case OpDiv:
		instr.Vectorizable = true
		instr.Batchable = true
		instr.Differentiable = true
		instr.MayPanic = true
	case OpMod:
		instr.MayPanic = true
	}
}

func (b *builder) buildExpr(e ast.Expr) (Value, error) {
	switch x := e.(type) {
	case *ast.IntLit:
		v := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: v, Op: OpConst, Imm: x.Value, Type: TInt, TypeOK: true, Pure: true, Vectorizable: true, Batchable: true, Line: line, Col: col})
		return v, nil
	case *ast.FloatLit:
		v := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: v, Op: OpConst, Imm: x.Value, Type: TFloat, TypeOK: true, Pure: true, Vectorizable: true, Batchable: true, Line: line, Col: col})
		return v, nil
	case *ast.StringLit:
		v := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: v, Op: OpConst, Imm: x.Value, Type: TString, TypeOK: true, Pure: true, Line: line, Col: col})
		return v, nil
	case *ast.BoolLit:
		v := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: v, Op: OpConst, Imm: x.Value, Type: TBool, TypeOK: true, Pure: true, Line: line, Col: col})
		return v, nil
	case *ast.NoneLit:
		v := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: v, Op: OpConst, Imm: nil, Type: TNone, TypeOK: true, Pure: true, Line: line, Col: col})
		return v, nil

	case *ast.Ident:
		line, col := x.Pos()
		if b.isLocal(x.Name) {
			return b.defVal(x.Name), nil
		}
		v := b.newValue()
		b.emit(&Instruction{Result: v, Op: OpLoadGlobal, Imm: x.Name, Line: line, Col: col})
		return v, nil

	case *ast.ListLit:
		args := make([]Value, len(x.Elements))
		for i, el := range x.Elements {
			v, err := b.buildExpr(el)
			if err != nil {
				return Undef, err
			}
			args[i] = v
		}
		r := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: r, Op: OpBuildList, Args: args, Type: TList, TypeOK: true, Pure: true, Cost: len(args), Line: line, Col: col})
		return r, nil

	case *ast.DictLit:
		var args []Value
		for _, ent := range x.Entries {
			kv, err := b.buildExpr(ent.Key)
			if err != nil {
				return Undef, err
			}
			vv, err := b.buildExpr(ent.Value)
			if err != nil {
				return Undef, err
			}
			args = append(args, kv, vv)
		}
		r := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: r, Op: OpBuildDict, Args: args, Type: TDict, TypeOK: true, Pure: true, Cost: len(x.Entries), Line: line, Col: col})
		return r, nil

	case *ast.UnaryExpr:
		v, err := b.buildExpr(x.X)
		if err != nil {
			return Undef, err
		}
		op := OpNeg
		if x.Op == "not" {
			op = OpNot
		}
		r := b.newValue()
		line, col := x.Pos()
		instr := &Instruction{Result: r, Op: op, Args: []Value{v}, Pure: true, Line: line, Col: col}
		if op == OpNeg {
			instr.Vectorizable, instr.Differentiable, instr.MayPanic = true, true, true
		}
		b.emit(instr)
		return r, nil

	case *ast.BinaryExpr:
		if x.Op == "and" || x.Op == "or" {
			return b.buildShortCircuit(x)
		}
		lv, err := b.buildExpr(x.Left)
		if err != nil {
			return Undef, err
		}
		rv, err := b.buildExpr(x.Right)
		if err != nil {
			return Undef, err
		}
		op, ok := binOps[x.Op]
		line, col := x.Pos()
		if !ok {
			return Undef, &Error{line, col, fmt.Sprintf("unsupported operator %q", x.Op)}
		}
		r := b.newValue()
		instr := &Instruction{Result: r, Op: op, Args: []Value{lv, rv}, Pure: true, Line: line, Col: col}
		setArithMeta(instr, op)
		b.emit(instr)
		return r, nil

	case *ast.CallExpr:
		callee, err := b.buildExpr(x.Callee)
		if err != nil {
			return Undef, err
		}
		args := []Value{callee}
		for _, a := range x.Args {
			v, err := b.buildExpr(a)
			if err != nil {
				return Undef, err
			}
			args = append(args, v)
		}
		r := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: r, Op: OpCall, Args: args, SideEffect: true, MayPanic: true, Cost: 10, Line: line, Col: col})
		return r, nil

	case *ast.SpawnExpr:
		callee, err := b.buildExpr(x.Call.Callee)
		if err != nil {
			return Undef, err
		}
		args := []Value{callee}
		for _, a := range x.Call.Args {
			v, err := b.buildExpr(a)
			if err != nil {
				return Undef, err
			}
			args = append(args, v)
		}
		r := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: r, Op: OpSpawn, Args: args, SideEffect: true, Cost: 20, Line: line, Col: col})
		return r, nil

	case *ast.IndexExpr:
		xv, err := b.buildExpr(x.X)
		if err != nil {
			return Undef, err
		}
		iv, err := b.buildExpr(x.Index)
		if err != nil {
			return Undef, err
		}
		r := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: r, Op: OpGetIndex, Args: []Value{xv, iv}, MayPanic: true, Line: line, Col: col})
		return r, nil

	case *ast.AttrExpr:
		xv, err := b.buildExpr(x.X)
		if err != nil {
			return Undef, err
		}
		r := b.newValue()
		line, col := x.Pos()
		b.emit(&Instruction{Result: r, Op: OpGetAttr, Args: []Value{xv}, Imm: x.Name, MayPanic: true, Line: line, Col: col})
		return r, nil
	}
	line, col := e.Pos()
	return Undef, &Error{line, col, fmt.Sprintf("unsupported expression %T", e)}
}

// buildShortCircuit lowers `and`/`or` to a real branch plus a Phi merging
// the short-circuited left value with the evaluated right value -- the IR
// equivalent of bytecode's OpJumpIfFalseOrPop/OpJumpIfTrueOrPop stack trick
// (internal/compiler.compileBinary).
func (b *builder) buildShortCircuit(x *ast.BinaryExpr) (Value, error) {
	leftVal, err := b.buildExpr(x.Left)
	if err != nil {
		return Undef, err
	}
	leftEnd := b.cur
	rightStart := b.fn.newBlock()
	merge := b.fn.newBlock()
	if x.Op == "and" {
		leftEnd.Term = &Branch{Cond: leftVal, True: rightStart, False: merge}
	} else {
		leftEnd.Term = &Branch{Cond: leftVal, True: merge, False: rightStart}
	}
	connect(leftEnd, rightStart)
	connect(leftEnd, merge)

	b.cur = rightStart
	rightVal, err := b.buildExpr(x.Right)
	if err != nil {
		return Undef, err
	}
	rightEnd := b.cur
	rightEnd.Term = &Jump{Target: merge}
	connect(rightEnd, merge)

	b.cur = merge
	r := b.newValue()
	merge.Instrs = append(merge.Instrs, &Instruction{Result: r, Op: OpPhi, Args: []Value{leftVal, rightVal}, Pure: true})
	return r, nil
}
