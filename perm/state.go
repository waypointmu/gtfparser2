package perm

import "slices"

// What a saved state keeps of the policy. Only what narrows is kept: allowances
// and lane declarations are the start files' to make again, so that restoring
// never widens anything (LANE-83).

// Narrowing is what /restrict, /deny, /protect, /lockset, /lane -seal and
// /load -lib hold against code.
type Narrowing struct {
	Restriction int                      `json:"restriction,omitempty"`
	Origins     map[string]int           `json:"origins,omitempty"` // level of each named origin
	Denied      []SavedRule              `json:"denied,omitempty"`
	Commands    []SavedRule              `json:"commands,omitempty"`
	Protected   []SavedProtection        `json:"protected,omitempty"`
	Locked      map[string]SavedLockRule `json:"locked,omitempty"`
	Libs        map[string]int           `json:"libs,omitempty"`
	Sealed      bool                     `json:"sealed,omitempty"`
	Revoked     []string                 `json:"revoked,omitempty"` // refusals in the engine's own permission store
}

// SavedRule is one /deny: of a capability, or with -c of a command.
type SavedRule struct {
	Lane   string `json:"lane"`
	Setter int    `json:"setter"`
	Name   string `json:"name"`
}

// SavedProtection is one /protect rule.
type SavedProtection struct {
	Setter int    `json:"setter"`
	Below  int    `json:"below"`
	Level  Level  `json:"level"`
	Lib    string `json:"lib,omitempty"`
	Name   string `json:"name,omitempty"`
	Core   bool   `json:"core,omitempty"`
	Scope  int    `json:"scope"`
	By     string `json:"by,omitempty"`
}

// SavedLockRule is one /lockset.
type SavedLockRule struct {
	Setter  int  `json:"setter"`
	Tighten bool `json:"tighten,omitempty"`
}

// Narrowing is what is in force now.
func (pol *Policy) Narrowing() *Narrowing {
	n := &Narrowing{Restriction: pol.restriction, Sealed: pol.sealed, Origins: map[string]int{},
		Locked: map[string]SavedLockRule{}, Libs: map[string]int{}}
	for name, x := range pol.parties {
		if x.level > 0 {
			n.Origins[name] = x.level
		}
	}
	for _, r := range pol.rules {
		if r.deny {
			n.Denied = append(n.Denied, SavedRule{pol.lanes[r.target].name, r.setter, r.c.String()})
		}
	}
	for _, r := range pol.commands {
		n.Commands = append(n.Commands, SavedRule{pol.lanes[r.target].name, r.setter, r.name})
	}
	for _, r := range pol.protects {
		// Above user, a rule that opens is its start file's to make again.
		if r.level > Open || r.setter <= RankUser {
			n.Protected = append(n.Protected, SavedProtection{r.setter, r.below, r.level, r.lib, r.name, r.core, r.scope, r.by})
		}
	}
	for name, l := range pol.locks {
		n.Locked[name] = SavedLockRule{l.setter, l.tighten}
	}
	for lib, rank := range pol.libs {
		n.Libs[lib] = rank
	}
	// A host's own Gate keeps its answers itself.
	if store, ok := pol.Gate.(*Store); ok {
		for k, d := range store.m {
			if d == Deny {
				n.Revoked = append(n.Revoked, k)
			}
		}
		slices.Sort(n.Revoked)
	}
	return n
}

// Narrow adds a saved Narrowing to what the start files have set up. Nothing in
// force is loosened, and nothing is given the authority of the system lane.
func (pol *Policy) Narrow(n *Narrowing) {
	if n == nil {
		return
	}
	pol.Restrict(min(n.Restriction, 3))
	for origin, level := range n.Origins {
		pol.RestrictOrigin(origin, min(level, 3))
	}
	for _, s := range n.Denied {
		c, ok := parseCap(s.Name)
		if i := pol.laneIndex(s.Lane); i >= 0 && ok {
			if r := (capRule{target: i, setter: min(s.Setter, RankAdmin), c: c, deny: true}); !slices.Contains(pol.rules, r) {
				pol.rules = append(pol.rules, r)
			}
		}
	}
	for _, s := range n.Commands {
		if i := pol.laneIndex(s.Lane); i >= 0 {
			if r := (cmdRule{i, min(s.Setter, RankAdmin), s.Name}); !slices.Contains(pol.commands, r) {
				pol.commands = append(pol.commands, r)
			}
		}
	}
	for _, s := range n.Protected {
		setter := min(s.Setter, RankAdmin)
		if s.Level <= Open && setter > RankUser {
			continue
		}
		r := protectRule{setter: setter, below: min(s.Below, setter+1), level: min(s.Level, Private), lib: s.Lib,
			name: s.Name, core: s.Core, scope: s.Scope, by: s.By}
		// The last rule of the same reach decides: add only if it says otherwise.
		last := -1
		for i, o := range pol.protects {
			if o.setter == r.setter && o.below == r.below && o.lib == r.lib && o.name == r.name && o.core == r.core {
				last = i
			}
		}
		if last < 0 || pol.protects[last].level != r.level {
			pol.protects = append(pol.protects, r)
			pol.private = pol.private || r.level == Private
		}
	}
	for name, s := range n.Locked {
		l := lockRule{min(s.Setter, RankAdmin), s.Tighten}
		if old, ok := pol.locks[name]; ok && (old.setter > l.setter || old.setter == l.setter && !old.tighten) {
			continue
		}
		if pol.locks == nil {
			pol.locks = map[string]lockRule{}
		}
		pol.locks[name] = l
		pol.lockedByHigh = pol.lockedByHigh || l.setter >= RankAdmin
	}
	for lib, rank := range n.Libs {
		if pol.libs == nil {
			pol.libs = map[string]int{}
		}
		pol.libs[lib] = max(pol.libs[lib], min(rank, RankAdmin))
	}
	if len(n.Revoked) > 0 {
		if pol.Gate == nil {
			pol.Gate = &Store{}
		}
		if store, ok := pol.Gate.(*Store); ok {
			if store.m == nil {
				store.m = map[string]Decision{}
			}
			for _, k := range n.Revoked {
				store.m[k] = Deny
			}
		}
	}
	pol.sealed = pol.sealed || n.Sealed
	pol.gen++
	clear(pol.levels)
	clear(pol.guards)
}

// Origins are the named origins with a part in p, p's own first.
func (p *Principal) Origins() []string {
	p = p.orUnknown()
	var out []string
	if p.origin != "" {
		out = append(out, p.origin)
	}
	for _, x := range p.parties {
		if x.origin != p.origin {
			out = append(out, x.origin)
		}
	}
	return out
}

// WithOrigins is p with these origins' part in it too, as restored code had.
func (pol *Policy) WithOrigins(p *Principal, origins []string) *Principal {
	if len(origins) == 0 {
		return p
	}
	q := *p.orUnknown()
	var add []*party
	for _, o := range origins {
		add = append(add, pol.party(o))
	}
	q.parties = joinParties(q.parties, add)
	if q.origin == "" {
		q.origin = origins[0]
	}
	return &q
}
