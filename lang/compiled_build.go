package lang

// Building compiled bundles.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/bundle"
)

// CompileOptions says how to build a compiled bundle.
type CompileOptions struct {
	// Strip leaves macro body text out where the code can stand for it.
	// /list and /savedef then show a placeholder, and a script that reads a
	// body as text (${name}) gets that. Such a bundle runs only if the host
	// vouches for it (MountVouchedBundle).
	Strip bool
}

// CompileStats counts what was built.
type CompileStats struct {
	Lines    int
	Bodies   int // stored as code
	AsText   int // left to be compiled on the device
	Stripped int
}

// stripPrefix starts the body shown for one whose text was left out. As a
// command it does not exist.
const stripPrefix = "/_text_not_kept "

// placeholder stands for a body whose text is left out.
func placeholder(body string) string {
	sum := sha256.Sum256([]byte(body))
	return stripPrefix + fmt.Sprintf("%x", sum[:8])
}

// Compile builds a .gtfx of compiled code from the files of a library, and
// the symbol file that belongs to it. Files not named *.tf are stored as they
// are.
func Compile(m bundle.Manifest, files map[string][]byte, o CompileOptions) (gtfx, symbols []byte, stats CompileStats, err error) {
	in := New(nil)
	code := map[string][]byte{}
	syms := &symbolFile{files: map[string]*fileSymbols{}}
	for _, p := range sortedKeys(files) {
		if path.Ext(p) != ".tf" {
			continue
		}
		f, fs := in.compileFile(string(files[p]), o, &stats)
		data := encodeFile(f)
		// What is built is what an engine will accept.
		back, err := decodeFile(data)
		if err == nil {
			_, err = back.decodeBodies()
		}
		if err == nil && back.npos != len(fs.positions) {
			err = errors.New("positions differ")
		}
		if err != nil {
			return nil, nil, stats, fmt.Errorf("%s: %w", p, err)
		}
		fs.sum = sha256.Sum256(files[p])
		code[p], syms.files[p] = data, fs
	}
	gtfx, err = bundle.BuildCompiled(m, InstructionSet, files, code)
	if err != nil {
		return nil, nil, stats, err
	}
	syms.bundle = sha256.Sum256(gtfx)
	symbols, err = encodeSymbols(syms)
	return gtfx, symbols, stats, err
}

func sortedKeys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// readLines is the lines of a source as a compiled file holds them, and the
// places its position numbers stand for.
func readLines(content string) (*preFile, []srcPos) {
	f := &preFile{}
	var positions []srcPos
	src := &Source{}
	var warns []preWarn
	var warnLines []int
	r := newLineReader(src, content, func(line int, msg string) {
		warns = append(warns, preWarn{msg: msg})
		warnLines = append(warnLines, line)
	})
	position := func(line, col int) int {
		positions = append(positions, srcPos{line, col})
		return len(positions) - 1
	}
	takeWarns := func() []preWarn {
		out := warns
		for i := range out {
			out[i].at = position(warnLines[i], 0)
		}
		warns, warnLines = nil, nil
		return out
	}
	for {
		l, incomplete, ok := r.read()
		if !ok {
			break
		}
		pl := preLine{text: l.text, incomplete: incomplete, warns: takeWarns(), notes: r.notes, silent: r.silent}
		r.notes, r.silent = nil, 0
		pl.start, pl.end = position(l.start, 0), position(l.end, 0)
		for _, g := range l.smap.Segs {
			pl.segs = append(pl.segs, Segment{Offset: g.Offset, Line: position(g.Line, g.Column)})
		}
		f.lines = append(f.lines, pl)
	}
	f.tail = takeWarns()
	f.npos = len(positions)
	return f, positions
}

func (in *Interp) compileFile(content string, o CompileOptions, stats *CompileStats) (*preFile, *fileSymbols) {
	f, positions := readLines(content)
	fs := &fileSymbols{positions: positions}
	names := map[string]bool{}
	for n := range f.lines {
		in.compileDefs(n, f, o, names, stats)
	}
	stats.Lines += len(f.lines)
	for _, p := range in.statementsIn(&Source{}, content) {
		fs.statements = append(fs.statements, srcPos{p.Line, p.Column})
	}
	fs.names = make([]string, 0, len(names))
	for n := range names {
		fs.names = append(fs.names, n)
	}
	slices.Sort(fs.names)
	return f, fs
}

// compileDefs stores the code of the bodies that the /def commands of a line
// write out, and with Strip takes their text from the line.
func (in *Interp) compileDefs(n int, f *preFile, o CompileOptions, names map[string]bool, stats *CompileStats) {
	pl := &f.lines[n]
	// Only what is built is kept, so no places are needed.
	p, err := in.compileBody(pl.text, SourceMap{}, mode{literal: true, backslash: precompiledBackslash})
	if err != nil {
		return
	}
	var args []string
	for pc := 0; pc+1 < len(p.code); pc++ {
		if p.code[pc].op() != opStr || p.code[pc+1].op() != opCmd {
			continue
		}
		if strings.EqualFold(p.cmds[p.code[pc+1].a()].name, "def") {
			args = append(args, p.strs[p.code[pc].a()])
		}
	}
	var done []string
	for _, a := range args {
		m, bad := parseDef(a)
		if bad != "" || m == nil || m.Body == "" || slices.Contains(done, m.Body) {
			continue
		}
		done = append(done, m.Body)
		body := m.Body
		off := strings.LastIndex(pl.text, body)
		if off < 0 {
			continue
		}
		c, err := in.compileBody(body, SourceMap{}, mode{backslash: precompiledBackslash})
		if err != nil || len(c.warns) > 0 || !c.storable() {
			stats.AsText++
			continue
		}
		// Kept as code only if it reads back and passes the check.
		pb := preBody{line: n, code: encodeCode(c.Code)}
		if _, err := decodeCode(pb.code); err != nil {
			stats.AsText++
			continue
		}
		if m.Name != "" {
			names[m.Name] = true
		}
		for _, v := range c.Code.vars {
			names[c.strs[v]] = true
		}
		// Only a body that ends its line can go without moving the rest.
		if o.Strip && strings.HasSuffix(pl.text, body) && off+len(body) == len(pl.text) && len(args) == 1 {
			body = placeholder(body)
			pl.text = pl.text[:off] + body
			pb.stripped = true
			stats.Stripped++
		}
		pb.off, pb.n = off, len(body)
		f.bodies = append(f.bodies, pb)
		stats.Bodies++
	}
}

// compiledForm is a script as it would run from a compiled bundle, under its
// own name; for compileAll. Test builds only: it vouches for code it has just
// built from the text, so that the stored form is what the suites run.
func (in *Interp) compiledForm(fl file) (file, error) {
	gtfx, symbols, _, err := Compile(bundle.Manifest{Name: "all", Entry: "f.tf"},
		map[string][]byte{"f.tf": fl.data}, CompileOptions{Strip: compileAllStrip})
	if err != nil {
		return file{}, err
	}
	b, err := bundle.Parse(gtfx)
	if err != nil {
		return file{}, err
	}
	b.SetSymbols(func() ([]byte, error) { return symbols, nil })
	u, err := in.unit(&mounted{b: b, who: fl.who, vouched: true}, "f.tf")
	if err != nil {
		return file{}, err
	}
	u.text, u.found = string(fl.data), true
	fl.unit, fl.data = u, nil
	return fl, nil
}
