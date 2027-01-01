package lang

// Where names lead. Every path the engine uses is made here, so that nothing
// goes past the file system the application gave (vfs).
//
// A name is: ~ expanded (HOME, else Interp.Home), put under the /lcd
// directory, else Interp.WorkDir, else the file system's Getwd, rewritten by
// the file system's Resolve, checked, and used. A relative name of /load and
// /require that does not start with "." is also tried in each of LibDirs, in
// order: an earlier directory hides a later one, file by file. From a file of
// one of them, the directories come before the current one (fromLibrary).

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// SetFS gives the engine its file system. With a complete one (vfs.FS) other
// than the disk, the permission layer reads through it too, so that no check
// or load goes past it. With one that cannot say who may write a file, the
// permission layer is given none, and a loaded file runs no higher than user.
func (in *Interp) SetFS(f FS) {
	if f == nil {
		return
	}
	in.FS = f
	switch v := f.(type) {
	case vfs.Disk:
	case vfs.FS:
		in.Policy.FS = vfs.Perm(v)
	default:
		in.Policy.FS = nil
	}
}

// virtual is the file system if it is a complete one other than the plain
// disk. The disk is given names as scripts wrote them.
func (in *Interp) virtual() (vfs.FS, bool) {
	if _, disk := in.FS.(vfs.Disk); disk {
		return nil, false
	}
	v, ok := in.FS.(vfs.FS)
	return v, ok
}

// cwd is where relative names start.
func (in *Interp) cwd() string {
	if in.ext.dir != "" {
		return in.ext.dir
	}
	if in.WorkDir != "" {
		return in.ownPath(in.WorkDir)
	}
	// The process's directory costs two stats, and only the host moves it: it
	// is asked once a run. A host's own FS is asked every time.
	_, disk := in.FS.(vfs.Disk)
	if disk && in.nest > 0 && in.wd != "" {
		return in.wd
	}
	if v, ok := in.FS.(interface{ Getwd() (string, error) }); ok {
		if d, err := v.Getwd(); err == nil {
			if disk {
				in.wd = d
			}
			return d
		}
	}
	return "/"
}

// ownPath expands ~ in a directory the application gave: its Home comes
// first, so that a script's HOME does not move the library.
func (in *Interp) ownPath(p string) string {
	if in.Home != "" && (p == "~" || strings.HasPrefix(p, "~/")) {
		return in.Home + p[1:]
	}
	return in.expandHome(p)
}

// SetLibDirs changes the library directories and which of them %TFLIBDIR
// names, at any time. A value a script gave %TFLIBDIR stays.
func (in *Interp) SetLibDirs(dirs []string, installed string) {
	in.LibDirs, in.InstalledLibDir = slices.Clone(dirs), installed
	c := in.varCell("TFLIBDIR")
	if c.isSet && c.global.String() != in.tflib {
		return
	}
	dir := installed
	if dir == "" && len(dirs) > 0 {
		dir = dirs[0]
	}
	if dir == "" && !c.isSet {
		return
	}
	in.tflib = in.ownPath(dir)
	in.setGlobal(nil, c, Str(in.tflib), 0)
}

// abs is p made absolute, for the rules and records.
func (in *Interp) abs(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(in.cwd(), p)
}

// rewrite is what the file system is given for p, a name already expanded and
// put in its directory.
func (in *Interp) rewrite(p string) (string, error) {
	v, ok := in.virtual()
	if !ok {
		return p, nil
	}
	return v.Resolve(in.abs(p))
}

// locate is the path a script's name means.
func (in *Interp) locate(name string) (string, error) {
	return in.rewrite(in.inDir(in.expandHome(name)))
}

// realPath is filepath.EvalSymlinks. During a run the directory's own
// resolution is kept, as each step of a path is a stat and a load asks for
// the same folders many times; the last step is looked at every time. A
// shell command forgets what was kept.
func (in *Interp) realPath(d vfs.Disk, a string) (string, error) {
	dir, base := filepath.Split(a)
	if in.nest == 0 || base == "" || dir == a {
		return filepath.EvalSymlinks(a)
	}
	real, ok := in.dirs[dir]
	if !ok {
		var err error
		if real, err = filepath.EvalSymlinks(filepath.Clean(dir)); err != nil {
			return "", err
		}
		if in.dirs == nil {
			in.dirs = map[string]string{}
		}
		in.dirs[dir] = real
	}
	p := filepath.Join(real, base)
	info, err := d.Stat(p)
	if err != nil {
		return "", err
	}
	if info.Link != "" {
		return filepath.EvalSymlinks(p)
	}
	return p, nil
}

// fileKey is a file's full path with symbolic links resolved, which is what
// the records of loaded files keep (ENH-05). A bundle's name stays.
func (in *Interp) fileKey(p string) string {
	if in.isBundleName(p) {
		return p
	}
	a := in.abs(p)
	switch f := in.FS.(type) {
	case vfs.Disk:
		if r, err := in.realPath(f, a); err == nil {
			return r
		}
	case vfs.FS:
		if r, err := f.Resolve(a); err == nil {
			a = r
		}
		if r, err := vfs.Real(f, a); err == nil {
			return r
		}
	}
	return a
}

// SetOwnerOnly makes the next loads follow the rule for ./.tfrc: the file is
// user code only if nobody else can write it, else untrusted (LANE-25).
func (in *Interp) SetOwnerOnly(on bool) { in.ownerOnly = on }
