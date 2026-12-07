package xpath

import (
	"strings"
	"unicode/utf8"

	"github.com/polestorm/goxmlgo/xmlchars"
)

type tokKind uint8

const (
	tEOF tokKind = iota
	tLParen
	tRParen
	tLBracket
	tRBracket
	tDot
	tDotDot
	tAt
	tComma
	tColonColon
	tNameTest // *, NCName:*, QName
	tNodeType // comment, text, processing-instruction, node (followed by '(')
	tOperator // and or mod div / // | + - = != < <= > >= *
	tFuncName
	tAxisName
	tLiteral
	tNumber
	tVarRef
)

type token struct {
	kind tokKind
	text string // operator, name, literal text (without quotes), number text, variable QName
	pos  int    // offset in the expression, in bytes
}

var nodeTypes = map[string]bool{"comment": true, "text": true, "processing-instruction": true, "node": true}

var axisNames = map[string]bool{
	"ancestor": true, "ancestor-or-self": true, "attribute": true, "child": true, "descendant": true,
	"descendant-or-self": true, "following": true, "following-sibling": true, "namespace": true, "parent": true,
	"preceding": true, "preceding-sibling": true, "self": true,
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

// ncName czyta NCName od pozycji i; zwraca koniec (i, gdy nazwy nie ma).
func ncName(s string, i int) int {
	j := i
	for j < len(s) {
		r, size := utf8.DecodeRuneInString(s[j:])
		if r == ':' {
			break
		}
		if j == i {
			if !xmlchars.IsNameStart5(r) {
				break
			}
		} else if !xmlchars.IsNameChar5(r) {
			break
		}
		j += size
	}
	return j
}

// lex dzieli wyrażenie na tokeny według XPath 1.0, 3.7 (z regułami rozróżniania).
func lex(s string) ([]token, error) {
	var out []token
	// operatorAllowed: czy poprzedni token pozwala czytać * jako mnożenie, a NCName jako nazwę operatora
	operatorAllowed := func() bool {
		if len(out) == 0 {
			return false
		}
		switch p := out[len(out)-1]; p.kind {
		case tAt, tColonColon, tLParen, tLBracket, tComma, tOperator:
			return false
		}
		return true
	}
	i := 0
	for {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			out = append(out, token{kind: tEOF, pos: i})
			return out, nil
		}
		start := i
		c := s[i]
		add := func(k tokKind, text string, n int) {
			out = append(out, token{kind: k, text: text, pos: start})
			i += n
		}
		switch {
		case c == '(':
			add(tLParen, "(", 1)
		case c == ')':
			add(tRParen, ")", 1)
		case c == '[':
			add(tLBracket, "[", 1)
		case c == ']':
			add(tRBracket, "]", 1)
		case c == '@':
			add(tAt, "@", 1)
		case c == ',':
			add(tComma, ",", 1)
		case strings.HasPrefix(s[i:], "::"):
			add(tColonColon, "::", 2)
		case strings.HasPrefix(s[i:], ".."):
			add(tDotDot, "..", 2)
		case c == '.' && !(i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9'):
			add(tDot, ".", 1)
		case c == '"' || c == '\'':
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				return nil, syntaxErr(s, i, "unterminated string literal")
			}
			add(tLiteral, s[i+1:i+1+j], j+2)
		case c >= '0' && c <= '9' || c == '.':
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j < len(s) && s[j] == '.' {
				j++
				for j < len(s) && s[j] >= '0' && s[j] <= '9' {
					j++
				}
			}
			add(tNumber, s[i:j], j-i)
		case c == '$':
			j := ncName(s, i+1)
			if j == i+1 {
				return nil, syntaxErr(s, i, "variable name expected after $")
			}
			if j+1 < len(s) && s[j] == ':' {
				if k := ncName(s, j+1); k > j+1 {
					j = k
				}
			}
			add(tVarRef, s[i+1:j], j-i)
		case strings.HasPrefix(s[i:], "//"):
			add(tOperator, "//", 2)
		case strings.HasPrefix(s[i:], "!="), strings.HasPrefix(s[i:], "<="), strings.HasPrefix(s[i:], ">="):
			add(tOperator, s[i:i+2], 2)
		case strings.IndexByte("/|+-=<>", c) >= 0:
			add(tOperator, string(c), 1)
		case c == '*':
			if operatorAllowed() {
				add(tOperator, "*", 1)
			} else {
				add(tNameTest, "*", 1)
			}
		default:
			j := ncName(s, i)
			if j == i {
				r, _ := utf8.DecodeRuneInString(s[i:])
				return nil, syntaxErr(s, i, "unexpected character "+strconvQuote(r))
			}
			name := s[i:j]
			if operatorAllowed() {
				switch name {
				case "and", "or", "mod", "div":
					add(tOperator, name, j-i)
					continue
				}
			}
			// NCName:* albo QName
			if j+1 < len(s) && s[j] == ':' && s[j+1] != ':' {
				if s[j+1] == '*' {
					add(tNameTest, s[i:j+2], j+2-i)
					continue
				}
				if k := ncName(s, j+1); k > j+1 {
					j = k
					name = s[i:j]
				}
			}
			k := j
			for k < len(s) && isSpace(s[k]) {
				k++
			}
			switch {
			case strings.HasPrefix(s[k:], "::") && !strings.Contains(name, ":"):
				add(tAxisName, name, j-i)
			case k < len(s) && s[k] == '(' && nodeTypes[name]:
				add(tNodeType, name, j-i)
			case k < len(s) && s[k] == '(':
				add(tFuncName, name, j-i)
			default:
				add(tNameTest, name, j-i)
			}
		}
	}
}

func strconvQuote(r rune) string { return "'" + string(r) + "'" }
