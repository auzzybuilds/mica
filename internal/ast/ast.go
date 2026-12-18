// Package ast defines the syntax tree produced by the Mica parser.
package ast

// Node is any syntax tree node with a 1-based source Span.
type Node interface {
	Pos() (line, col int)
}

// Span is a 1-based source Span embedded in every node.
type Span struct {
	Line int
	Col  int
}

// Pos returns the node's 1-based line and column.
func (s Span) Pos() (int, int) { return s.Line, s.Col }

// Stmt is a statement node.
type Stmt interface {
	Node
	stmtNode()
}

// Expr is an expression node.
type Expr interface {
	Node
	exprNode()
}

// Program is the root of a parsed file.
type Program struct {
	Stmts []Stmt
}

// Statements.

type LetStmt struct {
	Span
	Name     string
	NameLine int
	NameCol  int
	Value    Expr
}

func (*LetStmt) stmtNode() {}

type FnDecl struct {
	Span
	Name     string
	NameLine int
	NameCol  int
	Params   []string
	Body     *BlockStmt
}

func (*FnDecl) stmtNode() {}

type ReturnStmt struct {
	Span
	Value Expr // may be nil
}

func (*ReturnStmt) stmtNode() {}

type BreakStmt struct{ Span }

func (*BreakStmt) stmtNode() {}

type ContinueStmt struct{ Span }

func (*ContinueStmt) stmtNode() {}

type IfStmt struct {
	Span
	Cond Expr
	Then *BlockStmt
	Else Stmt // *BlockStmt, *IfStmt or nil
}

func (*IfStmt) stmtNode() {}

type WhileStmt struct {
	Span
	Cond Expr
	Body *BlockStmt
}

func (*WhileStmt) stmtNode() {}

type ForStmt struct {
	Span
	Init Stmt // *LetStmt, *ExprStmt or nil
	Cond Expr // may be nil
	Post Expr // may be nil
	Body *BlockStmt
}

func (*ForStmt) stmtNode() {}

type ForInStmt struct {
	Span
	Name     string
	NameLine int
	NameCol  int
	Iterable Expr
	Body     *BlockStmt
}

func (*ForInStmt) stmtNode() {}

type BlockStmt struct {
	Span
	Stmts []Stmt
}

func (*BlockStmt) stmtNode() {}

type ExprStmt struct {
	Span
	Expr Expr
}

func (*ExprStmt) stmtNode() {}

// Expressions.

type NumberLit struct {
	Span
	Value float64
}

func (*NumberLit) exprNode() {}

type StringLit struct {
	Span
	Value string
}

func (*StringLit) exprNode() {}

type BoolLit struct {
	Span
	Value bool
}

func (*BoolLit) exprNode() {}

type NilLit struct{ Span }

func (*NilLit) exprNode() {}

type Ident struct {
	Span
	Name string
}

func (*Ident) exprNode() {}

type ArrayLit struct {
	Span
	Elements []Expr
}

func (*ArrayLit) exprNode() {}

type MapLit struct {
	Span
	Keys   []string
	KeyPos []Span
	Values []Expr
}

func (*MapLit) exprNode() {}

type UnaryExpr struct {
	Span
	Op    string // "-" or "not"
	Right Expr
}

func (*UnaryExpr) exprNode() {}

type BinaryExpr struct {
	Span
	Op    string
	Left  Expr
	Right Expr
}

func (*BinaryExpr) exprNode() {}

type AssignExpr struct {
	Span
	Target Expr // *Ident or *IndexExpr
	Value  Expr
}

func (*AssignExpr) exprNode() {}

type CallExpr struct {
	Span
	Callee Expr
	Args   []Expr
}

func (*CallExpr) exprNode() {}

type IndexExpr struct {
	Span
	Object Expr
	Index  Expr
}

func (*IndexExpr) exprNode() {}

type FnExpr struct {
	Span
	Params []string
	Body   *BlockStmt
}

func (*FnExpr) exprNode() {}
