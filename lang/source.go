package lang

import (
	"sort"
	"strings"
)

// Source is a text the author wrote or that was built at run time.
type Source struct {
	ID     int
	Name   string    // file path, or "" for typed and generated text
	File   FileID    // registry entry; unused for generated text
	Parent *Position // generated text: the statement that made it
	unit   *codeUnit // the compiled file, if it is one (compiled.go)
}

// Position is a place in a source. Line and Column are 1-based; Column counts
// bytes (SEAM-SRC-01).
type Position struct {
	Source       *Source
	Line, Column int
}

// SourceMap translates offsets in a (joined) body to file positions.
type SourceMap struct {
	Source *Source
	Segs   []Segment // ordered by Offset; empty means every offset maps to Segs-less origin
}

// Segment says that the text from Offset on starts at Line and Column.
type Segment struct{ Offset, Line, Column int }

// Position returns the file position of a body offset.
func (m SourceMap) Position(off int) Position {
	if len(m.Segs) == 0 {
		return Position{Source: m.Source}
	}
	i := sort.Search(len(m.Segs), func(i int) bool { return m.Segs[i].Offset > off }) - 1
	if i < 0 {
		i = 0
	}
	g := m.Segs[i]
	return Position{m.Source, g.Line, g.Column + off - g.Offset}
}

// Slice returns the map for the text starting at offset off.
func (m SourceMap) Slice(off int) SourceMap {
	if len(m.Segs) == 0 {
		return m
	}
	p := m.Position(off)
	r := SourceMap{Source: m.Source, Segs: []Segment{{0, p.Line, p.Column}}}
	for _, g := range m.Segs {
		if g.Offset > off {
			r.Segs = append(r.Segs, Segment{g.Offset - off, g.Line, g.Column})
		}
	}
	return r
}

// fileLine is one logical line of a script file, after joining.
type fileLine struct {
	text       string
	smap       SourceMap
	start, end int // first and last physical line
}

// lineReader splits a script file into logical lines (LEX-1 to LEX-11).
type lineReader struct {
	notes []string // see appState.notes
	// silent is +1 after a ";;; /load -s" line, -1 after ";;; /load -s end".
	silent int8
	lines  []string
	next   int
	src    *Source
	warn   func(line int, msg string)
	// prevCommand is the line number of the command line directly before.
	prevCommand int
	// unit gives the lines of a compiled file, ready joined.
	unit *codeUnit
	// Lines of one piece, as most are, share these, a chunk at a time.
	texts strings.Builder
	segs  []Segment
}

// keep copies the text of a line into the shared chunk. A macro that keeps its
// body keeps no more than the chunk, not the whole file.
func (r *lineReader) keep(text string) string {
	if len(text) > 1024 {
		return strings.Clone(text)
	}
	if r.texts.Cap()-r.texts.Len() < len(text) {
		r.texts = strings.Builder{}
		r.texts.Grow(4096)
	}
	at := r.texts.Len()
	r.texts.WriteString(text)
	return r.texts.String()[at:]
}

// seg is a list of one segment, from the shared chunk.
func (r *lineReader) seg(g Segment) []Segment {
	if len(r.segs) == cap(r.segs) {
		r.segs = make([]Segment, 0, 32)
	}
	n := len(r.segs)
	r.segs = append(r.segs, g)
	return r.segs[n : n+1 : n+1]
}

func newLineReader(src *Source, content string, warn func(int, string)) *lineReader {
	lines := strings.Split(content, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return &lineReader{lines: lines, src: src, warn: warn}
}

// read returns the next logical line, or ok=false at the end. incomplete
// reports that the file ended in a continuation.
func (r *lineReader) read() (l fileLine, incomplete, ok bool) {
	if r.unit != nil {
		return r.readCompiled()
	}
	var b strings.Builder
	smap := SourceMap{Source: r.src}
	start, continuing := 0, false
	for r.next < len(r.lines) {
		raw := strings.TrimSuffix(r.lines[r.next], "\r")
		r.next++
		num := r.next
		if raw != "" && (raw[0] == ';' || raw[0] == '#') {
			if strings.HasPrefix(raw, ";;; -i") || strings.HasPrefix(raw, ";;; -x{") {
				r.notes = append(r.notes, raw)
			}
			switch raw {
			case ";;; /load -s":
				r.silent = 1
			case ";;; /load -s end":
				r.silent = -1
			}
			r.prevCommand = 0
			continue // LEX-2, LEX-7
		}
		text := strings.TrimLeft(raw, " \t")
		indent := len(raw) - len(text)
		if text == "" {
			if continuing {
				break // LEX-8
			}
			r.prevCommand = 0
			continue
		}
		if !continuing {
			start = num
			if indent > 0 && r.prevCommand == num-1 && r.prevCommand > 0 && (text[0] == '/' || text[0] == ';') {
				r.warn(r.prevCommand, "Warning: possibly missing trailing \\")
			}
		}
		if t := strings.TrimRight(text, " \t"); len(t) < len(text) && strings.HasSuffix(t, "\\") {
			r.warn(num, "Warning: whitespace following final '\\'") // LEX-10
		}
		cont := false
		if strings.HasSuffix(text, "\\") && !strings.HasSuffix(text, "%\\") {
			cont, text = true, text[:len(text)-1]
		}
		if !continuing && !cont && text != "" {
			r.prevCommand = num
			smap.Segs = r.seg(Segment{0, num, indent + 1})
			return fileLine{r.keep(text), smap, start, num}, false, true
		}
		if text != "" {
			smap.Segs = append(smap.Segs, Segment{b.Len(), num, indent + 1})
			b.WriteString(text)
		}
		continuing = cont
		if !cont {
			r.prevCommand = num
			return fileLine{b.String(), smap, start, num}, false, true
		}
	}
	r.prevCommand = 0
	if start == 0 {
		return fileLine{}, false, false
	}
	return fileLine{b.String(), smap, start, r.next}, continuing && r.next >= len(r.lines), true
}

// readCompiled is read for a compiled file.
func (r *lineReader) readCompiled() (l fileLine, incomplete, ok bool) {
	u := r.unit
	warn := func(list []preWarn) {
		for _, w := range list {
			r.warn(u.lineAt(w.at), w.msg)
		}
	}
	if r.next >= len(u.file.lines) {
		if r.next == len(u.file.lines) {
			r.next++
			warn(u.file.tail)
		}
		return fileLine{}, false, false
	}
	p := &u.file.lines[r.next]
	r.next++
	warn(p.warns)
	r.notes = append(r.notes, p.notes...)
	r.silent = p.silent
	segs := make([]Segment, len(p.segs))
	for i, g := range p.segs {
		segs[i] = Segment{Offset: g.Offset, Line: u.lineAt(g.Line)}
	}
	return fileLine{p.text, SourceMap{Source: r.src, Segs: segs}, u.lineAt(p.start), u.lineAt(p.end)}, p.incomplete, true
}
