package vfs

import (
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Mem is a file system in memory. It never touches the disk. Parent
// directories are made as needed. Files and directories are writable by the
// user unless Own says otherwise, so nothing in it loads above user by chance.
type Mem struct {
	// Dir is what Getwd answers; "" is "/".
	Dir   string
	files map[string]*memNode
}

type memNode struct {
	dir     bool
	data    []byte
	link    string
	writers int
}

// NewMem returns an empty file system holding files, by absolute path.
func NewMem(files map[string]string) *Mem {
	m := &Mem{files: map[string]*memNode{"/": {dir: true, writers: perm.RankUser}}}
	for p, text := range files {
		m.Put(p, text)
	}
	return m
}

func clean(p string) string { return path.Clean("/" + p) }

// node returns the entry at p, making it and its parents.
func (m *Mem) node(p string, dir bool) *memNode {
	p = clean(p)
	n := m.files[p]
	if n == nil {
		m.node(path.Dir(p), true)
		n = &memNode{dir: dir, writers: perm.RankUser}
		m.files[p] = n
	}
	return n
}

// Put sets a file's text.
func (m *Mem) Put(p, text string) { m.node(p, false).data = []byte(text) }

// Mkdir makes a directory.
func (m *Mem) Mkdir(p string) { m.node(p, true) }

// MakeDir is Mkdir, refused where a file is in the way.
func (m *Mem) MakeDir(p string) error {
	for q := clean(p); ; q = path.Dir(q) {
		if n := m.files[q]; n != nil {
			if !n.dir && n.link == "" {
				return pathError("mkdir", p, syscall.ENOTDIR)
			}
			break
		}
	}
	m.Mkdir(p)
	return nil
}

// Symlink makes p a link to target.
func (m *Mem) Symlink(target, p string) { m.node(p, false).link = target }

// Own sets the lowest rank of anyone who can write p, a file or directory.
// Code of a lane above user loads p only if p and every directory above it,
// "/" included, rank at least that lane.
func (m *Mem) Own(p string, rank int) {
	if n := m.files[clean(p)]; n != nil {
		n.writers = rank
	}
}

// Text is a file's text, and whether there is such a file.
func (m *Mem) Text(p string) (string, bool) {
	n := m.files[clean(p)]
	if n == nil || n.dir {
		return "", false
	}
	return string(n.data), true
}

func pathError(op, p string, err error) error { return &fs.PathError{Op: op, Path: p, Err: err} }

func (m *Mem) Getwd() (string, error) {
	if m.Dir == "" {
		return "/", nil
	}
	return m.Dir, nil
}

func (m *Mem) Resolve(p string) (string, error) { return p, nil }

func (m *Mem) Stat(p string) (Info, error) {
	n := m.files[clean(p)]
	if n == nil {
		return Info{}, pathError("stat", p, syscall.ENOENT)
	}
	return Info{Dir: n.dir, Link: n.link, Writers: n.writers}, nil
}

// follow is the entry p names, links followed.
func (m *Mem) follow(op, p string) (string, *memNode, error) {
	r, err := Real(m, clean(p))
	if err != nil {
		return "", nil, pathError(op, p, err)
	}
	return r, m.files[r], nil
}

func (m *Mem) ReadFile(p string) ([]byte, error) {
	_, n, err := m.follow("open", p)
	switch {
	case err != nil:
		return nil, err
	case n == nil:
		return nil, pathError("open", p, syscall.ENOENT)
	case n.dir:
		return nil, pathError("read", p, syscall.EISDIR)
	}
	return slices.Clone(n.data), nil
}

func (m *Mem) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	r, n, err := m.follow("open", p)
	if err != nil {
		return nil, err
	}
	if n != nil && n.dir {
		return nil, pathError("open", p, syscall.EISDIR)
	}
	for d := path.Dir(r); d != "/"; d = path.Dir(d) {
		if up := m.files[d]; up != nil && !up.dir {
			return nil, pathError("open", p, syscall.ENOTDIR)
		}
	}
	if n == nil {
		n = m.node(r, false)
	}
	if !appendTo {
		n.data = nil
	}
	return memWriter{n}, nil
}

type memWriter struct{ n *memNode }

func (w memWriter) Write(b []byte) (int, error) {
	w.n.data = append(w.n.data, b...)
	return len(b), nil
}
func (memWriter) Close() error { return nil }

func (m *Mem) ReadDir(p string) ([]string, error) {
	r, n, err := m.follow("open", p)
	switch {
	case err != nil:
		return nil, err
	case n == nil:
		return nil, pathError("open", p, syscall.ENOENT)
	case !n.dir:
		return nil, pathError("readdir", p, syscall.ENOTDIR)
	}
	if r != "/" {
		r += "/"
	}
	var out []string
	for name, e := range m.files {
		rest, ok := strings.CutPrefix(name, r)
		if !ok || rest == "" || strings.Contains(rest, "/") {
			continue
		}
		dir := e.dir
		if e.link != "" {
			_, to, err := m.follow("open", name)
			dir = err == nil && to != nil && to.dir
		}
		if dir {
			rest += "/"
		}
		out = append(out, rest)
	}
	slices.Sort(out)
	return out, nil
}

var _ FS = (*Mem)(nil)
