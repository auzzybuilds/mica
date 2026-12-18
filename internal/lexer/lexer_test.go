package lexer

import "testing"

func lexAll(input string) []Token {
	l := New(input)
	var tokens []Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == EOF || tok.Type == Illegal {
			return tokens
		}
	}
}

func TestLexerBasicTokens(t *testing.T) {
	input := `let answer = 40 + 2 * 3 - 1 / 2 % 5;`
	want := []struct {
		typ Type
		lit string
	}{
		{Let, "let"}, {Ident, "answer"}, {Assign, "="}, {Number, "40"},
		{Plus, "+"}, {Number, "2"}, {Star, "*"}, {Number, "3"},
		{Minus, "-"}, {Number, "1"}, {Slash, "/"}, {Number, "2"},
		{Percent, "%"}, {Number, "5"}, {Semi, ";"}, {EOF, ""},
	}
	got := lexAll(input)
	if len(got) != len(want) {
		t.Fatalf("got %d tokens, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Type != w.typ || got[i].Literal != w.lit {
			t.Errorf("token %d = %q/%q, want %q/%q", i, got[i].Type, got[i].Literal, w.typ, w.lit)
		}
	}
}

func TestLexerKeywordsAndIdentifiers(t *testing.T) {
	input := `let fn if else while for in return break continue true false nil and or not letdown fn_1`
	want := []Type{
		Let, Fn, If, Else, While, For, In, Return, Break, Continue,
		True, False, Nil, And, Or, Not, Ident, Ident, EOF,
	}
	got := lexAll(input)
	if len(got) != len(want) {
		t.Fatalf("got %d tokens, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Type != w {
			t.Errorf("token %d = %q, want %q", i, got[i].Type, w)
		}
	}
}

func TestLexerOperatorsAndPunctuation(t *testing.T) {
	input := `== != <= >= = < > ! && || ( ) { } [ ] , : ;`
	want := []Type{
		Eq, NotEq, LtEq, GtEq, Assign, Lt, Gt, Not, And, Or,
		LParen, RParen, LBrace, RBrace, LBracket, RBracket, Comma, Colon, Semi, EOF,
	}
	got := lexAll(input)
	if len(got) != len(want) {
		t.Fatalf("got %d tokens, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Type != w {
			t.Errorf("token %d = %q (%q), want %q", i, got[i].Type, got[i].Literal, w)
		}
	}
}

func TestLexerStringsAndEscapes(t *testing.T) {
	input := `"hello" "line\nbreak" "tab\there" "quote\"inside" "back\\slash" ""`
	got := lexAll(input)
	want := []string{"hello", "line\nbreak", "tab\there", "quote\"inside", "back\\slash", ""}
	if len(got) != len(want)+1 {
		t.Fatalf("got %d tokens, want %d: %v", len(got), len(want)+1, got)
	}
	for i, w := range want {
		if got[i].Type != String || got[i].Literal != w {
			t.Errorf("token %d = %q/%q, want STRING/%q", i, got[i].Type, got[i].Literal, w)
		}
	}
}

func TestLexerNumbers(t *testing.T) {
	input := `0 7 42 3.14 0.5 10.0`
	got := lexAll(input)
	want := []string{"0", "7", "42", "3.14", "0.5", "10.0"}
	if len(got) != len(want)+1 {
		t.Fatalf("got %d tokens, want %d", len(got), len(want)+1)
	}
	for i, w := range want {
		if got[i].Type != Number || got[i].Literal != w {
			t.Errorf("token %d = %q/%q, want NUMBER/%q", i, got[i].Type, got[i].Literal, w)
		}
	}
}

func TestLexerComments(t *testing.T) {
	input := "let x = 1; // trailing comment\n// full line\nlet y = 2;"
	got := lexAll(input)
	// let x = 1 ; let y = 2 ; EOF
	if len(got) != 11 {
		t.Fatalf("got %d tokens: %v", len(got), got)
	}
	if got[0].Type != Let || got[5].Type != Let || got[5].Line != 3 || got[5].Col != 1 {
		t.Errorf("unexpected tokens after comments: %v", got)
	}
}

func TestLexerPositions(t *testing.T) {
	input := "let x = 1;\n  let y = 2;\n"
	got := lexAll(input)
	// token 5 is the second "let"
	if got[5].Type != Let || got[5].Line != 2 || got[5].Col != 3 {
		t.Errorf("second let = %v, want line 2 col 3", got[5])
	}
	if got[6].Type != Ident || got[6].Line != 2 || got[6].Col != 7 {
		t.Errorf("y = %v, want line 2 col 7", got[6])
	}
}

func TestLexerErrors(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
		line  int
		col   int
	}{
		{"unexpected char", "let x = @;", "unexpected character '@'", 1, 9},
		{"unterminated string", `let s = "abc`, "unterminated string", 1, 9},
		{"string with newline", "let s = \"abc\ndef\";", "unterminated string", 1, 9},
		{"bad escape", `"\q"`, `unknown escape sequence \q`, 1, 1},
		{"single ampersand", "a & b", "unexpected character '&' (use 'and' or '&&')", 1, 3},
		{"single pipe", "a | b", "unexpected character '|' (use 'or' or '||')", 1, 3},
		{"dollar", "$", "unexpected character '$'", 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lexAll(tc.input)
			last := got[len(got)-1]
			if last.Type != Illegal {
				t.Fatalf("last token = %v, want Illegal", last)
			}
			if last.Literal != tc.want {
				t.Errorf("literal = %q, want %q", last.Literal, tc.want)
			}
			if last.Line != tc.line || last.Col != tc.col {
				t.Errorf("position = %d:%d, want %d:%d", last.Line, last.Col, tc.line, tc.col)
			}
		})
	}
}

func TestEOFIsStable(t *testing.T) {
	l := New("let")
	l.NextToken()
	a := l.NextToken()
	b := l.NextToken()
	if a.Type != EOF || b.Type != EOF {
		t.Errorf("EOF tokens = %v, %v", a, b)
	}
}
