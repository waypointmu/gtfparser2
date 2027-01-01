package engine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// Locations says where the engine finds files. All paths are names in the
// engine's file system (Seams.Files), so they mean the same on a virtual one.
// "~" at the start is Home. The zero value finds nothing but what a script
// names, relative to the file system's Getwd.
type Locations struct {
	// Home expands ~ while the script variable HOME is unset, and in the
	// paths below, which a script's HOME never moves.
	Home string
	// WorkDir is where relative names start; "" is the file system's Getwd.
	// /lcd changes it for the scripts.
	WorkDir string
	// LibDirs are searched in order for a relative name of /load and /require:
	// an earlier directory hides a later one, file by file (ENH-06).
	LibDirs []string
	// InstalledLibDir is what %TFLIBDIR names; "" is the first of LibDirs.
	InstalledLibDir string

	// LoadStartFiles runs these. Every file of SystemFiles and then of
	// AdminFiles that exists runs, in that lane, if its ownership passes
	// (LANE-20). Of UserFiles only the first that exists runs; one given as a
	// relative name is in the current directory, and runs as untrusted unless
	// only the user can write it (LANE-25).
	SystemFiles, AdminFiles, UserFiles []string
	// SafeStart leaves UserFiles unloaded; /script safe names what was left
	// out (DBG-54). System and admin files always run.
	SafeStart bool
}

// TerminalLocations are the places of a plain terminal program on this
// computer. They name no administrator or system file: an application that has
// them says which. An application changes what it likes and passes the result to
// WithLocations or Seams.Locations.
func TerminalLocations() Locations {
	home, _ := os.UserHomeDir()
	const installed = "/usr/local/share/gtfparser2/lib"
	return Locations{
		Home:            home,
		LibDirs:         []string{"~/.local/share/gtfparser2/lib", installed, "/usr/share/gtfparser2/lib"},
		InstalledLibDir: installed,
		// tf's order.
		UserFiles: []string{"~/.tfrc", "~/tfrc", "./.tfrc", "./tfrc"},
	}
}

// WithLocations sets where files are found. Unset fields leave what other
// options set.
func WithLocations(l Locations) Option {
	return func(e *Engine) {
		e.locations = l.clone()
		if l.Home != "" {
			e.in.Home = l.Home
		}
		if l.WorkDir != "" {
			e.in.WorkDir = l.WorkDir
		}
		if l.LibDirs != nil {
			e.in.LibDirs = slices.Clone(l.LibDirs)
		}
		if l.InstalledLibDir != "" {
			e.in.InstalledLibDir = l.InstalledLibDir
		}
	}
}

func (l Locations) clone() Locations {
	for _, s := range []*[]string{&l.LibDirs, &l.SystemFiles, &l.AdminFiles, &l.UserFiles} {
		*s = slices.Clone(*s)
	}
	return l
}

// SetLocations replaces where files are found, at any time: change what
// Locations returns and give it back, as when a library is installed or an
// override folder added. %TFLIBDIR follows unless a script has set it. Start
// files take effect at the next LoadStartFiles.
func (e *Engine) SetLocations(l Locations) {
	e.locations = l.clone()
	e.in.Home, e.in.WorkDir = l.Home, l.WorkDir
	e.in.Policy.Home = l.Home
	e.in.SetLibDirs(l.LibDirs, l.InstalledLibDir)
}

// LibDir is what %TFLIBDIR names, "" if nothing yet.
func (e *Engine) LibDir() string {
	v, _ := e.in.Var("TFLIBDIR")
	return v.String()
}

// Locations is what the engine was given, with the library directories now in
// force.
func (e *Engine) Locations() Locations {
	l := e.locations.clone()
	l.Home, l.WorkDir = e.in.Home, e.in.WorkDir
	l.LibDirs, l.InstalledLibDir = slices.Clone(e.in.LibDirs), e.in.InstalledLibDir
	return l
}

// LoadStartFiles runs the start files of Locations: system, administrator,
// then libraries (the application's choice of script library, run as a user
// file), then the person's own. The order is fixed, so that nothing of the
// person's runs before the administrator's rules (LANE-11). A missing file is
// skipped, a library excepted; the errors of the others are joined.
func (e *Engine) LoadStartFiles(libraries ...string) error {
	// Admin lanes need the ownership checks.
	if f, ok := e.in.FS.(vfs.FS); ok && e.in.Policy.FS == nil {
		e.in.Policy.FS = vfs.Perm(f)
	}
	var errs []error
	load := func(path string, ch perm.Channel) {
		errs = append(errs, e.LoadFile(path, Source{Channel: ch}))
	}
	for _, name := range e.locations.SystemFiles {
		if path, ok := e.startFile(name); ok {
			load(path, perm.SystemFile)
		}
	}
	for _, name := range e.locations.AdminFiles {
		if path, ok := e.startFile(name); ok {
			load(path, perm.AdminFile)
		}
	}
	for _, name := range libraries {
		errs = append(errs, e.LoadFile(name, Source{}))
	}
	for _, name := range e.locations.UserFiles {
		path, ok := e.startFile(name)
		if !ok {
			continue
		}
		if e.locations.SafeStart {
			e.in.SafeSkipped(path)
			break
		}
		here := !filepath.IsAbs(name) && name != "~" && !strings.HasPrefix(name, "~/")
		e.in.SetOwnerOnly(here)
		load(path, perm.UserFile)
		e.in.SetOwnerOnly(false)
		break
	}
	return errors.Join(errs...)
}

// startFile is the full path of a start file, and whether there is one.
func (e *Engine) startFile(name string) (string, bool) {
	p := name
	if name == "~" || strings.HasPrefix(name, "~/") {
		if e.in.Home == "" {
			return "", false
		}
		p = e.in.Home + name[1:]
	}
	if !filepath.IsAbs(p) {
		dir := e.in.WorkDir
		if f, ok := e.in.FS.(vfs.FS); ok && dir == "" {
			dir, _ = f.Getwd()
		}
		p = filepath.Join("/", dir, p)
	}
	var err error
	if f, ok := e.in.FS.(vfs.FS); ok {
		var r string
		if r, err = f.Resolve(p); err == nil {
			if r, err = vfs.Real(f, r); err == nil {
				_, err = f.Stat(r)
			}
		}
	} else {
		_, err = e.in.FS.ReadFile(p)
	}
	return p, !errors.Is(err, fs.ErrNotExist)
}
