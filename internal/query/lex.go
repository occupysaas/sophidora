package query

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type token struct {
	pos  Position
	text string
	kind tokenKind
}

type tokenKind int

const (
	end tokenKind = iota
	word
	quoted
	symbol
)

func (t token) is(s string) bool {
	return t.kind != quoted && strings.EqualFold(t.text, s)
}

func (p *Position) advance(r rune) {
	if r == '\n' {
		p.Line++
		p.Column = 1
	} else {
		p.Column++
	}
}

const maxLength = 10000

func lex(input string) ([]token, error) {
	pos := Position{1, 1}
	var chars []rune
	for len(input) > 0 {
		if len(chars) == maxLength {
			return nil, pos.errorf("a query can have at most %d characters", maxLength)
		}
		r, size := utf8.DecodeRuneInString(input)
		if r == utf8.RuneError && size == 1 {
			return nil, pos.errorf("expected UTF-8 text")
		}
		chars = append(chars, r)
		pos.advance(r)
		input = input[size:]
	}

	pos = Position{1, 1}
	var tokens []token
	take := func() rune {
		r := chars[0]
		chars = chars[1:]
		pos.advance(r)
		return r
	}
	const punctuation = "()!,=~<>&|\"'\\"
	for len(chars) > 0 {
		rest, start := chars, pos
		r := take()
		switch {
		case unicode.IsSpace(r):
			continue
		case r == '"' || r == '\'':
			var b strings.Builder
			for len(chars) > 0 && chars[0] != r {
				c := take()
				if c == '\\' {
					if len(chars) == 0 {
						return nil, pos.errorf("expected a character after the backslash")
					}
					c = take()
				}
				b.WriteRune(c)
			}
			if len(chars) == 0 {
				return nil, start.errorf("expected a closing %c", r)
			}
			take()
			tokens = append(tokens, token{start, b.String(), quoted})
		case strings.ContainsRune(punctuation, r):
			s := string(r)
			if len(chars) > 0 {
				switch s + string(chars[0]) {
				case "!=", "!~", ">=", "<=", "&&", "||":
					s += string(take())
				}
			}
			tokens = append(tokens, token{start, s, symbol})
		default:
			for len(chars) > 0 && !unicode.IsSpace(chars[0]) && !strings.ContainsRune(punctuation, chars[0]) {
				take()
			}
			tokens = append(tokens, token{start, string(rest[:len(rest)-len(chars)]), word})
		}
	}
	return append(tokens, token{pos: pos}), nil
}
