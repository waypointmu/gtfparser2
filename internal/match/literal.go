package match

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Literal is text that every match of a pattern contains.
type Literal struct {
	Text string // lower case in ASCII when Fold is set
	Fold bool   // ASCII letters of the subject match in either case
}

// In reports whether s contains the literal.
func (l Literal) In(s string) bool {
	if !l.Fold {
		return strings.Contains(s, l.Text)
	}
	n := len(l.Text)
	if n == 0 {
		return true
	}
	c := l.Text[0]
	for i := 0; i+n <= len(s); i++ {
		if lower(s[i]) == c && equalLower(s[i:i+n], l.Text) {
			return true
		}
	}
	return false
}

// Required returns a literal that any text this pattern matches must contain,
// for filtering before Match. ok is false when none is known, which is always
// safe.
func (p *Pattern) Required() (Literal, bool) { return p.req, p.hasReq }

// required picks the longest literal outside sets and brace groups.
func (g *glob) required() (Literal, bool) {
	best := ""
	for _, seg := range g.segs {
		for _, n := range seg {
			if n.kind != nLit {
				continue
			}
			// The filter folds ASCII only, so it takes an ASCII run, without
			// 'k' and 's', which also match characters outside ASCII.
			for _, run := range strings.FieldsFunc(n.lit, func(r rune) bool { return r >= utf8.RuneSelf || r == 'k' || r == 's' }) {
				if len(run) > len(best) {
					best = run
				}
			}
		}
	}
	return Literal{best, true}, best != ""
}

// smartCaseless repeats go-pcre's TinyFugue rule (PAT-12): case is ignored
// unless an upper-case letter occurs other than right after a backslash.
func smartCaseless(src string) bool {
	for i := 0; i < len(src); {
		if src[i] == '\\' {
			i += 2
			continue
		}
		r, w := utf8.DecodeRuneInString(src[i:])
		if unicode.IsUpper(r) {
			return false
		}
		i += w
	}
	return true
}

// regexpRequired finds the longest run of plain characters at the top level of
// the pattern. It reads only a small part of the syntax and gives up on
// anything that could change what the rest means.
func regexpRequired(src string) (Literal, bool) {
	none := Literal{}
	if !utf8.ValidString(src) || strings.Contains(src, `\Q`) || strings.Contains(src, `\E`) ||
		strings.Contains(src, `\c`) || strings.Contains(src, "(*") {
		return none, false
	}
	for rest := src; ; {
		i := strings.Index(rest, "(?")
		if i < 0 {
			break
		}
		rest = rest[i+2:]
		// Flags and comments are the forms that change how text is read.
		if rest == "" || !strings.ContainsRune(":=!<>P'|", rune(rest[0])) {
			return none, false
		}
	}
	fold := smartCaseless(src)
	var best, run []byte
	depth := 0
	lastW := 0 // width of the last character of run, if it can be quantified away
	end := func() {
		if len(run) > len(best) {
			best = append(best[:0], run...)
		}
		run, lastW = run[:0], 0
	}
	add := func(r rune) {
		// Ignoring case, k and s also match characters outside ASCII
		// (Kelvin sign, long s), as may any non-ASCII letter's other case.
		if depth > 0 || (fold && (r >= utf8.RuneSelf || r|0x20 == 'k' || r|0x20 == 's')) {
			end()
			return
		}
		if fold {
			r = rune(lower(byte(r))) // ASCII, checked above
		}
		run = utf8.AppendRune(run, r)
		lastW = utf8.RuneLen(r)
	}
	for i := 0; i < len(src); {
		r, w := utf8.DecodeRuneInString(src[i:])
		i += w
		switch r {
		case '\\':
			if i >= len(src) {
				return none, false
			}
			r, w = utf8.DecodeRuneInString(src[i:])
			i += w
			switch {
			case r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)):
				if !strings.ContainsRune("dDsSwWbBAzZGhHvVRntrfea", r) {
					return none, false // takes an argument, or unknown here
				}
				end()
			default:
				add(r)
			}
		case '|':
			if depth == 0 {
				return none, false
			}
		case '(':
			end()
			depth++
		case ')':
			depth--
		case '[':
			end()
			j := classEnd(src, i)
			if j < 0 {
				return none, false
			}
			i = j
		case '.', '^', '$':
			end()
		case '*', '?', '{':
			if r == '{' {
				j := quantEnd(src, i)
				if j < 0 {
					return none, false
				}
				i = j
			}
			run = run[:len(run)-lastW] // the quantified character may be absent
			end()
		case '+':
			end()
		default:
			add(r)
		}
	}
	end()
	return Literal{string(best), fold}, len(best) > 0
}

// classEnd returns the index after the ']' of the class whose body starts at i.
func classEnd(src string, i int) int {
	if i < len(src) && src[i] == '^' {
		i++
	}
	if i < len(src) && src[i] == ']' {
		i++
	}
	for ; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '[':
			if i+1 < len(src) && src[i+1] == ':' {
				if j := strings.Index(src[i+2:], ":]"); j >= 0 {
					i += 2 + j + 1
				}
			}
		case ']':
			return i + 1
		}
	}
	return -1
}

// quantEnd returns the index after the '}' of a {n,m} quantifier whose '{' is
// before i, or -1 if it is not one.
func quantEnd(src string, i int) int {
	for ; i < len(src); i++ {
		switch c := src[i]; {
		case c == '}':
			return i + 1
		case c != ',' && c != ' ' && c != '\t' && (c < '0' || c > '9'):
			return -1
		}
	}
	return -1
}
