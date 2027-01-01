package lang

// Library bundles (docs/specification/core/33-bundle-format.md). A mounted bundle's files are
// named library:path, and that name is what errors, the source registry,
// /loaded and /unload use. A bundled file runs no higher than whoever supplied
// the bundle, and no higher than its caller.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

const maxBundles = 64

type mounted struct {
	b      *bundle.Bundle
	who    *perm.Principal   // the supplier
	disk   string            // the .gtfx file; "" if the host gave the bytes
	sum    [sha256.Size]byte // of that file
	search bool              // relative names from outside find its files
	// loaded: a script or the person loaded the file, so its files answer
	// relative names the disk has not.
	loaded bool
	// vouched lets stored code run unverified. Only MountVouchedBundle sets
	// it (and compileAll builds): never a script, never a file it names.
	vouched bool

	units    map[string]*codeUnit // compiled files loaded
	syms     *symbolFile
	symsRead bool
	mapPath  string // of the symbol file of one on disk
}

type bundleState struct {
	mounts map[string]*mounted
	order  []string // names, first mounted first
}

// MountBundle makes a bundle's files loadable as name:path. src is who
// supplies it and sets its lane. With search, a relative name given to /load
// or /require anywhere finds its files too, ahead of the disk, as for a
// library that ships with the application. Nothing is run: load name:entry,
// which is returned.
//
// Macro bodies of a compiled bundle are compiled from their text, so what runs
// is what /list shows; the stored code is ignored.
func (in *Interp) MountBundle(b *bundle.Bundle, src perm.Source, search bool) (entry string, err error) {
	return in.mountHost(&mounted{b: b, who: in.Policy.Enter(src).Stored(), search: search})
}

// MountVouchedBundle is MountBundle for a compiled bundle whose stored code the
// host vouches for (CB-11): that code runs without being compared with the
// text, so a wrong one can do other than what /list, /savedef and the debugger
// show, with the authority of src. A stripped bundle runs no other way. Give it
// only bytes that no user and no script can write, such as those built into the
// application or checked against its own signature. src must be above the user
// lane.
func (in *Interp) MountVouchedBundle(b *bundle.Bundle, src perm.Source, search bool) (entry string, err error) {
	who := in.Policy.Enter(src).Stored()
	if who.Rank() <= perm.RankUser {
		return "", errors.New("only a supplier above the user lane can vouch for a bundle")
	}
	return in.mountHost(&mounted{b: b, who: who, search: search, vouched: true})
}

func (in *Interp) mountHost(m *mounted) (string, error) {
	man := m.b.Manifest()
	if err := in.mount(m); err != nil {
		return "", err
	}
	return man.Name + ":" + man.Entry, nil
}

// mount adds a bundle, or replaces the one of its name, which takes at least
// that one's lane.
func (in *Interp) mount(m *mounted) error {
	man := m.b.Manifest()
	switch old := in.bundles.mounts[man.Name]; {
	case m.b.InstructionSet() != 0 && m.b.InstructionSet() != InstructionSet:
		return fmt.Errorf("bundle %s has code of instruction set %d, and this engine runs %d: build it again from its source",
			man.Name, m.b.InstructionSet(), InstructionSet)
	case len(man.Requires) > 0:
		// No optional feature exists yet.
		return fmt.Errorf("bundle %s needs %s", man.Name, strings.Join(man.Requires, ", "))
	case m.who.Jailed():
		return errors.New("a jail cannot load a bundle")
	case old != nil && m.who.Rank() < old.who.Rank():
		return fmt.Errorf("bundle %s belongs to a higher lane", man.Name)
	case old != nil:
		m.search = m.search || old.search && m.who.Rank() == old.who.Rank()
	case len(in.bundles.order) >= maxBundles:
		return errors.New("too many bundles")
	default:
		if in.bundles.mounts == nil {
			in.bundles.mounts = map[string]*mounted{}
		}
		in.bundles.order = append(in.bundles.order, man.Name)
	}
	in.bundles.mounts[man.Name] = m
	return nil
}

// BundleInfo describes a mounted bundle.
type BundleInfo struct {
	Name, Version, Entry, Path, Lane string
}

// Bundles lists the mounted bundles.
func (in *Interp) Bundles() []BundleInfo {
	var out []BundleInfo
	for _, name := range in.bundles.order {
		m := in.bundles.mounts[name]
		man := m.b.Manifest()
		out = append(out, BundleInfo{name, man.Version, man.Entry, m.disk, in.Policy.LaneName(m.who)})
	}
	return out
}

// BundleSource is the text of a bundled file, named as errors name it, for a
// debugger to show.
func (in *Interp) BundleSource(name string) ([]byte, error) {
	if m, inner := in.bundleRef(name); m != nil && m.b.Compiled(inner) {
		u, err := in.unit(m, inner)
		if err != nil {
			return nil, err
		}
		if text, ok := u.source(); ok {
			return []byte(text), nil
		}
	} else if m != nil {
		return m.b.Source(inner)
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// bundleRef splits name:path for a mounted name.
func (in *Interp) bundleRef(s string) (*mounted, string) {
	name, inner, ok := strings.Cut(s, ":")
	if !ok {
		return nil, ""
	}
	return in.bundles.mounts[name], inner
}

// isBundleName reports a name of the form library:path that is no file, so it
// is not to be made into an absolute path.
func (in *Interp) isBundleName(p string) bool {
	name, inner, ok := strings.Cut(p, ":")
	if !ok || bundle.CheckName(name) != nil || bundle.CheckPath(inner) != nil {
		return false
	}
	if v, ok := in.FS.(vfs.FS); ok {
		_, err := v.Stat(in.abs(p))
		return err != nil
	}
	return in.bundles.mounts[name] != nil
}

// runningBundle is the bundle that holds the running statement.
func (in *Interp) runningBundle() *mounted {
	if len(in.ex.frames) == 0 {
		return nil
	}
	at := in.Location(in.site())
	if at.Kind != FileBundle {
		return nil
	}
	m, _ := in.bundleRef(at.File)
	return m
}

// open finds a script file, in a bundle or through openFile.
func (in *Interp) open(name string, caller *perm.Principal) (file, error) {
	fl, err := in.find(name, caller)
	// A .gtfx larger than a script file may be is not expected here.
	if compileAll && err == nil && fl.unit == nil && len(fl.data) <= bundle.MaxFileSize {
		return in.compiledForm(fl)
	}
	return fl, err
}

func (in *Interp) find(name string, caller *perm.Principal) (file, error) {
	if strings.HasSuffix(strings.ToLower(name), ".gtfx") {
		return in.openBundle(name, caller)
	}
	if len(in.bundles.order) == 0 {
		return in.openFile(name, caller)
	}
	from := in.runningBundle()
	if m, inner := in.bundleRef(name); m != nil {
		return in.openInner(m, inner, caller, m == from)
	}
	rel := name
	// A library may name its own files under %TFLIBDIR.
	if from != nil {
		if dir, ok := in.Var("TFLIBDIR"); ok && dir.String() != "" {
			if r, ok := strings.CutPrefix(rel, strings.TrimSuffix(dir.String(), "/")+"/"); ok {
				rel = r
			}
		}
	}
	// A name starting "/", "~" or "." asks for the disk.
	if rel == "" || strings.ContainsRune("/~.", rune(rel[0])) {
		return in.openFile(name, caller)
	}
	rel = path.Clean(rel)
	if from != nil && from.b.Has(rel) {
		return in.openInner(from, rel, caller, true)
	}
	// Ahead of the disk, what the application mounted for that.
	if m := in.holder(rel, caller, func(m *mounted) bool { return m.search }); m != nil {
		return in.openInner(m, rel, caller, false)
	}
	fl, err := in.openFile(name, caller)
	// After it, the packages that were loaded: a file on disk wins.
	if errors.Is(err, fs.ErrNotExist) {
		if m := in.holder(rel, caller, func(m *mounted) bool { return m.loaded }); m != nil {
			return in.openInner(m, rel, caller, false)
		}
	}
	return fl, err
}

// holder is the first mounted bundle, of those wanted, with a file the caller
// may find by this name from outside.
func (in *Interp) holder(name string, caller *perm.Principal, wanted func(*mounted) bool) *mounted {
	for _, n := range in.bundles.order {
		m := in.bundles.mounts[n]
		// Code above user finds nothing of a lower lane (LANE-13).
		high := caller != nil && caller.Rank() > perm.RankUser && m.who.Rank() < caller.Rank()
		if wanted(m) && !high && m.b.Has(name) {
			return m
		}
	}
	return nil
}

// openInner reads one file of a mounted bundle. own says the caller's code is
// from the same bundle; other code needs to be allowed to read it.
func (in *Interp) openInner(m *mounted, inner string, caller *perm.Principal, own bool) (file, error) {
	full := m.b.Manifest().Name + ":" + inner
	who := m.who
	if caller != nil {
		if !own {
			at := m.disk
			if at == "" {
				at = "/" + full
			}
			if err := in.Policy.Check(caller, "fs:read:"+at); err != nil {
				return file{}, err
			}
		}
		who = perm.Call(caller, m.who)
	}
	if m.b.Compiled(inner) {
		u, err := in.unit(m, inner)
		if err != nil {
			return file{}, err
		}
		return file{path: full, who: who, unit: u}, nil
	}
	data, err := m.b.Source(inner)
	if err != nil {
		return file{}, err
	}
	return file{path: full, data: data, who: who}, nil
}

// openBundle mounts a .gtfx file and gives its entry file. The file itself is
// found and checked as any script is, which gives the bundle its lane.
func (in *Interp) openBundle(name string, caller *perm.Principal) (file, error) {
	fl, err := in.openFile(name, caller)
	if err != nil {
		return fl, err
	}
	b, err := bundle.Parse(fl.data)
	if err != nil {
		return file{}, err
	}
	man := b.Manifest()
	sum := sha256.Sum256(fl.data)
	// The same bytes again keep their mount, so a lower lane may run a
	// library a higher one loaded.
	if old := in.bundles.mounts[man.Name]; old != nil && old.sum == sum && fl.who.Rank() <= old.who.Rank() {
		return in.openInner(old, man.Entry, fl.who, true)
	}
	m := &mounted{b: b, who: fl.who.Stored(), disk: in.fileKey(fl.path), sum: sum, mapPath: in.abs(fl.path) + ".map", loaded: true}
	if err := in.mount(m); err != nil {
		return file{}, err
	}
	return in.openInner(m, man.Entry, nil, true)
}

// bundleEntry turns the path of a mounted .gtfx file into the name of its
// entry file, so /unload takes either.
func (in *Interp) bundleEntry(name string) string {
	if !strings.HasSuffix(strings.ToLower(name), ".gtfx") {
		return name
	}
	paths, _ := in.candidates(in.expandHome(name))
	for _, n := range in.bundles.order {
		m := in.bundles.mounts[n]
		if m.disk != "" && slices.ContainsFunc(paths, func(p string) bool { return in.fileKey(p) == m.disk }) {
			return n + ":" + m.b.Manifest().Entry
		}
	}
	return name
}
