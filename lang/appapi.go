package lang

// What an application may ask of the engine or set in it, beyond running
// script (docs/specification/core/30-differences.md, ENH-03 and on).

import (
	"math/rand/v2"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/internal/data"
)

// Ceilings are limits an application sets and no script can raise (ENH-08).
// Zero leaves a limit as it is without one.
type Ceilings struct {
	Statements uint64 // statements in one run
	Recursion  int    // nesting of macro bodies and evaluated text
	Loads      int    // files loading one another; 0 is 32 (LOAD-06)
	StringSize int    // bytes in one string; at most the engine's 16 MiB
	Output     int    // bytes shown by one run
}

const defaultLoadNesting = 32

// SetCeilings replaces the application's limits.
func (in *Interp) SetCeilings(c Ceilings) { in.app.ceil = c }

func (in *Interp) stringLimit() int {
	if n := in.app.ceil.StringSize; n > 0 && n < maxString {
		return n
	}
	return maxString
}

// loadsFull reports that one more file would pass the load nesting limit.
func (in *Interp) loadsFull() bool {
	limit := in.app.ceil.Loads
	if limit <= 0 {
		limit = defaultLoadNesting
	}
	n := 0
	for i := in.floor; i < len(in.ex.frames); i++ {
		if in.ex.frames[i].load != nil {
			n++
		}
	}
	if n < limit {
		return false
	}
	in.report("", "load nesting limit (%d) exceeded", limit)
	return true
}

// spend counts output against the ceiling; false drops the line. Passing it
// stops the run.
func (in *Interp) spend(n int) bool {
	limit := in.app.ceil.Output
	if in.app.shown > limit {
		return false
	}
	if in.app.shown += n; in.app.shown <= limit {
		return true
	}
	in.alert(func() { in.Host.Warn("% output limit (" + strconv.Itoa(limit) + " bytes) exceeded.") })
	if len(in.ex.frames) > 0 {
		in.ended(EndInstrLimit)
		in.interrupted.Store(true)
		in.nextCheck = in.count
	}
	return false
}

// PauseAutomation stops, or lets go again, what triggers, hooks and timers
// send to a world (ENH-10). What the person types still goes.
func (in *Interp) PauseAutomation(world string, on bool) {
	key := strings.ToLower(world)
	switch {
	case !on:
		delete(in.app.paused, key)
	case key != "":
		if in.app.paused == nil {
			in.app.paused = map[string]int{}
		}
		if _, ok := in.app.paused[key]; !ok {
			in.app.paused[key] = 0
		}
	}
}

// AutomationPaused says whether world is paused, and how many lines were
// dropped for it.
func (in *Interp) AutomationPaused(world string) (dropped int, paused bool) {
	dropped, paused = in.app.paused[strings.ToLower(world)]
	return dropped, paused
}

// automatic reports that the running code was started by a trigger, a hook or
// a timer, not by the person.
func (in *Interp) automatic() bool {
	if in.curProc != nil || in.app.stepping > 0 || in.current != nil && in.current.auto {
		return true
	}
	for _, f := range in.ex.frames {
		if f.pass != nil || f.hook != nil {
			return true
		}
	}
	return false
}

// heldSend drops a line automation sends to a paused world.
func (in *Interp) heldSend(world string) bool {
	if len(in.app.paused) == 0 {
		return false
	}
	key := strings.ToLower(world)
	n, ok := in.app.paused[key]
	if !ok || !in.automatic() {
		return false
	}
	in.app.paused[key] = n + 1
	return true
}

// notConnected is the warning for a line that could not be sent (ENH-14).
func (in *Interp) notConnected(world, line string) string {
	if !in.NameUnsent || in.secretInput() {
		return "Not connected."
	}
	if world == "" {
		world = "no world"
	}
	n := 0
	for i := range line {
		if n++; n > 40 {
			line = line[:i] + "..."
			break
		}
	}
	return "Not connected to " + world + ": " + line
}

// TypedByPlayer reports, to an application's command or function, that the
// macro calling it was run directly by a line the person typed (ENH-19).
func (in *Interp) TypedByPlayer() bool {
	if in.source == nil || !in.source.Typed || in.floor != 0 || in.automatic() {
		return false
	}
	fs := in.ex.frames
	if len(fs) == 0 || len(fs) > 2 || fs[0].kind != fLine || len(fs) == 2 && fs[1].kind != fMacro {
		return false
	}
	for _, f := range fs {
		for _, s := range f.saved {
			if s.capture {
				return false
			}
		}
	}
	return true
}

// RestoreHistory puts saved lines, oldest first, before those a history
// already holds (ENH-16). The host is not told of them as new.
func (in *Interp) RestoreHistory(id HistoryID, lines []HistoryLine) {
	h := &in.hist
	var list []**histBuf
	switch id.Kind {
	case HistoryInput:
		list = []**histBuf{&h.input, &h.edit}
	case HistoryLocal:
		list = []**histBuf{&h.local}
	case HistoryGlobal:
		list = []**histBuf{&h.global}
	case HistoryWorld:
		if b := in.worldHistory(id.World, true); b != nil {
			list = []**histBuf{&b}
		}
	}
	for _, p := range list {
		b := *p
		all := append(slices.Clone(lines), b.lines()...)
		if n := len(all) - b.capacity; n > 0 {
			all = all[n:]
		}
		b.s, b.next = data.NewStore[HistoryLine](false, 0), 0
		for _, l := range all {
			b.add(l)
			b.last = l.Text
		}
	}
}

type limitFilter struct {
	match     Matcher
	invert    bool
	attrs, on bool
}

// noteLimit keeps what /limit, /relimit and /unlimit asked of the screen.
func (in *Interp) noteLimit(op, args string) {
	key := strings.ToLower(in.Here())
	old := in.app.limits[key]
	var f limitFilter
	switch op {
	case "unlimit", "relimit":
		if old == nil {
			return
		}
		old.on = op == "relimit"
		return
	case "limit":
		f.on = true
		style := MatchGlob
		if in.vMatching.isSet {
			style = MatchStyle(in.vMatching.global.n)
		}
		rest := strings.TrimLeft(args, " \t")
		for strings.HasPrefix(rest, "-") {
			word, r, err := cutOption(rest, "am")
			if err != nil {
				in.reportOption("LIMIT", err)
				return
			}
			rest = strings.TrimLeft(r, " \t")
			if word == "-" || word == "--" {
				break
			}
		letters:
			for i := 1; i < len(word); i++ {
				switch word[i] {
				case 'a':
					f.attrs = true
				case 'v':
					f.invert = true
				case 'm':
					if st, ok := in.matchStyle(word[i+1:]); ok {
						style = st
					}
					break letters
				}
			}
		}
		if rest != "" {
			m, err := in.matcher(style, rest)
			if err != nil {
				return
			}
			f.match = m
		}
	default:
		return
	}
	if in.app.limits == nil {
		in.app.limits = map[string]*limitFilter{}
	}
	in.app.limits[key] = &f
}

// PassesLimit reports whether a stored line passes world's current /limit
// (ENH-17). Nothing is run.
func (in *Interp) PassesLimit(world string, l HistoryLine) bool {
	f := in.app.limits[strings.ToLower(world)]
	if f == nil || !f.on {
		return true
	}
	ok := true
	if f.attrs {
		ok = l.Attrs != "" || len(l.Spans) > 0
	}
	if ok && f.match != nil {
		_, ok = f.match.Match(l.Text)
	}
	return ok != f.invert
}

// appRenamed and appRemoved carry what is kept by world name.
func (in *Interp) appRenamed(old, name string) {
	from, to := strings.ToLower(old), strings.ToLower(name)
	if n, ok := in.app.paused[from]; ok {
		delete(in.app.paused, from)
		in.app.paused[to] = n
	}
	if f := in.app.limits[from]; f != nil {
		delete(in.app.limits, from)
		in.app.limits[to] = f
	}
}

func (in *Interp) appRemoved(world string) {
	delete(in.app.paused, strings.ToLower(world))
	delete(in.app.limits, strings.ToLower(world))
}

// ImportEnvironment makes the variables of environ ("NAME=value") exported
// globals. A string setting found there, such as TERM or LANG, keeps the
// environment's value (ENH-03); other settings keep their own. An application
// that wants no import does not call it.
func (in *Interp) ImportEnvironment(environ []string) {
	for _, e := range environ {
		name, value, ok := strings.Cut(e, "=")
		if !ok || !validName(name) {
			continue
		}
		c := in.varCell(name)
		if c.special != nil && c.special.Kind != SpecialString || c.isSet && c.special == nil {
			continue
		}
		c.global, c.isSet, c.export = Str(value), true, true
		if in.app.fromEnv == nil {
			in.app.fromEnv = map[string]bool{}
		}
		in.app.fromEnv[name] = true
	}
	in.watchMail(false)
}

// GlobalVar is one global variable (ENH-20).
type GlobalVar struct {
	Name, Value string
	Exported    bool
	FromEnv     bool // it came from ImportEnvironment
}

// Globals lists the set global variables by name.
func (in *Interp) Globals() []GlobalVar {
	var out []GlobalVar
	for _, name := range in.VarNames() {
		c := in.vars[name]
		out = append(out, GlobalVar{name, c.global.String(), c.export, in.app.fromEnv[name]})
	}
	return out
}

// SpecialInfo describes a setting: its kind and, for an enumeration, the words
// it takes.
func (in *Interp) SpecialInfo(name string) (Special, bool) {
	c := in.lookupVar(name)
	if c == nil || c.special == nil {
		return Special{}, false
	}
	s := *c.special
	s.Words = slices.Clone(s.Words)
	return s, true
}

// Builtin is one built-in command or function (ENH-21).
type Builtin struct {
	Name           string
	Function       bool
	Stub, Disabled bool // a stub only says it is not supported
	Help, Usage    string
}

type helpText struct{ help, usage string }

// Builtins lists the built-in commands and functions, commands first.
func (in *Interp) Builtins() []Builtin {
	var out []Builtin
	add := func(name string, function, stub bool) {
		b := Builtin{Name: name, Function: function, Stub: stub, Disabled: in.app.isOff(name, function)}
		h := in.app.help[strings.ToLower(name)]
		b.Help, b.Usage = h.help, h.usage
		out = append(out, b)
	}
	var names []string
	for name, c := range in.cmds {
		if c.builtin != nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		add(name, false, slices.Contains(stubCommands, name) && !in.cmds[name].builtin.replaced)
	}
	names = names[:0]
	for name := range in.funcs {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		stub := slices.ContainsFunc(stubFunctions, func(s struct{ name, capability string }) bool { return s.name == name })
		add(name, true, stub && !in.app.replacedFn[name])
	}
	return out
}

func (a *appState) isOff(name string, function bool) bool {
	if function {
		return a.offFn[name] != nil
	}
	return a.offCmd[name] != nil
}

// Disable turns a built-in command and function of a name off, or on again.
// Script that uses it is told "/name: disabled" and gets 0. A macro of the
// name still runs. It reports whether there was such a built-in.
func (in *Interp) Disable(name string, off bool) bool {
	key := strings.ToLower(name)
	found := false
	say := func() Value {
		in.reportIn("/"+key, "disabled")
		return Int(0)
	}
	if c := in.cmds[key]; c != nil && c.builtin != nil {
		found = true
		switch old := in.app.offCmd[key]; {
		case off && old == nil:
			if in.app.offCmd == nil {
				in.app.offCmd = map[string]*builtin{}
			}
			in.app.offCmd[key] = c.builtin
			c.builtin = &builtin{name: c.builtin.name, fn: func(*Call) Value { return say() }}
		case !off && old != nil:
			c.builtin = old
			delete(in.app.offCmd, key)
		}
	}
	if f := in.funcs[name]; f != nil {
		found = true
		switch old := in.app.offFn[name]; {
		case off && old == nil:
			if in.app.offFn == nil {
				in.app.offFn = map[string]*Function{}
			}
			in.app.offFn[name] = f
			g := *f
			g.Refs, g.borrows = false, false
			g.Fn = func(*Call, []Value) (Value, error) { return say(), nil }
			in.RegisterFunction(&g)
		case !off && old != nil:
			in.RegisterFunction(old)
			delete(in.app.offFn, name)
		}
	}
	return found
}

// SetHelp attaches help and usage text to a command or function.
func (in *Interp) SetHelp(name, help, usage string) {
	if in.app.help == nil {
		in.app.help = map[string]helpText{}
	}
	in.app.help[strings.ToLower(name)] = helpText{help, usage}
}

// Help is the help and usage text of a name; ok is false for none.
func (in *Interp) Help(name string) (help, usage string, ok bool) {
	h, ok := in.app.help[strings.ToLower(name)]
	return h.help, h.usage, ok
}

// MacroChange tells an application that a macro was defined or removed.
type MacroChange struct {
	Num     int
	Name    string
	Removed bool
}

// ObserveMacros calls fn after each definition and removal; nil stops it. fn
// must not run script.
func (in *Interp) ObserveMacros(fn func(MacroChange)) { in.app.observer = fn }

func (in *Interp) changed(m *Macro, removed bool) {
	in.indexTrigger(m, removed)
	if fn := in.app.observer; fn != nil {
		fn(MacroChange{m.Num, m.Name, removed})
	}
}

// Preview is what the triggers would do to a line's display, without running a
// body, using up a shot or recording the line (ENH-22). A trigger with a -E
// condition is left out, and of equals the first is taken.
func (in *Interp) Preview(l Line) LineResult {
	p := in.newPass()
	p.cands = in.trig.candidates(l.Text, p.cands)
	p.text, p.world, p.global = l.Text, l.World, l.World == ""
	p.spans = lineSpans(l.Text, l.Spans)
	if l.Attrs != "" {
		p.in, _ = parseAttrs(l.Attrs, "")
	}
	caps := in.caps
	var best *Macro
	for _, m := range p.cands {
		if m.spec.cond != nil || m.spec.chance < 100 || !in.matches(p, m) {
			continue
		}
		switch {
		case m.spec.fall || m.Principal.Jail() != nil:
			in.applyAttrs(p, m)
		case best == nil || m.spec.priority > best.spec.priority:
			best = m
		}
	}
	if best != nil {
		in.applyAttrs(p, best)
	}
	in.caps = caps
	r := LineResult{Text: l.Text, Spans: p.spans, Attrs: p.out.style, Gag: p.out.gag, NoLog: p.out.nolog,
		NoHistory: p.out.nohistory, NoActivity: p.out.noactivity, Bell: p.out.bell}
	in.freePass(p)
	return r
}

// randN is a random number in [0, n).
func (in *Interp) randN(n int64) int64 {
	if in.Random != nil {
		return in.Random(n)
	}
	return rand.Int64N(n)
}

func (in *Interp) intN(n int) int { return int(in.randN(int64(n))) }

// AddMatchStyle adds a pattern style, usable as -m<name>. The four built-in
// names cannot be replaced.
func (in *Interp) AddMatchStyle(name string, compile func(pattern string) (Matcher, error)) bool {
	if name == "" || compile == nil || slices.Contains(matchNames, name) || strings.ContainsAny(name, " \t") {
		return false
	}
	for i := range in.app.styles {
		if in.app.styles[i].name == name {
			in.app.styles[i].compile = compile
			return true
		}
	}
	in.app.styles = append(in.app.styles, appStyle{name, compile})
	return true
}

type appStyle struct {
	name    string
	compile func(string) (Matcher, error)
}

func (in *Interp) matchStyle(s string) (MatchStyle, bool) {
	for i, a := range in.app.styles {
		if a.name == s {
			return MatchStyle(len(matchNames) + i), true
		}
	}
	return matchStyle(s)
}

func (in *Interp) styleName(st MatchStyle) string {
	if i := int(st) - len(matchNames); i >= 0 && i < len(in.app.styles) {
		return in.app.styles[i].name
	}
	return matchNames[st]
}

// gameAddress reads a pasted URL (WORLD-11). Anything else, a bad port
// included, is ordinary text.
func gameAddress(s string) (host, port string, tls, ok bool) {
	if !strings.Contains(s, "://") {
		return "", "", false, false
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", "", false, false
	}
	web := false
	switch strings.ToLower(u.Scheme) {
	case "telnet":
		port = "23"
	case "telnets", "tls", "ssl":
		port, tls = "992", true
	case "ws", "http":
		port, web = "80", true
	case "wss", "https":
		port, tls, web = "443", true, true
	default:
		return "", "", false, false
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return "", "", false, false
		}
		port = p
	} else if _, p, err := net.SplitHostPort(u.Host); err == nil && p == "" {
		return "", "", false, false
	}
	if !web {
		return u.Hostname(), port, tls, true
	}
	u.User = nil
	u.Scheme = "ws"
	if tls {
		u.Scheme = "wss"
	}
	return u.String(), port, tls, true
}

// appState is what these keep.
type appState struct {
	ceil     Ceilings
	notes    []string // the ";;; -" lines before the line being loaded
	shown    int
	stepping int // timer steps running
	paused   map[string]int
	limits   map[string]*limitFilter
	id       Identity
	fromEnv  map[string]bool
	offCmd   map[string]*builtin
	offFn    map[string]*Function
	help     map[string]helpText
	observer func(MacroChange)
	styles   []appStyle
	// byTrigger is for macro_query(); nil until one asks by trigger.
	byTrigger map[string][]*Macro
	// replacedFn are the built-in functions an application supplied.
	replacedFn map[string]bool
}
