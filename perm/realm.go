package perm

import (
	"fmt"
	"slices"
	"strings"
)

// Realm identifies the set of lanes, grant holders and jails in p's chain. Code
// with different realms must not share mutable interpreter state: state planted
// by one would otherwise run with the authority of the other (LANE-04, -80).
// The key is only meaningful inside this process.
func (p *Principal) Realm() string {
	links := p.orUnknown().links
	keys := make([]string, len(links))
	for i, l := range links {
		keys[i] = fmt.Sprintf("%d:%p:%p", l.lane, l.unit, l.jail)
	}
	slices.Sort(keys)
	return strings.Join(keys, ",")
}
