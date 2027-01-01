package lang

// Loading a file on first use. The library's /autoload is script; what script
// cannot do is here. A stand-in is a macro whose whole body is
// "/@loadcall <file>". Running it
//   - loads the file with the authority of the stand-in's definer, not the
//     caller's (a script could only load with the lower of the two),
//   - keeps the macros that others have defined in the meantime (/def has no
//     "if absent"), and
//   - goes on, in the same frame, as the macro of that name the file defined,
//     so it gets the same parameters and is a command or a function as it was
//     called (a script can neither tell which nor pass its parameters on
//     unsplit).

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

const standInBody = "/@loadcall "

// standIn is the file a stand-in names. The name is literal: one with a
// substitution in it would let a caller choose the file.
func standIn(m *Macro) (file string, ok bool) {
	file, ok = strings.CutPrefix(m.Body, standInBody)
	return file, ok && file != "" && !strings.ContainsAny(file, "%$\\")
}

// autoRef is one file some stand-in names: beside is where the file beside its
// declarer would be, lib the declarer's library.
type autoRef struct{ beside, lib string }

// noteStandIn records that a file is loaded on demand, so that loading it, on
// demand or by name, keeps what others defined.
func (in *Interp) noteStandIn(m *Macro, name string) {
	if in.autoFiles == nil {
		in.autoFiles = map[string][]autoRef{}
	}
	r := autoRef{in.beside(m, name), m.lib}
	base := baseName(name)
	if !slices.Contains(in.autoFiles[base], r) {
		in.autoFiles[base] = append(in.autoFiles[base], r)
	}
}

// onDemand reports that the file at path is one a stand-in names, and the
// library it belongs to. A file of the same name elsewhere is not, unless the
// declarer has none beside it.
func (in *Interp) onDemand(path string) (lib string, ok bool) {
	for _, r := range in.autoFiles[baseName(path)] {
		if r.beside != "" && in.fileKey(r.beside) != in.fileKey(path) {
			if _, err := in.open(r.beside, nil); err == nil {
				continue
			}
		}
		return r.lib, true
	}
	return "", false
}

func baseName(p string) string {
	if _, inner, ok := strings.Cut(p, ":"); ok {
		p = inner
	}
	return filepath.Base(p)
}

// beside is name next to the file that defined m, or "".
func (in *Interp) beside(m *Macro, name string) string {
	if strings.ContainsAny(name, ":") || filepath.IsAbs(name) || strings.HasPrefix(name, "~") {
		return ""
	}
	at := in.Location(m.Site).File
	if filepath.IsAbs(at) {
		return filepath.Join(filepath.Dir(at), name)
	}
	if in.isBundleName(at) {
		lib, inner, _ := strings.Cut(at, ":")
		return lib + ":" + path.Join(path.Dir(inner), name)
	}
	return ""
}

// keeping is the load now running if it is of an on-demand file, or of one
// such a file loads.
func (in *Interp) keeping() *loading {
	for i := len(in.ex.frames) - 1; i >= 0; i-- {
		if l := in.ex.frames[i].load; l != nil {
			if l.keep {
				return l
			}
			return nil
		}
	}
	return nil
}

// dropStandIns removes the stand-ins with this body: their file is loaded, or
// cannot be, so a failure is said once.
func (in *Interp) dropStandIns(body string) {
	var gone []*Macro
	for _, m := range in.numbered {
		if m.Body == body {
			gone = append(gone, m)
		}
	}
	slices.SortFunc(gone, func(a, b *Macro) int { return a.Num - b.Num })
	for _, m := range gone {
		in.remove(m)
	}
}

// openBeside opens a stand-in's file: beside the file that made the stand-in
// first, so that the directory the caller is in does not choose it.
func (in *Interp) openBeside(m *Macro, name string, who *perm.Principal) (file, error) {
	if beside := in.beside(m, name); beside != "" {
		if fl, err := in.open(beside, who); err == nil {
			return fl, nil
		}
	}
	return in.open(name, who)
}

// loadCall is /@loadcall file.
func (in *Interp) loadCall(c *Call) Value {
	f := c.f
	if f.kind != fMacro || f.name == "" {
		return c.err("only the body of a macro can use it")
	}
	cell := in.cmds[strings.ToLower(f.name)]
	m := in.lookup(cell, f.who)
	if m == nil || m.proto != f.p {
		return c.err("%s is not the running macro", f.name)
	}
	name, ok := standIn(m)
	if !ok || strings.TrimSpace(c.Args) != name {
		return c.err("the body must be /@loadcall <file> and no more")
	}
	body, lib, who := m.Body, m.lib, m.Principal.Stored()
	if in.restricted(who, 2) {
		return c.err("%s", errRestricted)
	}
	fl, err := in.openBeside(m, name, who)
	if err != nil {
		in.dropStandIns(body)
		return c.err("%s", loadError(name, err))
	}
	in.entry(fl.who, func() {
		p := in.pushLoad(fl, rCmd, true)
		p.load.keep = true
		p.lib = lib
	})
	caller := in.entryWho
	if n := len(in.ex.frames); n > 1 && n-2 >= in.floor {
		caller = in.ex.frames[n-2].who
	}
	next := in.lookup(cell, caller)
	missing := next == nil
	if !missing {
		_, missing = standIn(next)
	}
	if missing {
		in.dropStandIns(body)
		return c.err("%s did not define %s", name, f.name)
	}
	if err := in.Policy.CheckCall(caller, next.def()); err != nil {
		return c.err("%s", err)
	}
	run := perm.Call(caller, next.Principal)
	if next.exported {
		if run, err = in.Policy.CallExported(caller, next.Principal, next.Name); err != nil {
			return c.err("%s", err)
		}
	}
	p, err := in.macroProto(next)
	if err != nil {
		return c.err("%s", err)
	}
	// Go on as that macro, in this frame.
	old := f.who
	f.p, f.pc, f.stmt, f.name, f.who, f.lib = p, 0, 0, next.Name, run, next.lib
	if old != run {
		in.cross(f, old, run)
	}
	next.used[usedName]++
	c.done = true
	return Value{}
}
