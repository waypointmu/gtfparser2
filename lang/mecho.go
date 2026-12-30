package lang

// The %mecho trace (DBG-80): each statement, before it runs, with %mprefix
// repeated by depth.

import "strings"

var blockEnds = []string{"/endif", "/done"}

// mecho shows the statement f is at.
func (in *Interp) mecho(f *frame) {
	if f.p == nil {
		return
	}
	text := f.p.text
	if off := f.p.stmtOff(f.stmt); off < len(text) {
		text = statementSpan(text[off:])
	}
	in.mechoLine(f, text)
}

// mechoLine shows text as traced in f.
func (in *Interp) mechoLine(f *frame, text string) {
	if f.p == nil || f.kind > fLine || f.hush && in.vMecho.global.n < 2 || f.unseen {
		return
	}
	depth := 0
	for _, g := range in.ex.frames {
		if g.kind.body() && g.p != nil {
			depth++
		}
	}
	name := "USER"
	switch {
	case f.kind == fMacro:
		name = "/" + f.name
	case f.kind == fEval:
		name = "EVAL"
	case depth > 1 && in.location() != "":
		name = "LOAD"
	}
	line := strings.Repeat(in.text("mprefix"), depth) + " " + name + ": " + text
	if in.testing != nil {
		in.testing.add("expand", in.Here(), line)
		return
	}
	in.echoTrace(line)
}

// statementSpan is one statement at the start of s with what ends it, and the
// condition alone of a block that opens with one in parentheses.
func statementSpan(s string) string {
	for _, word := range blockEnds {
		if strings.HasPrefix(s, word) {
			return word
		}
	}
	for _, word := range []string{"/if", "/while", "/elseif"} {
		rest, ok := strings.CutPrefix(s, word)
		if !ok {
			continue
		}
		if rest = strings.TrimLeft(rest, " \t"); !strings.HasPrefix(rest, "(") {
			break
		}
		depth := 0
		for i := 0; i < len(rest); i++ {
			switch c := rest[i]; c {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					end := len(s) - len(rest) + i + 1
					for end < len(s) && s[end] == ' ' {
						end++
					}
					return s[:end]
				}
			case '"', '\'', '`':
				for i++; i < len(rest) && rest[i] != c; i++ {
					if rest[i] == '\\' {
						i++
					}
				}
			}
		}
		break
	}
	for i := 0; i+1 < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		switch s[i+1] {
		case ';', '|':
			end := i + 2
			for end < len(s) && (s[end] == ' ' || s[end] == '\t') {
				end++
			}
			return s[:end]
		case '%':
			for i+1 < len(s) && s[i+1] == '%' {
				i++
			}
		}
	}
	return s
}
