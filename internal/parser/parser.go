// Package parser builds a Mica syntax tree with a recursive-descent parser.
package parser

import (
	"fmt"
	"strconv"

	"github.com/auzzybuilds/mica/internal/ast"
	"github.com/auzzybuilds/mica/internal/lexer"
)

// Error is a syntax error with a source position.
type Error struct {
	Line int
	Col  int
	Msg  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("parse error at line %d, col %d: %s", e.Line, e.Col, e.Msg)
}

// Parser consumes a token slice.
type Parser struct {
	tokens []lexer.Token
	pos    int
}

// Parse lexes and parses a complete Mica program.
func Parse(input string) (*ast.Program, error) {
	tokens, err := tokenize(input)
	if err != nil {
		return nil, err
	}
	p := &Parser{tokens: tokens}
	prog := &ast.Program{}
	for !p.check(lexer.EOF) {
		stmt, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		if stmt != nil {
			prog.Stmts = append(prog.Stmts, stmt)
		}
	}
	return prog, nil
}

// ParseExpr parses a single expression, used by tooling and tests.
func ParseExpr(input string) (ast.Expr, error) {
	tokens, err := tokenize(input)
	if err != nil {
		return nil, err
	}
	p := &Parser{tokens: tokens}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if !p.check(lexer.EOF) {
		tok := p.cur()
		return nil, &Error{Line: tok.Line, Col: tok.Col, Msg: fmt.Sprintf("unexpected %s after expression", describe(tok))}
	}
	return expr, nil
}

func tokenize(input string) ([]lexer.Token, error) {
	l := lexer.New(input)
	var tokens []lexer.Token
	for {
		tok := l.NextToken()
		if tok.Type == lexer.Illegal {
			return nil, &Error{Line: tok.Line, Col: tok.Col, Msg: tok.Literal}
		}
		tokens = append(tokens, tok)
		if tok.Type == lexer.EOF {
			return tokens, nil
		}
	}
}

func describe(tok lexer.Token) string {
	switch tok.Type {
	case lexer.EOF:
		return "end of input"
	case lexer.Illegal:
		return tok.Literal
	default:
		return fmt.Sprintf("%q", tok.Literal)
	}
}

func (p *Parser) cur() lexer.Token {
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

func (p *Parser) peek(offset int) lexer.Token {
	i := p.pos + offset
	if i >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[i]
}

func (p *Parser) advance() lexer.Token {
	tok := p.cur()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func (p *Parser) check(typ lexer.Type) bool {
	return p.cur().Type == typ
}

func (p *Parser) match(types ...lexer.Type) bool {
	for _, t := range types {
		if p.check(t) {
			p.advance()
			return true
		}
	}
	return false
}

func (p *Parser) errorAt(tok lexer.Token, format string, args ...any) error {
	return &Error{Line: tok.Line, Col: tok.Col, Msg: fmt.Sprintf(format, args...)}
}

func (p *Parser) expect(typ lexer.Type, context string) (lexer.Token, error) {
	if p.check(typ) {
		return p.advance(), nil
	}
	tok := p.cur()
	return tok, p.errorAt(tok, "expected %s %s, got %s", typeName(typ), context, describe(tok))
}

func typeName(typ lexer.Type) string {
	switch typ {
	case lexer.Ident:
		return "identifier"
	case lexer.Number:
		return "number"
	case lexer.String:
		return "string"
	case lexer.EOF:
		return "end of input"
	case lexer.Semi:
		return "';'"
	default:
		return fmt.Sprintf("'%s'", typ)
	}
}

func (p *Parser) expectSemi(context string) error {
	if p.match(lexer.Semi) {
		return nil
	}
	tok := p.cur()
	return p.errorAt(tok, "expected ';' after %s, got %s", context, describe(tok))
}

func (p *Parser) parseStmt() (ast.Stmt, error) {
	switch p.cur().Type {
	case lexer.Semi:
		p.advance()
		return nil, nil
	case lexer.Let:
		return p.parseLet()
	case lexer.Fn:
		if p.peek(1).Type == lexer.Ident {
			return p.parseFnDecl()
		}
		return p.parseExprStmt()
	case lexer.If:
		return p.parseIf()
	case lexer.While:
		return p.parseWhile()
	case lexer.For:
		return p.parseFor()
	case lexer.Return:
		return p.parseReturn()
	case lexer.Break:
		tok := p.advance()
		if err := p.expectSemi("break"); err != nil {
			return nil, err
		}
		return &ast.BreakStmt{Span: spanOf(tok)}, nil
	case lexer.Continue:
		tok := p.advance()
		if err := p.expectSemi("continue"); err != nil {
			return nil, err
		}
		return &ast.ContinueStmt{Span: spanOf(tok)}, nil
	case lexer.LBrace:
		return p.parseBlock()
	default:
		return p.parseExprStmt()
	}
}

func (p *Parser) parseExprStmt() (ast.Stmt, error) {
	start := p.cur()
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expectSemi("expression"); err != nil {
		return nil, err
	}
	return &ast.ExprStmt{Span: spanOf(start), Expr: expr}, nil
}

func (p *Parser) parseLet() (ast.Stmt, error) {
	letTok := p.advance()
	nameTok, err := p.expect(lexer.Ident, "after 'let'")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.Assign, fmt.Sprintf("after 'let %s'", nameTok.Literal)); err != nil {
		return nil, err
	}
	value, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expectSemi("let statement"); err != nil {
		return nil, err
	}
	return &ast.LetStmt{
		Span:     spanOf(letTok),
		Name:     nameTok.Literal,
		NameLine: nameTok.Line,
		NameCol:  nameTok.Col,
		Value:    value,
	}, nil
}

func (p *Parser) parseFnDecl() (ast.Stmt, error) {
	fnTok := p.advance()
	nameTok, err := p.expect(lexer.Ident, "after 'fn'")
	if err != nil {
		return nil, err
	}
	params, body, err := p.parseFnTail()
	if err != nil {
		return nil, err
	}
	return &ast.FnDecl{
		Span:     spanOf(fnTok),
		Name:     nameTok.Literal,
		NameLine: nameTok.Line,
		NameCol:  nameTok.Col,
		Params:   params,
		Body:     body,
	}, nil
}

// parseFnTail parses "(params) { body }" after the fn keyword or name.
func (p *Parser) parseFnTail() ([]string, *ast.BlockStmt, error) {
	if _, err := p.expect(lexer.LParen, "to start parameter list"); err != nil {
		return nil, nil, err
	}
	var params []string
	seen := map[string]bool{}
	if !p.check(lexer.RParen) {
		for {
			tok, err := p.expect(lexer.Ident, "as parameter name")
			if err != nil {
				return nil, nil, err
			}
			if seen[tok.Literal] {
				return nil, nil, p.errorAt(tok, "duplicate parameter %q", tok.Literal)
			}
			seen[tok.Literal] = true
			params = append(params, tok.Literal)
			if p.match(lexer.Comma) {
				if p.check(lexer.RParen) {
					break // trailing comma
				}
				continue
			}
			break
		}
	}
	if _, err := p.expect(lexer.RParen, "to close parameter list"); err != nil {
		return nil, nil, err
	}
	if !p.check(lexer.LBrace) {
		tok := p.cur()
		return nil, nil, p.errorAt(tok, "expected '{' to start function body, got %s", describe(tok))
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, nil, err
	}
	return params, body, nil
}

func (p *Parser) parseBlock() (*ast.BlockStmt, error) {
	open, err := p.expect(lexer.LBrace, "to start block")
	if err != nil {
		return nil, err
	}
	block := &ast.BlockStmt{Span: spanOf(open)}
	for !p.check(lexer.RBrace) {
		if p.check(lexer.EOF) {
			tok := p.cur()
			return nil, p.errorAt(tok, "unexpected end of input: missing '}' for block opened at line %d", open.Line)
		}
		stmt, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		if stmt != nil {
			block.Stmts = append(block.Stmts, stmt)
		}
	}
	p.advance() // }
	return block, nil
}

func (p *Parser) parseIf() (ast.Stmt, error) {
	ifTok := p.advance()
	cond, thenBlock, err := p.parseConditionAndBlock("if")
	if err != nil {
		return nil, err
	}
	stmt := &ast.IfStmt{Span: spanOf(ifTok), Cond: cond, Then: thenBlock}
	if p.match(lexer.Else) {
		switch p.cur().Type {
		case lexer.If:
			elseIf, err := p.parseIf()
			if err != nil {
				return nil, err
			}
			stmt.Else = elseIf
		case lexer.LBrace:
			elseBlock, err := p.parseBlock()
			if err != nil {
				return nil, err
			}
			stmt.Else = elseBlock
		default:
			tok := p.cur()
			return nil, p.errorAt(tok, "expected '{' or 'if' after 'else', got %s", describe(tok))
		}
	}
	return stmt, nil
}

func (p *Parser) parseWhile() (ast.Stmt, error) {
	whileTok := p.advance()
	cond, body, err := p.parseConditionAndBlock("while")
	if err != nil {
		return nil, err
	}
	return &ast.WhileStmt{Span: spanOf(whileTok), Cond: cond, Body: body}, nil
}

func (p *Parser) parseConditionAndBlock(keyword string) (ast.Expr, *ast.BlockStmt, error) {
	if _, err := p.expect(lexer.LParen, fmt.Sprintf("after '%s'", keyword)); err != nil {
		return nil, nil, err
	}
	cond, err := p.parseExpr()
	if err != nil {
		return nil, nil, err
	}
	if _, err := p.expect(lexer.RParen, fmt.Sprintf("to close '%s' condition", keyword)); err != nil {
		return nil, nil, err
	}
	if !p.check(lexer.LBrace) {
		tok := p.cur()
		return nil, nil, p.errorAt(tok, "expected '{' to start %s body, got %s", keyword, describe(tok))
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, nil, err
	}
	return cond, body, nil
}

func (p *Parser) parseFor() (ast.Stmt, error) {
	forTok := p.advance()
	if _, err := p.expect(lexer.LParen, "after 'for'"); err != nil {
		return nil, err
	}
	// for (let x in iterable) { ... }
	if p.check(lexer.Let) && p.peek(1).Type == lexer.Ident && p.peek(2).Type == lexer.In {
		p.advance() // let
		nameTok := p.advance()
		p.advance() // in
		iterable, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.RParen, "to close 'for' clause"); err != nil {
			return nil, err
		}
		if !p.check(lexer.LBrace) {
			tok := p.cur()
			return nil, p.errorAt(tok, "expected '{' to start for body, got %s", describe(tok))
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &ast.ForInStmt{
			Span:     spanOf(forTok),
			Name:     nameTok.Literal,
			NameLine: nameTok.Line,
			NameCol:  nameTok.Col,
			Iterable: iterable,
			Body:     body,
		}, nil
	}
	// C-style: for (init; cond; post) { ... }
	var initStmt ast.Stmt
	if p.check(lexer.Semi) {
		p.advance()
	} else if p.check(lexer.Let) {
		let, err := p.parseLet()
		if err != nil {
			return nil, err
		}
		initStmt = let
	} else {
		start := p.cur()
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.Semi, "after for-loop initializer"); err != nil {
			return nil, err
		}
		initStmt = &ast.ExprStmt{Span: spanOf(start), Expr: expr}
	}
	var cond ast.Expr
	if !p.check(lexer.Semi) {
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		cond = expr
	}
	if _, err := p.expect(lexer.Semi, "after for-loop condition"); err != nil {
		return nil, err
	}
	var post ast.Expr
	if !p.check(lexer.RParen) {
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		post = expr
	}
	if _, err := p.expect(lexer.RParen, "to close 'for' clause"); err != nil {
		return nil, err
	}
	if !p.check(lexer.LBrace) {
		tok := p.cur()
		return nil, p.errorAt(tok, "expected '{' to start for body, got %s", describe(tok))
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.ForStmt{Span: spanOf(forTok), Init: initStmt, Cond: cond, Post: post, Body: body}, nil
}

func (p *Parser) parseReturn() (ast.Stmt, error) {
	tok := p.advance()
	if p.match(lexer.Semi) {
		return &ast.ReturnStmt{Span: spanOf(tok)}, nil
	}
	value, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expectSemi("return statement"); err != nil {
		return nil, err
	}
	return &ast.ReturnStmt{Span: spanOf(tok), Value: value}, nil
}

// Expressions.

func (p *Parser) parseExpr() (ast.Expr, error) {
	return p.parseAssignment()
}

func (p *Parser) parseAssignment() (ast.Expr, error) {
	left, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.check(lexer.Assign) {
		opTok := p.advance()
		switch left.(type) {
		case *ast.Ident, *ast.IndexExpr:
		default:
			return nil, p.errorAt(opTok, "invalid assignment target")
		}
		value, err := p.parseAssignment()
		if err != nil {
			return nil, err
		}
		return &ast.AssignExpr{Span: spanOf(opTok), Target: left, Value: value}, nil
	}
	return left, nil
}

func (p *Parser) parseBinaryLevel(next func() (ast.Expr, error), ops ...lexer.Type) (ast.Expr, error) {
	left, err := next()
	if err != nil {
		return nil, err
	}
	for {
		matched := false
		for _, op := range ops {
			if p.check(op) {
				opTok := p.advance()
				right, err := next()
				if err != nil {
					return nil, err
				}
				left = &ast.BinaryExpr{
					Span:  spanOf(opTok),
					Op:    string(op),
					Left:  left,
					Right: right,
				}
				matched = true
				break
			}
		}
		if !matched {
			return left, nil
		}
	}
}

func (p *Parser) parseOr() (ast.Expr, error) {
	return p.parseBinaryLevel(p.parseAnd, lexer.Or)
}

func (p *Parser) parseAnd() (ast.Expr, error) {
	return p.parseBinaryLevel(p.parseNot, lexer.And)
}

// parseNot puts "not" below comparisons and above "and", so "not a == b"
// means "not (a == b)" and "not a and b" means "(not a) and b".
func (p *Parser) parseNot() (ast.Expr, error) {
	if p.check(lexer.Not) {
		tok := p.advance()
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Span: spanOf(tok), Op: "not", Right: right}, nil
	}
	return p.parseEquality()
}

func (p *Parser) parseEquality() (ast.Expr, error) {
	return p.parseBinaryLevel(p.parseComparison, lexer.Eq, lexer.NotEq)
}

func (p *Parser) parseComparison() (ast.Expr, error) {
	return p.parseBinaryLevel(p.parseTerm, lexer.Lt, lexer.LtEq, lexer.Gt, lexer.GtEq)
}

func (p *Parser) parseTerm() (ast.Expr, error) {
	return p.parseBinaryLevel(p.parseFactor, lexer.Plus, lexer.Minus)
}

func (p *Parser) parseFactor() (ast.Expr, error) {
	return p.parseBinaryLevel(p.parseUnary, lexer.Star, lexer.Slash, lexer.Percent)
}

func (p *Parser) parseUnary() (ast.Expr, error) {
	if p.check(lexer.Minus) {
		tok := p.advance()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Span: spanOf(tok), Op: "-", Right: right}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (ast.Expr, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.cur().Type {
		case lexer.LParen:
			open := p.advance()
			var args []ast.Expr
			if !p.check(lexer.RParen) {
				for {
					arg, err := p.parseExpr()
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if p.match(lexer.Comma) {
						if p.check(lexer.RParen) {
							break // trailing comma
						}
						continue
					}
					break
				}
			}
			if _, err := p.expect(lexer.RParen, "to close argument list"); err != nil {
				return nil, err
			}
			expr = &ast.CallExpr{Span: spanOf(open), Callee: expr, Args: args}
		case lexer.LBracket:
			open := p.advance()
			index, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.RBracket, "to close index expression"); err != nil {
				return nil, err
			}
			expr = &ast.IndexExpr{Span: spanOf(open), Object: expr, Index: index}
		default:
			return expr, nil
		}
	}
}

func (p *Parser) parsePrimary() (ast.Expr, error) {
	tok := p.cur()
	switch tok.Type {
	case lexer.Number:
		p.advance()
		v, err := strconv.ParseFloat(tok.Literal, 64)
		if err != nil {
			return nil, p.errorAt(tok, "invalid number %q", tok.Literal)
		}
		return &ast.NumberLit{Span: spanOf(tok), Value: v}, nil
	case lexer.String:
		p.advance()
		return &ast.StringLit{Span: spanOf(tok), Value: tok.Literal}, nil
	case lexer.True:
		p.advance()
		return &ast.BoolLit{Span: spanOf(tok), Value: true}, nil
	case lexer.False:
		p.advance()
		return &ast.BoolLit{Span: spanOf(tok), Value: false}, nil
	case lexer.Nil:
		p.advance()
		return &ast.NilLit{Span: spanOf(tok)}, nil
	case lexer.Ident:
		p.advance()
		return &ast.Ident{Span: spanOf(tok), Name: tok.Literal}, nil
	case lexer.LParen:
		p.advance()
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.RParen, "to close grouped expression"); err != nil {
			return nil, err
		}
		return expr, nil
	case lexer.LBracket:
		return p.parseArrayLit()
	case lexer.LBrace:
		return p.parseMapLit()
	case lexer.Fn:
		fnTok := p.advance()
		params, body, err := p.parseFnTail()
		if err != nil {
			return nil, err
		}
		return &ast.FnExpr{Span: spanOf(fnTok), Params: params, Body: body}, nil
	default:
		return nil, p.errorAt(tok, "expected expression, got %s", describe(tok))
	}
}

func (p *Parser) parseArrayLit() (ast.Expr, error) {
	open := p.advance()
	lit := &ast.ArrayLit{Span: spanOf(open)}
	if !p.check(lexer.RBracket) {
		for {
			el, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			lit.Elements = append(lit.Elements, el)
			if p.match(lexer.Comma) {
				if p.check(lexer.RBracket) {
					break // trailing comma
				}
				continue
			}
			break
		}
	}
	if _, err := p.expect(lexer.RBracket, "to close array literal"); err != nil {
		return nil, err
	}
	return lit, nil
}

func (p *Parser) parseMapLit() (ast.Expr, error) {
	open := p.advance()
	lit := &ast.MapLit{Span: spanOf(open)}
	if !p.check(lexer.RBrace) {
		for {
			keyTok := p.cur()
			if keyTok.Type != lexer.String {
				return nil, p.errorAt(keyTok, "map keys must be string literals, got %s", describe(keyTok))
			}
			p.advance()
			if _, err := p.expect(lexer.Colon, fmt.Sprintf("after map key %q", keyTok.Literal)); err != nil {
				return nil, err
			}
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			lit.Keys = append(lit.Keys, keyTok.Literal)
			lit.KeyPos = append(lit.KeyPos, spanOf(keyTok))
			lit.Values = append(lit.Values, val)
			if p.match(lexer.Comma) {
				if p.check(lexer.RBrace) {
					break // trailing comma
				}
				continue
			}
			break
		}
	}
	if _, err := p.expect(lexer.RBrace, "to close map literal"); err != nil {
		return nil, err
	}
	return lit, nil
}

func spanOf(tok lexer.Token) ast.Span {
	return ast.Span{Line: tok.Line, Col: tok.Col}
}
