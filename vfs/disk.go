package vfs

import (
	"io"
	"os"
	"path/filepath"
)

// Getwd is the process's directory.
func (Disk) Getwd() (string, error) { return os.Getwd() }

// Resolve leaves the name as it is.
func (Disk) Resolve(p string) (string, error) { return p, nil }

// ReadFile reads a file of the disk.
func (Disk) ReadFile(p string) ([]byte, error) { return os.ReadFile(p) }

// OpenWrite creates a file with mode 0600, or appends to it.
func (Disk) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if appendTo {
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	return os.OpenFile(p, flags, 0o600)
}

// MakeDir creates a directory, and missing ones above it, with mode 0700.
func (Disk) MakeDir(p string) error { return os.MkdirAll(p, 0o700) }

// ReadDir lists a directory; a link to a directory counts as one.
func (Disk) ReadDir(p string) ([]string, error) {
	es, err := os.ReadDir(p)
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Name()
		dir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			s, serr := os.Stat(filepath.Join(p, out[i]))
			dir = serr == nil && s.IsDir()
		}
		if dir {
			out[i] += "/"
		}
	}
	return out, err
}
