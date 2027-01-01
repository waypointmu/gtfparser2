package lang

// Script control, budgets and the profiler's command
// (core/debugging.md, DBG-50 to DBG-72). A script is a loaded file; what it
// owns is what the source registry places in it.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Budget limits what a script, or all scripts of a lane, may use. 0 is no
// limit of its own.
type Budget struct {
	Time       time.Duration // wall time of one run
	Statements int           // statements of one run
	Depth      int           // nested macro calls
	Timers     int           // /repeat timers at once
	Processes  int           // /quote processes at once
	Callbacks  int           // waiting scripts and pending callbacks at once
}

var budgetKeys = []string{"time", "statements", "depth", "timers", "processes", "callbacks"}

func (b *Budget) get(key string) int64 {
	switch key {
	case "time":
		return int64(b.Time / time.Millisecond)
	case "statements":
		return int64(b.Statements)
	case "depth":
		return int64(b.Depth)
	case "timers":
		return int64(b.Timers)
	case "processes":
		return int64(b.Processes)
	}
	return int64(b.Callbacks)
}

func (b *Budget) set(key string, n int64) {
	switch key {
	case "time":
		b.Time = time.Duration(n) * time.Millisecond
	case "statements":
		b.Statements = int(n)
	case "depth":
		b.Depth = int(n)
	case "timers":
		b.Timers = int(n)
	case "processes":
		b.Processes = int(n)
	case "callbacks":
		b.Callbacks = int(n)
	}
}

// within gives b no looser than the lane's.
func (b Budget) within(lane Budget) Budget {
	for _, k := range budgetKeys {
		if l := lane.get(k); l > 0 && (b.get(k) == 0 || b.get(k) > l) {
			b.set(k, l)
		}
	}
	return b
}

type scriptState struct {
	budget  Budget
	stopped bool
	off     []*Macro   // disabled by /script stop
	held    []*Process // suspended by it
	errors  int
	aborts  []time.Time // budget aborts, for DBG-61
}

type scriptTable struct {
	byFile   map[FileID]*scriptState
	lanes    map[string]Budget
	budgeted bool // some budget is set
	run      uint64
	started  time.Time // of run
	asked    bool      // the soft time of run was offered
}

func (in *Interp) scriptState(id FileID) *scriptState {
	if in.scripts.byFile == nil {
		in.scripts.byFile = map[FileID]*scriptState{}
	}
	s := in.scripts.byFile[id]
	if s == nil {
		s = &scriptState{}
		in.scripts.byFile[id] = s
	}
	return s
}

func (in *Interp) siteFile(s SiteID) FileID {
	if s == 0 {
		return 0
	}
	return in.reg.sites[s].file
}

// loadedScripts are the files that are loaded, in the order first loaded.
func (in *Interp) loadedScripts() []FileInfo {
	var out []FileInfo
	for _, f := range in.reg.files[1:] {
		if _, ok := in.add.parents[f.ID]; ok && f.Loads > 0 {
			out = append(out, f)
		}
	}
	return out
}

type scriptCounts struct{ macros, triggers, hooks, keys, timers, processes, callbacks int }

func (in *Interp) scriptOwns(id FileID) (n scriptCounts) {
	for _, m := range in.numbered {
		if in.siteFile(m.Site) != id {
			continue
		}
		n.macros++
		if m.isTrigger() {
			n.triggers++
		}
		if m.spec.events != 0 || m.spec.user != "" {
			n.hooks++
		}
		if m.option('b') != "" || m.option('B') != "" {
			n.keys++
		}
	}
	held := []*Process(nil)
	if s := in.scripts.byFile[id]; s != nil {
		held = s.held
	}
	for _, list := range [][]*Process{in.procs, held} {
		for _, p := range list {
			if in.siteFile(p.Site) != id {
				continue
			}
			if p.Quote {
				n.processes++
			} else {
				n.timers++
			}
		}
	}
	for _, w := range in.add.done {
		if in.siteFile(w.site) == id {
			n.callbacks++
		}
	}
	if in.async != nil {
		for _, t := range in.async.tasks {
			if !t.dead && in.siteFile(t.at) == id {
				n.callbacks++
			}
		}
	}
	return n
}

// budgetOf is what holds for a file: its own, no looser than its lane's.
func (in *Interp) budgetOf(id FileID) Budget {
	var b Budget
	if s := in.scripts.byFile[id]; s != nil {
		b = s.budget
	}
	return b.within(in.scripts.lanes[in.reg.files[id].Lane])
}

// admit refuses one more timer, process or callback of a script at its budget.
func (in *Interp) admit(kind string, site SiteID) error {
	id := in.siteFile(site)
	if !in.scripts.budgeted || id == 0 {
		return nil
	}
	b, n := in.budgetOf(id), in.scriptOwns(id)
	have := map[string]int{"timers": n.timers, "processes": n.processes, "callbacks": n.callbacks}[kind]
	if most := int(b.get(kind)); most > 0 && have >= most {
		return fmt.Errorf("script %s is at its %s budget (%d)", in.reg.files[id].Name, kind, most)
	}
	return nil
}

// LongRunHost is a Host that can ask the person, during a long run, whether to
// stop it (DBG-62).
type LongRunHost interface {
	LongRun(elapsed time.Duration) (stop bool)
}

const softRunTime = time.Second

// overBudget is called at check points while a budget is set. It ends the run
// that is over one.
func (in *Interp) overBudget() bool {
	t := &in.scripts
	if t.run != in.countBase+1 {
		t.run, t.started = in.countBase+1, in.Now()
	}
	used := int(in.count - in.countBase)
	elapsed := in.Now().Sub(t.started)
	depth := map[FileID]int{}
	for _, f := range in.ex.frames {
		if f.p == nil || f.p.nstmt == 0 || f.kind == fExpr {
			continue
		}
		id := in.siteFile(in.reg.siteAt(f.p.smap.Position(f.p.stmtOff(f.stmt))))
		if id == 0 {
			continue
		}
		d := depth[id]
		if f.kind == fMacro {
			d++
		}
		depth[id] = d
	}
	for id, d := range depth {
		b := in.budgetOf(id)
		var what string
		var most int64
		switch {
		case b.Statements > 0 && used > b.Statements:
			what, most = "statements", int64(b.Statements)
		case b.Time > 0 && elapsed > b.Time:
			what, most = "time", int64(b.Time/time.Millisecond)
		case b.Depth > 0 && d > b.Depth:
			what, most = "depth", int64(b.Depth)
		default:
			continue
		}
		name := in.reg.files[id].Name
		in.ended(EndInstrLimit)
		in.report("", "script %s exceeded its %s budget (%d).", name, what, most)
		in.unwind(false)
		in.countBase = in.count
		s := in.scriptState(id)
		now := in.Now()
		s.aborts = append(slices.DeleteFunc(s.aborts, func(at time.Time) bool { return now.Sub(at) >= time.Minute }), now)
		if len(s.aborts) >= 3 && !s.stopped {
			s.aborts = nil
			in.stopScript(id)
			in.report("", "script %s disabled after 3 budget breaches in 60 s; /script resume enables it.", name)
		}
		return true
	}
	return false
}

// longRun offers to stop a run past the soft time.
func (in *Interp) longRun(h LongRunHost) {
	t := &in.scripts
	if t.run != in.countBase+1 {
		t.run, t.started, t.asked = in.countBase+1, in.Now(), false
		return
	}
	if d := in.Now().Sub(t.started); !t.asked && d > softRunTime {
		t.asked = true
		if h.LongRun(d) {
			in.interrupted.Store(true)
		}
	}
}

// stopScript suspends a script's triggers, hooks, keys, timers, processes and
// waits; its definitions stay.
func (in *Interp) stopScript(id FileID) {
	s := in.scriptState(id)
	if s.stopped {
		return
	}
	s.stopped = true
	for _, m := range in.Macros() {
		if in.siteFile(m.Site) == id && !m.disabled {
			in.SetEnabled(m.Num, false)
			s.off = append(s.off, m)
		}
	}
	in.procs = slices.DeleteFunc(in.procs, func(p *Process) bool {
		if in.siteFile(p.Site) != id {
			return false
		}
		s.held = append(s.held, p)
		return true
	})
	// A wait cannot be held: it is given up.
	in.cancelTasks(func(t *task) bool { return in.siteFile(t.at) == id })
}

func (in *Interp) resumeScript(id FileID) {
	s := in.scripts.byFile[id]
	if s == nil || !s.stopped {
		return
	}
	for _, m := range s.off {
		if in.numbered[m.Num] == m {
			in.SetEnabled(m.Num, true)
		}
	}
	in.procs = append(in.procs, s.held...)
	s.stopped, s.off, s.held, s.aborts = false, nil, nil, nil
}

// mayScript: another lane's script is for that lane or higher (DBG-55), and a
// jail has only its own.
func (in *Interp) mayScript(who *perm.Principal, id FileID) error {
	if err := in.Policy.Check(who, "define"); err != nil {
		return err
	}
	if who.Rank() < in.add.fileRanks[id] {
		return errors.New("belongs to a higher lane")
	}
	for _, l := range in.add.loaders[id] {
		if !who.Covers(l) {
			return errors.New("belongs to other code")
		}
	}
	return nil
}

// running reports that a frame of the file is on the stack.
func (in *Interp) running(id FileID) bool {
	for _, f := range in.ex.frames {
		if f.p != nil && f.p.nstmt > 0 && f.kind != fExpr &&
			in.siteFile(in.reg.siteAt(f.p.smap.Position(f.p.stmtOff(f.stmt)))) == id {
			return true
		}
	}
	return false
}

const scriptUsage = "usage: /script list | info|stop|resume|unload|reload file | safe | budget file|lane:name key=value..."

// scriptCommand is /script.
func (in *Interp) scriptCommand(c *Call) Value {
	verb, rest := cutBlank(strings.TrimSpace(c.Args))
	rest = strings.TrimSpace(rest)
	switch verb {
	case "list", "":
		for _, f := range in.loadedScripts() {
			if in.add.fileRanks[f.ID] > c.f.who.Rank() && in.ruled() {
				continue
			}
			c.Out("% " + in.scriptLine(f))
		}
		return Int(1)
	case "safe":
		if len(in.safeSkipped) == 0 {
			c.Out("% No scripts were held back.")
		}
		for _, p := range in.safeSkipped {
			c.Out("% not loaded: " + p)
		}
		return Int(int64(len(in.safeSkipped)))
	case "budget":
		return in.budgetCommand(c, rest)
	case "info", "stop", "resume", "unload", "reload":
	default:
		return c.report(scriptUsage)
	}
	id := in.fileNamed(rest)
	if _, loaded := in.add.parents[id]; id == 0 || !loaded {
		return c.report("%s: not loaded", rest)
	}
	f := in.reg.files[id]
	if verb != "info" {
		if err := in.mayScript(c.f.who, id); err != nil {
			return c.report("%s: %s", rest, err)
		}
	}
	switch verb {
	case "info":
		c.Out("% " + in.scriptLine(f))
		b := in.budgetOf(id)
		line := "% budget:"
		for _, k := range budgetKeys {
			if n := b.get(k); n > 0 {
				line += " " + k + "=" + strconv.FormatInt(n, 10)
			}
		}
		c.Out(line)
	case "stop":
		own := in.running(id)
		in.stopScript(id)
		c.Out("% Stopped " + f.Name)
		if own {
			in.interrupted.Store(true)
		}
	case "resume":
		// A jail does not lift its own limits (JAIL-13).
		if !c.f.who.Jailed() {
			for _, j := range in.jailsOfFile(f.Name) {
				in.resumeJail(j)
			}
		}
		in.resumeScript(id)
		c.Out("% Resumed " + f.Name)
	case "unload":
		in.resumeScript(id)
		delete(in.scripts.byFile, id)
		c.Args = f.Name
		return in.unloadCommand(c)
	case "reload":
		return in.reloadScript(c, id)
	}
	return Int(1)
}

func (in *Interp) scriptLine(f FileInfo) string {
	n := in.scriptOwns(f.ID)
	state, errs := "running", 0
	if s := in.scripts.byFile[f.ID]; s != nil {
		if errs = s.errors; s.stopped {
			state = "stopped"
		}
	}
	lane := f.Lane
	if lane == "" {
		lane = perm.User
	}
	jail := ""
	if l := in.add.loaders[f.ID]; len(l) > 0 && l[0].Jail() != nil {
		jail = " jailed"
	}
	for _, j := range in.jailsOfFile(f.Name) {
		if j.Stopped() {
			state = "disabled"
		}
	}
	return fmt.Sprintf("%s: lane %s%s, %s, %d macros, %d triggers, %d hooks, %d keys, %d timers, %d processes, %d waiting, %d errors",
		f.Name, lane, jail, state, n.macros, n.triggers, n.hooks, n.keys, n.timers, n.processes, n.callbacks, errs)
}

// reloadScript unloads a file and loads it again with the authority it was
// loaded with, never more than the caller's (DBG-53).
func (in *Interp) reloadScript(c *Call, id FileID) Value {
	name := in.reg.files[id].Name
	loaders := in.add.loaders[id]
	if len(loaders) == 0 {
		return c.report("%s: cannot be reloaded", name)
	}
	key := in.fileKey(name)
	for _, p := range in.ext.jailFiles {
		if p == key || loaders[0].Jail() != nil {
			return c.report("%s: is jailed; unload it and load it with /load -j", name)
		}
	}
	// Read first, so that a file that cannot be read is left loaded.
	fl, err := in.open(name, perm.Call(c.f.who, loaders[0]))
	if err != nil {
		return c.report("%s", loadError(name, err))
	}
	in.resumeScript(id)
	delete(in.scripts.byFile, id)
	if _, err := in.unload(c.f.who, name); err != nil {
		return c.report("%s", err)
	}
	in.pushLoad(fl, c.ret, false)
	c.deferred = true
	return Value{}
}

// budgetCommand is /script budget target key=value...
func (in *Interp) budgetCommand(c *Call, args string) Value {
	words := strings.Fields(args)
	if len(words) < 2 {
		return c.report(scriptUsage)
	}
	target, who := words[0], c.f.who
	lane, isLane := strings.CutPrefix(target, "lane:")
	var id FileID
	var b Budget
	// A script, and code below its lane, may only tighten.
	lower := false
	if isLane {
		rank := -1
		for _, l := range in.Policy.Lanes() {
			if l.Name == lane {
				rank = l.Rank
			}
		}
		if rank < 0 || who.Rank() < rank {
			return c.report("%s: permission denied", target)
		}
		b = in.scripts.lanes[lane]
		for i := range in.ex.frames {
			lower = lower || in.ex.frames[i].kind == fMacro
		}
	} else {
		id = in.fileNamed(target)
		if _, loaded := in.add.parents[id]; id == 0 || !loaded {
			return c.report("%s: not loaded", target)
		}
		if err := in.mayScript(who, id); err != nil {
			return c.report("%s: %s", target, err)
		}
		b, lower = in.budgetOf(id), in.running(id)
	}
	for _, w := range words[1:] {
		key, val, ok := strings.Cut(w, "=")
		n, err := strconv.ParseInt(val, 10, 64)
		if !ok || err != nil || n < 0 || !slices.Contains(budgetKeys, key) {
			return c.report("bad budget %s; keys are %s", w, strings.Join(budgetKeys, " "))
		}
		if lower && b.get(key) > 0 && (n == 0 || n > b.get(key)) {
			return c.report("%s: a script may only lower its budget", key)
		}
		b.set(key, n)
	}
	if isLane {
		in.SetLaneBudget(lane, b)
	} else {
		in.scriptState(id).budget = b
		in.scripts.budgeted = true
		in.nextCheck = in.count
	}
	return Int(1)
}

// SetLaneBudget is the host's limit for every script of a lane.
func (in *Interp) SetLaneBudget(lane string, b Budget) {
	if in.scripts.lanes == nil {
		in.scripts.lanes = map[string]Budget{}
	}
	in.scripts.lanes[lane] = b
	in.scripts.budgeted = true
	in.nextCheck = in.count
}

// SafeSkipped records a user file a safe start did not load (DBG-54).
func (in *Interp) SafeSkipped(path string) { in.safeSkipped = append(in.safeSkipped, path) }

// countError is called for each diagnostic, for /script list.
func (in *Interp) countError() {
	if id := in.siteFile(in.site()); id != 0 {
		if _, ok := in.add.parents[id]; ok {
			in.scriptState(id).errors++
		}
	}
}
