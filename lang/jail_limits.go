package lang

// The limits of a world jail (core/security-lanes.md, JAIL-13, LANE-84). They
// are the outermost jail's: a jail made inside one, its timers, processes,
// waits and whatever is done on its behalf all count against it.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// JailLimits is what each jail may use. 0 in Budget is no limit; 0 SendRate is
// the default.
type JailLimits struct {
	Budget   Budget // Time, Statements and Depth of one run; the others at once
	SendRate int    // lines per second
}

// DefaultJailLimits are what a jail has unless the host says otherwise.
var DefaultJailLimits = JailLimits{
	Budget: Budget{Time: time.Second, Statements: 100000, Depth: 100,
		Timers: 64, Processes: 16, Callbacks: maxPending},
	SendRate: 50,
}

const (
	jailBreaches     = 3
	jailBreachWindow = time.Minute
)

type jailUse struct {
	sends    []time.Time // of the last second
	flooded  time.Time   // the send breach last counted
	breaches []time.Time
	// the run being measured
	run   uint64
	start uint64
	since time.Time
	// what /script resume puts back
	off  []*Macro
	held []*Process
}

// SetJailLimits is the host's limit for every jail.
func (in *Interp) SetJailLimits(l JailLimits) {
	if l.SendRate <= 0 {
		l.SendRate = DefaultJailLimits.SendRate
	}
	in.jailLimits = &l
}

func (in *Interp) jailLimit() JailLimits {
	if in.jailLimits != nil {
		return *in.jailLimits
	}
	return DefaultJailLimits
}

func (in *Interp) jailUse(j *perm.Jail) *jailUse {
	u := in.jailUses[j]
	if u == nil {
		if in.jailUses == nil {
			in.jailUses = map[*perm.Jail]*jailUse{}
		}
		u = &jailUse{}
		in.jailUses[j] = u
	}
	return u
}

// jailName says which jail a message is about.
func (in *Interp) jailName(j *perm.Jail) string {
	for k, path := range in.ext.jailFiles {
		if k == j {
			return fmt.Sprintf("jail of %s (world %s)", path, j.World)
		}
	}
	return fmt.Sprintf("jail of world %s", j.World)
}

// jailBreach counts one, and disables the jail at the third within a minute.
func (in *Interp) jailBreach(j *perm.Jail) {
	u, now := in.jailUse(j), in.Now()
	u.breaches = append(slices.DeleteFunc(u.breaches, func(at time.Time) bool { return now.Sub(at) >= jailBreachWindow }), now)
	if len(u.breaches) < jailBreaches || j.Stopped() {
		return
	}
	u.breaches = nil
	in.stopJail(j)
	in.reportIn("JAIL", "%s disabled after %d limit breaches in 60 s; /script resume enables it.", in.jailName(j), jailBreaches)
}

// jailSend admits one line to a world, or drops it over the rate of a jail in
// the chain. The excess of one second is one breach.
func (in *Interp) jailSend(who *perm.Principal) bool {
	if len(in.jails) == 0 || in.testing != nil {
		return true
	}
	var buf [4]*perm.Jail
	jails := who.RootJails(buf[:0])
	if len(jails) == 0 {
		return true
	}
	now, limit := in.Now(), in.jailLimit().SendRate
	ok := true
	for _, j := range jails {
		if j.Stopped() {
			return false
		}
		u := in.jailUse(j)
		u.sends = slices.DeleteFunc(u.sends, func(at time.Time) bool { return now.Sub(at) >= time.Second })
		if len(u.sends) < limit {
			continue
		}
		ok = false
		if u.flooded.IsZero() || now.Sub(u.flooded) >= time.Second {
			u.flooded = now
			in.reportIn("JAIL", "%s sends more than %d lines a second; the excess is dropped.", in.jailName(j), limit)
			in.jailBreach(j)
			in.nextCheck = in.count // a jail now disabled stops running
		}
	}
	if ok {
		for _, j := range jails {
			u := in.jailUse(j)
			u.sends = append(u.sends, now)
		}
	}
	return ok
}

// jailEntered starts the measure of a run of jailed code, entered from code
// outside the jail.
func (in *Interp) jailEntered(from, to *perm.Principal) {
	j := to.Jail().Root()
	if j == nil || from.Jail().Root() == j {
		return
	}
	u := in.jailUse(j)
	u.run, u.start, u.since = in.countBase+1, in.count, in.Now()
	in.nextCheck = in.count
}

// jailResumed restarts the clock of runs that waited: a budget of time is of
// time running.
func (in *Interp) jailResumed() {
	for _, u := range in.jailUses {
		u.run = 0
	}
}

// jailOver is called at check points while there are jails. It ends the jailed
// part of the run where that is over its budget, leaving the caller to go on
// (LANE-84).
func (in *Interp) jailOver() bool {
	n := len(in.ex.frames)
	if n <= in.floor {
		return false
	}
	who := in.ex.frames[n-1].who
	j := who.Jail().Root()
	if j == nil {
		return false
	}
	if j.Stopped() {
		in.dropJail(j)
		return true
	}
	u := in.jailUse(j)
	if u.run != in.countBase+1 {
		// The whole run is the jail's: a timer of its own, say.
		u.run, u.start, u.since = in.countBase+1, in.countBase, in.Now()
	}
	depth := 0
	for _, f := range in.ex.frames {
		if f.kind == fMacro && f.who.Jail().Root() == j {
			depth++
		}
	}
	b := in.jailLimit().Budget
	var what string
	var most int64
	switch {
	case b.Statements > 0 && in.count-u.start > uint64(b.Statements):
		what, most = "statements", int64(b.Statements)
	case b.Time > 0 && in.Now().Sub(u.since) > b.Time:
		what, most = "time", int64(b.Time/time.Millisecond)
	case b.Depth > 0 && depth > b.Depth:
		what, most = "depth", int64(b.Depth)
	default:
		return false
	}
	u.run = 0
	in.ended(EndInstrLimit)
	in.report("", "%s exceeded its %s budget (%d).", in.jailName(j), what, most)
	in.dropJail(j)
	in.jailBreach(j)
	return true
}

// dropJail ends the frames on top that run for the jail; the code that called
// into it goes on, with 0.
func (in *Interp) dropJail(j *perm.Jail) {
	var last *frame
	var ret retKind
	var buf [4]*perm.Jail
	for len(in.ex.frames) > in.floor && slices.Contains(in.ex.top().who.RootJails(buf[:0]), j) {
		last = in.drop()
		ret = last.ret
	}
	in.nextCheck = in.count
	if last != nil && ret != rReturn && ret != rResult {
		last.negate = false
		in.deliver(last, Int(0))
	}
}

// jailStopped refuses to run a macro of a disabled jail, such as a command it
// exported.
func (in *Interp) jailStopped(m *Macro, who *perm.Principal) bool {
	j := who.Jail()
	if !j.Stopped() {
		return false
	}
	in.reportIn(m.Name, "%s is disabled", in.jailName(j.Root()))
	return true
}

// stopJail disables a jail: its triggers, hooks, keys and timers are held and
// its waits given up.
func (in *Interp) stopJail(j *perm.Jail) {
	u := in.jailUse(j)
	j.Stop()
	mine := func(p *perm.Principal) bool { return p.Jail().Root() == j }
	for _, m := range in.Macros() {
		if mine(m.Principal) && !m.disabled {
			in.SetEnabled(m.Num, false)
			u.off = append(u.off, m)
		}
	}
	in.procs = slices.DeleteFunc(in.procs, func(p *Process) bool {
		if !mine(p.who) {
			return false
		}
		u.held = append(u.held, p)
		return true
	})
	in.add.done = slices.DeleteFunc(in.add.done, func(w *doneWait) bool { return mine(w.who) })
	in.cancelTasks(func(t *task) bool { return mine(t.who) })
	in.cancelOps(func(o *operation) bool { return mine(o.who) })
}

func (in *Interp) resumeJail(j *perm.Jail) {
	u := in.jailUses[j]
	if u == nil || !j.Stopped() {
		return
	}
	j.Resume()
	for _, m := range u.off {
		if in.numbered[m.Num] == m {
			in.SetEnabled(m.Num, true)
		}
	}
	now := in.Now()
	for _, p := range u.held {
		if p.Next.Before(now) {
			p.Next = now // no catching up
		}
		in.procs = append(in.procs, p)
	}
	slices.SortFunc(in.procs, func(a, b *Process) int { return a.PID - b.PID })
	*u = jailUse{}
}

// jailsOfFile are the jails a file was loaded into.
func (in *Interp) jailsOfFile(name string) []*perm.Jail {
	var out []*perm.Jail
	key := in.fileKey(name)
	for j, path := range in.ext.jailFiles {
		if path == key || strings.EqualFold(path, name) {
			out = append(out, j.Root())
		}
	}
	return out
}

// jailAdmit refuses one more timer, process or callback to a jail at its
// budget, counting those of every jail inside it.
func (in *Interp) jailAdmit(kind string, who *perm.Principal) error {
	if len(in.jails) == 0 {
		return nil
	}
	b := in.jailLimit().Budget
	most := int(b.get(kind))
	var buf [4]*perm.Jail
	for _, j := range who.RootJails(buf[:0]) {
		mine := func(p *perm.Principal) bool { return slices.Contains(p.RootJails(nil), j) }
		have := 0
		if kind == "callbacks" {
			for _, w := range in.add.done {
				if mine(w.who) {
					have++
				}
			}
			if in.async != nil {
				for _, t := range in.async.tasks {
					if !t.dead && mine(t.who) {
						have++
					}
				}
			}
		} else {
			for _, p := range in.procs {
				if p.Quote == (kind == "processes") && mine(p.who) {
					have++
				}
			}
		}
		if most > 0 && have >= most {
			return fmt.Errorf("%s is at its %s budget (%d)", in.jailName(j), kind, most)
		}
	}
	return nil
}
