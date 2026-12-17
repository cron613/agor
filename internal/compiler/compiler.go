// Package compiler lowers an Agor AST into bytecode.Chunk instruction
// streams that internal/vm can execute directly, or that can be serialized
// to a .agorc file and executed later.
package compiler

import (
	"fmt"

	"agor/internal/ast"
	"agor/internal/bytecode"
)

type Error struct {
	Line, Col int
	Msg       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d:%d: %s", e.Line, e.Col, e.Msg)
}

type loopCtx struct {
	continueTarget int32
	breakJumps     []int
	// isFor marks a `for` loop specifically (not `while`): a for loop keeps
	// its iterator value sitting on the VM operand stack for the loop's
	// whole duration (pushed once by OpGetIter, peeked every iteration by
	// OpForIter, popped only when the loop exits normally via its own
	// trailing OpPop -- see compileFor). `break` is fine because it jumps to
	// that same trailing OpPop. `return`, compiled in compileStmt's
	// ReturnStmt case, exits straight through OpReturn instead, bypassing
	// every enclosing loop's own cleanup -- see compileStmt's ReturnStmt
	// case and OpReturn's doc comment for how that gets fixed.
	isFor bool
}

type Compiler struct {
	chunk     *bytecode.Chunk
	locals    map[string]int32 // nil => global/top-level scope
	loopStack []*loopCtx
	globals   *bytecode.GlobalTable
}

// Compile compiles a full program into a top-level Chunk executed with a
// global variable scope. Each call gets its own fresh global slot table;
// use CompileREPL with a caller-owned *bytecode.GlobalTable when multiple
// compiles must share stable global slots (e.g. successive REPL inputs).
func Compile(prog *ast.Program) (*bytecode.Chunk, error) {
	c := &Compiler{chunk: bytecode.NewChunk(), globals: bytecode.NewGlobalTable()}
	for _, s := range prog.Statements {
		if err := c.compileStmt(s); err != nil {
			return nil, err
		}
	}
	c.chunk.Emit(bytecode.OpHalt, 0, 0)
	c.chunk.Globals = c.globals.Names()
	optimizeChunk(c.chunk)
	return c.chunk, nil
}

// CompileREPL is like Compile but, when the program's final statement is a
// bare expression, leaves its value on the stack instead of popping it —
// the REPL uses this to echo results the way an interactive shell does.
// gt must be the same GlobalTable reused across a REPL session so that a
// name assigned in one input keeps the same slot in the next.
func CompileREPL(prog *ast.Program, gt *bytecode.GlobalTable) (*bytecode.Chunk, error) {
	c := &Compiler{chunk: bytecode.NewChunk(), globals: gt}
	for i, s := range prog.Statements {
		if i == len(prog.Statements)-1 {
			if es, ok := s.(*ast.ExprStmt); ok {
				if err := c.compileExpr(es.X); err != nil {
					return nil, err
				}
				c.chunk.Emit(bytecode.OpHalt, 0, 0)
				c.chunk.Globals = gt.Names()
				optimizeChunk(c.chunk)
				return c.chunk, nil
			}
		}
		if err := c.compileStmt(s); err != nil {
			return nil, err
		}
	}
	c.chunk.Emit(bytecode.OpHalt, 0, 0)
	c.chunk.Globals = gt.Names()
	optimizeChunk(c.chunk)
	return c.chunk, nil
}

func (c *Compiler) isGlobalScope() bool { return c.locals == nil }

func (c *Compiler) resolve(name string) (slot int32, isLocal bool) {
	if c.locals == nil {
		return 0, false
	}
	slot, ok := c.locals[name]
	return slot, ok
}

// ---- statements ----

func (c *Compiler) compileStmt(s ast.Stmt) error {
	switch st := s.(type) {
	case *ast.ExprStmt:
		if err := c.compileExpr(st.X); err != nil {
			return err
		}
		line, _ := st.Pos()
		c.chunk.Emit(bytecode.OpPop, 0, line)
		return nil

	case *ast.AssignStmt:
		return c.compileAssign(st)

	case *ast.FuncDecl:
		return c.compileFuncDecl(st)

	case *ast.ReturnStmt:
		line, _ := st.Pos()
		if st.Value != nil {
			if err := c.compileExpr(st.Value); err != nil {
				return err
			}
		} else {
			c.chunk.Emit(bytecode.OpNone, 0, line)
		}
		// A is how many enclosing `for` loops' iterators OpReturn must
		// discard from the operand stack on its way out -- see loopCtx's
		// isFor doc comment. `while` loops don't count: they never push
		// anything extra onto the stack for loop bookkeeping.
		forDepth := int32(0)
		for _, lc := range c.loopStack {
			if lc.isFor {
				forDepth++
			}
		}
		c.chunk.Emit(bytecode.OpReturn, forDepth, line)
		return nil

	case *ast.IfStmt:
		return c.compileIf(st)

	case *ast.WhileStmt:
		return c.compileWhile(st)

	case *ast.ForStmt:
		return c.compileFor(st)

	case *ast.BreakStmt:
		line, col := st.Pos()
		if len(c.loopStack) == 0 {
			return &Error{line, col, "'break' outside loop"}
		}
		lc := c.loopStack[len(c.loopStack)-1]
		pos := c.chunk.Emit(bytecode.OpJump, 0, line)
		lc.breakJumps = append(lc.breakJumps, pos)
		return nil

	case *ast.ContinueStmt:
		line, col := st.Pos()
		if len(c.loopStack) == 0 {
			return &Error{line, col, "'continue' outside loop"}
		}
		lc := c.loopStack[len(c.loopStack)-1]
		c.chunk.Emit(bytecode.OpJump, lc.continueTarget, line)
		return nil
	}
	line, col := s.Pos()
	return &Error{line, col, fmt.Sprintf("unsupported statement %T", s)}
}

func (c *Compiler) compileAssign(st *ast.AssignStmt) error {
	line, col := st.Pos()
	switch target := st.Target.(type) {
	case *ast.Ident:
		if err := c.compileExpr(st.Value); err != nil {
			return err
		}
		if st.DeclaredType != "" {
			c.chunk.Emit(bytecode.OpConst,c.chunk.AddConstant(st.DeclaredType),line)
			if slot,ok:=c.resolve(target.Name);ok {c.chunk.Emit(bytecode.OpDeclareLocal,slot,line)} else {c.chunk.Emit(bytecode.OpDeclareGlobal,c.globals.Intern(target.Name),line)}
			return nil
		}
		if slot, ok := c.resolve(target.Name); ok {
			c.chunk.Emit(bytecode.OpStoreLocal, slot, line)
		} else {
			slot := c.globals.Intern(target.Name)
			c.chunk.Emit(bytecode.OpStoreGlobal, slot, line)
		}
		return nil
	case *ast.IndexExpr:
		if err := c.compileExpr(target.X); err != nil {
			return err
		}
		if err := c.compileExpr(target.Index); err != nil {
			return err
		}
		if err := c.compileExpr(st.Value); err != nil {
			return err
		}
		c.chunk.Emit(bytecode.OpSetIndex, 0, line)
		return nil
	default:
		return &Error{line, col, "invalid assignment target"}
	}
}

func (c *Compiler) compileFuncDecl(fd *ast.FuncDecl) error {
	line, col := fd.Pos()
	if !c.isGlobalScope() {
		return &Error{line, col, "nested function definitions are not supported"}
	}
	locals, err := collectLocals(fd.Params, fd.Body)
	if err != nil {
		return err
	}
	fnCompiler := &Compiler{chunk: bytecode.NewChunk(), locals: locals, globals: c.globals}
	for i, s := range fd.Body {
		if fd.AutoReturn && i == len(fd.Body)-1 {
			if expr, ok := s.(*ast.ExprStmt); ok {
				if err := fnCompiler.compileExpr(expr.X); err != nil { return err }
				fnCompiler.chunk.Emit(bytecode.OpReturn, 0, line)
				continue
			}
		}
		if err := fnCompiler.compileStmt(s); err != nil { return err }
	}
	fnCompiler.chunk.Emit(bytecode.OpNone, 0, line)
	fnCompiler.chunk.Emit(bytecode.OpReturn, 0, line)

	kind := bytecode.FunctionKindFunc
	if fd.AutoReturn { kind = bytecode.FunctionKindProc }
	proto := &bytecode.FunctionProto{
		Name: fd.Name, Params: fd.Params, NumLocals: len(locals),
		Chunk: fnCompiler.chunk, Memo: fd.Memo, Kind: kind,
	}
	constIdx := c.chunk.AddConstant(proto)
	c.chunk.Emit(bytecode.OpMakeFunction, constIdx, line)
	slot := c.globals.Intern(fd.Name)
	c.chunk.Emit(bytecode.OpStoreGlobal, slot, line)
	_ = col
	return nil
}

func (c *Compiler) compileIf(st *ast.IfStmt) error {
	line, _ := st.Pos()
	if err := c.compileExpr(st.Cond); err != nil {
		return err
	}
	elseJump := c.chunk.Emit(bytecode.OpJumpIfFalse, 0, line)
	for _, s := range st.Then {
		if err := c.compileStmt(s); err != nil {
			return err
		}
	}
	var endJumps []int
	hasMore := len(st.Elifs) > 0 || st.Else != nil
	if hasMore {
		endJumps = append(endJumps, c.chunk.Emit(bytecode.OpJump, 0, line))
	}
	c.chunk.Patch(elseJump, c.chunk.Here())

	for i, elif := range st.Elifs {
		if err := c.compileExpr(elif.Cond); err != nil {
			return err
		}
		nextJump := c.chunk.Emit(bytecode.OpJumpIfFalse, 0, line)
		for _, s := range elif.Body {
			if err := c.compileStmt(s); err != nil {
				return err
			}
		}
		isLast := i == len(st.Elifs)-1
		if !isLast || st.Else != nil {
			endJumps = append(endJumps, c.chunk.Emit(bytecode.OpJump, 0, line))
		}
		c.chunk.Patch(nextJump, c.chunk.Here())
	}

	if st.Else != nil {
		for _, s := range st.Else {
			if err := c.compileStmt(s); err != nil {
				return err
			}
		}
	}

	end := c.chunk.Here()
	for _, pos := range endJumps {
		c.chunk.Patch(pos, end)
	}
	return nil
}

func (c *Compiler) compileWhile(st *ast.WhileStmt) error {
	line, _ := st.Pos()
	loopStart := c.chunk.Here()
	lc := &loopCtx{continueTarget: loopStart}
	c.loopStack = append(c.loopStack, lc)

	if err := c.compileExpr(st.Cond); err != nil {
		return err
	}
	endJump := c.chunk.Emit(bytecode.OpJumpIfFalse, 0, line)
	for _, s := range st.Body {
		if err := c.compileStmt(s); err != nil {
			return err
		}
	}
	c.chunk.Emit(bytecode.OpJump, loopStart, line)
	end := c.chunk.Here()
	c.chunk.Patch(endJump, end)

	c.loopStack = c.loopStack[:len(c.loopStack)-1]
	for _, pos := range lc.breakJumps {
		c.chunk.Patch(pos, c.chunk.Here())
	}
	return nil
}

func (c *Compiler) compileFor(st *ast.ForStmt) error {
	line, col := st.Pos()
	if err := c.compileExpr(st.Iter); err != nil {
		return err
	}
	c.chunk.Emit(bytecode.OpGetIter, 0, line)

	loopStart := c.chunk.Here()
	lc := &loopCtx{continueTarget: loopStart, isFor: true}
	c.loopStack = append(c.loopStack, lc)

	forIterPos := c.chunk.Emit(bytecode.OpForIter, 0, line)

	if slot, ok := c.resolve(st.Var); ok {
		c.chunk.Emit(bytecode.OpStoreLocal, slot, line)
	} else if c.isGlobalScope() {
		slot := c.globals.Intern(st.Var)
		c.chunk.Emit(bytecode.OpStoreGlobal, slot, line)
	} else {
		return &Error{line, col, fmt.Sprintf("internal error: loop var %q not resolved", st.Var)}
	}

	for _, s := range st.Body {
		if err := c.compileStmt(s); err != nil {
			return err
		}
	}
	c.chunk.Emit(bytecode.OpJump, loopStart, line)

	end := c.chunk.Here()
	c.chunk.Patch(forIterPos, end)
	c.loopStack = c.loopStack[:len(c.loopStack)-1]
	for _, pos := range lc.breakJumps {
		c.chunk.Patch(pos, end)
	}
	c.chunk.Emit(bytecode.OpPop, 0, line) // discard exhausted iterator
	return nil
}

// ---- expressions ----

func (c *Compiler) compileExpr(e ast.Expr) error {
	switch x := e.(type) {
	case *ast.IntLit:
		line, _ := x.Pos()
		idx := c.chunk.AddConstant(x.Value)
		c.chunk.Emit(bytecode.OpConst, idx, line)
	case *ast.FloatLit:
		line, _ := x.Pos()
		idx := c.chunk.AddConstant(x.Value)
		c.chunk.Emit(bytecode.OpConst, idx, line)
	case *ast.StringLit:
		line, _ := x.Pos()
		idx := c.chunk.AddConstant(x.Value)
		c.chunk.Emit(bytecode.OpConst, idx, line)
	case *ast.BoolLit:
		line, _ := x.Pos()
		if x.Value {
			c.chunk.Emit(bytecode.OpTrue, 0, line)
		} else {
			c.chunk.Emit(bytecode.OpFalse, 0, line)
		}
	case *ast.NoneLit:
		line, _ := x.Pos()
		c.chunk.Emit(bytecode.OpNone, 0, line)
	case *ast.Ident:
		line, _ := x.Pos()
		if slot, ok := c.resolve(x.Name); ok {
			c.chunk.Emit(bytecode.OpLoadLocal, slot, line)
		} else {
			slot := c.globals.Intern(x.Name)
			c.chunk.Emit(bytecode.OpLoadGlobal, slot, line)
		}
	case *ast.ListLit:
		line, _ := x.Pos()
		for _, el := range x.Elements {
			if err := c.compileExpr(el); err != nil {
				return err
			}
		}
		c.chunk.Emit(bytecode.OpBuildList, int32(len(x.Elements)), line)
	case *ast.DictLit:
		line, _ := x.Pos()
		for _, ent := range x.Entries {
			if err := c.compileExpr(ent.Key); err != nil {
				return err
			}
			if err := c.compileExpr(ent.Value); err != nil {
				return err
			}
		}
		c.chunk.Emit(bytecode.OpBuildDict, int32(len(x.Entries)), line)
	case *ast.UnaryExpr:
		line, _ := x.Pos()
		if err := c.compileExpr(x.X); err != nil {
			return err
		}
		switch x.Op {
		case "-":
			c.chunk.Emit(bytecode.OpNeg, 0, line)
		case "not":
			c.chunk.Emit(bytecode.OpNot, 0, line)
		}
	case *ast.BinaryExpr:
		return c.compileBinary(x)
	case *ast.CallExpr:
		line, _ := x.Pos()
		if err := c.compileExpr(x.Callee); err != nil {
			return err
		}
		for _, a := range x.Args {
			if err := c.compileExpr(a); err != nil {
				return err
			}
		}
		c.chunk.Emit(bytecode.OpCall, int32(len(x.Args)), line)
	case *ast.SpawnExpr:
		line, _ := x.Pos()
		if err := c.compileExpr(x.Call.Callee); err != nil {
			return err
		}
		for _, a := range x.Call.Args {
			if err := c.compileExpr(a); err != nil {
				return err
			}
		}
		c.chunk.Emit(bytecode.OpSpawn, int32(len(x.Call.Args)), line)
	case *ast.IndexExpr:
		line, _ := x.Pos()
		if err := c.compileExpr(x.X); err != nil {
			return err
		}
		if err := c.compileExpr(x.Index); err != nil {
			return err
		}
		c.chunk.Emit(bytecode.OpGetIndex, 0, line)
	case *ast.AttrExpr:
		line, _ := x.Pos()
		if err := c.compileExpr(x.X); err != nil { return err }
		nameIdx := c.chunk.AddName(x.Name)
		c.chunk.Emit(bytecode.OpGetAttr, nameIdx, line)
	case *ast.LambdaExpr:
		return c.compileLambda(x)
	default:
		line, col := e.Pos()
		return &Error{line, col, fmt.Sprintf("unsupported expression %T", e)}
	}
	return nil
}

func (c *Compiler) compileLambda(expr *ast.LambdaExpr) error {
	line, _ := expr.Pos()
	seen := map[string]bool{}
	for _, param := range expr.Params { seen[param] = true }
	var free []string
	collectExprNames(expr.Body, func(name string) {
		if !seen[name] {
			if _, local := c.resolve(name); local {
				seen[name] = true
				free = append(free, name)
			}
		}
	})
	locals := map[string]int32{}
	for _, param := range expr.Params { if _, ok := locals[param]; !ok { locals[param] = int32(len(locals)) } }
	captureSlots := make([]int, len(free))
	for i, name := range free {
		captureSlots[i] = len(locals)
		locals[name] = int32(len(locals))
		outerSlot, _ := c.resolve(name)
		c.chunk.Emit(bytecode.OpLoadLocal, outerSlot, line)
	}
	fnCompiler := &Compiler{chunk: bytecode.NewChunk(), locals: locals, globals: c.globals}
	if err := fnCompiler.compileExpr(expr.Body); err != nil { return err }
	fnCompiler.chunk.Emit(bytecode.OpReturn, 0, line)
	proto := &bytecode.FunctionProto{
		Name: "<lambda>", Params: expr.Params, NumLocals: len(locals),
		Chunk: fnCompiler.chunk, Kind: bytecode.FunctionKindLambda, CaptureSlots: captureSlots,
	}
	idx := c.chunk.AddConstant(proto)
	c.chunk.Emit(bytecode.OpMakeClosure, idx, line)
	return nil
}

func collectExprNames(expr ast.Expr, visit func(string)) {
	switch x := expr.(type) {
	case *ast.Ident: visit(x.Name)
	case *ast.ListLit:
		for _, item := range x.Elements { collectExprNames(item, visit) }
	case *ast.DictLit:
		for _, item := range x.Entries { collectExprNames(item.Key, visit); collectExprNames(item.Value, visit) }
	case *ast.UnaryExpr: collectExprNames(x.X, visit)
	case *ast.BinaryExpr: collectExprNames(x.Left, visit); collectExprNames(x.Right, visit)
	case *ast.CallExpr:
		collectExprNames(x.Callee, visit); for _, arg := range x.Args { collectExprNames(arg, visit) }
	case *ast.IndexExpr: collectExprNames(x.X, visit); collectExprNames(x.Index, visit)
	case *ast.AttrExpr: collectExprNames(x.X, visit)
	case *ast.SpawnExpr: collectExprNames(x.Call, visit)
	case *ast.LambdaExpr:
		// Propagate a nested lambda's free names outward. The enclosing
		// lambda must capture any of its own outer locals that the nested
		// lambda will need when it is later created.
		bound := map[string]bool{}
		for _, param := range x.Params { bound[param] = true }
		collectExprNames(x.Body, func(name string) {
			if !bound[name] { visit(name) }
		})
	}
}

func (c *Compiler) compileBinary(x *ast.BinaryExpr) error {
	line, _ := x.Pos()
	switch x.Op {
	case "and":
		if err := c.compileExpr(x.Left); err != nil {
			return err
		}
		jmp := c.chunk.Emit(bytecode.OpJumpIfFalseOrPop, 0, line)
		if err := c.compileExpr(x.Right); err != nil {
			return err
		}
		c.chunk.Patch(jmp, c.chunk.Here())
		return nil
	case "or":
		if err := c.compileExpr(x.Left); err != nil {
			return err
		}
		jmp := c.chunk.Emit(bytecode.OpJumpIfTrueOrPop, 0, line)
		if err := c.compileExpr(x.Right); err != nil {
			return err
		}
		c.chunk.Patch(jmp, c.chunk.Here())
		return nil
	}

	if err := c.compileExpr(x.Left); err != nil {
		return err
	}
	if err := c.compileExpr(x.Right); err != nil {
		return err
	}
	ops := map[string]bytecode.Op{
		"+": bytecode.OpAdd, "-": bytecode.OpSub, "*": bytecode.OpMul,
		"/": bytecode.OpDiv, "%": bytecode.OpMod,
		"==": bytecode.OpEq, "!=": bytecode.OpNeq,
		"<": bytecode.OpLt, ">": bytecode.OpGt, "<=": bytecode.OpLe, ">=": bytecode.OpGe,
	}
	op, ok := ops[x.Op]
	if !ok {
		line, col := x.Pos()
		return &Error{line, col, fmt.Sprintf("unsupported operator %q", x.Op)}
	}
	c.chunk.Emit(op, 0, line)
	return nil
}

// ---- local-variable prescan ----
//
// Agor functions follow Python-style scoping: any name assigned anywhere in
// a function body (including nested if/while/for blocks) is local to that
// function for its whole body. Names never assigned inside the function
// resolve to globals. This lets `return fib(n-1) + fib(n-2)` inside `fib`
// reach the global `fib` while still letting later statements assign to a
// same-named local.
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
