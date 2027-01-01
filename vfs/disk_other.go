//go:build !unix

package vfs

import (
	"io/fs"
	"os"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Disk is the real file system, the engine's default. Ownership cannot be told
// here, so no file of it ranks above untrusted in the ownership checks.
type Disk struct{}

// Stat is lstat.
func (Disk) Stat(p string) (Info, error) {
	i, err := os.Lstat(p)
	if err != nil {
		return Info{}, err
	}
	n := Info{Dir: i.IsDir()}
	if i.Mode()&fs.ModeSymlink != 0 {
		n.Link, err = os.Readlink(p)
	}
	return n, err
}

func (Disk) permFS() perm.FileSystem { return nil }
