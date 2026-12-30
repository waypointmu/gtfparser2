package lang

import (
	"slices"
	"strings"
)

// Text that a statement hands on to be run (the argument of /eval, the body of
// /for) is compiled anew, and on its own would have no place in a file. While
// a debugger is attached, such text that is written out in the statement, with
// % and $ doubled, keeps the positions it was written at, so that breakpoints
// and steps work inside it.

// mapped finds text in the statement being run by the frame running c, or by
// the one that called it, and gives its positions.
func (c *Call) mapped(text string) (SourceMap, bool) {
	in := c.In
	if in.dbg == nil || in.dbg.d == nil || text == "" {
		return SourceMap{}, false
	}
	at := slices.Index(in.ex.frames, c.f)
	for i := at; i >= 0 && i >= at-1; i-- {
		if m, ok := in.mappedIn(in.ex.frames[i], text); ok {
			return m, true
		}
	}
	return SourceMap{}, false
}

func (in *Interp) mappedIn(f *frame, text string) (SourceMap, bool) {
	if f.p == nil || f.p.nstmt == 0 {
		return SourceMap{}, false
	}
	src, smap := f.p.text, f.p.smap
	if src == "" && f.kind == fMacro {
		if info := in.dbg.calls[f]; info != nil {
			src, smap = info.m.Body, info.m.smap
		}
	}
	for start := f.p.stmtOff(f.stmt); start < len(src); start++ {
		if src[start] != text[0] {
			continue
		}
		offs, end, ok := undoubled(src[start:], text)
		if !ok || !endsStatement(src[start+end:]) {
			continue
		}
		return picked(smap, start, offs), true
	}
	return SourceMap{}, false
}

// picked is the map of the text whose byte j is byte start+offs[j] of the text
// smap is for.
func picked(smap SourceMap, start int, offs []int) SourceMap {
	m := SourceMap{Source: smap.Source}
	var last Position
	for j, off := range offs {
		p := smap.Position(start + off)
		if j == 0 || p.Line != last.Line || p.Column != last.Column+1 {
			m.Segs = append(m.Segs, Segment{j, p.Line, p.Column})
		}
		last = p
	}
	return m
}

// bodyStatements appends where the statements of a body are, for breakpoints
// set by reading a file: its own, and those of text written out as the
// argument of /eval or the body of /for.
func (in *Interp) bodyStatements(out []Position, body string, smap SourceMap, depth int) []Position {
	p, err := in.compileBody(body, smap, in.mode(false))
	if err != nil {
		return out
	}
	// The next compilation reuses nothing of p, which newCompiler made anew.
	for i := 0; i < p.nstmt; i++ {
		off := p.stmtOff(i)
		out = append(out, smap.Position(off))
		start := handedOn(body[off:])
		if start < 0 || depth > 8 {
			continue
		}
		start += off
		var text []byte
		var offs []int
		for j := 0; start+j < len(body); j++ {
			c := body[start+j]
			next := byte(0)
			if start+j+1 < len(body) {
				next = body[start+j+1]
			}
			if c == '%' && strings.IndexByte(";|)\\", next) >= 0 && next != 0 {
				break // the statement ends
			}
			text, offs = append(text, c), append(offs, j)
			if (c == '%' || c == '$') && next == c {
				j++
			}
		}
		if len(text) > 0 {
			out = in.bodyStatements(out, string(text), picked(smap, start, offs), depth+1)
		}
	}
	return out
}

// handedOn is where, in a statement that starts s, the text it will run
// begins: after "/eval", or after the name and bounds of "/for". -1 if none.
func handedOn(s string) int {
	i, skip := 0, 0
	word := func() string {
		j := i
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		w := s[j:i]
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		return w
	}
	switch word() {
	case "/eval":
	case "/for":
		skip = 3
	default:
		return -1
	}
	for range skip {
		word()
	}
	return i
}

// undoubled matches text against the start of src, where %% and $$ in src
// stand for % and $. It gives where in src each byte of text is, and how much
// of src was used.
func undoubled(src, text string) (offs []int, end int, ok bool) {
	offs = make([]int, len(text))
	i := 0
	for j := 0; j < len(text); j++ {
		if i >= len(src) || src[i] != text[j] {
			return nil, 0, false
		}
		offs[j] = i
		if (text[j] == '%' || text[j] == '$') && i+1 < len(src) && src[i+1] == text[j] {
			i++
		}
		i++
	}
	return offs, i, true
}

func endsStatement(rest string) bool {
	rest = strings.TrimLeft(rest, " \t")
	return rest == "" || len(rest) > 1 && rest[0] == '%' && strings.IndexByte(";|)\\", rest[1]) >= 0
}
