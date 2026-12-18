package parser

import (
	"strings"
	"testing"

	"github.com/auzzybuilds/mica/internal/ast"
)

func parseProgram(t *testing.T, src string) *ast.Program {
	t.Helper()
	prog, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q) failed: %v", src, err)
	}
	return prog
}

func TestParseEmptyProgram(t *testing.T) {
	prog := parseProgram(t, "// only a comment\n\n")
	if len(prog.Stmts) != 0 {
		t.Fatalf("got %d statements, want 0", len(prog.Stmts))
	}
}

func TestParseLetAndExpressions(t *testing.T) {
	prog := parseProgram(t, `let x = 1 + 2 * 3;`)
	if len(prog.Stmts) != 1 {
		t.Fatalf("got %d statements, want 1", len(prog.Stmts))
	}
	let, ok := prog.Stmts[0].(*ast.LetStmt)
	if !ok {
		t.Fatalf("statement is %T, want *ast.LetStmt", prog.Stmts[0])
	}
	if let.Name != "x" {
		t.Errorf("name = %q, want x", let.Name)
	}
	bin, ok := let.Value.(*ast.BinaryExpr)
	if !ok || bin.Op != "+" {
		t.Fatalf("value = %#v, want addition", let.Value)
	}
	mul, ok := bin.Right.(*ast.BinaryExpr)
	if !ok || mul.Op != "*" {
		t.Fatalf("right = %#v, want multiplication", bin.Right)
	}
	line, col := let.Pos()
	if line != 1 || col != 1 {
		t.Errorf("let position = %d:%d, want 1:1", line, col)
	}
}

func TestParsePrecedence(t *testing.T) {
	expr, err := ParseExpr("1 + 2 * 3 - 4 / 2")
	if err != nil {
		t.Fatalf("ParseExpr failed: %v", err)
	}
	top, ok := expr.(*ast.BinaryExpr)
	if !ok || top.Op != "-" {
		t.Fatalf("top = %#v, want minus", expr)
	}
	left, ok := top.Left.(*ast.BinaryExpr)
	if !ok || left.Op != "+" {
		t.Fatalf("left = %#v, want plus", top.Left)
	}
	if _, ok := left.Right.(*ast.BinaryExpr); !ok {
		t.Fatalf("left.right = %#v, want multiplication node", left.Right)
	}
	if _, ok := top.Right.(*ast.BinaryExpr); !ok {
		t.Fatalf("right = %#v, want division node", top.Right)
	}
}

func TestParseLogicalPrecedence(t *testing.T) {
	expr, err := ParseExpr("a or b and not c == d")
	if err != nil {
		t.Fatalf("ParseExpr failed: %v", err)
	}
	or, ok := expr.(*ast.BinaryExpr)
	if !ok || or.Op != "or" {
		t.Fatalf("top = %#v, want or", expr)
	}
	and, ok := or.Right.(*ast.BinaryExpr)
	if !ok || and.Op != "and" {
		t.Fatalf("or.right = %#v, want and", or.Right)
	}
	not, ok := and.Right.(*ast.UnaryExpr)
	if !ok || not.Op != "not" {
		t.Fatalf("and.right = %#v, want not", and.Right)
	}
	if _, ok := not.Right.(*ast.BinaryExpr); !ok {
		t.Fatalf("not.right = %#v, want equality node", not.Right)
	}
}

func TestParseAssignmentTargets(t *testing.T) {
	prog := parseProgram(t, "x = 1;\narr[0] = 2;\nmap[\"k\"] = 3;\n")
	if len(prog.Stmts) != 3 {
		t.Fatalf("got %d statements, want 3", len(prog.Stmts))
	}
	first := prog.Stmts[0].(*ast.ExprStmt).Expr.(*ast.AssignExpr)
	if _, ok := first.Target.(*ast.Ident); !ok {
		t.Errorf("first target = %T, want *ast.Ident", first.Target)
	}
	second := prog.Stmts[1].(*ast.ExprStmt).Expr.(*ast.AssignExpr)
	if _, ok := second.Target.(*ast.IndexExpr); !ok {
		t.Errorf("second target = %T, want *ast.IndexExpr", second.Target)
	}
}

func TestParseFunctionDeclarationAndClosure(t *testing.T) {
	src := `fn add(a, b,) { return a + b; }
let double = fn(x) { return x * 2; };`
	prog := parseProgram(t, src)
	if len(prog.Stmts) != 2 {
		t.Fatalf("got %d statements, want 2", len(prog.Stmts))
	}
	fn, ok := prog.Stmts[0].(*ast.FnDecl)
	if !ok || fn.Name != "add" || len(fn.Params) != 2 {
		t.Fatalf("first statement = %#v", prog.Stmts[0])
	}
	let := prog.Stmts[1].(*ast.LetStmt)
	closure, ok := let.Value.(*ast.FnExpr)
	if !ok || len(closure.Params) != 1 {
		t.Fatalf("value = %#v, want FnExpr", let.Value)
	}
}

func TestParseControlFlow(t *testing.T) {
	src := `if (x > 1) { print("a"); } else if (x == 1) { print("b"); } else { print("c"); }
while (x > 0) { x = x - 1; }
for (let i = 0; i < 10; i = i + 1) { if (i == 5) { break; } continue; }
for (let v in arr) { print(v); }
for (;;) { break; }`
	prog := parseProgram(t, src)
	if len(prog.Stmts) != 5 {
		t.Fatalf("got %d statements, want 5", len(prog.Stmts))
	}
	ifStmt := prog.Stmts[0].(*ast.IfStmt)
	if _, ok := ifStmt.Else.(*ast.IfStmt); !ok {
		t.Fatalf("else = %T, want *ast.IfStmt", ifStmt.Else)
	}
	if _, ok := prog.Stmts[1].(*ast.WhileStmt); !ok {
		t.Fatalf("statement 2 = %T, want WhileStmt", prog.Stmts[1])
	}
	forStmt := prog.Stmts[2].(*ast.ForStmt)
	if forStmt.Init == nil || forStmt.Cond == nil || forStmt.Post == nil {
		t.Fatalf("for loop = %#v, want init/cond/post", forStmt)
	}
	if _, ok := prog.Stmts[3].(*ast.ForInStmt); !ok {
		t.Fatalf("statement 4 = %T, want ForInStmt", prog.Stmts[3])
	}
	empty := prog.Stmts[4].(*ast.ForStmt)
	if empty.Init != nil || empty.Cond != nil || empty.Post != nil {
		t.Fatalf("empty for loop = %#v, want nil clauses", empty)
	}
}

func TestParseLiteralsAndIndexing(t *testing.T) {
	prog := parseProgram(t, `let xs = [1, "two", true, nil, fn() { return 0; },];
let m = {"a": 1, "b": [2, 3],};
print(xs[0], m["b"][1], (1 + 2) * 3);`)
	if len(prog.Stmts) != 3 {
		t.Fatalf("got %d statements, want 3", len(prog.Stmts))
	}
	arr := prog.Stmts[0].(*ast.LetStmt).Value.(*ast.ArrayLit)
	if len(arr.Elements) != 5 {
		t.Errorf("array elements = %d, want 5", len(arr.Elements))
	}
	m := prog.Stmts[1].(*ast.LetStmt).Value.(*ast.MapLit)
	if len(m.Keys) != 2 || m.Keys[0] != "a" || m.Keys[1] != "b" {
		t.Errorf("map keys = %v", m.Keys)
	}
	call := prog.Stmts[2].(*ast.ExprStmt).Expr.(*ast.CallExpr)
	if len(call.Args) != 3 {
		t.Errorf("call args = %d, want 3", len(call.Args))
	}
	idx, ok := call.Args[1].(*ast.IndexExpr)
	if !ok {
		t.Fatalf("second arg = %T, want IndexExpr", call.Args[1])
	}
	if _, ok := idx.Object.(*ast.IndexExpr); !ok {
		t.Errorf("nested index object = %T, want IndexExpr", idx.Object)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"missing semicolon", "let x = 1\nlet y = 2;", "expected ';' after let statement"},
		{"missing initializer", "let x;", "expected '=' after 'let x'"},
		{"bad assignment target", "1 = 2;", "invalid assignment target"},
		{"missing paren", "if x > 1 { }", "expected '(' after 'if'"},
		{"missing brace", "while (x) print(x);", "expected '{' to start while body"},
		{"unclosed block", "fn f() { let x = 1;", "missing '}' for block"},
		{"unclosed array", "let a = [1, 2;", "expected ']' to close array literal"},
		{"non-string map key", "let m = {1: 2};", "map keys must be string literals"},
		{"duplicate param", "fn f(a, a) { return a; }", "duplicate parameter \"a\""},
		{"bad else", "if (true) { } else print(1);", "expected '{' or 'if' after 'else'"},
		{"missing expr", "let x = ;", "expected expression"},
		{"bad token", "let x = @;", "unexpected character '@'"},
		{"return missing semicolon", "return 1", "expected ';' after return statement"},
		{"unterminated string", "let s = \"abc", "unterminated string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tc.want)
			}
			if !strings.HasPrefix(err.Error(), "parse error at line ") {
				t.Errorf("error = %q, want line/col prefix", err.Error())
			}
		})
	}
}

func TestParseExprTrailingTokens(t *testing.T) {
	if _, err := ParseExpr("1 2"); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("error = %v, want trailing token error", err)
	}
}
