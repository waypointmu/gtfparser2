package lang

// Unloading one script file with what it created. What a file created is what the source registry places
// in it, whenever it was created, and what the files it alone loaded created.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// UnloadReport is what an unload did.
type UnloadReport struct {
	Files     []string // unloaded
	Macros    int      // macros, triggers, hooks and bindings
	Processes int      // timers, quotes, waiting scripts and pending callbacks
	Variables int
	Streams   int
	Kept      []string // what another file has since changed, left as it is
}

func (r UnloadReport) String() string {
	return fmt.Sprintf("%d macros, %d processes, %d variables, %d streams", r.Macros, r.Processes, r.Variables, r.Streams)
}

// noteSource records, for a file about to run, who loaded it and with what rank.
func (in *Interp) noteSource(id FileID, who *perm.Principal) {
	parent := FileID(0)
	// With no script running it is the host that loads.
	if len(in.ex.frames) > 0 {
		s := in.site()
		f := in.reg.sites[s].file
		switch in.reg.files[f].Kind {
		case FileDisk, FileBundle, FileMemory:
			parent = f
		}
	}
	if in.add.parents == nil {
		in.add.parents, in.add.fileRanks = map[FileID]map[FileID]bool{}, map[FileID]int{}
	}
	if in.add.parents[id] == nil {
		in.add.parents[id] = map[FileID]bool{}
	}
	in.add.parents[id][parent] = true
	in.add.fileRanks[id] = who.SelfRank()
	if in.add.loaders == nil {
		in.add.loaders = map[FileID][]*perm.Principal{}
	}
	if !slices.ContainsFunc(in.add.loaders[id], func(l *perm.Principal) bool {
		return l.SelfRank() == who.SelfRank() && l.Covers(who) && who.Covers(l)
	}) {
		in.add.loaders[id] = append(in.add.loaders[id], who.Stored())
	}
}

// ownUnit marks a load with /require or -lib as a unit of its own, which the
// unload of its loader leaves in place.
func (in *Interp) ownUnit(path string) {
	if id := in.fileNamed(path); id != 0 {
		if in.add.parents[id] == nil {
			return
		}
		in.add.parents[id][0] = true
	}
}

// noteToken remembers which file made a /loaded mark.
func (in *Interp) noteToken(key string) {
	s := in.site()
	if s == 0 {
		return
	}
	if in.add.tokens == nil {
		in.add.tokens = map[string]FileID{}
	}
	in.add.tokens[key] = in.reg.sites[s].file
}

func (in *Interp) fileNamed(name string) FileID {
	name = in.bundleEntry(name)
	var want []string
	paths, _ := in.candidates(in.expandHome(name))
	for _, p := range paths {
		want = append(want, in.fileKey(p))
	}
	for _, f := range in.reg.files[1:] {
		switch f.Kind {
		case FileDisk, FileBundle, FileMemory:
			if f.Loads > 0 && (f.Name == name || slices.Contains(want, in.fileKey(f.Name))) {
				return f.ID
			}
		}
	}
	return 0
}

// Unload removes what the file created, with the authority of the source set
// with Do. Lines sent and files written stay done.
func (in *Interp) Unload(name string) (UnloadReport, error) {
	return in.unload(in.principal(), name)
}

func (in *Interp) unload(who *perm.Principal, name string) (r UnloadReport, err error) {
	if err := in.Policy.Check(who, "define"); err != nil {
		return r, err
	}
	root := in.fileNamed(name)
	if _, loaded := in.add.parents[root]; root == 0 || !loaded {
		return r, fmt.Errorf("%s: not loaded", name)
	}
	files := map[FileID]bool{root: true}
	for grew := true; grew; {
		grew = false
		for child, parents := range in.add.parents {
			own := !files[child]
			for p := range parents {
				own = own && files[p]
			}
			if own && len(parents) > 0 {
				files[child], grew = true, true
			}
		}
	}
	in1 := func(s SiteID) bool { return s != 0 && files[in.reg.sites[s].file] }

	// Everything is checked before anything is removed.
	higher := errors.New(name + ": belongs to a higher lane")
	// A jail or package takes away only what is its own, also at equal rank:
	// every load of the files and everything they made.
	other := errors.New(name + ": belongs to other code")
	for f := range files {
		if who.Rank() < in.add.fileRanks[f] {
			return r, higher
		}
		for _, l := range in.add.loaders[f] {
			if !who.Covers(l) {
				return r, other
			}
		}
	}
	for _, m := range in.Macros() {
		if in1(m.Site) && m.Principal.SelfRank() <= who.Rank() && !who.Covers(m.Principal) {
			return r, other
		}
	}
	for _, p := range in.procs {
		if in1(p.Site) && p.who.SelfRank() <= who.Rank() && !who.Covers(p.who) {
			return r, other
		}
	}
	for _, w := range in.add.done {
		if in1(w.site) && !who.Covers(w.who) {
			return r, other
		}
	}
	if in.async != nil {
		for _, t := range in.async.tasks {
			if !t.dead && in1(t.at) && !who.Covers(t.who) {
				return r, other
			}
		}
	}
	for _, s := range in.streams {
		if in1(s.site) && !who.Covers(s.who) {
			return r, other
		}
	}
	for _, c := range in.scopedCells {
		if c.scoped == nil {
			continue
		}
		for _, b := range c.scoped.m {
			if in1(b.set) && !who.Covers(b.owner) {
				return r, other
			}
		}
	}
	var macros []*Macro
	for _, m := range in.Macros() {
		if !in1(m.Site) {
			continue
		}
		if m.Principal.SelfRank() > who.Rank() || who.Jailed() && m.Principal.Jail() != who.Jail() {
			return r, higher
		}
		if err := in.Policy.CheckModify(who, m.def()); err != nil {
			return r, err
		}
		macros = append(macros, m)
	}
	var procs []*Process
	for _, p := range in.procs {
		if in1(p.Site) {
			if !in.mayControl(who, p) {
				return r, higher
			}
			procs = append(procs, p)
		}
	}

	// Pending callbacks first, so that removing a process does not fire one of
	// the file's own.
	before := len(in.add.done)
	in.add.done = slices.DeleteFunc(in.add.done, func(w *doneWait) bool { return in1(w.site) })
	r.Processes += before - len(in.add.done)
	r.Processes += in.cancelTasks(func(t *task) bool { return in1(t.at) })
	for _, p := range procs {
		in.removeProcess(p)
		r.Processes++
	}
	for _, m := range macros {
		in.remove(m)
		r.Macros++
	}
	in.cancelReads(func(t *typedRead) bool { return in1(t.site) })
	for n, s := range in.streams {
		if !in1(s.site) {
			continue
		}
		delete(in.streams, n)
		if s.w != nil {
			if err := s.w.Close(); err != nil {
				in.report("", "%s", err)
			}
		}
		in.streamClosed(n, s)
		r.Streams++
	}
	for _, v := range in.VarNames() {
		c := in.vars[v]
		if c.special != nil || c.hostOnly || v == "_loaded_libs" || v == "status_fields" {
			continue
		}
		switch created, changed := in1(c.def), in1(c.set); {
		case created && changed:
			if _, err := in.unset(who, c); err != nil {
				r.Kept = append(r.Kept, "variable "+v+": "+err.Error())
			} else {
				r.Variables++
			}
		case created || changed:
			r.Kept = append(r.Kept, "variable "+v)
		}
	}
	for _, c := range in.scopedCells {
		if c.scoped == nil {
			continue
		}
		for w, b := range c.scoped.m {
			if in1(b.set) {
				delete(c.scoped.m, w)
				r.Variables++
			}
		}
	}

	// The file, its jails and its load-once marks are forgotten.
	gone := map[string]bool{}
	for f := range files {
		info := in.reg.files[f]
		gone[in.fileKey(info.Name)] = true
		r.Files = append(r.Files, info.Name)
		in.dropOffers(info.Name)
		delete(in.add.parents, f)
		delete(in.add.fileRanks, f)
		delete(in.add.loaders, f)
	}
	slices.Sort(r.Files)
	for j, path := range in.ext.jailFiles {
		if gone[path] {
			in.UnloadJail(j)
		}
	}
	for key, f := range in.add.tokens {
		if files[f] {
			gone[key] = true
			delete(in.add.tokens, key)
		}
	}
	suffixGone := func(key string) bool {
		if i := strings.IndexByte(key, 0); i >= 0 {
			key = key[i+1:]
		}
		return gone[key]
	}
	for key := range in.ext.files {
		if suffixGone(key) {
			delete(in.ext.files, key)
		}
	}
	for key := range in.ext.loaded {
		if suffixGone(key) {
			delete(in.ext.loaded, key)
		}
	}
	in.ext.fileOrder = slices.DeleteFunc(in.ext.fileOrder, func(p string) bool { return gone[p] })
	if c := in.vars["_loaded_libs"]; c != nil && c.isSet {
		old := c.global.String()
		var kept []string
		for _, w := range strings.Fields(old) {
			if !gone[w] {
				kept = append(kept, w)
			}
		}
		if list := strings.Join(kept, " "); list != old {
			if err := in.setGlobal(nil, c, Str(list), in.site()); err != nil {
				in.report("", "%s", err)
			}
		}
	}
	return r, nil
}

// unloadCommand is /unload file.
func (in *Interp) unloadCommand(c *Call) Value {
	name := strings.TrimSpace(c.Args)
	if name == "" {
		return c.report("usage: /unload file")
	}
	r, err := in.unload(c.f.who, name)
	if err != nil {
		return c.report("%s", err)
	}
	c.Out("% Unloaded " + name + ": " + r.String() + ".")
	for _, k := range r.Kept {
		c.Out("% Kept " + k)
	}
	return Int(1)
}
