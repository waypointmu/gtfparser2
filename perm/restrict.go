package perm

import (
	"errors"
	"slices"
)

// ErrRestricted refuses what Restrict has ruled out.
var ErrRestricted = errors.New("restricted")

// Restrict raises the restriction level for all code (RES-01, RES-02): 1
// shell, 2 file, 3 world. It is never lowered.
func (pol *Policy) Restrict(level int) { pol.restriction = max(pol.restriction, level) }

// A party is one origin the host has named, with a restriction level of its
// own (RES-03). Every principal carries the parties of its whole call chain,
// and so does everything it creates.
type party struct {
	origin string
	level  int
}

func (pol *Policy) party(origin string) *party {
	x := pol.parties[origin]
	if x == nil {
		if pol.parties == nil {
			pol.parties = map[string]*party{}
		}
		x = &party{origin: origin}
		pol.parties[origin] = x
	}
	return x
}

// RestrictOrigin raises the level of one origin, for the host.
func (pol *Policy) RestrictOrigin(origin string, level int) {
	x := pol.party(origin)
	x.level = max(x.level, level)
	pol.partied = pol.partied || x.level > 0
}

// LiftOrigin lowers the level of one origin to level, for the host alone: no
// script or command reaches it. It reports whether the level was higher. The
// level for everyone (Restrict) is never lowered.
func (pol *Policy) LiftOrigin(origin string, level int) bool {
	x := pol.parties[origin]
	level = max(level, 0)
	if x == nil || x.level <= level {
		return false
	}
	x.level = level
	pol.partied = false
	for _, y := range pol.parties {
		pol.partied = pol.partied || y.level > 0
	}
	return true
}

// OriginLevel is the level raised on one origin, 0 if none.
func (pol *Policy) OriginLevel(origin string) int {
	if x := pol.parties[origin]; x != nil {
		return x.level
	}
	return 0
}

// Restriction is the level in force for p: the strictest of the engine's and
// of every origin in p's chain.
func (pol *Policy) Restriction(p *Principal) int {
	level := pol.restriction
	if pol.partied && p != nil {
		for _, x := range p.parties {
			level = max(level, x.level)
		}
	}
	return level
}

// RestrictAs is /restrict run by p. Code of a named origin raises only that
// origin's level (RES-03); other code raises the level for everyone. It
// reports which it was.
func (pol *Policy) RestrictAs(p *Principal, level int) (own bool) {
	if !p.HasOrigin() {
		pol.Restrict(level)
		return false
	}
	for _, x := range p.parties {
		pol.RestrictOrigin(x.origin, level)
	}
	return true
}

// HasOrigin reports code that a named origin has a part in.
func (p *Principal) HasOrigin() bool { return p != nil && len(p.parties) > 0 }

func hasParties(all, some []*party) bool {
	for _, x := range some {
		if !slices.Contains(all, x) {
			return false
		}
	}
	return true
}

// joinParties is a plus what b adds; a itself when that is nothing.
func joinParties(a, b []*party) []*party {
	if hasParties(a, b) {
		return a
	}
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
