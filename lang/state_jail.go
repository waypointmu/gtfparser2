package lang

// Jails in saved state (core/security-lanes.md, JAIL-16, JAIL-17): a restart
// keeps them; a start that loads no state has none but the start files'.

import (
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type savedJail struct {
	perm.SavedJail
	Parent   int         `json:"parent,omitempty"` // 1-based, among the saved jails
	Path     string      `json:"path"`
	Rank     int         `json:"rank"` // of its loader: who may replace it
	Stopped  bool        `json:"stopped,omitempty"`
	Breaches []time.Time `json:"breaches,omitempty"`
}

// saveJails lists the jails that can be made again, and numbers them from 1.
func (in *Interp) saveJails() (out []savedJail, number map[*perm.Jail]int) {
	number = map[*perm.Jail]int{}
	for _, j := range in.jails {
		s, ok := in.Policy.Save(j)
		if !ok || j.Parent() != nil && number[j.Parent()] == 0 {
			continue
		}
		x := savedJail{SavedJail: s, Parent: number[j.Parent()], Path: in.ext.jailFiles[j], Rank: in.ext.jailRanks[j]}
		if u := in.jailUses[j]; u != nil {
			x.Breaches = u.breaches
		}
		x.Stopped = j.Stopped() && (j.Parent() == nil || !j.Parent().Stopped())
		out = append(out, x)
		number[j] = len(out)
	}
	return out, number
}

// savedIn is the number of the jail who runs in (0 for none) and the lane an
// entry of who's is restored in; "" if it is not saved.
func (in *Interp) savedIn(who *perm.Principal, number map[*perm.Jail]int) (jail int, lane string) {
	if who == nil || who.Jail() == nil {
		return 0, in.savedLane(who)
	}
	j, ok := who.Confinement()
	if !ok || number[j] == 0 {
		return 0, ""
	}
	if who.Rank() >= perm.RankUser {
		return number[j], perm.User
	}
	return number[j], in.Policy.LaneName(who)
}

// restoredJail is a saved jail as it is now.
type restoredJail struct {
	j    *perm.Jail
	site SiteID // of its file: what it made goes when the file is unloaded
	// changed: the start files loaded another version of the file, whose
	// definitions stand instead of the saved ones.
	changed bool
}

// restoreJails makes the saved jails again. One the start files have loaded
// (the same file, world and outer jail) is narrowed and not made twice.
func (in *Interp) restoreJails(saved []savedJail) []restoredJail {
	out := make([]restoredJail, len(saved))
	for i, s := range saved {
		var parent *perm.Jail
		if s.Parent > 0 {
			if s.Parent > i || out[s.Parent-1].j == nil {
				continue
			}
			parent = out[s.Parent-1].j
		}
		if s.World == "" {
			continue
		}
		if in.Policy.Gate == nil {
			in.Policy.Gate = &perm.Store{}
		}
		at := slices.IndexFunc(in.jails, func(j *perm.Jail) bool {
			return !j.Dead() && j.Parent() == parent && strings.EqualFold(j.World, s.World) && in.ext.jailFiles[j] == s.Path
		})
		if at >= 0 {
			j := in.jails[at]
			in.Policy.NarrowJail(j, s.SavedJail)
			out[i] = restoredJail{j: j, site: in.jailSite(j), changed: s.Unit != nil && s.Unit.Hash != j.Hash()}
			continue
		}
		j := in.Policy.RestoreJail(parent, s.SavedJail)
		if in.ext.jailFiles == nil {
			in.ext.jailFiles, in.ext.jailRanks = map[*perm.Jail]string{}, map[*perm.Jail]int{}
		}
		in.jails = append(in.jails, j)
		in.ext.jailFiles[j], in.ext.jailRanks[j] = s.Path, min(s.Rank, perm.RankAdmin)
		// /script and /unload know the file as loaded.
		name := s.Path
		if s.Unit != nil {
			in.noteUnit(s.Unit)
			name = s.Unit.Origin
		}
		who := j.Principal()
		id := in.noteLoad(name, who)
		in.noteFile(name, who)
		in.noteSource(id, who)
		if parent != nil {
			delete(in.add.parents[id], 0)
			in.add.parents[id][in.reg.sites[in.jailSite(parent)].file] = true
		}
		out[i] = restoredJail{j: j, site: in.jailSite(j)}
	}
	return out
}

// jailSite is a place in the file the jail was made for.
func (in *Interp) jailSite(j *perm.Jail) SiteID {
	if id := in.fileNamed(in.ext.jailFiles[j]); id != 0 {
		return in.reg.siteOf(id, 0)
	}
	return in.hostSite()
}

// holdJails stops again, after their definitions are back, the jails that were
// disabled.
func (in *Interp) holdJails(saved []savedJail, jails []restoredJail) {
	for i, s := range saved {
		j := jails[i].j
		if j == nil {
			continue
		}
		if len(s.Breaches) > 0 {
			in.jailUse(j).breaches = s.Breaches
		}
		if s.Stopped {
			in.stopJail(j)
		}
	}
}
