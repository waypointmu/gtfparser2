package perm

import (
	"maps"
	"slices"
	"strings"
)

// A saved jail comes back with what it had and no more: its grants are checked
// against its loader again, and one the start files have made already is
// narrowed to what both allow (JAIL-16, JAIL-17).

// SavedJail is a jail as saved state holds it.
type SavedJail struct {
	World    string   `json:"world"`
	Grants   []string `json:"grants,omitempty"`
	Extended []string `json:"extended,omitempty"` // those granted after it was made
	Expose   []string `json:"expose,omitempty"`
	Unit     *Unit    `json:"unit,omitempty"`
	Lane     string   `json:"lane"`  // of the file
	Floor    string   `json:"floor"` // the lowest lane that had a part in loading it
	Origins  []string `json:"origins,omitempty"`
}

// Parent is the jail this one is inside, or nil.
func (j *Jail) Parent() *Jail { return j.parent }

// Principal is the authority the jail's file ran with.
func (j *Jail) Principal() *Principal { return j.who }

// Hash is the content hash of the file the jail was made for.
func (j *Jail) Hash() string {
	if j.unit == nil {
		return ""
	}
	return j.unit.Hash
}

// Confinement is the jail p runs in. ok is false if p cannot be made again from
// that jail and a lane: something else has a part in it.
func (p *Principal) Confinement() (j *Jail, ok bool) {
	p = p.orUnknown()
	j = p.self.jail
	inside := map[*Jail]bool{}
	units := map[*Unit]bool{}
	for x := j; x != nil; x = x.parent {
		inside[x], units[x.unit] = true, true
	}
	for _, l := range p.links {
		if l.jail != nil && !inside[l.jail] || l.unit != nil && l.unit.Package && !units[l.unit] {
			return j, false
		}
	}
	return j, true
}

// Save is the jail as state holds it; ok is false for one that cannot be made
// again as it is.
func (pol *Policy) Save(j *Jail) (s SavedJail, ok bool) {
	if j.who == nil || j.Dead() {
		return s, false
	}
	if _, ok := j.who.Confinement(); !ok {
		return s, false
	}
	s = SavedJail{World: j.World, Unit: j.unit, Lane: pol.lanes[j.who.self.lane].name, Floor: pol.LaneName(j.who),
		Origins: j.who.Origins(), Expose: slices.Sorted(maps.Keys(j.exposed))}
	for _, c := range j.grants {
		s.Grants = append(s.Grants, c.String())
	}
	for _, c := range j.extended {
		s.Extended = append(s.Extended, c.String())
	}
	return s, true
}

// held are the names that are grants a jail made by loader may have.
func (pol *Policy) held(loader *Principal, names []string) (out []capability) {
	for _, name := range names {
		c, ok := parseCap(name)
		if ok {
			c, ok = pol.normalize(c)
		}
		if ok && c.base != "worlds" && !strings.HasPrefix(c.base, "worlds:") && c.base != "var.write" &&
			pol.Check(loader, c.String()) == nil {
			out = append(out, c)
		}
	}
	return out
}

// loader is who loads a restored jail: its parent's code, or a restored entry
// of the lane that loaded it, never above user.
func (pol *Policy) loader(parent *Jail, floor string) *Principal {
	if parent != nil {
		return parent.who
	}
	if floor == Admin || floor == System {
		floor = User
	}
	return pol.Enter(Source{Channel: Restore, Recorded: floor})
}

// RestoreJail makes a saved jail again, inside parent.
func (pol *Policy) RestoreJail(parent *Jail, s SavedJail) *Jail {
	from := pol.loader(parent, s.Floor)
	lane := pol.Enter(Source{Channel: Restore, Recorded: s.Lane}).self.lane
	j := &Jail{World: s.World, parent: parent, unit: s.Unit, exposed: map[string]bool{},
		grants: pol.held(from, s.Grants), extended: pol.held(from, s.Extended)}
	for _, v := range s.Expose {
		if parent == nil || parent.exposed[v] {
			j.exposed[v] = true
		}
	}
	l := link{lane: lane, unit: s.Unit, jail: j}
	q := *from
	q.links = append(append([]link(nil), from.links...), l)
	q.self, q.selfRank = l, pol.lanes[lane].rank
	q.rank = min(from.rank, q.selfRank)
	q.restricted, q.declares, q.typed, q.caller = true, false, nil, ""
	j.who = pol.WithOrigins(&q, s.Origins)
	return j
}

// NarrowJail holds a jail the start files made to what the saved one of the
// same file allowed too. What was granted to the saved one later comes back.
func (pol *Policy) NarrowJail(j *Jail, s SavedJail) {
	from := pol.loader(j.parent, s.Floor)
	saved := pol.held(from, s.Grants)
	covered := func(by []capability, c capability) bool {
		return slices.ContainsFunc(by, func(g capability) bool { return pol.covers(g, c, false) })
	}
	var both []capability
	add := func(c capability) {
		if !slices.Contains(both, c) {
			both = append(both, c)
		}
	}
	for _, c := range j.grants {
		if covered(saved, c) {
			add(c)
		}
	}
	for _, c := range saved {
		if covered(j.grants, c) {
			add(c)
		}
	}
	for _, c := range pol.held(from, s.Extended) {
		add(c)
		if !slices.Contains(j.extended, c) {
			j.extended = append(j.extended, c)
		}
	}
	j.grants = both
	maps.DeleteFunc(j.exposed, func(v string, _ bool) bool { return !slices.Contains(s.Expose, v) })
	pol.gen++
}
