// Package checker performs static analysis on an Agor AST: it finds bugs
// that would otherwise only surface at runtime, and only on whichever code
// path happens to execute, by looking at the whole program at once instead.
// It never runs the program and has no dependency on the compiler, bytecode,
// or VM, so it's cheap enough to re-run on every keystroke (e.g. from an
// editor/LSP integration).
//
// Agor stays dynamically typed — this package does no type inference and
// never rejects a program for what a variable's value *might* be. It only
// flags things that are structurally wrong regardless of what runs:
// referencing a name that can't possibly be bound, calling a function with
// the wrong number of arguments, `break`/`continue` outside a loop, and so
// on. Checks that would require knowing a value's type (e.g. "you can't
// add a string and an int") are deliberately out of scope.
package checker

import (
	"fmt"

	"agor/internal/ast"
)

type Severity int

const (
	SeverityError Severity = iota
	SeverityWarning
)

func (s Severity) String() string {
	if s == SeverityWarning {
		return "warning"
	}
	return "error"
}

// Issue is a single static-analysis finding.
type Issue struct {
	Line, Col int
	Severity  Severity
	Msg       string
}

func (i *Issue) Error() string {
	return fmt.Sprintf("line %d:%d: %s: %s", i.Line, i.Col, i.Severity, i.Msg)
}

// builtinArity gives the [min, max] argument count for every builtin
// registered by internal/builtins (max -1 means unlimited). Kept as a
// hand-maintained mirror rather than an import so this package stays
// dependency-free; internal/builtins_test.go cross-checks the two.
var builtinArity = map[string][2]int{
	"print":       {0, -1},
	"len":         {1, 1},
 "burnout": {0,1},
 "mia": {2,2},
 "bounded": {3,3},
 "uncertain": {2,2}, "lazy": {1,1}, "buffer": {1,1}, "tensor": {2,2}, "fixed": {2,2}, "rational": {2,2}, "cell": {1,1}, "adaptive": {1,1}, "history": {2,2}, "bounded_value": {3,3},
 "partial": {1,-1},
 "compose": {2,2},
 "mia_inspect": {1,1},
 "mia_lazy": {2,2},
 "burnout_status": {0,0},
	"range":       {1, 3},
	"random":      {1, 2},
	"input":       {0, 1},
	"str":         {1, 1},
	"int":         {1, 1},
	"float":       {1, 1},
	"clock":       {0, 0},
	"clock_start": {0, 0},
	"clock_stop":  {0, 0},
	"type":        {1, 1},
	"wait_all":    {1, 1},
	"sum":         {1, 1},
	"min":         {1, 1},
	"max":         {1, 1},
}

type checker struct {
	issues []*Issue

	globals      map[string]bool // every name reachable at global scope (assigned or func-declared, anywhere in the file)
	assignedVars map[string]bool // top-level names that get a plain `name = ...` somewhere (may shadow a func/builtin at runtime)
	funcArity    map[string]int  // name -> param count, only when a name is unambiguously one function (see collectTopLevel)
}

func (c *checker) report(sev Severity, line, col int, format string, args ...any) {
	c.issues = append(c.issues, &Issue{line, col, sev, fmt.Sprintf(format, args...)})
}

// Check statically analyzes prog and returns every issue found. Unlike the
// compiler, which stops at the first error, Check keeps going, so one pass
// tells you everything that's wrong before you ever run the program.
func Check(prog *ast.Program) []*Issue {
	c := &checker{}
	c.collectTopLevel(prog.Statements)
	c.checkStmts(prog.Statements, nil, 0)
	return c.issues
}

// collectTopLevel walks every top-level statement — recursing into
// if/while/for bodies, which stay in global scope, but not into function
// bodies, which get their own scope — to find every name that exists at
// global scope by the time the file has run once, and the param count of
// every unambiguously-named top-level function. Order doesn't matter here:
// Agor's functions can call each other regardless of textual position, so
// a forward reference to a name assigned later at top level is treated as
// fine rather than flagged (the same trade-off most dynamic-language
// linters make, since modeling real execution order is impractical).
func (c *checker) collectTopLevel(stmts []ast.Stmt) {
	assigned := map[string]bool{}
	var funcDecls []*ast.FuncDecl

	var walk func([]ast.Stmt)
	walk = func(ss []ast.Stmt) {
		for _, s := range ss {
			switch st := s.(type) {
			case *ast.AssignStmt:
				if id, ok := st.Target.(*ast.Ident); ok {
					assigned[id.Name] = true
				}
			case *ast.ForStmt:
				assigned[st.Var] = true
				walk(st.Body)
			case *ast.FuncDecl:
				funcDecls = append(funcDecls, st)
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

	c.assignedVars = assigned
	c.globals = map[string]bool{}
	for name := range assigned {
		c.globals[name] = true
	}

	counts := map[string]int{}
	arity := map[string]int{}
	seen := map[string]bool{}
	for _, fd := range funcDecls {
		c.globals[fd.Name] = true
		if seen[fd.Name] {
			line, col := fd.Pos()
			c.report(SeverityWarning, line, col, "function %q is redefined", fd.Name)
		}
		seen[fd.Name] = true
		counts[fd.Name]++
		arity[fd.Name] = len(fd.Params)
	}
	c.funcArity = map[string]int{}
	for name, n := range arity {
		// Only trust the arity when the name is bound by exactly one
		// function and never reassigned elsewhere at top level — anything
		// else means a call site's real callee can't be known statically.
		if counts[name] == 1 && !assigned[name] {
			c.funcArity[name] = n
		}
	}
}

// collectFuncLocals mirrors the compiler's local-variable prescan: every
// name assigned anywhere in a function body (including nested blocks) is
// local to that function for its entire body. It also reports duplicate
// parameter names and nested function definitions, which are always
// invalid regardless of what runs.
func (c *checker) collectFuncLocals(fd *ast.FuncDecl) map[string]bool {
	locals := map[string]bool{}
	seenParams := map[string]bool{}
	for _, p := range fd.Params {
		if seenParams[p] {
			line, col := fd.Pos()
			c.report(SeverityError, line, col, "duplicate parameter name %q in function %q", p, fd.Name)
		}
		seenParams[p] = true
		locals[p] = true
	}

	var walk func([]ast.Stmt)
	walk = func(stmts []ast.Stmt) {
		for _, s := range stmts {
			switch st := s.(type) {
			case *ast.AssignStmt:
				if id, ok := st.Target.(*ast.Ident); ok {
					locals[id.Name] = true
				}
			case *ast.ForStmt:
				locals[st.Var] = true
				walk(st.Body)
			case *ast.IfStmt:
				walk(st.Then)
				for _, e := range st.Elifs {
					walk(e.Body)
				}
				walk(st.Else)
			case *ast.WhileStmt:
				walk(st.Body)
			case *ast.FuncDecl:
				line, col := st.Pos()
				c.report(SeverityError, line, col, "nested function definitions are not supported")
			}
		}
	}
	walk(fd.Body)
	return locals
}

func (c *checker) checkFuncDecl(fd *ast.FuncDecl) {
	locals := c.collectFuncLocals(fd)
	c.checkStmts(fd.Body, locals, 0)
}

// resolveIdent reports whether name is bound: as a param/local (when locals
// is non-nil), as a global, or as a builtin.
func (c *checker) resolveIdent(name string, locals map[string]bool) bool {
	if locals != nil && locals[name] {
		return true
	}
	if c.globals[name] {
		return true
	}
	_, isBuiltin := builtinArity[name]
	return isBuiltin || name == "math" || name == "statistics" || name == "json" || name == "os" || name == "pathlib" || name == "sys" || name == "datetime" || name == "re" || name == "collections" || name == "string" || name == "itertools" || name == "bits" || name == "entropy"
}

// checkStmts walks one statement list. locals is nil at global scope, or
// the function's local-name set inside a function body. loopDepth counts
// enclosing while/for loops so break/continue can be validated.
func (c *checker) checkStmts(stmts []ast.Stmt, locals map[string]bool, loopDepth int) {
	terminated := false
	for _, s := range stmts {
		if terminated {
			line, col := s.Pos()
			c.report(SeverityWarning, line, col, "unreachable code")
		}

		switch st := s.(type) {
		case *ast.ExprStmt:
			c.checkExpr(st.X, locals)

		case *ast.AssignStmt:
			if idx, ok := st.Target.(*ast.IndexExpr); ok {
				c.checkExpr(idx.X, locals)
				c.checkExpr(idx.Index, locals)
			}
			c.checkExpr(st.Value, locals)

		case *ast.FuncDecl:
			// A FuncDecl nested inside a function body was already reported
			// by collectFuncLocals; only descend when it's a legal
			// declaration (i.e. we're still at global scope).
			if locals == nil {
				c.checkFuncDecl(st)
			}

		case *ast.ReturnStmt:
			if st.Value != nil {
				c.checkExpr(st.Value, locals)
			}
			terminated = true

		case *ast.IfStmt:
			c.checkExpr(st.Cond, locals)
			c.checkStmts(st.Then, locals, loopDepth)
			for _, e := range st.Elifs {
				c.checkExpr(e.Cond, locals)
				c.checkStmts(e.Body, locals, loopDepth)
			}
			if st.Else != nil {
				c.checkStmts(st.Else, locals, loopDepth)
			}

		case *ast.WhileStmt:
			c.checkExpr(st.Cond, locals)
			c.checkStmts(st.Body, locals, loopDepth+1)

		case *ast.ForStmt:
			c.checkExpr(st.Iter, locals)
			c.checkStmts(st.Body, locals, loopDepth+1)

		case *ast.BreakStmt:
			if loopDepth == 0 {
				line, col := st.Pos()
				c.report(SeverityError, line, col, "'break' outside loop")
			}
			terminated = true

		case *ast.ContinueStmt:
			if loopDepth == 0 {
				line, col := st.Pos()
				c.report(SeverityError, line, col, "'continue' outside loop")
			}
			terminated = true
		}
	}
}

func (c *checker) checkExpr(e ast.Expr, locals map[string]bool) {
	switch x := e.(type) {
	case *ast.Ident:
		if !c.resolveIdent(x.Name, locals) {
			line, col := x.Pos()
			c.report(SeverityError, line, col, "undefined name '%s'", x.Name)
		}
	case *ast.ListLit:
		for _, el := range x.Elements {
			c.checkExpr(el, locals)
		}
	case *ast.DictLit:
		for _, ent := range x.Entries {
			c.checkExpr(ent.Key, locals)
			c.checkExpr(ent.Value, locals)
		}
	case *ast.UnaryExpr:
		c.checkExpr(x.X, locals)
	case *ast.BinaryExpr:
		c.checkExpr(x.Left, locals)
		c.checkExpr(x.Right, locals)
	case *ast.CallExpr:
		c.checkExpr(x.Callee, locals)
		for _, a := range x.Args {
			c.checkExpr(a, locals)
		}
		c.checkCallArity(x, locals)
	case *ast.SpawnExpr:
		// A SpawnExpr always wraps a CallExpr (the parser enforces this),
		// so the wrapped call gets exactly the same checks — undefined
		// name, arity — as a normal call would.
		c.checkExpr(x.Call, locals)
	case *ast.IndexExpr:
		c.checkExpr(x.X, locals)
		c.checkExpr(x.Index, locals)
	case *ast.AttrExpr:
		c.checkExpr(x.X, locals)
		// x.Name is an attribute (e.g. "push"), not a variable reference.
	case *ast.LambdaExpr:
		lambdaLocals := map[string]bool{}
		for name := range locals { lambdaLocals[name] = true }
		seen := map[string]bool{}
		for _, param := range x.Params {
			if seen[param] {
				line, col := x.Pos()
				c.report(SeverityError, line, col, "duplicate parameter name %q in lambda", param)
			}
			seen[param] = true
			lambdaLocals[param] = true
		}
		c.checkExpr(x.Body, lambdaLocals)
	}
}

// checkCallArity flags a call with the wrong argument count, but only when
// the callee is a plain name whose binding is statically unambiguous — a
// bare identifier naming exactly one top-level function that's never
// reassigned, or a builtin whose name isn't shadowed by a top-level
// variable. Anything else (a param/local, a shadowed or reassigned name, a
// computed callee) is left unchecked rather than risk a false positive.
func (c *checker) checkCallArity(call *ast.CallExpr, locals map[string]bool) {
	id, ok := call.Callee.(*ast.Ident)
	if !ok {
		return
	}
	if locals != nil && locals[id.Name] {
		return
	}
	argc := len(call.Args)

	if n, ok := c.funcArity[id.Name]; ok {
		if argc != n {
			line, col := call.Pos()
			c.report(SeverityError, line, col, "%s() takes %d argument(s) but %d were given", id.Name, n, argc)
		}
		return
	}
	if c.assignedVars[id.Name] {
		return
	}
	if mm, ok := builtinArity[id.Name]; ok {
		min, max := mm[0], mm[1]
		if argc < min || (max >= 0 && argc > max) {
			line, col := call.Pos()
			switch {
			case min == max:
				c.report(SeverityError, line, col, "%s() takes %d argument(s) but %d were given", id.Name, min, argc)
			case max < 0:
				c.report(SeverityError, line, col, "%s() takes at least %d argument(s) but %d were given", id.Name, min, argc)
			default:
				c.report(SeverityError, line, col, "%s() takes %d to %d arguments but %d were given", id.Name, min, max, argc)
			}
		}
	}
}
