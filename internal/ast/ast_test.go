package ast

import "testing"

func TestNodePositions(t *testing.T) {
	span := Span{Line: 3, Col: 7}
	nodes := []Node{
		&LetStmt{Span: span},
		&FnDecl{Span: span},
		&ReturnStmt{Span: span},
		&BreakStmt{Span: span},
		&ContinueStmt{Span: span},
		&IfStmt{Span: span},
		&WhileStmt{Span: span},
		&ForStmt{Span: span},
		&ForInStmt{Span: span},
		&BlockStmt{Span: span},
		&ExprStmt{Span: span},
		&NumberLit{Span: span},
		&StringLit{Span: span},
		&BoolLit{Span: span},
		&NilLit{Span: span},
		&Ident{Span: span},
		&ArrayLit{Span: span},
		&MapLit{Span: span},
		&UnaryExpr{Span: span},
		&BinaryExpr{Span: span},
		&AssignExpr{Span: span},
		&CallExpr{Span: span},
		&IndexExpr{Span: span},
		&FnExpr{Span: span},
	}
	for _, n := range nodes {
		line, col := n.Pos()
		if line != 3 || col != 7 {
			t.Errorf("%T.Pos() = (%d, %d), want (3, 7)", n, line, col)
		}
	}
}

func TestStmtAndExprMarkers(t *testing.T) {
	var _ Stmt = &LetStmt{}
	var _ Stmt = &BlockStmt{}
	var _ Stmt = &ExprStmt{}
	var _ Expr = &CallExpr{}
	var _ Expr = &FnExpr{}
}
