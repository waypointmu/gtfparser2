package vfs

import "errors"

// Extras a file system may give. The engine asks for them and does without
// when they are not there; middleware that embeds FS hides them unless it
// forwards them.

// Private is a file system that can restrict a file to its owner.
type Private interface{ MakePrivate(path string) error }

// DirMaker is a file system that has directories to make: path, and the ones
// above it that are missing, the owner's alone.
type DirMaker interface{ MakeDir(path string) error }

// makeDir is MakeDir of a layer under a middleware.
func makeDir(f FS, path string) error {
	if d, ok := f.(DirMaker); ok {
		return d.MakeDir(path)
	}
	return errors.ErrUnsupported
}
