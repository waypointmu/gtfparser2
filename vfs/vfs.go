// Package vfs is the engine's file system seam, and pieces to build one from.
//
// Every file a script can name goes through one FS: load, require, save,
// logs' names, streams, /quote ', file_lines, dir_list, world files, bundles,
// /lcd and the start files. An application replaces it (a virtual file
// system, Mem) or wraps it (Redirect, Hook, ReadOnly, Cache, Overlay, or a
// type of its own that embeds FS and overrides some methods).
//
// Order, for every name a script gives:
//
//  1. the engine expands ~ and makes the name absolute (/lcd, Getwd);
//  2. Resolve rewrites it (this is where middleware moves files);
//  3. the permission rules and lanes check the resolved name, following links
//     with Stat of this same FS;
//  4. ReadFile, OpenWrite, ReadDir or Stat run on the resolved name.
//
// So a redirect made in Resolve is checked as what it is. A wrapper that
// instead opens another file inside ReadFile or OpenWrite is trusted code: the
// rules saw the name it was given, not the file it used.
package vfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Info is what the engine and the ownership checks need of one path element:
// whether it is a directory (or anything else that is not a regular file), the
// target of a symbolic link, and Writers, the lowest rank of anyone who can
// write it (perm.RankUntrusted ... perm.RankSystem). Unknown must be 0.
type Info = perm.Node

// FS is a complete file system for the engine. Paths are absolute and
// slash-separated, except on Disk, which also gets the names scripts give.
// A missing element is an error satisfying errors.Is(err, fs.ErrNotExist).
// It is called on the engine's goroutine.
type FS interface {
	// Getwd is the directory relative names start in, before any /lcd.
	Getwd() (string, error)
	// Resolve rewrites a name before it is checked and used. Most return it
	// unchanged. It must be idempotent: Resolve(Resolve(p)) == Resolve(p).
	// It does not follow links; Stat reports those.
	Resolve(path string) (string, error)
	// Stat describes a path without following a final link.
	Stat(path string) (Info, error)
	// ReadFile reads a whole file.
	ReadFile(path string) ([]byte, error)
	// OpenWrite opens a file for writing, appending or truncating. Data
	// written must be readable at once; the engine does not wait for Close.
	OpenWrite(path string, appendTo bool) (io.WriteCloser, error)
	// ReadDir names a directory's entries; a directory's name ends in "/".
	ReadDir(path string) ([]string, error)
}

// ErrReadOnly is the refusal of a write.
var ErrReadOnly = fmt.Errorf("read-only file system: %w", fs.ErrPermission)

// Real is the path with every symbolic link followed, as far as the file
// system knows it; missing elements are kept as written.
func Real(f FS, path string) (string, error) { return perm.RealPath(Perm(f), path) }

// Perm is f as the permission layer reads it, so that links, lanes and
// ownership checks see the same files, through the same middleware, as the
// engine does. The engine sets perm.Policy.FS to this itself.
func Perm(f FS) perm.FileSystem {
	if d, ok := f.(Disk); ok {
		if p := d.permFS(); p != nil {
			return p
		}
	}
	return permFS{f}
}

type permFS struct{ fs FS }

func (p permFS) Lstat(path string) (Info, error) { return p.fs.Stat(path) }

func (p permFS) Open(path string) (perm.File, error) {
	info, err := p.fs.Stat(path)
	if err != nil {
		return nil, err
	}
	o := &opened{info: info}
	// A directory, a link or a special file is never read.
	if !info.Dir && info.Link == "" {
		if o.data, err = p.fs.ReadFile(path); err != nil {
			return nil, err
		}
	}
	return o, nil
}

type opened struct {
	info Info
	data []byte
}

func (o *opened) Read(b []byte) (int, error) {
	if len(o.data) == 0 {
		return 0, io.EOF
	}
	n := copy(b, o.data)
	o.data = o.data[n:]
	return n, nil
}
func (o *opened) Close() error        { return nil }
func (o *opened) Stat() (Info, error) { return o.info, nil }

func notExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
