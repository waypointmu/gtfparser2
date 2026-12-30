// Package perm decides what a piece of script code may do: its lane (how far it
// is trusted), its jail (which world it lives in) and its grants (which
// capabilities it holds). See docs/specification/core/security-lanes.md.
//
// How the engine uses it:
//   - Host input: Policy.Enter(Source) gives the Principal to run the text with.
//   - Files: Policy.Load checks the file and gives its Principal and bytes.
//   - Every definition, trigger, timer, process stores Principal.Stored().
//   - Running a stored body: Call(current, stored) or Policy.CallExported.
//   - Before an action: Policy.Check(p, "send").
//
// A nil *Principal is unknown code: untrusted, no grants.
// A Policy is not safe for concurrent use.
package perm

import "slices"

// Built-in lane names and ranks (LANE-01).
const (
	System    = "system"
	Admin     = "admin"
	User      = "user"
	Untrusted = "untrusted"

	RankSystem    = 100
	RankAdmin     = 80
	RankUser      = 20
	RankUntrusted = 0
)

// Channel is the way the host got a text (LANE-03). The zero value is unknown.
type Channel int

const (
	Unknown Channel = iota
	Builtin
	PolicyRules // "policy"
	SystemFile
	AdminFile
	UserFile
	Typed
	Paste
	Upload
	Editor
	Console
	Menu
	Package
	Download
	Link
	Page
	PageOwn // the deployment's own page script (D-05)
	Server
	Peer
	Remote
	Restore
	Import
	Sync
	numChannels
)

var channelNames = [numChannels]string{"unknown", "builtin", "policy", "system", "admin", "userfile",
	"typed", "paste", "upload", "editor", "console", "menu", "package", "download", "link", "page",
	"pagescript", "server", "peer", "remote", "restore", "import", "sync"}

func (c Channel) String() string {
	if c < 0 || c >= numChannels {
		return channelNames[0]
	}
	return channelNames[c]
}

// ParseChannel maps a -source= name. ok is false for names not in the list.
func ParseChannel(s string) (Channel, bool) {
	for i, n := range channelNames {
		if i != 0 && n == s {
			return Channel(i), true
		}
	}
	return Unknown, false
}

// declaring reports channels that may declare lanes and /allow (LANE-10).
func (c Channel) declaring() bool {
	return c == Builtin || c == PolicyRules || c == SystemFile || c == AdminFile
}

// Source describes one text a host runs.
type Source struct {
	Channel Channel
	Origin  string     // package id, peer name, ...; used in messages
	Path    string     // informational; files go through Policy.Load
	Typed   bool       // a real keyboard line; honoured only on channel Typed
	Unit    *Unit      // grant holder: packages, peers with a pairing role
	From    *Principal // Menu: who supplied the string
	// Recorded is the lane saved with restored, imported or synced text
	// (LANE-39). Empty means unaccepted: untrusted.
	Recorded string
}

type link struct {
	lane int // index in Policy.lanes
	unit *Unit
	jail *Jail
}

// Principal is the authority of running code. It is immutable except for the
// one-use typed token. links holds every distinct lane, unit and jail in the
// call chain (LANE-04, LANE-46).
type Principal struct {
	links      []link
	self       link // who wrote the code now running; used for name lookup
	rank       int  // lowest rank in the chain
	selfRank   int
	restricted bool // some link is below user, packaged or jailed
	declares   bool
	typed      *bool
	caller     string // lane of the caller of an exported command
	path       string
	origin     string
	parties    []*party // every named origin in the chain (RES-03)
}

var unknown = &Principal{links: []link{{lane: idxUntrusted}}, self: link{lane: idxUntrusted}, restricted: true}

func (p *Principal) orUnknown() *Principal {
	if p == nil {
		return unknown
	}
	return p
}

// Rank is the effective rank: the lowest in the calling chain.
func (p *Principal) Rank() int { return p.orUnknown().rank }

// SelfRank is the rank of whoever wrote the running code.
func (p *Principal) SelfRank() int { return p.orUnknown().selfRank }

// Jail is the jail of the running code, or nil.
func (p *Principal) Jail() *Jail { return p.orUnknown().self.jail }

// Jailed reports whether any part of the chain is jailed.
func (p *Principal) Jailed() bool {
	for _, l := range p.orUnknown().links {
		if l.jail != nil {
			return true
		}
	}
	return false
}

func (p *Principal) Origin() string { return p.orUnknown().origin }
func (p *Principal) Path() string   { return p.orUnknown().path }

// IsTyped reports whether an unused typed flag is present.
func (p *Principal) IsTyped() bool { return p != nil && p.typed != nil && *p.typed }

// UseTyped consumes the typed flag; typed-only commands call it (LANE-12).
func (p *Principal) UseTyped() bool {
	if !p.IsTyped() {
		return false
	}
	*p.typed = false
	return true
}

// CallerLane is the lane that called an exported command, else "" (LANE-40).
func (p *Principal) CallerLane() string { return p.orUnknown().caller }

// Stored is what a definition or delayed job keeps: everything but the typed
// flag and the exported-call information (LANE-02, LANE-81).
func (p *Principal) Stored() *Principal {
	p = p.orUnknown()
	if p.typed == nil && p.caller == "" {
		return p
	}
	q := *p
	q.typed, q.caller = nil, ""
	return &q
}

func has(ls []link, l link) bool {
	for _, x := range ls {
		if x == l {
			return true
		}
	}
	return false
}

// Call is the authority of the body of callee when run by caller: the union of
// both chains, so it never exceeds either. The typed flag does not pass into a
// body. It does not allocate when the callee's chain already covers the
// caller's (the ordinary all-user case).
func Call(caller, callee *Principal) *Principal {
	caller, callee = caller.orUnknown(), callee.Stored()
	if caller == callee {
		return caller.Stored()
	}
	covered := true
	for _, l := range caller.links {
		if !has(callee.links, l) {
			covered = false
			break
		}
	}
	// A library called from a jail runs as jail code (JAIL-14).
	enter := caller.self.jail != nil && callee.self.jail == nil
	if covered && !enter && (!callee.declares || caller.declares) && hasParties(callee.parties, caller.parties) {
		return callee
	}
	q := *callee
	q.links = append([]link(nil), callee.links...)
	for _, l := range caller.links {
		if !has(q.links, l) {
			q.links = append(q.links, l)
		}
	}
	q.parties = joinParties(callee.parties, caller.parties)
	q.rank = min(caller.rank, callee.rank)
	q.restricted = caller.restricted || callee.restricted
	q.declares = caller.declares && callee.declares
	if enter {
		q.self.jail = caller.self.jail
	}
	return &q
}

// Covers reports whether p may remove what owner made: no lower lane than
// whoever wrote it, and every jail and package in p's calling chain is in
// owner's too, so none reaches what is not its own at equal rank.
func (p *Principal) Covers(owner *Principal) bool {
	p, owner = p.orUnknown(), owner.orUnknown()
	if p.rank < owner.selfRank {
		return false
	}
	for _, l := range p.links {
		if l.jail != nil && !slices.ContainsFunc(owner.links, func(o link) bool { return o.jail == l.jail }) {
			return false
		}
		if l.unit != nil && !slices.ContainsFunc(owner.links, func(o link) bool { return o.unit == l.unit }) {
			return false
		}
	}
	return true
}
