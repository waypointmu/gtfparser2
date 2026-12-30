package perm

// What the engine needs on top of the rules: whether any exist, what a lane is
// told, variables and libraries, and a permission store for hosts without one.

import (
	"slices"
	"strconv"
	"strings"
)

// HasRules reports that system, admin or policy code has made a lane rule or
// protection (LANE-03).
func (pol *Policy) HasRules() bool {
	if pol.sealed || pol.guarded || len(pol.lanes) > 4 {
		return true
	}
	high := func(rank int) bool { return rank >= RankAdmin }
	return slices.ContainsFunc(pol.rules, func(r capRule) bool { return high(r.setter) }) ||
		slices.ContainsFunc(pol.commands, func(r cmdRule) bool { return high(r.setter) }) ||
		slices.ContainsFunc(pol.protects, func(r protectRule) bool { return high(r.setter) }) ||
		pol.lockedByHigh
}

// Protected reports that any protection exists.
func (pol *Policy) Protected() bool { return len(pol.protects) > 0 }

// HasPrivate reports that some rule hides names.
func (pol *Policy) HasPrivate() bool { return pol.private }

// HiddenBelow is the rank below which a variable of a name and library cannot
// be read (LANE-57); 0 if every lane may.
func (pol *Policy) HiddenBelow(name, lib string) int {
	n := 0
	for _, r := range pol.protects {
		if r.level == Private && !r.core && (r.lib == "" || r.lib == lib) && (r.name != "" || r.lib != "") &&
			(r.name == "" || globMatch(r.name, name)) {
			n = max(n, r.below)
		}
	}
	return n
}

// LibRank is the rank that reserved a library name, or 0.
func (pol *Policy) LibRank(lib string) int { return pol.libs[lib] }

// CheckSetLib refuses a change to a variable a locked library created
// (LANE-52). hook protection does not reach variables.
func (pol *Policy) CheckSetLib(p *Principal, name, lib string) error {
	p = p.orUnknown()
	if lv, by := pol.Level(p.rank, Def{Name: name, Lib: lib, OwnerRank: pol.libs[lib]}); !lv.CanModify() && lv > Hook {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Name: name, Lane: by, Level: lv})
	}
	return nil
}

// DescribeRules lists the capability rules and removed commands of a lane.
func (pol *Policy) DescribeRules(lane string) (rank int, out []string, ok bool) {
	i := pol.laneIndex(lane)
	if i < 0 {
		return 0, nil, false
	}
	for _, r := range pol.rules {
		if r.target != i {
			continue
		}
		verb := "allow "
		if r.deny {
			verb = "deny "
		}
		out = append(out, verb+r.c.String()+" (set by rank "+strconv.Itoa(r.setter)+")")
	}
	for _, r := range pol.commands {
		if r.target == i {
			out = append(out, "deny -c "+r.name+" (set by rank "+strconv.Itoa(r.setter)+")")
		}
	}
	return pol.lanes[i].rank, out, true
}

// RankName is the lane of a rank.
func (pol *Policy) RankName(rank int) string { return pol.rankName(rank) }

// Declares reports code from a channel that may declare and allow (LANE-10).
func (p *Principal) Declares() bool {
	q := p.orUnknown()
	return q.declares && !q.restricted && q.rank >= RankAdmin
}

// Restricted reports that some part of the chain is below user, packaged or
// jailed.
func (p *Principal) Restricted() bool { return p.orUnknown().restricted }

// Unit is the grant holder of the running code, or nil.
func (p *Principal) Unit() *Unit { return p.orUnknown().self.unit }

// Granter is a Gate that /grant can write to.
type Granter interface {
	Gate
	Grant(k GrantKey, capability string, allow bool)
}

// Store is the in-memory permission store used when the host has none. It
// allows what a jail's loader granted and what /grant added.
type Store struct {
	m map[string]Decision
}

func storeKey(k GrantKey, capability string) string {
	return strings.Join([]string{k.Origin, k.Hash, k.World, capability}, "\x00")
}

func (s *Store) Check(k GrantKey, capability string) Decision {
	if d, ok := s.m[storeKey(k, capability)]; ok {
		return d
	}
	if k.LoaderGranted {
		return Allow
	}
	return Deny
}

func (s *Store) Request(GrantKey, string) {}

// Grant records an answer; allow false revokes (LANE-81).
func (s *Store) Grant(k GrantKey, capability string, allow bool) {
	if s.m == nil {
		s.m = map[string]Decision{}
	}
	d := Deny
	if allow {
		d = Allow
	}
	s.m[storeKey(k, capability)] = d
}

// Extend adds what the player granted later to a jail that runs the script
// (GRANT-01). Its parents and the loader's lane still limit it, and a jail
// never gets other worlds or variable writes (JAIL-04, JAIL-07).
func (pol *Policy) Extend(j *Jail, k GrantKey, capName string) {
	c, ok := parseCap(capName)
	if ok {
		c, ok = pol.normalize(c)
	}
	if !ok || c.base == "var.write" || c.base == "worlds" || strings.HasPrefix(c.base, "worlds:") {
		return
	}
	if j.unit != nil && j.unit.Origin == k.Origin && j.unit.Hash == k.Hash && j.unit.World == k.World {
		j.grants = append(j.grants, c)
		j.extended = append(j.extended, c)
	}
}
