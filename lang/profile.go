package lang

// /profile and profile_data() (DBG-70 to DBG-72).

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type profileLine struct {
	kind string // macro, script or pattern
	ProfileRow
}

// profileLines are the figures who may see: macros, their sum per script, and
// patterns.
func (in *Interp) profileLines(who *perm.Principal) []profileLine {
	var p *profiler
	if in.dbg != nil {
		p = in.dbg.prof
	}
	if p == nil {
		p = in.profKept
	}
	if p == nil {
		return nil
	}
	var out []profileLine
	scripts := map[string]*ProfileRow{}
	add := func(kind string, r *ProfileRow) {
		m := in.Macro(r.Name)
		if m != nil && !in.sees(who, m) {
			return
		}
		out = append(out, profileLine{kind, *r})
		if m == nil || kind != "macro" {
			return
		}
		if id := in.siteFile(m.Site); id != 0 {
			if _, ok := in.add.parents[id]; !ok {
				return
			}
			name := in.reg.files[id].Name
			s := scripts[name]
			if s == nil {
				s = &ProfileRow{Name: name}
				scripts[name] = s
			}
			s.Calls, s.Own, s.Statements = s.Calls+r.Calls, s.Own+r.Own, s.Statements+r.Statements
			s.Total += r.Own
		}
	}
	for _, r := range p.macros {
		add("macro", r)
	}
	for _, r := range p.matches {
		add("pattern", r)
	}
	for _, r := range scripts {
		out = append(out, profileLine{"script", *r})
	}
	return out
}

func sortProfile(rows []profileLine, key string) bool {
	var by func(a, b profileLine) int
	switch key {
	case "", "total":
		by = func(a, b profileLine) int { return cmp.Compare(b.Total+b.MatchTime, a.Total+a.MatchTime) }
	case "own":
		by = func(a, b profileLine) int { return cmp.Compare(b.Own, a.Own) }
	case "calls":
		by = func(a, b profileLine) int { return cmp.Compare(b.Calls, a.Calls) }
	case "statements":
		by = func(a, b profileLine) int { return cmp.Compare(b.Statements, a.Statements) }
	case "tries":
		by = func(a, b profileLine) int { return cmp.Compare(b.Tries, a.Tries) }
	case "name":
		by = func(a, b profileLine) int { return 0 }
	default:
		return false
	}
	slices.SortFunc(rows, func(a, b profileLine) int {
		return cmp.Or(by(a, b), strings.Compare(a.Name, b.Name), strings.Compare(a.kind, b.kind))
	})
	return true
}

func ms(d time.Duration) string { return fmt.Sprintf("%.3f", float64(d)/float64(time.Millisecond)) }

// profileCommand is /profile on|off|reset|report [-s key].
func (in *Interp) profileCommand(c *Call) Value {
	words := strings.Fields(c.Args)
	verb := "report"
	if len(words) > 0 && !strings.HasPrefix(words[0], "-") {
		verb, words = words[0], words[1:]
	}
	on := in.dbg != nil && in.dbg.prof != nil
	switch verb {
	case "on":
		if !on {
			kept := in.profKept
			in.SetProfiling(true)
			if kept != nil {
				in.dbg.prof, in.profKept = kept, nil
			}
		}
	case "off":
		if on {
			kept := in.dbg.prof
			clear(kept.open)
			kept.stack = nil
			in.SetProfiling(false)
			in.profKept = kept
		}
	case "reset":
		in.profKept = nil
		if on {
			in.SetProfiling(true)
		}
	case "report":
		key := ""
		if len(words) == 2 && words[0] == "-s" {
			key = words[1]
		} else if len(words) == 1 && strings.HasPrefix(words[0], "-s") {
			key = words[0][2:]
		} else if len(words) > 0 {
			return c.report("usage: /profile on|off|reset|report [-s total|own|calls|statements|tries|name]")
		}
		rows := in.profileLines(c.f.who)
		if !sortProfile(rows, key) {
			return c.report("unknown sort key %s", key)
		}
		c.Out(fmt.Sprintf("%% %-7s %8s %10s %10s %10s %8s %8s  %s", "kind", "calls", "total ms", "own ms", "statements", "tries", "matches", "name"))
		for _, r := range rows {
			total := r.Total
			if r.kind == "pattern" {
				total = r.MatchTime
			}
			c.Out(fmt.Sprintf("%% %-7s %8d %10s %10s %10d %8d %8d  %s", r.kind, r.Calls, ms(total), ms(r.Own), r.Statements, r.Tries, r.Matches, r.Name))
		}
		return Int(int64(len(rows)))
	default:
		return c.report("usage: /profile on|off|reset|report [-s key]")
	}
	return Int(1)
}

// profileData is profile_data(): the figures as a list of maps.
func (in *Interp) profileData(c *Call, _ []Value) (Value, error) {
	rows := in.profileLines(c.f.who)
	sortProfile(rows, "")
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = Object{{"kind", r.kind}, {"name", r.Name}, {"calls", int64(r.Calls)},
			{"total_us", r.Total.Microseconds()}, {"own_us", r.Own.Microseconds()},
			{"statements", int64(r.Statements)}, {"tries", int64(r.Tries)}, {"matches", int64(r.Matches)},
			{"match_us", r.MatchTime.Microseconds()}}
	}
	return in.fromForeign(out)
}
