//go:build unix

package perm

import (
	"io/fs"
	"os"
	"syscall"
)

// OS is the real file system. Root and group 0 rank as system, the process's
// own user as user, anyone else as untrusted. UserRank and GroupRank, if set,
// replace that for other ids. POSIX ACL write grants show in the group bits on
// Linux; access lists on macOS are not seen.
type OS struct {
	UserRank  func(uid uint32) int
	GroupRank func(gid uint32) int
}

func (o OS) node(i fs.FileInfo) Node {
	n := Node{Dir: i.IsDir()}
	st, ok := i.Sys().(*syscall.Stat_t)
	if !ok {
		return n
	}
	switch {
	case o.UserRank != nil:
		n.Writers = o.UserRank(st.Uid)
	case st.Uid == 0:
		n.Writers = RankSystem
	case int(st.Uid) == os.Geteuid():
		n.Writers = RankUser
	}
	if i.Mode()&0o020 != 0 {
		g := RankUntrusted
		if o.GroupRank != nil {
			g = o.GroupRank(st.Gid)
		} else if st.Gid == 0 {
			g = RankSystem
		}
		n.Writers = min(n.Writers, g)
	}
	if i.Mode()&0o002 != 0 {
		n.Writers = RankUntrusted
	}
	return n
}

func (o OS) Lstat(p string) (Node, error) {
	i, err := os.Lstat(p)
	if err != nil {
		return Node{}, err
	}
	n := o.node(i)
	if i.Mode()&fs.ModeSymlink != 0 {
		n.Link, err = os.Readlink(p)
	}
	return n, err
}

// Open does not follow a final link and does not block on a FIFO.
func (o OS) Open(p string) (File, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return osFile{f, o}, nil
}

type osFile struct {
	*os.File
	o OS
}

func (f osFile) Stat() (Node, error) {
	i, err := f.File.Stat()
	if err != nil {
		return Node{}, err
	}
	n := f.o.node(i)
	if !i.Mode().IsRegular() {
		n.Dir = true
	}
	return n, nil
}
