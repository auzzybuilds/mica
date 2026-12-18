// Package lexer turns Mica source text into a stream of tokens with line and
// column positions.
package lexer

import "fmt"

// Type identifies the kind of a token.
type Type string

// Token types. Keywords use their literal spelling as the type name.
const (
	EOF     Type = "EOF"
	Illegal Type = "ILLEGAL"
	Ident   Type = "IDENT"
	Number  Type = "NUMBER"
	String  Type = "STRING"

	// Keywords.
	Let      Type = "let"
	Fn       Type = "fn"
	If       Type = "if"
	Else     Type = "else"
	While    Type = "while"
	For      Type = "for"
	In       Type = "in"
	Return   Type = "return"
	Break    Type = "break"
	Continue Type = "continue"
	True     Type = "true"
	False    Type = "false"
	Nil      Type = "nil"
	And      Type = "and"
	Or       Type = "or"
	Not      Type = "not"

	// Operators and punctuation.
	Assign   Type = "="
	Plus     Type = "+"
	Minus    Type = "-"
	Star     Type = "*"
	Slash    Type = "/"
	Percent  Type = "%"
	Eq       Type = "=="
	NotEq    Type = "!="
	Lt       Type = "<"
	LtEq     Type = "<="
	Gt       Type = ">"
	GtEq     Type = ">="
	LParen   Type = "("
	RParen   Type = ")"
	LBrace   Type = "{"
	RBrace   Type = "}"
	LBracket Type = "["
	RBracket Type = "]"
	Comma    Type = ","
	Colon    Type = ":"
	Semi     Type = ";"
)

// Token is one lexical unit with its 1-based source position.
type Token struct {
	Type    Type
	Literal string
	Line    int
	Col     int
}

func (t Token) String() string {
	return fmt.Sprintf("%s(%q) at %d:%d", t.Type, t.Literal, t.Line, t.Col)
}

var keywords = map[string]Type{
	"let":      Let,
	"fn":       Fn,
	"if":       If,
	"else":     Else,
	"while":    While,
	"for":      For,
	"in":       In,
	"return":   Return,
	"break":    Break,
	"continue": Continue,
	"true":     True,
	"false":    False,
	"nil":      Nil,
	"and":      And,
	"or":       Or,
	"not":      Not,
}

// Lexer scans source text one token at a time.
type Lexer struct {
	input string
	pos   int
	line  int
	col   int
}

// New returns a lexer positioned at the start of input.
func New(input string) *Lexer {
	return &Lexer{input: input, line: 1, col: 1}
}

func (l *Lexer) peek() byte {
	if l.pos >= len(l.input) {
		return 0
	}
	return l.input[l.pos]
}

func (l *Lexer) peekNext() byte {
	if l.pos+1 >= len(l.input) {
		return 0
	}
	return l.input[l.pos+1]
}

func (l *Lexer) advance() byte {
	if l.pos >= len(l.input) {
		return 0
	}
	ch := l.input[l.pos]
	l.pos++
	if ch == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return ch
}

func (l *Lexer) skipWhitespaceAndComments() {
	for {
		for {
			ch := l.peek()
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				l.advance()
				continue
			}
			break
		}
		if l.peek() == '/' && l.peekNext() == '/' {
			for l.peek() != 0 && l.peek() != '\n' {
				l.advance()
			}
			continue
		}
		return
	}
}

func isLetter(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isIdentPart(ch byte) bool {
	return isLetter(ch) || isDigit(ch)
}

// NextToken scans and returns the next token. At end of input it returns EOF
// tokens forever. A malformed token is returned as an Illegal token whose
// Literal is a human-readable message.
func (l *Lexer) NextToken() Token {
	l.skipWhitespaceAndComments()
	line, col := l.line, l.col
	ch := l.peek()
	if ch == 0 {
		return Token{Type: EOF, Literal: "", Line: line, Col: col}
	}
	illegal := func(format string, args ...any) Token {
		l.advance()
		return Token{Type: Illegal, Literal: fmt.Sprintf(format, args...), Line: line, Col: col}
	}

	switch ch {
	case '=':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: Eq, Literal: "==", Line: line, Col: col}
		}
		return Token{Type: Assign, Literal: "=", Line: line, Col: col}
	case '!':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: NotEq, Literal: "!=", Line: line, Col: col}
		}
		return Token{Type: Not, Literal: "!", Line: line, Col: col}
	case '<':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: LtEq, Literal: "<=", Line: line, Col: col}
		}
		return Token{Type: Lt, Literal: "<", Line: line, Col: col}
	case '>':
		l.advance()
		if l.peek() == '=' {
			l.advance()
			return Token{Type: GtEq, Literal: ">=", Line: line, Col: col}
		}
		return Token{Type: Gt, Literal: ">", Line: line, Col: col}
	case '&':
		l.advance()
		if l.peek() == '&' {
			l.advance()
			return Token{Type: And, Literal: "&&", Line: line, Col: col}
		}
		l.advance()
		return Token{Type: Illegal, Literal: "unexpected character '&' (use 'and' or '&&')", Line: line, Col: col}
	case '|':
		l.advance()
		if l.peek() == '|' {
			l.advance()
			return Token{Type: Or, Literal: "||", Line: line, Col: col}
		}
		l.advance()
		return Token{Type: Illegal, Literal: "unexpected character '|' (use 'or' or '||')", Line: line, Col: col}
	case '+':
		l.advance()
		return Token{Type: Plus, Literal: "+", Line: line, Col: col}
	case '-':
		l.advance()
		return Token{Type: Minus, Literal: "-", Line: line, Col: col}
	case '*':
		l.advance()
		return Token{Type: Star, Literal: "*", Line: line, Col: col}
	case '/':
		l.advance()
		return Token{Type: Slash, Literal: "/", Line: line, Col: col}
	case '%':
		l.advance()
		return Token{Type: Percent, Literal: "%", Line: line, Col: col}
	case '(':
		l.advance()
		return Token{Type: LParen, Literal: "(", Line: line, Col: col}
	case ')':
		l.advance()
		return Token{Type: RParen, Literal: ")", Line: line, Col: col}
	case '{':
		l.advance()
		return Token{Type: LBrace, Literal: "{", Line: line, Col: col}
	case '}':
		l.advance()
		return Token{Type: RBrace, Literal: "}", Line: line, Col: col}
	case '[':
		l.advance()
		return Token{Type: LBracket, Literal: "[", Line: line, Col: col}
	case ']':
		l.advance()
		return Token{Type: RBracket, Literal: "]", Line: line, Col: col}
	case ',':
		l.advance()
		return Token{Type: Comma, Literal: ",", Line: line, Col: col}
	case ':':
		l.advance()
		return Token{Type: Colon, Literal: ":", Line: line, Col: col}
	case ';':
		l.advance()
		return Token{Type: Semi, Literal: ";", Line: line, Col: col}
	case '"':
		return l.readString(line, col)
	}

	if isDigit(ch) {
		return l.readNumber(line, col)
	}
	if isLetter(ch) {
		return l.readIdent(line, col)
	}
	// Report the full rune for non-ASCII or control characters.
	r := rune(ch)
	if ch >= 0x80 {
		// Advance through UTF-8 continuation bytes so the error shows one character.
		for l.peek()&0xC0 == 0x80 {
			l.advance()
		}
	}
	return illegal("unexpected character %q", r)
}

func (l *Lexer) readIdent(line, col int) Token {
	start := l.pos
	for isIdentPart(l.peek()) {
		l.advance()
	}
	lit := l.input[start:l.pos]
	if typ, ok := keywords[lit]; ok {
		return Token{Type: typ, Literal: lit, Line: line, Col: col}
	}
	return Token{Type: Ident, Literal: lit, Line: line, Col: col}
}

func (l *Lexer) readNumber(line, col int) Token {
	start := l.pos
	for isDigit(l.peek()) {
		l.advance()
	}
	if l.peek() == '.' && isDigit(l.peekNext()) {
		l.advance()
		for isDigit(l.peek()) {
			l.advance()
		}
	}
	return Token{Type: Number, Literal: l.input[start:l.pos], Line: line, Col: col}
}

func (l *Lexer) readString(line, col int) Token {
	l.advance() // opening quote
	var buf []byte
	for {
		ch := l.peek()
		if ch == 0 {
			return Token{Type: Illegal, Literal: "unterminated string", Line: line, Col: col}
		}
		if ch == '\n' {
			return Token{Type: Illegal, Literal: "unterminated string", Line: line, Col: col}
		}
		if ch == '"' {
			l.advance()
			return Token{Type: String, Literal: string(buf), Line: line, Col: col}
		}
		if ch == '\\' {
			l.advance()
			esc := l.peek()
			if esc == 0 {
				return Token{Type: Illegal, Literal: "unterminated string", Line: line, Col: col}
			}
			l.advance()
			switch esc {
			case 'n':
				buf = append(buf, '\n')
			case 't':
				buf = append(buf, '\t')
			case 'r':
				buf = append(buf, '\r')
			case '\\':
				buf = append(buf, '\\')
			case '"':
				buf = append(buf, '"')
			default:
				return Token{Type: Illegal, Literal: fmt.Sprintf("unknown escape sequence \\%c", esc), Line: line, Col: col}
			}
			continue
		}
		buf = append(buf, l.advance())
	}
}
