package perm

import "strings"

// Decision is a Gate answer. The zero value denies.
type Decision int

const (
	Deny Decision = iota
	Allow
	Ask
)

// Unit identifies a grant holder: a package, a paired peer or a jailed script.
type Unit struct {
	Origin  string // package id or script path
	Hash    string // content hash or signer (GRANT-02)
	World   string // the only world it may touch; "" none given
	Package bool   // GRANT-05 applies
	// WorldPackage gets the implicit capabilities of GRANT-06.
	WorldPackage bool
}

// GrantKey is what the permission store is keyed by (GRANT-02).
type GrantKey struct {
	Origin, Hash, World string
	// LoaderGranted: the capability is in the jail's -grant list.
	LoaderGranted bool
}

// Gate is implemented by the host over its permission store.
type Gate interface {
	Check(k GrantKey, capability string) Decision
	// Request asks the player; later Checks must reflect the answer.
	Request(k GrantKey, capability string)
}

type askKey struct {
	k GrantKey
	c string
}

type capRule struct {
	target int // lane index
	setter int // rank
	c      capability
	deny   bool
}

type cmdRule struct {
	target, setter int
	name           string
}

func (pol *Policy) ruleAuthority(p *Principal, lane string, allow bool) (int, error) {
	i := pol.laneIndex(lane)
	if i < 0 {
		return 0, pol.deny(p, "no lane %q", lane)
	}
	r := pol.lanes[i].rank
	if allow {
		if !p.declares || p.restricted || p.rank <= r {
			return 0, pol.deny(p, "%s may not allow anything to lane %s", pol.Who(p), lane)
		}
		return i, nil
	}
	own := pol.lanes[p.self.lane].rank == p.rank && p.self.lane == i
	if !own && p.rank <= r {
		return 0, pol.deny(p, "%s may not make rules about lane %s", pol.Who(p), lane)
	}
	return i, nil
}

// Deny is /deny lane cap... Nothing changes unless every name is valid.
func (pol *Policy) Deny(p *Principal, lane string, caps ...string) error {
	return pol.addRules(p.orUnknown(), lane, caps, true)
}

// Allow is /allow lane cap... (LANE-44).
func (pol *Policy) Allow(p *Principal, lane string, caps ...string) error {
	return pol.addRules(p.orUnknown(), lane, caps, false)
}

func (pol *Policy) addRules(p *Principal, lane string, caps []string, deny bool) error {
	i, err := pol.ruleAuthority(p, lane, !deny)
	if err != nil {
		return err
	}
	add := make([]capRule, 0, len(caps))
	for _, s := range caps {
		c, ok := parseCap(s)
		if ok {
			c, ok = pol.normalize(c)
		}
		if !ok {
			return pol.deny(p, "unknown permission %q", s)
		}
		add = append(add, capRule{target: i, setter: p.rank, c: c, deny: deny})
	}
	pol.rules = append(pol.rules, add...)
	return nil
}

// DenyCommand is /deny lane -c name... (LANE-47). Not a security boundary.
func (pol *Policy) DenyCommand(p *Principal, lane string, names ...string) error {
	p = p.orUnknown()
	i, err := pol.ruleAuthority(p, lane, false)
	if err != nil {
		return err
	}
	for _, n := range names {
		pol.commands = append(pol.commands, cmdRule{i, p.rank, n})
	}
	return nil
}

// CheckCommand refuses a built-in removed for any lane of the chain. name is
// the plain name, without / or @.
func (pol *Policy) CheckCommand(p *Principal, name string) error {
	if len(pol.commands) == 0 {
		return nil
	}
	p = p.orUnknown()
	for _, r := range pol.commands {
		if r.name != name {
			continue
		}
		for _, l := range p.links {
			if l.lane == r.target {
				return pol.refuse(p, &Refusal{Who: pol.Who(p), Cap: "command:" + name})
			}
		}
	}
	return nil
}

// verdict applies LANE-45 to one lane: 1 allowed by rule, -1 denied, 0 no rule.
func (pol *Policy) verdict(lane int, q capability) (int, int) {
	res, setter, spec := 0, -1, -1
	for _, r := range pol.rules {
		if r.target != lane || !pol.covers(r.c, q, r.deny) {
			continue
		}
		s := specificity(r.c)
		if r.setter > setter || r.setter == setter && (s > spec || s == spec && r.deny) {
			setter, spec = r.setter, s
			res = 1
			if r.deny {
				res = -1
			}
		}
	}
	return res, setter
}

// Check reports whether p may use the capability now. For paths, hosts and
// GMCP pass the scoped form ("fs:write:/abs/path", "net:host:port"): a scoped
// rule cannot match a bare request.
func (pol *Policy) Check(p *Principal, capName string) error {
	if level := pol.Restriction(p); level > 0 && RestrictDenies(level, capName) {
		return ErrRestricted
	}
	p = p.orUnknown()
	if !p.restricted && len(pol.rules) == 0 &&
		(!pol.guarded || !strings.HasPrefix(capName, "fs:write")) {
		return nil
	}
	q, ok := parseCap(capName)
	if ok {
		q, ok = pol.normalize(q)
	}
	if !ok || !pol.allowed(p, q) {
		return pol.refuse(p, &Refusal{Who: pol.Who(p), Cap: capName})
	}
	return nil
}

// CheckAll requires every capability (CAP-R1).
func (pol *Policy) CheckAll(p *Principal, caps ...string) error {
	for _, c := range caps {
		if err := pol.Check(p, c); err != nil {
			return err
		}
	}
	return nil
}

func (pol *Policy) allowed(p *Principal, q capability) bool {
	if q.base == "fs:write" && q.scope != "" && !pol.writableStart(p, q.scope) {
		return false
	}
	belowUser := false
	for _, l := range p.links {
		v, _ := pol.verdict(l.lane, q)
		if v < 0 {
			return false
		}
		if pol.lanes[l.lane].rank < RankUser {
			belowUser = true
			if v == 0 && l.unit == nil && l.jail == nil {
				return false
			}
		}
		if l.jail != nil && !pol.jailHolds(l.jail, q) {
			return false
		}
		if l.unit != nil && (l.jail == nil || l.jail.unit != l.unit) && !pol.unitHolds(l.unit, q) {
			return false
		}
	}
	// No grant or allowance takes code below user past what user may do.
	if belowUser {
		if v, _ := pol.verdict(idxUser, q); v < 0 {
			return false
		}
	}
	return true
}

func (pol *Policy) gate(k GrantKey, q capability) bool {
	if pol.Gate == nil {
		return false
	}
	c := q.String()
	switch pol.Gate.Check(k, c) {
	case Allow:
		return true
	case Ask:
		a := askKey{k, c}
		if !pol.asked[a] {
			if pol.asked == nil {
				pol.asked = map[askKey]bool{}
			}
			pol.asked[a] = true
			pol.Gate.Request(k, c)
		}
	}
	return false
}

func neverPackage(q capability) bool {
	switch q.base {
	case "process", "exec", "worlds", "worlds:read", "worlds:connect", "worlds:all", "session", "session:connect":
		return true
	}
	return false
}

func (pol *Policy) unitHolds(u *Unit, q capability) bool {
	if u.Package {
		if neverPackage(q) {
			return false
		}
		if u.WorldPackage && u.World != "" {
			switch q.base {
			case "store", "media", "ui:world", "send", "lines", "gmcp":
				return true
			}
		}
	}
	return pol.gate(GrantKey{Origin: u.Origin, Hash: u.Hash, World: u.World}, q)
}
