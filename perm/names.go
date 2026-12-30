package perm

import "strings"

// Level is a /protect level.
type Level int

const (
	Open Level = iota
	Hook
	Lock
	Private
)

var levelNames = []string{"open", "hook", "lock", "private"}

func (l Level) String() string {
	if l < Open || l > Private {
		return "private"
	}
	return levelNames[l]
}

// ParseLevel reads "lock" or "lock:user".
func ParseLevel(s string) (l Level, lane string, ok bool) {
	name, lane, colon := strings.Cut(s, ":")
	for i, n := range levelNames {
		if n == name {
			return Level(i), lane, !colon || lane != ""
		}
	}
	return Open, "", false
}

// What a lower lane may still do at a level.
func (l Level) CanSee() bool     { return l < Private } // see and call
func (l Level) CanShadow() bool  { return l <= Hook }   // define its own of the name
func (l Level) CanModify() bool  { return l == Open }   // edit, undefine, disable, rebind
func (l Level) CanCompete() bool { return l == Open }   // stop or outrank its triggers and hooks

// Protect scopes, most specific last.
const (
	scopeCore = iota
	scopeLib
	scopePattern
	scopeName
)

type protectRule struct {
	setter int // rank
	below  int // restricts ranks < below
	level  Level
	lib    string
	name   string // name or * pattern; "" whole scope
	core   bool
	scope  int
	by     string
}

// Target is what /protect names. With Name and Lib: that name within the lib.
type Target struct {
	Core bool
	Lib  string
	Name string
	// OwnerRank is the rank owning the named definition (0 if none).
	OwnerRank int
}

// Protect is /protect -l level[:lane] (LANE-50..54, LANE-59).
func (pol *Policy) Protect(p *Principal, level Level, lane string, t Target) error {
	p = p.orUnknown()
	r := protectRule{setter: p.rank, below: p.rank, level: level, core: t.Core, lib: t.Lib, name: t.Name, by: pol.LaneName(p)}
	if lane != "" {
		i := pol.laneIndex(lane)
		if i < 0 || pol.lanes[i].rank >= p.rank {
			return pol.deny(p, "%s may only protect against lanes below its own", pol.Who(p))
		}
		r.below = pol.lanes[i].rank + 1
	}
	switch {
	case t.Name != "":
		if t.OwnerRank > p.rank {
			return pol.deny(p, "%s does not own %s", pol.Who(p), t.Name)
		}
		r.scope = scopeName
		if strings.ContainsAny(t.Name, "*?") {
			r.scope = scopePattern
		}
	case t.Lib != "":
		r.scope = scopeLib
	case t.Core:
		r.scope = scopeCore
	default:
		return pol.deny(p, "nothing to protect")
	}
	pol.protects = append(pol.protects, r)
	pol.gen++
	clear(pol.levels)
	clear(pol.guards)
	pol.private = pol.private || level == Private
	return nil
}

// DeclareLib reserves a library name for the loader's lane (LANE-58, LANE-68).
// A lower lane is refused. dropped is true when an earlier lower claim lost the
// name: the engine must remove that claim's tag and warn.
func (pol *Policy) DeclareLib(p *Principal, lib string) (dropped bool, err error) {
	p = p.orUnknown()
	old, ok := pol.libs[lib]
	if ok && p.rank < old {
		return false, pol.refuse(p, &Refusal{Who: pol.Who(p), Name: "library " + lib, Lane: pol.rankName(old), Level: Lock})
	}
	if pol.libs == nil {
		pol.libs = map[string]int{}
	}
	pol.libs[lib] = p.rank
	return ok && p.rank > old, nil
}

func (pol *Policy) rankName(rank int) string {
	for _, l := range pol.lanes {
		if l.rank == rank {
			return l.name
		}
	}
	return Untrusted
}

// LoadProtect is /load -lib name -protect level[:lane] (LANE-65..69). Call it
// before the file runs: it covers each definition as it is made.
func (pol *Policy) LoadProtect(p *Principal, lib, spec string) error {
	if old, held := pol.libs[lib]; held && p.Rank() < old {
		_, err := pol.DeclareLib(p, lib)
		return err
	}
	level, lane, ok := ParseLevel(spec)
	if !ok || lib == "" {
		return pol.deny(p, "bad -protect %q", spec)
	}
	if err := pol.Protect(p, level, lane, Target{Lib: lib}); err != nil {
		return err
	}
	_, err := pol.DeclareLib(p, lib)
	return err
}

// Def describes a named thing for protection checks.
type Def struct {
	Name string
	Lib  string
	Core bool // built-in command or function
	// OwnerRank is the rank of whoever wrote the current definition. The
	// engine must set it; built-ins and declared libraries are also counted.
	OwnerRank int
}

// guard is the default that needs no rules: code below user may not replace or
// undefine a name owned by a higher lane, unless the owner or higher said
// /protect -l open for it.
func (pol *Policy) guard(p *Principal, d Def) error {
	rank := p.Rank()
	if rank >= RankUser {
		return nil
	}
	owner := d.OwnerRank
	if d.Core {
		owner = RankSystem
	}
	if d.Lib != "" {
		owner = max(owner, pol.libs[d.Lib])
	}
	if owner <= rank {
		return nil
	}
	for _, r := range pol.protects {
		if r.level == Open && r.setter >= owner && r.matches(rank, d) {
			return nil
		}
	}
	return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: d.Name, Lane: pol.rankName(owner), Level: Lock})
}

func (r *protectRule) matches(rank int, d Def) bool {
	return rank < r.below && (!r.core || d.Core) && (r.lib == "" || r.lib == d.Lib) &&
		(r.name == "" || globMatch(r.name, d.Name))
}

// Level is the protection of d against code of the given rank. Each protector
// rank speaks with its most specific rule; the strictest of those holds, so a
// lower lane can never loosen a higher lane's rule.
func (pol *Policy) Level(rank int, d Def) (Level, string) {
	if len(pol.protects) == 0 {
		return Open, ""
	}
	// Names are asked about on hot paths, and rules change rarely: keep the
	// answers until they do.
	k := levelKey{rank, d}
	if v, ok := pol.levels[k]; ok {
		return v.level, v.by
	}
	lv, by := pol.level(rank, d)
	if pol.levels == nil || len(pol.levels) >= maxCached {
		pol.levels = make(map[levelKey]levelValue)
	}
	pol.levels[k] = levelValue{lv, by}
	return lv, by
}

// Gen changes when protections do, for callers that keep an answer of Level.
func (pol *Policy) Gen() uint32 { return pol.gen }

const maxCached = 1 << 15

type levelKey struct {
	rank int
	d    Def
}

type levelValue struct {
	level Level
	by    string
}

func (pol *Policy) level(rank int, d Def) (Level, string) {
	type best struct {
		setter, spec int
		level        Level
		by           string
	}
	var buf [8]best
	b := buf[:0]
next:
	for _, r := range pol.protects {
		if !r.matches(rank, d) {
			continue
		}
		if !d.Core && d.OwnerRank > 0 && d.OwnerRank < r.below {
			continue
		}
		spec := r.scope * 4
		if r.lib != "" {
			spec += 2
		}
		if r.core {
			spec++
		}
		for i := range b {
			if b[i].setter == r.setter {
				if spec >= b[i].spec { // later rule replaces an equal one
					b[i] = best{r.setter, spec, r.level, r.by}
				}
				continue next
			}
		}
		b = append(b, best{r.setter, spec, r.level, r.by})
	}
	lv, by := Open, ""
	for _, x := range b {
		if x.level > lv {
			lv, by = x.level, x.by
		}
	}
	return lv, by
}

// CheckCall: may p see and call d? Visibility goes by who wrote the running
// code, so a library reaches its own private helpers; authority does not.
func (pol *Policy) CheckCall(p *Principal, d Def) error {
	if !pol.private {
		return nil
	}
	if lv, by := pol.Level(p.SelfRank(), d); !lv.CanSee() {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: d.Name, Lane: by, Level: lv})
	}
	return nil
}

// CheckModify: may p replace, edit, undefine, disable, purge or rebind the
// existing definition d? Protection goes by the lowest lane in the chain.
func (pol *Policy) CheckModify(p *Principal, d Def) error {
	if err := pol.guard(p, d); err != nil {
		return err
	}
	if lv, by := pol.Level(p.Rank(), d); !lv.CanModify() {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: d.Name, Lane: by, Level: lv})
	}
	return nil
}

// CheckShadow: may p define its own d.Name? Under hook it gets a separate
// definition; the engine keeps the protected one for higher code and /@name.
// A jail's definitions never replace outside names (JAIL-06), so the default
// guard does not apply to them.
func (pol *Policy) CheckShadow(p *Principal, d Def) error {
	if p.Jail() == nil {
		if err := pol.guard(p, d); err != nil {
			return err
		}
	}
	if lv, by := pol.Level(p.Rank(), d); !lv.CanShadow() {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: d.Name, Lane: by, Level: lv})
	}
	return nil
}

// Resolves reports whether code of p may bind a name to a definition written by
// defRank: system and admin code only reaches system and admin ones (LANE-13),
// whatever the rules.
func Resolves(p *Principal, defRank int) bool {
	self := p.SelfRank()
	return self <= RankUser || defRank >= min(self, RankAdmin)
}

type lockRule struct {
	setter  int
	tighten bool
}

// TightenOrder registers a variable's values from loosest to strictest.
func (pol *Policy) TightenOrder(name string, values ...string) {
	if pol.orders == nil {
		pol.orders = map[string][]string{}
	}
	pol.orders[name] = values
}

// Lockset is /lockset [-tighten] (LANE-55). The engine calls it, then sets the
// value.
func (pol *Policy) Lockset(p *Principal, name string, tighten bool) error {
	p = p.orUnknown()
	if old, ok := pol.locks[name]; ok && p.rank < old.setter {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: name, Lane: pol.rankName(old.setter), Level: Lock})
	}
	if lv, by := pol.Level(p.rank, Def{Name: name}); !lv.CanModify() {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: name, Lane: by, Level: lv})
	}
	if pol.locks == nil {
		pol.locks = map[string]lockRule{}
	}
	pol.locks[name] = lockRule{p.rank, tighten}
	pol.lockedByHigh = pol.lockedByHigh || p.rank >= RankAdmin
	return nil
}

// GuardsSet reports that CheckSet has a lock or protection to apply to name.
// While it is false CheckSet allows any change, so the caller need not format
// the old and new values for it.
func (pol *Policy) GuardsSet(name string) bool {
	if len(pol.protects) != 0 && pol.protectsVar(name) {
		return true
	}
	if len(pol.locks) == 0 {
		return false
	}
	_, ok := pol.locks[name]
	return ok
}

// protectsVar reports a protection that names the variable, remembered per name.
func (pol *Policy) protectsVar(name string) bool {
	if v, ok := pol.guards[name]; ok {
		return v
	}
	found := false
	for i := range pol.protects {
		// Rules on a whole library or the built-ins do not name variables.
		if r := &pol.protects[i]; r.name != "" && !r.core && r.lib == "" && globMatch(r.name, name) {
			found = true
			break
		}
	}
	if pol.guards == nil || len(pol.guards) >= maxCached {
		pol.guards = make(map[string]bool)
	}
	pol.guards[name] = found
	return found
}

// ComparesValues reports that CheckSet reads the old and new values of name: it
// is locked for tightening only. Without it they may be passed empty.
func (pol *Policy) ComparesValues(name string) bool {
	l, ok := pol.locks[name]
	return ok && l.tighten
}

// CheckSet must pass before a global is changed or unset, so a refused change
// never takes effect. unset is true for /unset. A variable the caller did not
// create also needs var.write:<name> (CAP-60).
func (pol *Policy) CheckSet(p *Principal, name string, old, new string, unset bool) error {
	p = p.orUnknown()
	l, ok := pol.locks[name]
	if ok && p.rank < l.setter {
		order := pol.orders[name]
		from, to := index(order, old), index(order, new)
		if unset || !l.tighten || from < 0 || to < from {
			return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: name, Lane: pol.rankName(l.setter), Level: Lock})
		}
	}
	if lv, by := pol.Level(p.rank, Def{Name: name}); !lv.CanModify() {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: name, Lane: by, Level: lv})
	}
	return nil
}

func index(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

// globMatch: * matches any run, including '/', ? one byte.
func globMatch(pat, s string) bool {
	var pi, si int
	star, mark := -1, 0
	for si < len(s) {
		switch {
		case pi < len(pat) && pat[pi] == '*':
			star, mark = pi, si
			pi++
		case pi < len(pat) && (pat[pi] == '?' || pat[pi] == s[si]):
			pi++
			si++
		case star >= 0:
			mark++
			pi, si = star+1, mark
		default:
			return false
		}
	}
	for pi < len(pat) && pat[pi] == '*' {
		pi++
	}
	return pi == len(pat)
}
