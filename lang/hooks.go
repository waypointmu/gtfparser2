package lang

import (
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// The hook events (core/11-hooks.md). The order is internal: a definition
// keeps a bit per event.
const eventNames = "ACTIVITY BAMF BGTEXT BGTRIG CONFAIL CONFLICT CONNECT DISCONNECT ICONFAIL KEYBOARD KILL " +
	"LOAD LOADFAIL LOG LOGIN MAIL MORE NOMACRO PENDING PREACTIVITY PROCESS PROMPT PROXY REDEF RESIZE SEND " +
	"SHADOW SHELL SIGHUP SIGTERM SIGUSR1 SIGUSR2 WORLD " +
	// From here on the host enables them (HOOK-08).
	"ATCP OPTION102 GMCP MSDP GMCP_LOGIN VARCHANGE WORLD_RENAMED WORLD_READY GTF_BOOT_DONE CONTROL " +
	"PANEL_FOCUS PANEL_OPEN PANEL_CLOSE PANEL_ATTENTION SQUAT_CONNECT SQUAT_DISCONNECT SQUAT_PAIR"

const firstOptional = "ATCP"

var (
	events        = strings.Fields(eventNames)
	optionalFrom  = slices.Index(events, firstOptional)
	evCONFLICT    = eventIndex("CONFLICT")
	evKEYBOARD    = eventIndex("KEYBOARD")
	evLOAD        = eventIndex("LOAD")
	evLOADFAIL    = eventIndex("LOADFAIL")
	evNOMACRO     = eventIndex("NOMACRO")
	evPROMPT      = eventIndex("PROMPT")
	evREDEF       = eventIndex("REDEF")
	evKILL        = eventIndex("KILL")
	evPROCESS     = eventIndex("PROCESS")
	evSHELL       = eventIndex("SHELL")
	evSEND        = eventIndex("SEND")
	evSHADOW      = eventIndex("SHADOW")
	evVARCHANGE   = eventIndex("VARCHANGE")
	messageByName = map[string]string{
		"ACTIVITY": "%% Activity in world %s", "BGTRIG": "%% Trigger in world %s",
		"CONNECT": "%% Connected to %s.", "DISCONNECT": "%% Connection to %s closed by foreign host.",
		"MAIL": "%% You have new mail in %s", "BAMF": "%% Bamfing to %s",
		"LOG": "%% Logging to file %s", "PENDING": "%% Trying to connect to %s.",
		"CONFAIL": "%% Connection to %s failed", "ICONFAIL": "%% Intermediate connection to %s failed",
	}
)

func eventIndex(name string) int {
	for i, n := range strings.Fields(eventNames) {
		if strings.EqualFold(n, name) {
			return i
		}
	}
	return -1
}

func (in *Interp) enabled(i int) bool { return i < optionalFrom || in.optional&(1<<i) != 0 }

// EnableHookEvents turns on optional events (HOOK-08).
func (in *Interp) EnableHookEvents(names ...string) error {
	for _, n := range names {
		i := eventIndex(n)
		if i < 0 {
			return fmt.Errorf("unknown hook event %q", n)
		}
		in.optional |= 1 << i
	}
	return nil
}

// eventMask reads "A|B|C"; "*" or nothing is every event (HK-2).
func (in *Interp) eventMask(names string) (uint64, error) {
	if names == "" || names == "*" {
		return 1<<len(events) - 1, nil
	}
	var mask uint64
	for _, n := range strings.Split(names, "|") {
		if n == "*" {
			return 1<<len(events) - 1, nil
		}
		if strings.EqualFold(n, "BACKGROUND") {
			n = "BGTRIG"
		}
		i := in.eventNamed(n)
		if i < 0 || !in.enabled(i) {
			hint := ""
			if strings.EqualFold(n, "CONNETFAIL") {
				hint = `; see "/help /connect"`
			}
			return 0, fmt.Errorf("invalid hook event %q%s", strings.ToUpper(n), hint)
		}
		mask |= 1 << i
	}
	return mask, nil
}

func (in *Interp) addHook(m *Macro) {
	if u := m.spec.user; u != "" {
		in.userHooks[u] = insertSorted(in.userHooks[u], m)
	}
	for mask := m.spec.events; mask != 0; mask &= mask - 1 {
		i := bits.TrailingZeros64(mask)
		in.hooks[i] = insertSorted(in.hooks[i], m)
	}
}

func (in *Interp) removeHook(m *Macro) {
	if u := m.spec.user; u != "" {
		in.userHooks[u] = removeSorted(in.userHooks[u], m)
	}
	for mask := m.spec.events; mask != 0; mask &= mask - 1 {
		i := bits.TrailingZeros64(mask)
		in.hooks[i] = removeSorted(in.hooks[i], m)
	}
}

// HookEvent is an event the host raises.
type HookEvent struct {
	Name      string
	Args      []string
	World     string
	Message   string // replaces the default message if HasMsg
	HasMsg    bool
	NoMessage bool
}

// HookResult says what ran. Count is the non-quiet bodies (HOOK-05).
type HookResult struct {
	Count int
	Ran   []*Macro
}

// HookMessage is an event's default message.
type HookMessage struct {
	Event string
	World string
	Text  string
	Attrs string
	Gag   bool // a hook suppressed it
}

// HookDisplayHost is a Host that shows event messages itself.
type HookDisplayHost interface{ HookMessage(HookMessage) }

// selectHooks picks what an event runs, in order (HOOK-02, TRG-03).
func (in *Interp) selectHooks(ev int, text, world string, cause *perm.Principal) []*Macro {
	var run, equal []*Macro
	floor, floorRank, floored := 0, 0, false
	start := in.lastNum
	for _, m := range slices.Clone(in.hooks[ev]) {
		s := &m.spec
		if s.dead || m.Num > start {
			continue
		}
		if floored && s.priority < floor && !in.protected(floorRank, m) {
			continue
		}
		if ev == evVARCHANGE && !in.mayWatch(m, text) {
			continue
		}
		if s.world != "" && !sameWorld(s.world, world) {
			continue
		}
		if j := m.Principal.Jail(); j != nil && !strings.EqualFold(j.World, world) {
			continue
		}
		if cause != nil && cause.Jailed() && !perm.CanCall(cause, m.Principal, false, false) {
			continue
		}
		if s.hook != nil {
			if _, ok := s.hook.Match(text); !ok {
				continue
			}
		}
		if s.worldType != nil {
			if in.WorldType == nil {
				continue
			}
			if _, ok := s.worldType.Match(in.WorldType(world)); !ok {
				continue
			}
		}
		if in.Policy.Check(m.Principal, "hook") != nil ||
			ev == evSEND && m.Principal.Jail() != nil && in.Policy.Check(m.Principal, "input") != nil {
			continue
		}
		if s.cond != nil && !in.evalSync(m.Principal, s.cond).Bool() {
			continue
		}
		switch {
		case s.fall || m.Principal.Jail() != nil || floored && s.priority < floor:
			run = append(run, m)
		case !floored:
			floored, floor, floorRank = true, s.priority, m.Principal.SelfRank()
			equal = append(equal, m)
		case s.priority == floor:
			equal = append(equal, m)
		}
	}
	if len(equal) > 0 {
		run = append(run, equal[in.intN(len(equal))])
	}
	return run
}

// hookRun is the native frame running the bodies of an event.
type hookRun struct {
	ev    int
	list  []*Macro
	i     int
	text  string
	cause *perm.Principal
	res   *HookResult

	user  *eventInfo // an emitted event (events.go)
	outer *eventInfo
	world string
	caps  captures // the caller's, put back after the run
}

func (in *Interp) hookStep(f *frame) bool {
	h := f.hook
	for h.i < len(h.list) {
		m := h.list[h.i]
		h.i++
		s := &m.spec
		if s.dead || !in.enumOn(in.vHook) {
			continue
		}
		limit := int(in.vMaxHook.global.Int())
		hookRate := &in.hookRate
		if in.ctx != nil {
			hookRate = &in.ctx.hookRate
		}
		if !hookRate.allow(in.Now(), limit) {
			in.alert(func() {
				in.reportIn("TRIGGER", "Hook rate exceeded %%max_hook (%d) in less than 10s.  Setting %%hook off.", limit)
			})
			in.setSpecial(in.vHook, "off")
			continue
		}
		if s.chance < 100 && in.intN(100) >= s.chance {
			continue
		}
		in.caps = h.caps
		if s.hookRe {
			if g, ok := s.hook.Match(h.text); ok {
				in.caps = captures{h.text, g, nil}
			}
		}
		if s.shots > 0 {
			if s.shots--; s.shots == 0 {
				in.remove(m)
			}
		}
		if m.Body == "" {
			continue
		}
		who := m.Principal
		if h.cause != nil {
			who = perm.Call(h.cause, who)
		}
		name := m.Name
		if name == "" {
			name = "#" + strconv.Itoa(m.Num)
		}
		m.used[usedHook]++
		if in.dbg != nil {
			in.dbg.event = events[h.ev]
		}
		if !in.pushMacro(m, splitArgs(name, h.text), rNone, who) {
			continue
		}
		h.res.Ran = append(h.res.Ran, m)
		if !s.quiet {
			h.res.Count++
		}
		return true
	}
	f.status = Int(int64(h.res.Count))
	f.value = f.status
	return false
}

// fireHooks selects, shows the default message unless a hook gags it, and runs
// the bodies (HOOK-03, HOOK-04). cause is the script that raised the event, nil
// for the host: a script's event never gives a hook more than the script has.
// show may be nil.
func (in *Interp) fireHooks(ev int, text, world string, cause *perm.Principal, show func(lineAttrs)) HookResult {
	var res HookResult
	h, who := in.prepareHooks(ev, text, world, cause, show, &res)
	if h == nil {
		return res
	}
	old := in.ctx
	in.ctx = in.space(world)
	in.entry(who, func() { in.pushHooks(h, who) })
	in.ctx = old
	return res
}

// prepareHooks selects and shows; the run is nil if there is nothing to run.
func (in *Interp) prepareHooks(ev int, text, world string, cause *perm.Principal, show func(lineAttrs),
	res *HookResult) (*hookRun, *perm.Principal) {
	list := in.selectHooks(ev, text, world, cause)
	if in.dbg != nil {
		in.seeEvent(SeenEvent{Name: events[ev], World: world, Text: text, Handled: len(list) > 0})
	}
	var attrs lineAttrs
	for _, m := range list {
		attrs.add(m.spec.attrs)
	}
	if !in.enumOn(in.vGag) {
		attrs.gag = false
	}
	if !in.enumOn(in.vHilite) {
		attrs = lineAttrs{gag: attrs.gag}
	}
	if show != nil {
		show(attrs)
	}
	if len(list) == 0 || !in.enumOn(in.vHook) {
		return nil, nil
	}
	who := cause
	if who == nil {
		who = in.server()
	}
	return &hookRun{ev: ev, list: list, text: text, cause: cause, res: res}, who
}

func (in *Interp) pushHooks(h *hookRun, who *perm.Principal) {
	f := in.newFrame(fNative, rCmd)
	f.hook, f.args, f.who = h, &argList{}, who
	f.native = in.hookFn
	h.caps = in.caps
	in.enter(f, false)
}

// raise is an event the engine itself causes. message prints the diagnostic it
// replaces, and may be nil. It returns the number of counted bodies.
func (in *Interp) raise(ev int, text string, message func()) int {
	if len(in.hooks[ev]) == 0 {
		if in.dbg != nil {
			in.seeEvent(SeenEvent{Name: events[ev], World: in.Here(), Text: text})
		}
		if message != nil {
			message()
		}
		return 0
	}
	return in.fireHooks(ev, text, in.Here(), in.who(), func(a lineAttrs) {
		if message != nil && !a.gag {
			message()
		}
	}).Count
}

// FireHook raises an event for the host. It never returns nil.
func (in *Interp) FireHook(e HookEvent) *HookResult {
	ev, text, world, show, ok := in.hostHook(e)
	if !ok {
		return &HookResult{}
	}
	res := in.fireHooks(ev, text, world, nil, show)
	if events[ev] == "DISCONNECT" {
		in.sessionEnded(world)
	}
	return &res
}

// hostHook reads an event the host raises.
func (in *Interp) hostHook(e HookEvent) (ev int, text, world string, show func(lineAttrs), ok bool) {
	ev = in.eventNamed(e.Name)
	if ev < 0 || !in.enabled(ev) {
		in.warn(fmt.Sprintf("%% invalid hook event %q", e.Name))
		return
	}
	world = e.World
	if world == "" {
		world = in.foreground()
	}
	text = strings.Join(e.Args, " ")
	in.connectEvent(events[ev], world, e.Args)
	if events[ev] == "DISCONNECT" {
		in.WorldDisconnected(world)
	}
	msg := e.Message
	if !e.HasMsg {
		msg = defaultMessage(events[ev], e.Args)
	}
	show = func(a lineAttrs) {
		if msg == "" || e.NoMessage {
			return
		}
		in.recordMessage(msg, world, a, nil)
		if h, ok := in.Host.(HookDisplayHost); ok {
			style := a.style
			if style == "" {
				style = in.text("info_attr")
			}
			h.HookMessage(HookMessage{Event: events[ev], World: world, Text: msg, Attrs: style, Gag: a.gag})
		} else if !a.gag {
			in.Host.Echo(msg)
		}
	}
	return ev, text, world, show, true
}

// defaultMessage is an event's message for its arguments: a connection's gives
// the cipher or the reason too, when the host passes them (HOOK-CONNECT,
// -DISCONNECT, -CONFAIL).
func defaultMessage(event string, args []string) string {
	f := messageByName[event]
	if f == "" || len(args) == 0 {
		return ""
	}
	rest := strings.TrimSpace(strings.Join(args[1:], " "))
	switch {
	case rest == "":
	case event == "CONNECT":
		return "% Connected to " + args[0] + " using cipher " + rest + "."
	case event == "DISCONNECT":
		return "% Connection to " + args[0] + " closed: " + strings.TrimSuffix(rest, ".") + "."
	case event == "CONFAIL" || event == "ICONFAIL":
		return fmt.Sprintf(f, args[0]) + ": " + rest
	}
	return fmt.Sprintf(f, args[0])
}

// FireHookArgs is FireHook with positional arguments.
func (in *Interp) FireHookArgs(name string, args ...string) *HookResult {
	return in.FireHook(HookEvent{Name: name, Args: args})
}

// triggerHook is /trigger -h<event> text (HK-4: the reference prints the text).
func (in *Interp) triggerHook(c *Call, name, text, world string, listing bool) Value {
	ev := in.eventNamed(name)
	if ev < 0 || !in.enabled(ev) {
		return c.report("invalid hook event %q", name)
	}
	if listing {
		return in.list(c, nil, in.selectHooks(ev, text, world, c.f.who), true)
	}
	if text != "" && !noHandText[events[ev]] {
		c.Out(text)
	}
	// -w picks the hooks of that world; the context stays the caller's.
	var res HookResult
	if h, who := in.prepareHooks(ev, text, world, c.f.who, nil, &res); h != nil {
		in.entry(who, func() { in.pushHooks(h, who) })
	}
	if !in.enumOn(in.vHook) {
		return Int(0)
	}
	return Int(int64(res.Count))
}

// noHandText are the events whose text /trigger -h does not print (HK-4).
var noHandText = map[string]bool{"BAMF": true, "CONFAIL": true, "CONNECT": true, "DISCONNECT": true,
	"ICONFAIL": true, "PENDING": true, "PROXY": true, "WORLD": true}

// sendText sends a line a body or the keyboard produced, unless a SEND hook
// takes it (HK-9).
func (in *Interp) sendText(line string) bool {
	if (len(in.hooks[evSEND]) > 0 || in.dbg != nil) && in.raise(evSEND, line, nil) > 0 {
		return true
	}
	return in.send(line)
}

func (in *Interp) hookCommand(c *Call) Value {
	args := strings.Trim(c.Args, " \t")
	switch {
	case args == "":
		if in.enumOn(in.vHook) {
			c.Out("% Hooks enabled")
		} else {
			c.Out("% Hooks disabled")
		}
		return Int(1)
	case strings.EqualFold(args, "on") || strings.EqualFold(args, "off"):
		return Bool(in.setting(c, in.vHook, strings.ToLower(args)))
	}
	pattern, body := splitEq(args)
	return in.quick(c, pattern, body, DefOption{'p', "0"}, DefOption{'h', pattern})
}
