// Package ast defines the abstract syntax tree produced by the Agor parser.
package ast

// Node is implemented by every AST node.
type Node interface {
	Pos() (line, col int)
}

type Base struct {
	Line, Col int
}

func (b Base) Pos() (int, int) { return b.Line, b.Col }

// ---- Program ----

type Program struct {
	Base
	Statements []Stmt
}

// ---- Statements ----

type Stmt interface {
	Node
	stmtNode()
}

type ExprStmt struct {
	Base
	X Expr
}

type AssignStmt struct {
	Base
	Target Expr // Ident, IndexExpr
	Value  Expr
	DeclaredType string // empty for ordinary assignment; any for dynamic
}

type FuncDecl struct {
	Base
	Name   string
	Params []string
	Body   []Stmt
	// Memo marks a `memo func` declaration: the VM caches this function's
	// results by argument tuple, so a repeated call with the same
	// (hashable) arguments returns instantly instead of recomputing. Only
	// meaningful for functions whose result depends solely on their
	// arguments — see LANGUAGE.md.
	Memo bool
	// AutoReturn makes a proc return the final expression in its body.
	AutoReturn bool
}

type ReturnStmt struct {
	Base
	Value Expr // may be nil
}

type IfStmt struct {
	Base
	Cond  Expr
	Then  []Stmt
	Elifs []ElifClause
	Else  []Stmt // may be nil
}

type ElifClause struct {
	Cond Expr
	Body []Stmt
}

type WhileStmt struct {
	Base
	Cond Expr
	Body []Stmt
}

type ForStmt struct {
	Base
	Var  string
	Iter Expr
	Body []Stmt
}

type BreakStmt struct{ Base }
type ContinueStmt struct{ Base }

func (*ExprStmt) stmtNode()     {}
func (*AssignStmt) stmtNode()   {}
func (*FuncDecl) stmtNode()     {}
func (*ReturnStmt) stmtNode()   {}
func (*IfStmt) stmtNode()       {}
func (*WhileStmt) stmtNode()    {}
func (*ForStmt) stmtNode()      {}
func (*BreakStmt) stmtNode()    {}
func (*ContinueStmt) stmtNode() {}

// ---- Expressions ----

type Expr interface {
	Node
	exprNode()
}

type Ident struct {
	Base
	Name string
}

type IntLit struct {
	Base
	Value int64
}

type FloatLit struct {
	Base
	Value float64
}

type StringLit struct {
	Base
	Value string
}

type BoolLit struct {
	Base
	Value bool
}

type NoneLit struct{ Base }

type ListLit struct {
	Base
	Elements []Expr
}

type DictEntry struct {
	Key   Expr
	Value Expr
}

type DictLit struct {
	Base
	Entries []DictEntry
}

type UnaryExpr struct {
	Base
	Op string // "-", "not"
	X  Expr
}

type BinaryExpr struct {
	Base
	Op    string
	Left  Expr
	Right Expr
}

type CallExpr struct {
	Base
	Callee Expr
	Args   []Expr
}

type IndexExpr struct {
	Base
	X     Expr
	Index Expr
}

type AttrExpr struct {
	Base
	X    Expr
	Name string
}

// SpawnExpr runs Call concurrently in a new goroutine and evaluates to a
// `task` value; Call's result (or error) is retrieved later with
// `task.wait()`.
// LambdaExpr is an anonymous, single-expression function.
type LambdaExpr struct {
	Base
	Params []string
	Body Expr
}

type SpawnExpr struct {
	Base
	Call *CallExpr
}

func (*Ident) exprNode()      {}
func (*IntLit) exprNode()     {}
func (*FloatLit) exprNode()   {}
func (*StringLit) exprNode()  {}
func (*BoolLit) exprNode()    {}
func (*NoneLit) exprNode()    {}
func (*ListLit) exprNode()    {}
func (*DictLit) exprNode()    {}
func (*UnaryExpr) exprNode()  {}
func (*BinaryExpr) exprNode() {}
func (*CallExpr) exprNode()   {}
func (*IndexExpr) exprNode()  {}
func (*AttrExpr) exprNode()   {}
func (*SpawnExpr) exprNode()  {}
func (*LambdaExpr) exprNode() {}

// Constructors set the position from a line/col pair for convenience.

func NewBase(line, col int) Base { return Base{line, col} }
