package perm

import (
	"errors"
	"io/fs"
	"syscall"
)

var errNotExist error = syscall.ENOENT // as the disk words it

func isNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
