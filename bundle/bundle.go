// Package bundle reads and writes .gtfx files, each holding a whole script
// library (docs/specification/core/33-bundle-format.md), as source or compiled.
//
// A compiled bundle has an instruction set number, and code sections (kind 4)
// in place of the sources of its scripts; package lang reads and writes them.
//
// All numbers are little-endian:
//
//	header   "GTFX", u16 format, u16 instruction set (0: no code), u32 flags (0), u32 sections
//	table    per section: u8 kind, 3 zero bytes, u32 file id, u64 offset,
//	         u64 size, u64 stored size, SHA-256 of the unpacked bytes
//	sections manifest, files, then one source for each file, in that order,
//	         back to back to the end of the file
//
// manifest: name, version, entry, u32 count and required features. files: u32
// count and paths, sorted. A string is u16 length and bytes. A source section
// is DEFLATE data; the others are stored as they are.
//
// The hashes find damage. They do not say who made the file: the lane of a
// bundle comes from who supplied it.
package bundle

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Limits on what is read or written.
const (
	MaxFiles    = 4096
	MaxFileSize = 4 << 20  // one source, unpacked
	MaxTotal    = 32 << 20 // all sources, unpacked
	MaxSize     = 16 << 20 // the bundle itself, as the permission layer reads it

	maxMeta = 2 << 20 // manifest or files section
	maxName = 64
	maxPath = 255

	formatVersion = 1
	headerSize    = 16
	entrySize     = 64
	noFile        = 0xFFFFFFFF
)

const (
	kindManifest = 1
	kindFiles    = 2
	kindSource   = 3
	kindCompiled = 4 // only with an instruction set
)

var magic = []byte("GTFX")

// ErrNotBundle means the data does not start as a bundle does.
var ErrNotBundle = errors.New("not a .gtfx bundle")

// Manifest describes the library.
type Manifest struct {
	Name     string // names its files: name:path
	Version  string
	Entry    string   // the file /load runs
	Requires []string // engine features it cannot do without
}

// FileInfo is one file of a bundle.
type FileInfo struct {
	Path         string
	Size, Stored int
}

type section struct {
	off, size, stored int64
	sum               [sha256.Size]byte
	compiled          bool
}

// Bundle is an opened bundle. Sources are read, unpacked and checked only when
// asked for. It is safe for concurrent use if its reader is.
type Bundle struct {
	r       io.ReaderAt
	m       Manifest
	paths   []string // sorted
	sources []section
	isa     uint16
	size    int64
	symbols func() ([]byte, error)
}

var inflaters sync.Pool

// CheckName reports whether a library name can be used: 2 to 64 of letters,
// digits, "_", "-" and ".", starting with a letter or digit. One letter would
// read as a drive.
func CheckName(s string) error {
	ok := len(s) >= 2 && len(s) <= maxName
	for i := 0; ok && i < len(s); i++ {
		c := s[i]
		ok = 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			i > 0 && (c == '_' || c == '-' || c == '.')
	}
	if !ok {
		return fmt.Errorf("invalid library name %q", s)
	}
	return nil
}

// CheckPath reports whether a path can name a file of a bundle: a clean
// relative slash path with no ":", "\" or control characters.
func CheckPath(p string) error {
	if len(p) > maxPath || p == "." || !fs.ValidPath(p) || !utf8.ValidString(p) || strings.ContainsAny(p, `:\`) ||
		strings.ContainsFunc(p, unicode.IsControl) || strings.HasPrefix(p, "~") {
		return fmt.Errorf("invalid path %q", p)
	}
	return nil
}

func (m *Manifest) check() error {
	if err := CheckName(m.Name); err != nil {
		return err
	}
	if len(m.Version) > maxName || strings.ContainsFunc(m.Version, unicode.IsControl) {
		return errors.New("invalid version")
	}
	if len(m.Requires) > 64 {
		return errors.New("too many required features")
	}
	for _, f := range m.Requires {
		if err := CheckName(f); err != nil {
			return fmt.Errorf("invalid feature name %q", f)
		}
	}
	return CheckPath(m.Entry)
}

// Parse opens a bundle held in memory. The caller must not change data.
func Parse(data []byte) (*Bundle, error) { return Open(bytes.NewReader(data), int64(len(data))) }

// Open reads the header, table, manifest and file list of a bundle.
func Open(r io.ReaderAt, size int64) (*Bundle, error) {
	var h [headerSize]byte
	if size < headerSize {
		return nil, ErrNotBundle
	}
	if err := readAt(r, h[:], 0); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	if !bytes.Equal(h[:4], magic) {
		return nil, ErrNotBundle
	}
	if v := le.Uint16(h[4:]); v != formatVersion {
		return nil, fmt.Errorf("bundle format %d is not supported", v)
	}
	if le.Uint32(h[8:]) != 0 {
		return nil, errors.New("bundle has unknown flags")
	}
	n := int64(le.Uint32(h[12:]))
	if size > MaxSize {
		return nil, errors.New("bundle too large")
	}
	if n < 3 || n > MaxFiles+2 || headerSize+n*entrySize > size {
		return nil, errCorrupt("section count")
	}
	table := make([]byte, n*entrySize)
	if err := readAt(r, table, headerSize); err != nil {
		return nil, err
	}
	b := &Bundle{r: r, isa: le.Uint16(h[6:]), size: size}
	next := headerSize + n*entrySize
	var total int64
	var meta [2][]byte
	for i := range n {
		e := table[i*entrySize:][:entrySize]
		kind, id := e[0], le.Uint32(e[4:])
		off, sz, stored := le.Uint64(e[8:]), le.Uint64(e[16:]), le.Uint64(e[24:])
		wantKind, wantID, limit := byte(kindSource), uint32(i-2), uint64(MaxFileSize)
		if i < 2 {
			wantKind, wantID, limit = byte(i+1), noFile, maxMeta
		}
		compiled := i >= 2 && kind == kindCompiled && b.isa != 0
		if compiled {
			wantKind = kindCompiled
		}
		switch {
		case kind != wantKind || id != wantID || e[1]|e[2]|e[3] != 0:
			return nil, errCorrupt("section order")
		case off != uint64(next) || stored > uint64(size-next) || sz > limit:
			return nil, errCorrupt("section bounds")
		case i < 2 && stored != sz:
			return nil, errCorrupt("section size")
		}
		s := section{off: next, size: int64(sz), stored: int64(stored), compiled: compiled}
		copy(s.sum[:], e[32:])
		next += s.stored
		if i < 2 {
			d := make([]byte, s.stored)
			if err := readAt(r, d, s.off); err != nil {
				return nil, err
			}
			if sha256.Sum256(d) != s.sum {
				return nil, errCorrupt("checksum")
			}
			meta[i] = d
			continue
		}
		if total += s.size; total > MaxTotal {
			return nil, errors.New("bundle unpacks to too much")
		}
		b.sources = append(b.sources, s)
	}
	if next != size {
		return nil, errCorrupt("size")
	}

	d := decoder{b: meta[0]}
	b.m = Manifest{Name: d.string(), Version: d.string(), Entry: d.string()}
	for i := d.count(64); i > 0; i-- {
		b.m.Requires = append(b.m.Requires, d.string())
	}
	if d.bad || len(d.b) != 0 {
		return nil, errCorrupt("manifest")
	}
	if err := b.m.check(); err != nil {
		return nil, err
	}
	d = decoder{b: meta[1]}
	for i := d.count(MaxFiles); i > 0 && !d.bad; i-- {
		p := d.string()
		if err := CheckPath(p); err != nil {
			return nil, err
		}
		if k := len(b.paths); k > 0 && p <= b.paths[k-1] {
			return nil, errCorrupt("file order")
		}
		b.paths = append(b.paths, p)
	}
	if d.bad || len(d.b) != 0 || len(b.paths) != len(b.sources) {
		return nil, errCorrupt("file list")
	}
	if !b.Has(b.m.Entry) {
		return nil, fmt.Errorf("bundle has no entry file %q", b.m.Entry)
	}
	return b, nil
}

func errCorrupt(what string) error { return errors.New("corrupt bundle: bad " + what) }

func readAt(r io.ReaderAt, p []byte, off int64) error {
	n, err := r.ReadAt(p, off)
	if n == len(p) {
		return nil
	}
	if err == nil || err == io.EOF {
		err = errCorrupt("length")
	}
	return err
}

type decoder struct {
	b   []byte
	bad bool
}

func (d *decoder) take(n int) []byte {
	if d.bad || n > len(d.b) {
		d.bad = true
		return nil
	}
	p := d.b[:n]
	d.b = d.b[n:]
	return p
}

func (d *decoder) string() string {
	p := d.take(2)
	if p == nil {
		return ""
	}
	return string(d.take(int(binary.LittleEndian.Uint16(p))))
}

func (d *decoder) count(limit uint32) int {
	p := d.take(4)
	if p == nil {
		return 0
	}
	n := binary.LittleEndian.Uint32(p)
	if n > limit {
		d.bad = true
		return 0
	}
	return int(n)
}

// Manifest describes the library.
func (b *Bundle) Manifest() Manifest {
	m := b.m
	m.Requires = slices.Clone(m.Requires)
	return m
}

// Files lists the files, sorted by path.
func (b *Bundle) Files() []FileInfo {
	out := make([]FileInfo, len(b.paths))
	for i, p := range b.paths {
		out[i] = FileInfo{p, int(b.sources[i].size), int(b.sources[i].stored)}
	}
	return out
}

// Has reports whether the bundle holds a file.
func (b *Bundle) Has(path string) bool {
	_, ok := slices.BinarySearch(b.paths, path)
	return ok
}

// InstructionSet is that of the code, or 0 for a bundle of sources.
func (b *Bundle) InstructionSet() int { return int(b.isa) }

// Compiled reports a file held as code.
func (b *Bundle) Compiled(path string) bool {
	i, ok := slices.BinarySearch(b.paths, path)
	return ok && b.sources[i].compiled
}

// Sum is the SHA-256 of the whole bundle, which a symbol file records.
func (b *Bundle) Sum() ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	h := sha256.New()
	_, err := io.Copy(h, io.NewSectionReader(b.r, 0, b.size))
	h.Sum(sum[:0])
	return sum, err
}

// SetSymbols gives the way to read the bundle's symbol file, for a host that
// has the bundle from somewhere other than a file the engine can see. It is
// called when a line number is first wanted. Set it before mounting.
func (b *Bundle) SetSymbols(read func() ([]byte, error)) { b.symbols = read }

// Symbols is what SetSymbols gave.
func (b *Bundle) Symbols() func() ([]byte, error) { return b.symbols }

// Source reads, unpacks and checks one file held as source.
func (b *Bundle) Source(path string) ([]byte, error) {
	if b.Compiled(path) {
		return nil, fmt.Errorf("%s:%s is compiled: it has no source", b.m.Name, path)
	}
	return b.Section(path)
}

// Section reads, unpacks and checks what is held for one file.
func (b *Bundle) Section(path string) ([]byte, error) {
	i, ok := slices.BinarySearch(b.paths, path)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: b.m.Name + ":" + path, Err: fs.ErrNotExist}
	}
	s := b.sources[i]
	packed := make([]byte, s.stored)
	if err := readAt(b.r, packed, s.off); err != nil {
		return nil, err
	}
	in := bytes.NewReader(packed)
	// An inflater is some 40 KB, and a load asks for one file after another.
	z, _ := inflaters.Get().(io.ReadCloser)
	if z == nil {
		z = flate.NewReader(in)
	} else if err := z.(flate.Resetter).Reset(in, nil); err != nil {
		return nil, err
	}
	defer inflaters.Put(z)
	out := make([]byte, s.size)
	if _, err := io.ReadFull(z, out); err != nil {
		return nil, errCorrupt("data in " + path)
	}
	// The stream must end exactly here.
	var one [1]byte
	if n, err := z.Read(one[:]); n != 0 || err != io.EOF || in.Len() != 0 {
		return nil, errCorrupt("length of " + path)
	}
	if sha256.Sum256(out) != s.sum {
		return nil, errCorrupt("checksum of " + path)
	}
	return out, nil
}
