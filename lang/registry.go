package lang

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// The source registry (PLAN, "Source registry"): every loaded file and every
// other origin of script text is listed once, and every definition, timer,
// process and variable keeps a small id of the place that made it. It is
// always on. A write costs one slice lookup and a 4-byte store; the place is
// worked out only the first time a statement writes.

// FileID names a registry entry. 0 is unknown.
type FileID uint32

// SiteID names a file and line. 0 is unknown. Ids stay valid for the life of
// the engine; there is one per distinct place, so their number is bounded by
// the text that was run.
type SiteID uint32

// FileKind says where a registry entry's text comes from.
type FileKind uint8

const (
	FileUnknown FileKind = iota
	FileBuiltin          // set by the engine itself
	FileDisk
	FileBundle
	FileMemory // supplied by the host's FS
	FileTyped  // a keyboard line
	FileHost   // a host, Lua or JS call
)

var fileKindNames = [...]string{"unknown", "builtin", "disk", "bundle", "memory", "typed", "host"}

func (k FileKind) String() string { return fileKindNames[k] }

// FileInfo is one registry entry.
type FileInfo struct {
	ID     FileID
	Name   string // path, or "<typed>", "<host>", "<host:origin>"
	Kind   FileKind
	Lane   string    // lane of the latest load or call
	Loads  int       // times a file was loaded; 0 for other entries
	Loaded time.Time // latest load
}

// Location is a place in a registered source. Line is 0 where there are none.
type Location struct {
	File string
	Kind FileKind
	Line int
}

func (l Location) String() string {
	if l.File == "" {
		return "?"
	}
	if l.Line == 0 {
		return l.File
	}
	return l.File + ":" + strconv.Itoa(l.Line)
}

type site struct {
	file FileID
	line int32
}

type fileKey struct {
	name string
	kind FileKind
}

type registry struct {
	files   []FileInfo // index is FileID; entry 0 is unknown
	byName  map[fileKey]FileID
	roots   []*Source // one shared Source per non-file entry
	sites   []site    // index is SiteID
	siteIDs map[site]SiteID
	builtin SiteID
}

func (r *registry) init() {
	r.files, r.sites, r.roots = make([]FileInfo, 1), make([]site, 1), make([]*Source, 1)
	r.byName, r.siteIDs = map[fileKey]FileID{}, map[site]SiteID{}
	r.builtin = r.siteOf(r.file("<builtin>", FileBuiltin), 0)
}

// file returns the id of an entry, adding it if new.
func (r *registry) file(name string, kind FileKind) FileID {
	k := fileKey{name, kind}
	id, ok := r.byName[k]
	if !ok {
		id = FileID(len(r.files))
		r.files = append(r.files, FileInfo{ID: id, Name: name, Kind: kind})
		r.roots = append(r.roots, nil)
		r.byName[k] = id
	}
	return id
}

func (r *registry) siteOf(f FileID, line int) SiteID {
	k := site{f, int32(line)}
	id, ok := r.siteIDs[k]
	if !ok {
		id = SiteID(len(r.sites))
		r.sites = append(r.sites, k)
		r.siteIDs[k] = id
	}
	return id
}

// siteAt resolves a position. Text made at run time takes the place of the
// statement that made it.
func (r *registry) siteAt(p Position) SiteID {
	for p.Source != nil && p.Source.Parent != nil {
		p = *p.Source.Parent
	}
	if p.Source == nil {
		return 0
	}
	return r.siteOf(p.Source.File, p.Line)
}

// callSource is the entry for text the host gives outside any file.
func (in *Interp) callSource() *Source {
	name, kind := "<host>", FileHost
	if s := in.source; s != nil {
		switch {
		case s.Channel == perm.Typed && s.Typed:
			name, kind = "<typed>", FileTyped
		case s.Origin != "":
			name = "<host:" + s.Origin + ">"
		case s.Channel != perm.Unknown:
			name = "<host:" + s.Channel.String() + ">"
		}
	}
	id := in.reg.file(name, kind)
	src := in.reg.roots[id]
	if src == nil {
		src = &Source{Name: name, File: id}
		in.reg.roots[id] = src
	}
	return src
}

// hostSite is the place recorded for a host, Lua or JS call.
func (in *Interp) hostSite() SiteID {
	s := in.callSource()
	line := 0
	if in.reg.files[s.File].Kind == FileTyped {
		line = 1
	}
	return in.reg.siteOf(s.File, line)
}

// site is the place of the running statement, or of the host call when no
// script is running.
func (in *Interp) site() SiteID {
	frames := in.ex.frames
	for i := len(frames) - 1; i >= 0; i-- {
		f := frames[i]
		if f.p == nil || f.p.nstmt == 0 || f.kind == fExpr {
			continue
		}
		if f.p.sites == nil {
			f.p.sites = make([]SiteID, f.p.nstmt)
		}
		s := f.p.sites[f.stmt]
		if s == 0 {
			s = in.reg.siteAt(f.p.smap.Position(f.p.stmtOff(f.stmt)))
			f.p.sites[f.stmt] = s
		}
		return s
	}
	return in.hostSite()
}

// Location describes a site.
func (in *Interp) Location(id SiteID) Location {
	if id == 0 || int(id) >= len(in.reg.sites) {
		return Location{}
	}
	s := in.reg.sites[id]
	f := in.reg.files[s.file]
	return Location{File: f.Name, Kind: f.Kind, Line: in.line(int(s.line))}
}

// Files lists the registry.
func (in *Interp) Files() []FileInfo { return slices.Clone(in.reg.files[1:]) }

// noteLoad registers a file that is about to run.
func (in *Interp) noteLoad(path string, who *perm.Principal) FileID {
	kind := FileMemory
	if k, ok := in.FS.(interface{ Kind(path string) FileKind }); ok {
		kind = k.Kind(path)
	} else if _, virtual := in.virtual(); !virtual {
		if _, disk := in.FS.(osFS); disk || in.Policy.FS != nil {
			kind = FileDisk
		}
	}
	if m, inner := in.bundleRef(path); m != nil && m.b.Has(inner) {
		kind = FileBundle
	}
	id := in.reg.file(path, kind)
	f := &in.reg.files[id]
	f.Loads, f.Loaded, f.Lane = f.Loads+1, in.Now(), in.Policy.LaneName(who)
	return id
}

// Item is one thing the engine holds, with where it came from.
type Item struct {
	Kind    string // "macro", "trigger", "hook", "binding", "variable", "process"
	Name    string // macro or variable name, "#n" for an unnamed macro, the pid of a process
	Defined Location
	Set     Location // variables: where last set
}

// VarLocation returns where a global was defined and where it was last set.
func (in *Interp) VarLocation(name string) (defined, set Location, ok bool) {
	c := in.lookupVar(name)
	if c == nil || !c.isSet {
		return Location{}, Location{}, false
	}
	return in.Location(c.def), in.Location(c.set), true
}

// MacroLocation returns where a macro was defined.
func (in *Interp) MacroLocation(m *Macro) Location { return in.Location(m.Site) }

func (m *Macro) kinds() []string {
	var k []string
	if m.isTrigger() {
		k = append(k, "trigger")
	}
	if m.spec.events != 0 || m.spec.user != "" {
		k = append(k, "hook")
	}
	if m.option('b') != "" || m.option('B') != "" {
		k = append(k, "binding")
	}
	if k == nil {
		k = []string{"macro"}
	}
	return k
}

// Items lists every macro, trigger, hook, binding, global variable and process
// with its place, for DevTools and hosts.
func (in *Interp) Items() []Item {
	var out []Item
	nums := make([]int, 0, len(in.numbered))
	for n := range in.numbered {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	for _, n := range nums {
		m := in.numbered[n]
		name := m.Name
		if name == "" {
			name = "#" + strconv.Itoa(n)
		}
		for _, k := range m.kinds() {
			out = append(out, Item{Kind: k, Name: name, Defined: in.Location(m.Site)})
		}
	}
	for _, name := range in.VarNames() {
		c := in.vars[name]
		out = append(out, Item{Kind: "variable", Name: name, Defined: in.Location(c.def), Set: in.Location(c.set)})
	}
	for _, p := range in.procs {
		out = append(out, Item{Kind: "process", Name: strconv.Itoa(p.PID), Defined: in.Location(p.Site)})
	}
	return out
}

// whence is /whence [-m|-v|-p] name: the script's view of the registry. It
// prints one line per thing of that name and returns the place of the first.
func (in *Interp) whence(c *Call) Value {
	kind, name := "", strings.TrimSpace(c.Args)
	if opt, rest, ok := strings.Cut(name, " "); ok && len(opt) == 2 && opt[0] == '-' {
		kind, name = opt[1:], strings.TrimSpace(rest)
	}
	who := c.f.who
	var first string
	show := func(what, text string, at SiteID) {
		where := in.Location(at).String()
		if first == "" {
			first = where
		}
		c.Out("% " + what + " " + text + ": " + where)
	}
	switch kind {
	case "", "m", "v", "p":
	default:
		return c.report("invalid option")
	}
	if kind == "" || kind == "m" {
		var m *Macro
		if n, ok := strings.CutPrefix(name, "#"); ok {
			num, _ := strconv.Atoi(n)
			if m = in.numbered[num]; m != nil && !in.visible(who, m) {
				m = nil
			}
		} else if m = in.lookup(in.cmds[strings.ToLower(name)], who); m != nil && !in.visible(who, m) {
			m = nil
		}
		if m != nil {
			show("macro", name, m.Site)
		}
	}
	if kind == "" || kind == "v" {
		if v := in.lookupVar(name); v != nil && v.exists() && in.mayRead(who, v) {
			if n := len(v.locals); n > 0 {
				show("variable", name+" defined", v.locals[n-1].def)
				show("variable", name+" set", v.locals[n-1].set)
			} else {
				show("variable", name+" defined", v.def)
				show("variable", name+" set", v.set)
			}
		}
	}
	if kind == "p" || kind == "" {
		if pid, err := strconv.Atoi(name); err == nil {
			if p := in.process(pid); p != nil && in.mayControl(who, p) {
				show("process", name, p.Site)
			}
		}
	}
	return Str(first)
}

func (in *Interp) visible(who *perm.Principal, m *Macro) bool {
	return in.sees(who, m)
}

// SetNextMacroNumber sets the number the next definition gets, for a host that
// numbers from where its own library leaves off.
func (in *Interp) SetNextMacroNumber(n int) { in.lastNum = max(n-1, in.lastNum) }

// Running is the place of the statement now running, for a host called by a
// script; false when no script runs.
func (in *Interp) Running() (Location, bool) {
	if len(in.ex.frames) == 0 {
		return Location{}, false
	}
	return in.Location(in.site()), true
}
