package vfs

// Middleware. Each takes a file system and returns one, so they stack; the
// outermost sees a name first. To write one, embed FS and override only the
// methods that differ:
//
//	type upper struct{ vfs.FS }
//	func (u upper) ReadFile(p string) ([]byte, error) {
//		b, err := u.FS.ReadFile(p)
//		return bytes.ToUpper(b), err
//	}
//
// Move files in Resolve, not in the operations, so that the rules see where a
// name really leads. Keep Stat and ReadFile telling of the same file: the
// ownership checks take the rank from one and the text from the other.

import (
	"io"
	"slices"
	"strings"
)

// Op is what Hook hears of.
type Op uint8

const (
	OpResolve Op = iota
	OpStat
	OpRead
	OpWrite
	OpList
)

func (o Op) String() string {
	return [...]string{"resolve", "stat", "read", "write", "list"}[o]
}

// Hook calls f before every operation; an error from f refuses it. f sees
// resolved names, not link targets: a rule that must hold through links
// belongs in the permission rules (/deny), which follow them. Use it to log,
// count or deny.
func Hook(next FS, f func(op Op, path string) error) FS { return hook{next, f} }

type hook struct {
	FS
	f func(Op, string) error
}

func (h hook) Resolve(p string) (string, error) {
	if err := h.f(OpResolve, p); err != nil {
		return "", err
	}
	return h.FS.Resolve(p)
}

func (h hook) Stat(p string) (Info, error) {
	if err := h.f(OpStat, p); err != nil {
		return Info{}, err
	}
	return h.FS.Stat(p)
}

func (h hook) ReadFile(p string) ([]byte, error) {
	if err := h.f(OpRead, p); err != nil {
		return nil, pathError("open", p, err)
	}
	return h.FS.ReadFile(p)
}

func (h hook) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	if err := h.f(OpWrite, p); err != nil {
		return nil, pathError("open", p, err)
	}
	return h.FS.OpenWrite(p, appendTo)
}

func (h hook) MakeDir(p string) error {
	if err := h.f(OpWrite, p); err != nil {
		return pathError("mkdir", p, err)
	}
	return makeDir(h.FS, p)
}

func (h hook) ReadDir(p string) ([]string, error) {
	if err := h.f(OpList, p); err != nil {
		return nil, pathError("open", p, err)
	}
	return h.FS.ReadDir(p)
}

// ReadOnly refuses every write.
func ReadOnly(next FS) FS {
	return Hook(next, func(op Op, _ string) error {
		if op == OpWrite {
			return ErrReadOnly
		}
		return nil
	})
}

// Redirect serves the names under from out of to, both absolute. Names already
// under to stay, so it is idempotent. The rules see the new name.
func Redirect(next FS, from, to string) FS { return redirect{next, clean(from), clean(to)} }

type redirect struct {
	FS
	from, to string
}

func within(p, dir string) (string, bool) {
	if p == dir {
		return "", true
	}
	return strings.CutPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

func (r redirect) Resolve(p string) (string, error) {
	c := clean(p)
	if _, done := within(c, r.to); !done {
		if rest, ok := within(c, r.from); ok {
			p = clean(r.to + "/" + rest)
		}
	}
	return r.FS.Resolve(p)
}

func (r redirect) MakeDir(p string) error { return makeDir(r.FS, p) }

// Cache keeps what ReadFile read until the file is written through it. Stat is
// not cached, so ownership is always current. Changes made behind its back are
// seen after Forget.
type Cache struct {
	FS
	data map[string][]byte
}

// NewCache caches next.
func NewCache(next FS) *Cache { return &Cache{FS: next, data: map[string][]byte{}} }

// Forget drops one file, or all for "".
func (c *Cache) Forget(p string) {
	if p == "" {
		clear(c.data)
		return
	}
	delete(c.data, p)
}

// MakeDir passes to the file system cached.
func (c *Cache) MakeDir(p string) error { return makeDir(c.FS, p) }

func (c *Cache) ReadFile(p string) ([]byte, error) {
	if b, ok := c.data[p]; ok {
		return slices.Clone(b), nil
	}
	b, err := c.FS.ReadFile(p)
	if err == nil {
		c.data[p] = slices.Clone(b)
	}
	return b, err
}

func (c *Cache) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	// Any name may reach the file through a link.
	c.Forget("")
	w, err := c.FS.OpenWrite(p, appendTo)
	if err != nil {
		return nil, err
	}
	return cacheWriter{w, c}, nil
}

type cacheWriter struct {
	io.WriteCloser
	c *Cache
}

func (w cacheWriter) Write(b []byte) (int, error) {
	w.c.Forget("")
	return w.WriteCloser.Write(b)
}

// Overlay lays upper over lower: a file of upper hides the one of lower,
// directory lists are joined, and every write goes to upper (an append to a
// file only lower has copies it up first). A directory both have ranks as the
// less protected of the two.
func Overlay(upper, lower FS) FS { return overlay{upper, lower} }

type overlay struct{ up, low FS }

// inUpper reports whether the upper layer answers for p.
func (o overlay) inUpper(p string) bool {
	_, err := o.up.Stat(p)
	return err == nil || !notExist(err)
}

// pick is the layer that answers for p.
func (o overlay) pick(p string) FS {
	if o.inUpper(p) {
		return o.up
	}
	return o.low
}

func (o overlay) Getwd() (string, error) { return o.up.Getwd() }

// Resolve applies what either layer rewrites, the upper's first.
func (o overlay) Resolve(p string) (string, error) {
	p, err := o.up.Resolve(p)
	if err != nil {
		return "", err
	}
	return o.low.Resolve(p)
}
func (o overlay) ReadFile(p string) ([]byte, error) { return o.pick(p).ReadFile(p) }

func (o overlay) Stat(p string) (Info, error) {
	u, err := o.up.Stat(p)
	if err != nil {
		if notExist(err) {
			return o.low.Stat(p)
		}
		return u, err
	}
	if u.Dir {
		if l, err := o.low.Stat(p); err == nil && l.Dir {
			u.Writers = min(u.Writers, l.Writers)
		}
	}
	return u, nil
}

func (o overlay) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	var old []byte
	copyUp := false
	if appendTo && !o.inUpper(p) {
		b, err := o.low.ReadFile(p)
		if err != nil && !notExist(err) {
			return nil, err
		}
		old, copyUp = b, err == nil
	}
	w, err := o.up.OpenWrite(p, appendTo)
	if err == nil && copyUp {
		if _, err = w.Write(old); err != nil {
			w.Close()
			return nil, err
		}
	}
	return w, err
}

func (o overlay) MakeDir(p string) error { return makeDir(o.up, p) }

func (o overlay) ReadDir(p string) ([]string, error) {
	u, uerr := o.up.ReadDir(p)
	l, lerr := o.low.ReadDir(p)
	if uerr != nil && !notExist(uerr) {
		return nil, uerr
	}
	if uerr != nil && lerr != nil {
		return nil, lerr
	}
	seen := map[string]bool{}
	var out []string
	for _, name := range append(u, l...) {
		if k := strings.TrimSuffix(name, "/"); !seen[k] {
			seen[k] = true
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out, nil
}
