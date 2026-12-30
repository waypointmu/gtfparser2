package perm

import "fmt"

type laneDef struct {
	name    string
	rank    int
	globs   []string
	sources []Channel
}

const (
	idxSystem = iota
	idxAdmin
	idxUser
	idxUntrusted
)

// LaneSpec is one /lane declaration.
type LaneSpec struct {
	Name    string
	Rank    int
	Globs   []string  // -p: real paths that get this lane
	Sources []Channel // -source=
}

// Policy holds the lane table and all rules. Use New.
type Policy struct {
	// Gate is the host's permission store, asked for jailed and packaged code.
	// Nil denies for those.
	Gate Gate
	// FS is used to resolve links in paths and by Load. Nil: paths are only
	// cleaned lexically (web without links).
	FS FileSystem
	// Home expands a leading ~ in rule paths.
	Home string
	// FoldCase makes deny and write-protection matching ignore letter case.
	// Set it where the file system does.
	FoldCase bool
	// Abort makes an unsafe system or admin file fatal (D-06).
	Abort bool
	// OnRefuse, if set, receives every refusal and warning, for the log.
	OnRefuse func(p *Principal, err error)

	lanes       []laneDef
	sealed      bool
	rules       []capRule
	commands    []cmdRule
	protects    []protectRule
	locks       map[string]lockRule
	orders      map[string][]string
	libs        map[string]int
	autoload    []autoload
	skipped     []Skipped
	restriction int // /restrict
	parties     map[string]*party
	partied     bool // some origin has a level of its own
	guarded     bool // some start file or lane glob restricts writes
	asked       map[askKey]bool

	private      bool // some protection hides names
	gen          uint32
	levels       map[levelKey]levelValue // answers of Level
	guards       map[string]bool         // variables a protection names
	lockedByHigh bool                    // admin or higher has used /lockset
}

// New returns a policy with the built-in lanes and no rules.
func New() *Policy {
	return &Policy{lanes: []laneDef{
		{name: System, rank: RankSystem},
		{name: Admin, rank: RankAdmin},
		{name: User, rank: RankUser},
		{name: Untrusted, rank: RankUntrusted},
	}}
}

func (pol *Policy) laneIndex(name string) int {
	if name == "userland" {
		name = User
	}
	for i, l := range pol.lanes {
		if l.name == name {
			return i
		}
	}
	return -1
}

func (pol *Policy) refuse(p *Principal, r *Refusal) error {
	if pol.OnRefuse != nil {
		pol.OnRefuse(p, r)
	}
	return r
}

func (pol *Policy) deny(p *Principal, format string, a ...any) error {
	return pol.refuse(p, &Refusal{Who: pol.Who(p), Why: fmt.Sprintf(format, a...)})
}

// Who names a principal in messages: origin, else path, else its lowest lane.
func (pol *Policy) Who(p *Principal) string {
	p = p.orUnknown()
	if p.origin != "" {
		return p.origin
	}
	if p.path != "" {
		return p.path
	}
	return pol.LaneName(p)
}

// LaneName is the lowest lane in the chain.
func (pol *Policy) LaneName(p *Principal) string {
	p = p.orUnknown()
	for _, l := range p.links {
		if pol.lanes[l.lane].rank == p.rank {
			return pol.lanes[l.lane].name
		}
	}
	return Untrusted
}

// SelfLane is the lane of whoever wrote the running code (/lane -w).
func (pol *Policy) SelfLane(p *Principal) string { return pol.lanes[p.orUnknown().self.lane].name }

// Define declares a lane or adds globs and sources to one (LANE-10).
func (pol *Policy) Define(p *Principal, s LaneSpec) error {
	p = p.orUnknown()
	if pol.sealed {
		return pol.deny(p, "lane declarations are sealed")
	}
	if !p.declares || p.restricted || p.rank < RankAdmin {
		return pol.deny(p, "%s may not declare lanes", pol.Who(p))
	}
	if s.Name == "userland" {
		s.Name = User
	}
	if s.Name == "" || s.Rank < RankUntrusted || s.Rank > p.rank {
		return pol.deny(p, "bad lane %q or rank %d", s.Name, s.Rank)
	}
	i := pol.laneIndex(s.Name)
	if i >= 0 && pol.lanes[i].rank != s.Rank {
		return pol.deny(p, "the rank of lane %s cannot change", s.Name)
	}
	for _, c := range s.Sources {
		// A -source assignment may lower a channel, or raise it only to a
		// lane that is still below user.
		if c <= Unknown || c >= numChannels || (s.Rank >= RankUser && s.Rank > pol.lanes[defaultLane(c)].rank) {
			return pol.deny(p, "source %s cannot be given lane %s", c, s.Name)
		}
	}
	if i < 0 {
		i = len(pol.lanes)
		pol.lanes = append(pol.lanes, laneDef{name: s.Name, rank: s.Rank})
	}
	l := &pol.lanes[i]
	for _, g := range s.Globs {
		l.globs = append(l.globs, pol.realGlob(g))
		pol.guarded = true
	}
	l.sources = append(l.sources, s.Sources...)
	return nil
}

// Seal ends lane declarations for everyone (LANE-14).
func (pol *Policy) Seal(p *Principal) error {
	p = p.orUnknown()
	if !p.declares || p.restricted || p.rank < RankAdmin {
		return pol.deny(p, "%s may not seal lanes", pol.Who(p))
	}
	pol.sealed = true
	return nil
}

func (pol *Policy) Sealed() bool { return pol.sealed }

// LaneInfo is one row of /lane.
type LaneInfo struct {
	Name    string
	Rank    int
	Globs   []string
	Sources []Channel
}

func (pol *Policy) Lanes() []LaneInfo {
	out := make([]LaneInfo, len(pol.lanes))
	for i, l := range pol.lanes {
		out[i] = LaneInfo{l.name, l.rank, append([]string(nil), l.globs...), append([]Channel(nil), l.sources...)}
	}
	return out
}

// Skipped lists files not run, with reasons (LANE-23, LANE-71).
func (pol *Policy) Skipped() []Skipped { return append([]Skipped(nil), pol.skipped...) }

func defaultLane(c Channel) int {
	switch c {
	case Builtin, SystemFile:
		return idxSystem
	case PolicyRules, AdminFile:
		return idxAdmin
	case UserFile, Typed, Paste, Upload, Editor, Console, PageOwn:
		return idxUser
	}
	return idxUntrusted
}

// channelLane applies -source assignments; the lowest assigned rank wins.
func (pol *Policy) channelLane(c Channel) int {
	best := -1
	for i, l := range pol.lanes {
		for _, s := range l.sources {
			if s == c && (best < 0 || l.rank < pol.lanes[best].rank) {
				best = i
			}
		}
	}
	if best < 0 {
		return defaultLane(c)
	}
	return best
}

func (pol *Policy) principal(lane int, u *Unit, j *Jail) *Principal {
	l := link{lane: lane, unit: u, jail: j}
	r := pol.lanes[lane].rank
	p := &Principal{links: []link{l}, self: l, rank: r, selfRank: r}
	p.restricted = r < RankUser || u != nil || j != nil
	return p
}

// Enter gives the authority for a text from the host (LANE-03, LANE-30..39).
// Code calling back into the engine while a script runs must combine the result
// with the running principal through Call.
//
// SystemFile and AdminFile here give a lane without file checks; a host that
// reads a real file uses Load instead.
func (pol *Policy) Enter(s Source) *Principal {
	c := s.Channel
	if c < 0 || c >= numChannels {
		c = Unknown
	}
	lane := pol.channelLane(c)
	switch c {
	case Menu:
		if s.From != nil {
			q := *s.From.Stored()
			q.declares = false
			return &q
		}
	case Restore, Import, Sync:
		lane = idxUntrusted
		if i := pol.laneIndex(s.Recorded); i >= 0 {
			lane = i
			if pol.lanes[i].rank > RankUser {
				lane = idxUser
			}
		}
	}
	u := s.Unit
	p := pol.principal(lane, u, nil)
	p.origin, p.path = s.Origin, s.Path
	if p.origin == "" && u != nil {
		p.origin = u.Origin
	}
	if p.origin != "" {
		p.parties = []*party{pol.party(p.origin)}
	}
	p.declares = c.declaring() && p.rank >= RankAdmin
	if c == Typed && s.Typed {
		t := true
		p.typed = &t
	}
	return p
}

// CheckExport must pass before /protect -export: only code holding at least the
// definition's authority may export it, or exporting would raise the caller.
func (pol *Policy) CheckExport(p, owner *Principal, name string) error {
	p, owner = p.orUnknown(), owner.orUnknown()
	if p.rank < owner.rank || p.self.jail != owner.self.jail || p.restricted && !owner.restricted {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: name, Lane: pol.LaneName(owner), Level: Lock})
	}
	return nil
}

// CallExported is the authority for a command its owner exported (LANE-40).
// From a lower lane the body runs with the owner's authority; a jailed caller
// needs command:<name>. Otherwise it is an ordinary call.
func (pol *Policy) CallExported(caller, owner *Principal, name string) (*Principal, error) {
	caller, owner = caller.orUnknown(), owner.Stored()
	if caller.Jailed() {
		if err := pol.Check(caller, "command:"+name); err != nil {
			return nil, err
		}
	}
	if caller.rank >= owner.rank {
		return Call(caller, owner), nil
	}
	q := *owner
	q.parties = joinParties(q.parties, caller.parties)
	q.caller = pol.LaneName(caller)
	q.typed = caller.typed
	return &q, nil
}
