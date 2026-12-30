package lang

// Symbol files (.gtfx.map, CB-02 to CB-05, CB-10): where the positions of
// compiled code are in the sources. A map is read only when a place is wanted:
// for a message, /whence or the debugger.

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"errors"
	"io"
	"path"
	"slices"
	"sort"
)

const (
	symbolsMagic   = "GTFM"
	symbolsVersion = 1
	symbolsHeader  = 4 + 1 + 2*sha256.Size
	maxSymbols     = 32 << 20
)

type srcPos struct{ line, col int }

type fileSymbols struct {
	sum        [sha256.Size]byte // of the source
	positions  []srcPos          // by position number
	statements []srcPos          // where breakpoints can be
	names      []string          // macros and variables of its code
}

type symbolFile struct {
	bundle [sha256.Size]byte // of the .gtfx it was built with
	files  map[string]*fileSymbols
}

func encodeSymbols(s *symbolFile) ([]byte, error) {
	var w cwriter
	paths := make([]string, 0, len(s.files))
	for p := range s.files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	w.num(len(paths))
	list := func(ps []srcPos) {
		w.num(len(ps))
		last := 0
		for _, p := range ps {
			w.int64(int64(p.line - last))
			w.num(p.col)
			last = p.line
		}
	}
	for _, p := range paths {
		f := s.files[p]
		w.str(p)
		w.b = append(w.b, f.sum[:]...)
		list(f.positions)
		list(f.statements)
		w.num(len(f.names))
		for _, n := range f.names {
			w.str(n)
		}
	}
	sum := sha256.Sum256(w.b)
	out := bytes.NewBuffer(append(append(append([]byte(symbolsMagic), symbolsVersion), s.bundle[:]...), sum[:]...))
	z, err := flate.NewWriter(out, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(w.b); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func parseSymbols(data []byte) (*symbolFile, error) {
	bad := errors.New("not a usable symbol file")
	if len(data) < symbolsHeader || string(data[:4]) != symbolsMagic || data[4] != symbolsVersion {
		return nil, bad
	}
	s := &symbolFile{files: map[string]*fileSymbols{}}
	copy(s.bundle[:], data[5:])
	body, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(data[symbolsHeader:])), maxSymbols+1))
	if err != nil || len(body) > maxSymbols {
		return nil, bad
	}
	if sum := sha256.Sum256(body); !bytes.Equal(sum[:], data[5+sha256.Size:symbolsHeader]) {
		return nil, bad
	}
	r := creader{b: body}
	list := func() []srcPos {
		n := r.count()
		out := make([]srcPos, 0, min(n, len(r.b)/2))
		last := 0
		for ; n > 0 && !r.bad; n-- {
			last += int(r.int64())
			if last < 0 || last > 1<<28 {
				r.fail()
			}
			out = append(out, srcPos{last, r.num(MaxStoredText)})
		}
		return out
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		p := r.str()
		f := &fileSymbols{}
		if len(r.b) < sha256.Size {
			return nil, bad
		}
		copy(f.sum[:], r.b)
		r.b = r.b[sha256.Size:]
		f.positions, f.statements = list(), list()
		for j := r.count(); j > 0 && !r.bad; j-- {
			f.names = append(f.names, r.str())
		}
		s.files[p] = f
	}
	if r.bad || len(r.b) != 0 {
		return nil, bad
	}
	return s, nil
}

// codeUnit is one compiled file of a mounted bundle. Its positions have the
// numbers base+1 and up in the engine; a Position holds one as a negative
// Line.
type codeUnit struct {
	in     *Interp
	mount  *mounted
	path   string // inside the bundle
	file   *preFile
	bodies map[string]*precode // only of a vouched bundle
	base   int

	text    string // the source, once found
	found   bool
	dirsGen int // of the folders last searched
}

// unit is the loaded form of a compiled file, checked (CB-09).
func (in *Interp) unit(m *mounted, inner string) (*codeUnit, error) {
	if u := m.units[inner]; u != nil {
		return u, nil
	}
	data, err := m.b.Section(inner)
	if err != nil {
		return nil, err
	}
	f, err := decodeFile(data)
	if err != nil {
		return nil, err
	}
	// Code the host does not vouch for is not so much as decoded (CB-11).
	var bodies map[string]*precode
	switch {
	case m.vouched:
		if bodies, err = f.decodeBodies(); err != nil {
			return nil, err
		}
	case f.stripped():
		return nil, errors.New("built without body text, so only its code could run: only an application can load it, vouching for it")
	}
	u := &codeUnit{in: in, mount: m, path: inner, file: f, bodies: bodies, base: in.positions, dirsGen: -1}
	if in.positions+f.npos > 1<<30 {
		return nil, errors.New("too much compiled code loaded")
	}
	in.positions += f.npos
	in.codeUnits = append(in.codeUnits, u)
	if m.units == nil {
		m.units = map[string]*codeUnit{}
	}
	m.units[inner] = u
	return u, nil
}

// lineAt is the position number i of the unit as a Position.Line.
func (u *codeUnit) lineAt(i int) int { return -(u.base + i + 1) }

// symbols reads the symbol file of a bundle, once. One that is not there is
// no error; one that does not belong is ignored with one message (CB-03).
func (in *Interp) symbols(m *mounted) *symbolFile {
	if m.symsRead {
		return m.syms
	}
	m.symsRead = true
	load := m.b.Symbols()
	if load == nil && m.disk != "" {
		load = func() ([]byte, error) { return in.FS.ReadFile(m.mapPath) }
	}
	if load == nil {
		return nil
	}
	data, err := load()
	if err != nil {
		return nil
	}
	s, err := parseSymbols(data)
	if err == nil {
		var sum [sha256.Size]byte
		if sum, err = m.b.Sum(); err == nil && sum != s.bundle {
			err = errors.New("it was built with another bundle")
		}
	}
	if err != nil {
		in.warn("% " + m.b.Manifest().Name + ": symbol file ignored: " + err.Error())
		return nil
	}
	m.syms = s
	return s
}

func (u *codeUnit) symbols() *fileSymbols {
	s := u.in.symbols(u.mount)
	if s == nil {
		return nil
	}
	if f := s.files[u.path]; f != nil && len(f.positions) == u.file.npos {
		return f
	}
	return nil
}

// place is the line and column of a position number; zeros without a map.
func (in *Interp) posAt(line int) (int, int) {
	n := -line - 1
	i := sort.Search(len(in.codeUnits), func(i int) bool { return in.codeUnits[i].base > n }) - 1
	if i < 0 {
		return 0, 0
	}
	u := in.codeUnits[i]
	if f := u.symbols(); f != nil && n-u.base < len(f.positions) {
		p := f.positions[n-u.base]
		return p.line, p.col
	}
	return 0, 0
}

// line is Position.Line as a line number.
func (in *Interp) line(line int) int {
	if line >= 0 {
		return line
	}
	l, _ := in.posAt(line)
	return l
}

// Real gives a position in compiled code its line and column, from the symbol
// file; without one both are 0. Others are as they were.
func (p Position) Real() Position {
	if p.Line >= 0 {
		return p
	}
	var in *Interp
	for s := p.Source; s != nil && in == nil; {
		if s.unit != nil {
			in = s.unit.in
		} else if s.Parent != nil {
			s = s.Parent.Source
		} else {
			break
		}
	}
	if in == nil {
		p.Line, p.Column = 0, 0
		return p
	}
	line, col := in.posAt(p.Line)
	if line == 0 {
		p.Line, p.Column = 0, 0
		return p
	}
	p.Line, p.Column = line, col+p.Column
	return p
}

// SetSourceDirs sets the folders searched for the sources of compiled code
// (CB-10): a file is at its path in the bundle, in the folder or in the one of
// the library's name below it. Only text that matches the symbol file's
// checksum, and the lines and places of the compiled file, is used.
func (in *Interp) SetSourceDirs(dirs []string) {
	in.sourceDirs = slices.Clone(dirs)
	in.dirsGen++
}

// AddSourceDir adds a folder the person points to.
func (in *Interp) AddSourceDir(dir string) {
	in.SetSourceDirs(append(slices.Clone(in.sourceDirs), dir))
}

func (u *codeUnit) source() (string, bool) {
	in := u.in
	if u.found || u.dirsGen == in.dirsGen {
		return u.text, u.found
	}
	f := u.symbols()
	if f == nil {
		return "", false
	}
	u.dirsGen = in.dirsGen
	for _, dir := range in.sourceDirs {
		for _, p := range [...]string{path.Join(dir, u.path), path.Join(dir, u.mount.b.Manifest().Name, u.path)} {
			data, err := in.FS.ReadFile(p)
			// The map's checksum is only as good as the map.
			if err == nil && sha256.Sum256(data) == f.sum && u.matches(string(data), f) {
				u.text, u.found = string(data), true
				return u.text, true
			}
		}
	}
	return "", false
}

// matches reports that a source gives the lines the compiled file runs, at the
// places the symbol file has for them (CB-12).
func (u *codeUnit) matches(text string, syms *fileSymbols) bool {
	got, at := readLines(text)
	want := u.file
	if len(got.lines) != len(want.lines) || !slices.Equal(got.tail, want.tail) || !slices.Equal(at, syms.positions) {
		return false
	}
	// Only a vouched bundle has lines with text left out.
	stripped := map[int]int{}
	for _, b := range want.bodies {
		if b.stripped && u.mount.vouched {
			stripped[b.line] = b.off
		}
	}
	for i, g := range got.lines {
		w := want.lines[i]
		if off, ok := stripped[i]; ok && off <= len(g.text) {
			g.text = g.text[:off] + placeholder(g.text[off:])
		}
		if g.text != w.text || g.incomplete != w.incomplete || g.silent != w.silent || g.start != w.start || g.end != w.end ||
			!slices.Equal(g.segs, w.segs) || !slices.Equal(g.warns, w.warns) || !slices.Equal(g.notes, w.notes) {
			return false
		}
	}
	return true
}

// textOf is the text of a loaded file, as it was loaded or, for compiled
// code, as found and checked.
func (in *Interp) textOf(id FileID) (string, bool) {
	if u := in.compiledFiles[id]; u != nil {
		return u.source()
	}
	text, ok := in.loadedText[id]
	return text, ok
}

// AddSourceDir adds a folder of sources the person points to (CB-10).
func (d *Debugger) AddSourceDir(dir string) { d.in.AddSourceDir(dir) }
