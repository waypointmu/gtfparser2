package perm

import (
	"slices"
	"strings"
)

// Jail confines code to one world and its grants (JAIL-01).
type Jail struct {
	World    string
	who      *Principal   // the authority its file ran with
	extended []capability // granted later (Extend)
	grants   []capability
	exposed  map[string]bool
	parent   *Jail
	unit     *Unit
	dead     bool
	stopped  bool // over its limits (JAIL-13)
}

// JailSpec is /load -jail [-world] [-grant] [-expose].
type JailSpec struct {
	World  string // the caller passes the current world when -world is absent
	Grants []string
	Expose []string
	Unit   *Unit // identity of the jailed script, for the permission store
}

// NewJail jails code that would otherwise run as code (from Load or Enter),
// on behalf of loader. The loader must hold every grant (GRANT-03, JAIL-11).
// It returns the principal to run the file with; the lane is unchanged.
func (pol *Policy) NewJail(loader, code *Principal, s JailSpec) (*Principal, *Jail, error) {
	loader, code = loader.orUnknown(), code.Stored()
	parent := loader.self.jail
	if s.World == "" {
		return nil, nil, pol.deny(loader, "a jail needs a world")
	}
	if loader.Jailed() && (parent == nil || parent.World != s.World) {
		return nil, nil, pol.deny(loader, "a jail cannot leave its world")
	}
	j := &Jail{World: s.World, parent: parent, unit: s.Unit, exposed: map[string]bool{}}
	for _, g := range s.Grants {
		c, ok := parseCap(g)
		if ok {
			c, ok = pol.normalize(c)
		}
		if !ok {
			return nil, nil, pol.deny(loader, "unknown permission %q", g)
		}
		// worlds:* is ignored inside a jail (JAIL-04), variables are never
		// written (JAIL-07).
		if c.base == "worlds" || strings.HasPrefix(c.base, "worlds:") || c.base == "var.write" {
			continue
		}
		if err := pol.Check(loader, c.String()); err != nil {
			return nil, nil, err
		}
		j.grants = append(j.grants, c)
	}
	for _, v := range s.Expose {
		if parent == nil || parent.exposed[v] {
			j.exposed[v] = true
		}
	}
	l := link{lane: code.self.lane, unit: s.Unit, jail: j}
	q := *loader
	q.links = append(append([]link(nil), loader.links...), l)
	q.self, q.selfRank = l, code.selfRank
	q.rank = min(loader.rank, code.rank)
	q.restricted, q.declares, q.typed, q.caller = true, false, nil, ""
	q.path, q.origin = code.path, code.origin
	q.parties = joinParties(loader.parties, code.parties)
	j.who = q.Stored()
	return &q, j, nil
}

// Unload kills the jail: everything it still holds is refused (JAIL-12).
func (j *Jail) Unload() { j.dead = true }

// Replaces reports that j takes the place of o when a file is loaded again:
// they are for the same world, inside the same jail.
func (j *Jail) Replaces(o *Jail) bool {
	return j.parent == o.parent && strings.EqualFold(j.World, o.World)
}

// Dead reports that the jail or a parent was unloaded.
func (j *Jail) Dead() bool {
	for ; j != nil; j = j.parent {
		if j.dead {
			return true
		}
	}
	return false
}

// Root is the outermost jail of a nest: limits are its (JAIL-13), so that a
// jail cannot get fresh ones by jailing again.
func (j *Jail) Root() *Jail {
	for j != nil && j.parent != nil {
		j = j.parent
	}
	return j
}

// Stop refuses the jail, and those inside it, everything until Resume.
func (j *Jail) Stop()   { j.stopped = true }
func (j *Jail) Resume() { j.stopped = false }

// Stopped reports that the jail or a parent is stopped.
func (j *Jail) Stopped() bool {
	for ; j != nil; j = j.parent {
		if j.stopped {
			return true
		}
	}
	return false
}

// RootJails appends the outermost jail of every jail in the call chain: what is
// done on a jail's behalf counts against it.
func (p *Principal) RootJails(to []*Jail) []*Jail {
	p = p.orUnknown()
	if !p.restricted {
		return to
	}
	for _, l := range p.links {
		if r := l.jail.Root(); r != nil && !slices.Contains(to, r) {
			to = append(to, r)
		}
	}
	return to
}

// Exposed reports whether the jail may read the global (JAIL-07). world_*
// variables of its own world are the engine's to provide, never the password.
func (j *Jail) Exposed(name string) bool { return j.exposed[name] }

func (pol *Policy) jailHolds(j *Jail, q capability) bool {
	if q.base == "var.write" || q.base == "worlds" || strings.HasPrefix(q.base, "worlds:") {
		return false
	}
	for ; j != nil; j = j.parent {
		if j.dead || j.stopped {
			return false
		}
		ok := false
		for _, g := range j.grants {
			if pol.covers(g, q, false) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
		k := GrantKey{World: j.World, LoaderGranted: true}
		if j.unit != nil {
			if j.unit.Package && neverPackage(q) {
				return false
			}
			k.Origin, k.Hash = j.unit.Origin, j.unit.Hash
		}
		if !pol.gate(k, q) {
			return false
		}
	}
	return true
}

// CheckWorld refuses naming another world from jailed or world-bound code
// (JAIL-03, JAIL-04, CAP-R3). "" means the own world. It applies to every
// command and function, also those needing no capability. Unconfined code
// passes here and still needs worlds:* capabilities.
func (pol *Policy) CheckWorld(p *Principal, world string) error {
	p = p.orUnknown()
	if !p.restricted {
		return nil
	}
	for _, l := range p.links {
		bad := l.jail != nil && (l.jail.Dead() || world != "" && world != l.jail.World)
		bad = bad || l.unit != nil && l.unit.Package && world != "" && world != l.unit.World
		if bad {
			return pol.refuse(p, &Refusal{Who: pol.Who(p), Cap: "worlds:all"})
		}
	}
	return nil
}

// CanCall applies jail privacy to a macro or variable (JAIL-06, JAIL-08,
// JAIL-14). owner is the definition's stored principal; lib: it is a built-in
// or belongs to a library; exported: a jail /export'ed it.
func CanCall(caller, owner *Principal, lib, exported bool) bool {
	c, o := caller.orUnknown().self.jail, owner.orUnknown().self.jail
	switch {
	case c == o:
		return true
	case o != nil:
		return exported && o.parent == c && !o.Dead()
	}
	return lib // c != nil: only libraries are visible from inside
}

// SameSelection reports whether two triggers or hooks compete for priority,
// fall-through and random choice (JAIL-09).
func SameSelection(a, b *Principal) bool { return a.Jail() == b.Jail() }

// BudgetKey groups resource budgets (LANE-84).
func (pol *Policy) BudgetKey(p *Principal) (lane string, jail *Jail) {
	return pol.LaneName(p), p.orUnknown().self.jail
}
