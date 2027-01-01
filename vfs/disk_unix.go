//go:build unix

package vfs

import "github.com/waypointmu/gtfparser2/v2/perm"

// Disk is the real file system, the engine's default. Ownership says how user
// and group ids rank; the zero value is perm.OS's default.
type Disk struct{ Ownership perm.OS }

// Stat is lstat with the ownership rank.
func (d Disk) Stat(p string) (Info, error) { return d.Ownership.Lstat(p) }

func (d Disk) permFS() perm.FileSystem { return d.Ownership }
