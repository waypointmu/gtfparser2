package lang

// Saved state (docs/specification/core/35-saved-state.md, SEAM-STATE-10 to -13): what an application hands from
// one run of itself to the next. The format is this engine's own.
//
// Saved: global variables, the definitions of user rank and below, histories,
// processes, the world definitions it is given, what narrows the policy (restriction
// levels, denials, protections, locks), open log files, the status rows and the
// /lcd directory, and jails with what they made. Not saved: System and Admin
// definitions and those of packages (the boot loads them again),
// compiled code, breakpoints, traces, suspended runs, open files and world
// variables, which last as long as a session. The text holds world passwords:
// an application keeps it as privately as its world file.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/internal/data"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// StateFormat is the version SaveState writes.
const StateFormat = 1

const stateMagic = "gtfparser2-state"

// The ways saving or loading state fails.
var (
	ErrStateCorrupt      = errors.New("state is corrupt")
	ErrStateIncompatible = errors.New("state is of another engine")
	ErrStateTooNew       = errors.New("state is from a later version")
	ErrStateBusy         = errors.New("a script is running or suspended")
)

type savedState struct {
	Magic   string       `json:"magic"`
	Format  int          `json:"format"`
	Front   string       `json:"front,omitempty"`
	IDs     bool         `json:"worldIDs,omitempty"`
	Vars    []savedVar   `json:"vars,omitempty"`
	Macros  []savedMacro `json:"macros,omitempty"`
	History savedHistory `json:"history"`
	Procs   []savedProc  `json:"procs,omitempty"`
	Worlds  []WorldDef   `json:"worlds,omitempty"`

	Policy *perm.Narrowing `json:"policy,omitempty"`
	Logs   []savedLog      `json:"logs,omitempty"`
	Status [][]StatusField `json:"status,omitempty"`
	Dir    string          `json:"dir,omitempty"` // /lcd
	Jails  []savedJail     `json:"jails,omitempty"`
}

type savedLog struct {
	Selector string `json:"selector"`
	Path     string `json:"path"`
}

type savedVar struct {
	Name   string      `json:"name"`
	Kind   Kind        `json:"kind,omitempty"`
	Value  string      `json:"value"`
	Export bool        `json:"export,omitempty"`
	Lane   string      `json:"lane"`
	Jail   int         `json:"jail,omitempty"`  // 1-based, among the saved jails
	Shape  *savedShape `json:"shape,omitempty"` // what Value's JSON leaves out
}

type savedMacro struct {
	Name    string      `json:"name,omitempty"`
	Body    string      `json:"body,omitempty"`
	Options []savedOpts `json:"options,omitempty"`
	Lib     string      `json:"lib,omitempty"`
	Lane    string      `json:"lane"`
	Origins []string    `json:"origins,omitempty"`
	Jail    int         `json:"jail,omitempty"`
	Shared  bool        `json:"shared,omitempty"` // /export in a jail
	Yields  bool        `json:"yields,omitempty"` // /~yield_to_host
}

type savedOpts struct {
	L string `json:"l"`
	A string `json:"a,omitempty"`
}

type savedHistory struct {
	Input  []HistoryLine            `json:"input,omitempty"`
	Local  []HistoryLine            `json:"local,omitempty"`
	Global []HistoryLine            `json:"global,omitempty"`
	Edit   []HistoryLine            `json:"edit,omitempty"`
	Worlds map[string][]HistoryLine `json:"worlds,omitempty"`
}

type savedProc struct {
	Quote    bool          `json:"quote,omitempty"`
	World    string        `json:"world,omitempty"`
	Interval time.Duration `json:"interval"`
	Wait     time.Duration `json:"wait"` // until the next run
	Left     int           `json:"left"`
	Command  string        `json:"command,omitempty"`
	OnPrompt bool          `json:"onPrompt,omitempty"`
	Lines    []string      `json:"lines,omitempty"`
	Prefix   string        `json:"prefix,omitempty"`
	Disp     disposition   `json:"disp,omitempty"`
	Lane     string        `json:"lane"`
	Lib      string        `json:"lib,omitempty"`
	Origins  []string      `json:"origins,omitempty"`
	Jail     int           `json:"jail,omitempty"`
}

// savedLane is the lane an entry of who's is restored in; "" if it is not saved.
// It goes by the whole chain: what less trusted code had a part in does not
// come back with its author's authority.
func (in *Interp) savedLane(who *perm.Principal) string {
	switch {
	case who == nil:
		return perm.Untrusted
	case who.Jailed() || who.Unit() != nil || who.SelfRank() >= perm.RankAdmin:
		return ""
	case who.Rank() >= perm.RankUser:
		return perm.User
	}
	return in.Policy.LaneName(who)
}

func (in *Interp) busy() bool { return in.held != nil || len(in.ex.frames) > 0 }

// SaveState writes the state, with the worlds the caller keeps.
func (in *Interp) SaveState(w io.Writer, worlds []WorldDef) error {
	if in.busy() {
		return ErrStateBusy
	}
	s := savedState{Magic: stateMagic, Format: StateFormat, Front: in.front, IDs: in.worldIDs, Worlds: worlds}
	jails, number := in.saveJails()
	s.Jails = jails
	for _, name := range slices.Sorted(maps.Keys(in.vars)) {
		c := in.vars[name]
		if !c.isSet || c.hostOnly || c.hidden != 0 || c.set == in.reg.builtin || c.special != nil && c.global.String() == c.special.Default && !c.export {
			continue
		}
		lane, jail := perm.User, 0
		if c.owner != nil {
			jail, lane = in.savedIn(c.owner, number)
		}
		if lane != "" {
			c.global.share()
			s.Vars = append(s.Vars, savedVar{name, c.global.kind, c.global.String(), c.export, lane, jail, shapeOf(c.global)})
		}
	}
	for _, m := range in.Macros() {
		jail, lane := in.savedIn(m.Principal, number)
		if lane == "" {
			continue
		}
		sm := savedMacro{Name: m.Name, Body: m.Body, Lib: m.lib, Lane: lane, Origins: m.Principal.Origins(), Jail: jail, Shared: m.shared, Yields: m.yields}
		for _, o := range m.Options {
			// "the current world" is the one it was then.
			if o.Letter == 'w' && (o.Arg == "" || o.Arg == "+") {
				o.Arg = m.spec.world
			}
			sm.Options = append(sm.Options, savedOpts{string(o.Letter), o.Arg})
		}
		s.Macros = append(s.Macros, sm)
	}
	lines := func(b *histBuf) (out []HistoryLine) {
		if b == nil {
			return nil
		}
		b.s.All(func(_ int, e *data.Entry[HistoryLine]) bool {
			x := e.Val
			x.Styled = nil // the application's own, which it may not be able to write
			out = append(out, x)
			return true
		})
		return out
	}
	h := &in.hist
	s.History = savedHistory{Input: lines(h.input), Local: lines(h.local), Global: lines(h.global), Edit: lines(h.edit),
		Worlds: map[string][]HistoryLine{}}
	for k, b := range h.worlds {
		s.History.Worlds[k] = lines(b)
	}
	now := in.Now()
	procs := slices.Clone(in.procs)
	for _, j := range in.jails {
		if u := in.jailUses[j]; u != nil {
			procs = append(procs, u.held...) // of a disabled jail
		}
	}
	for _, p := range procs {
		jail, lane := in.savedIn(p.who, number)
		if lane == "" || p.dead || p.event != nil {
			continue
		}
		s.Procs = append(s.Procs, savedProc{p.Quote, p.World, p.Interval, max(p.Next.Sub(now), 0), p.Left, p.Command,
			p.OnPrompt, p.lines.lines, p.prefix, p.disp, lane, p.lib, p.who.Origins(), jail})
	}
	s.Policy = in.Policy.Narrowing()
	for _, f := range in.logs {
		s.Logs = append(s.Logs, savedLog{f.selector, f.path})
	}
	s.Status, s.Dir = in.status[:], in.ext.dir
	return json.NewEncoder(w).Encode(s)
}

// LoadState adds saved state to an engine the application has already set up,
// and gives back the saved worlds. Nothing is changed if it fails.
func (in *Interp) LoadState(r io.Reader) ([]WorldDef, error) {
	if in.busy() {
		return nil, ErrStateBusy
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var head struct {
		Magic  string
		Format int
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStateCorrupt, err)
	}
	switch {
	case head.Magic != stateMagic:
		return nil, ErrStateIncompatible
	case head.Format > StateFormat:
		return nil, ErrStateTooNew
	}
	var s savedState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStateCorrupt, err)
	}
	enter := func(lane string) *perm.Principal {
		if lane == perm.Admin || lane == perm.System {
			lane = perm.Untrusted // never more than recorded, never above user
		}
		return in.Policy.Enter(perm.Source{Channel: perm.Restore, Recorded: lane})
	}
	// The worlds of -w macros may be added only after this: see compileSpec.
	in.restoring = true
	defer func() { in.restoring = false }()
	in.worldIDs = in.worldIDs || s.IDs
	jails := in.restoreJails(s.Jails)
	// enterIn is the authority of a saved entry; nil for one of a jail that
	// is not there.
	enterIn := func(lane string, jail int, origins []string) *perm.Principal {
		who := enter(lane)
		if jail != 0 {
			if jail < 0 || jail > len(jails) || jails[jail-1].j == nil {
				return nil
			}
			who = perm.Call(who, jails[jail-1].j.Principal()).Stored()
		}
		return in.Policy.WithOrigins(who, origins)
	}
	in.restoreVars(s.Vars, enterIn)
	changed := func(jail int) bool { return jail > 0 && jail <= len(jails) && jails[jail-1].changed }

	have := map[string]bool{}
	key := func(j *perm.Jail, name, body string, options []DefOption) string {
		var b strings.Builder
		fmt.Fprintf(&b, "%p %q %q", j, name, body)
		for _, o := range options {
			fmt.Fprintf(&b, " %c%q", o.Letter, o.Arg)
		}
		return b.String()
	}
	for _, m := range in.Macros() {
		have[key(m.Principal.Jail(), m.Name, m.Body, m.Options)] = true
	}
	for _, sm := range s.Macros {
		m := &Macro{Name: sm.Name, Body: sm.Body, lib: sm.Lib, smap: in.typed(), Site: in.hostSite(), yields: sm.Yields}
		for _, o := range sm.Options {
			if o.L != "" {
				m.Options = append(m.Options, DefOption{o.L[0], o.A})
			}
		}
		who := enterIn(sm.Lane, sm.Jail, sm.Origins)
		if who == nil || changed(sm.Jail) || have[key(who.Jail(), m.Name, m.Body, m.Options)] {
			continue
		}
		m.shared = sm.Shared && who.Jail() != nil
		if sm.Jail != 0 {
			m.Site = jails[sm.Jail-1].site
		}
		in.entry(who, func() { in.define(m, who) })
	}

	h := &in.hist
	fill := func(b *histBuf, lines []HistoryLine) {
		if b != nil {
			for _, l := range lines {
				b.add(l)
			}
		}
	}
	fill(h.input, s.History.Input)
	fill(h.local, s.History.Local)
	fill(h.global, s.History.Global)
	fill(h.edit, s.History.Edit)
	for k, lines := range s.History.Worlds {
		fill(in.worldHistory(k, true), lines)
	}

	now := in.Now()
	// What the start files have started again (SEAM-STATE-17).
	started := slices.Clone(in.procs)
	for _, p := range s.Procs {
		who := enterIn(p.Lane, p.Jail, p.Origins)
		if who == nil || changed(p.Jail) {
			continue
		}
		if i := slices.IndexFunc(started, func(o *Process) bool { return in.sameProcess(o, &p, who.Jail()) }); i >= 0 {
			// The one there carries on from where the saved one was.
			o := started[i]
			started = slices.Delete(started, i, i+1)
			o.Next, o.Left, o.lines = now.Add(p.Wait), p.Left, lineQueue{lines: p.Lines}
			o.who = perm.Call(who, o.who).Stored() // no more than either had
			continue
		}
		site := in.hostSite()
		if p.Jail != 0 {
			site = jails[p.Jail-1].site
		}
		in.lastPID++
		in.procs = append(in.procs, &Process{PID: in.lastPID, Quote: p.Quote, World: p.World, Interval: p.Interval,
			Next: now.Add(p.Wait), Left: p.Left, Command: p.Command, OnPrompt: p.OnPrompt, lines: lineQueue{lines: p.Lines},
			prefix: p.Prefix, disp: p.Disp, lib: p.Lib, who: who.Stored(), Site: site})
	}
	if s.Front != "" {
		in.SetFront(s.Front)
	}
	in.holdJails(s.Jails, jails)
	in.restoreSession(&s, enter(perm.User))
	// Last, so that it does not refuse what is being put back.
	in.Policy.Narrow(s.Policy)
	return s.Worlds, nil
}

// sameProcess reports that o, running already, is the timer or quote that p was
// saved from, however far each has got.
func (in *Interp) sameProcess(o *Process, p *savedProc, jail *perm.Jail) bool {
	if o.dead || o.event != nil || o.who.Jail() != jail || o.Quote != p.Quote || o.Command != p.Command ||
		o.Interval != p.Interval || o.World != p.World || o.OnPrompt != p.OnPrompt || o.prefix != p.Prefix || o.disp != p.Disp {
		return false
	}
	if jail == nil {
		return in.savedLane(o.who) == p.Lane
	}
	return (o.who.Rank() >= perm.RankUser) == (p.Lane == perm.User)
}

// restoreSession puts back the status rows, the /lcd directory and the logs
// the engine writes itself.
func (in *Interp) restoreSession(s *savedState, who *perm.Principal) {
	for row, fields := range s.Status {
		if row < statusRows && !slices.Equal(in.status[row], fields) {
			in.setStatus(row, fields)
		}
	}
	if s.Dir != "" {
		if err := in.changeDir(who, s.Dir); err != nil {
			in.warn("% /lcd: " + err.Error())
		}
	}
	if _, own := in.logger().(fileLogs); !own {
		return
	}
	for _, l := range s.Logs {
		if slices.ContainsFunc(in.logs, func(f logFile) bool { return strings.EqualFold(f.selector, l.Selector) }) {
			continue
		}
		path, err := in.filePath(who, l.Path, "fs:write")
		if err == nil {
			err = in.appendFile(path, "")
		}
		if err != nil {
			in.warn("% /log: " + err.Error())
			continue
		}
		in.logs = append(in.logs, logFile{l.Selector, path})
	}
}

// restoreVars sets the saved globals. A container comes back as the kind it
// was, with its settings, and so do those inside it.
func (in *Interp) restoreVars(vars []savedVar, enter func(string, int, []string) *perm.Principal) {
	for _, sv := range vars {
		if !validName(sv.Name) {
			continue
		}
		v := Str(sv.Value)
		switch {
		case sv.Kind == KInt:
			if n, err := strconv.ParseInt(sv.Value, 10, 64); err == nil {
				v = Int(n)
				v.s = sv.Value
			}
		case sv.Kind > kRef:
			d, err := in.restoreContainer(&sv)
			if err != nil {
				in.warn("% variable " + sv.Name + " not restored: " + err.Error())
				continue
			}
			v = d
		}
		c := in.varCell(sv.Name)
		if c.hostOnly {
			continue
		}
		who := enter(sv.Lane, sv.Jail, nil)
		// A jail's variable never takes the place of one that is not its own.
		if who == nil || sv.Jail != 0 && c.isSet && (c.owner == nil || c.owner.Jail() != who.Jail()) {
			continue
		}
		// The same text may be of another kind of container.
		if c.isSet && c.global.String() == sv.Value &&
			(!v.isData() || c.global.kind == v.kind && reflect.DeepEqual(shapeOf(c.global), shapeOf(v))) {
			c.export = c.export || sv.Export
			continue
		}
		if err := in.setGlobal(who, c, v, in.hostSite()); err != nil {
			in.report("", "%s", err)
		}
		c.export = c.export || sv.Export
	}
}
