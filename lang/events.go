package lang

// Events with data (PROP-30 to -34): /on, /emit and emit(), and the seam by
// which an application (its Lua or JavaScript side) emits into and hears the
// public names.

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

const (
	userEvent  = "user:" // the prefix of -h'user:name'
	maxEmitted = 8       // events inside events (PROP-32)
)

// eventInfo is what a handler of an event can ask about it.
type eventInfo struct {
	name, lane, source string
	data               Value
}

// Event is an event as an application hears it.
type Event struct {
	Name, World  string
	Data         Value
	Lane, Source string
	FromHost     bool // emitted by the application itself
}

// JSON is the event's data as JSON, for Lua or JavaScript.
func (e Event) JSON() string {
	var b strings.Builder
	appendJSON(&b, e.Data)
	return b.String()
}

type listener struct {
	name string // "" hears every name
	fn   func(Event)
}

// Listen calls fn for each emitted event of name ("" for all), as it is
// emitted and before the handlers run. A jail's events are not heard. fn may
// call back into the engine. The result removes it.
func (in *Interp) Listen(name string, fn func(Event)) (cancel func()) {
	l := &listener{strings.ToLower(name), fn}
	in.listeners = append(in.listeners, l)
	return func() {
		if i := slices.Index(in.listeners, l); i >= 0 {
			in.listeners = slices.Delete(in.listeners, i, i+1)
		}
	}
}

func validEvent(name string) bool {
	return name != "" && !strings.ContainsAny(name, " \t|*\"'")
}

// eventDepth counts the events now being handled.
func (in *Interp) eventDepth() int {
	n := in.emitting
	for _, f := range in.ex.frames {
		if f.hook != nil && f.hook.user != nil {
			n++
		}
	}
	return n
}

// selectHandlers picks every handler the emitter reaches, in priority order.
func (in *Interp) selectHandlers(name, text, world string, who *perm.Principal) []*Macro {
	var run []*Macro
	for _, m := range slices.Clone(in.userHooks[strings.ToLower(name)]) {
		s := &m.spec
		if s.dead || s.world != "" && !sameWorld(s.world, world) {
			continue
		}
		// A jail's events stay in it, and it hears only its own world.
		j := m.Principal.Jail()
		if e := who.Jail(); e != nil && j != e || e == nil && j != nil && !strings.EqualFold(j.World, world) {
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
		if in.Policy.Check(m.Principal, "hook") != nil {
			continue
		}
		// A lane for which the name is private does not hear it (LANE-53).
		if level, _ := in.Policy.Level(m.Principal.SelfRank(), perm.Def{Name: userEvent + strings.ToLower(name)}); level == perm.Private {
			continue
		}
		if s.cond != nil && !in.evalSync(m.Principal, s.cond).Bool() {
			continue
		}
		run = append(run, m)
	}
	return run
}

// prepareEvent checks and selects, and tells the listeners. The run is nil if
// no handler is to run.
func (in *Interp) prepareEvent(name string, data Value, world, source string, who *perm.Principal, host bool,
	res *HookResult) (*hookRun, error) {
	if !validEvent(name) {
		return nil, errors.New("invalid event name")
	}
	lower := strings.ToLower(name)
	if in.dbg != nil {
		in.seeEvent(SeenEvent{Name: name, World: world, Text: data.String(), User: true, Source: source,
			Handled: len(in.userHooks[lower]) > 0})
	}
	// A lock on user:<name> keeps lower lanes from emitting it (PROP-33).
	if level, by := in.Policy.Level(who.Rank(), perm.Def{Name: userEvent + lower}); level >= perm.Lock {
		return nil, &perm.Refusal{Who: in.Policy.Who(who), Name: userEvent + lower, Lane: by, Level: level}
	}
	if in.eventDepth() >= maxEmitted {
		return nil, errors.New("events nested too deeply")
	}
	info := &eventInfo{name: name, lane: in.Policy.LaneName(who), source: source, data: data}
	data.share()
	info.data = data
	if len(in.listeners) > 0 && !who.Jailed() {
		in.emitting++
		for _, l := range slices.Clone(in.listeners) {
			if l.name == "" || l.name == lower {
				l.fn(Event{Name: name, World: world, Data: data, Lane: info.lane, Source: source, FromHost: host})
			}
		}
		in.emitting--
	}
	text := data.String()
	list := in.selectHandlers(name, text, world, who)
	if len(list) == 0 {
		return nil, nil
	}
	return &hookRun{list: list, text: text, res: res, user: info, world: world}, nil
}

// eventStep runs the handlers of an event one by one, each in its own lane.
func (in *Interp) eventStep(f *frame) bool {
	h := f.hook
	for h.i < len(h.list) {
		m := h.list[h.i]
		h.i++
		s := &m.spec
		if s.dead || s.chance < 100 && in.intN(100) >= s.chance {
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
		h.res.Count++
		if m.Body == "" {
			continue
		}
		name := m.Name
		if name == "" {
			name = "#" + strconv.Itoa(m.Num)
		}
		in.event = h.user
		m.used[usedHook]++
		if in.pushMacro(m, splitArgs(name, h.text), rNone, m.Principal) {
			return true
		}
	}
	in.event = h.outer
	f.status = Int(int64(h.res.Count))
	f.value = f.status
	return false
}

func (in *Interp) pushEvent(h *hookRun, ret retKind) *frame {
	if in.eventFn == nil {
		in.eventFn = in.eventStep
	}
	h.outer = in.event
	f := in.newFrame(fNative, ret)
	f.hook, f.args = h, &argList{}
	f.native = in.eventFn
	h.caps = in.caps
	in.enter(f, false)
	return f
}

// emitHere emits for the running script; the handlers run from the frame
// stack, so that they can be stopped and can wait.
func (in *Interp) emitHere(c *Call, name, world string, data Value) Value {
	who := c.f.who
	source := in.Location(in.site()).File
	h, err := in.prepareEvent(name, data, world, source, who.Stored(), false, &HookResult{})
	if err != nil {
		in.report("EMIT", "%s", err)
		return Int(0)
	}
	if h == nil || in.full() {
		return Int(0)
	}
	f := in.pushEvent(h, c.ret)
	f.negate = c.negate
	in.switchFrame(f, in.space(world))
	c.deferred = true
	return Value{}
}

func (in *Interp) hostEvent(name, world string, data Value) (*hookRun, *perm.Principal, *HookResult, error) {
	who := in.principal()
	if world == "" {
		world = in.Here()
	}
	res := &HookResult{}
	h, err := in.prepareEvent(name, data, world, in.callSource().Name, who, true, res)
	return h, who, res, err
}

// Emit raises an event for the application and runs its handlers to the end.
// The lane is that of the source set with Do. It returns the handlers run.
func (in *Interp) Emit(name, world string, data Value) (int, error) {
	h, who, res, err := in.hostEvent(name, world, data)
	if err != nil || h == nil {
		return 0, err
	}
	old := in.ctx
	in.ctx = in.space(h.world)
	in.entry(who, func() { in.pushEvent(h, rNone) })
	in.ctx, in.event = old, h.outer
	return res.Count, nil
}

// StartEmit is Emit as a run that may be suspended.
func (in *Interp) StartEmit(name, world string, data Value, done func(int, error)) bool {
	h, who, res, err := in.hostEvent(name, world, data)
	if err != nil || h == nil {
		done(0, err)
		return true
	}
	old := in.ctx
	in.ctx = in.space(h.world)
	return in.begin(who, old, func() { in.pushEvent(h, rNone) }, func(Value) {
		in.ctx, in.event = old, h.outer
		done(res.Count, nil)
	})
}

// DecodeJSON makes a value of JSON from Lua or JavaScript.
func (in *Interp) DecodeJSON(s string) (Value, error) { return in.decodeJSON(s) }

// onCommand is /on [def options] name [pattern] = body, short for
// /def [def options] -h'user:name [pattern]'.
func (in *Interp) onCommand(c *Call) Value {
	d, bad := parseDef(strings.Trim(c.Args, " \t"))
	if d == nil {
		return c.report("invalid option %s", bad[:1])
	}
	name, pattern, _ := strings.Cut(d.Name, " ")
	if !validEvent(name) || !strings.Contains(c.Args, "=") {
		return c.report("usage: /on [options] name [pattern] = body")
	}
	spec := userEvent + name
	if pattern = strings.TrimLeft(pattern, " \t"); pattern != "" {
		spec += " " + pattern
	}
	return in.quick(c, "", d.Body, append(d.Options, DefOption{'h', spec})...)
}

// emitCommand is /emit [-w<world>] name [data].
func (in *Interp) emitCommand(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	world := in.Here()
	if strings.HasPrefix(args, "-w") {
		word, rest, err := cutOption(args, "w")
		if err != nil {
			return in.reportOption("EMIT", err)
		}
		if word[2:] != "" {
			world = word[2:]
		}
		args = strings.TrimLeft(rest, " \t")
	}
	if err := in.Policy.CheckWorld(c.f.who, world); err != nil {
		return c.report("%s", err)
	}
	name, data := args, ""
	if i := strings.IndexAny(args, " \t"); i >= 0 {
		name, data = args[:i], strings.TrimLeft(args[i:], " \t")
	}
	return in.emitHere(c, name, world, Str(data))
}

func (in *Interp) emitFunction(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, 2); err != nil {
		return Value{}, err
	}
	return in.emitHere(c, a[0].String(), in.Here(), orDefault(a, 1)), nil
}

// eventText answers event_data(), event_lane() and event_source().
func (in *Interp) registerEvents() {
	in.userHooks = map[string][]*Macro{}
	in.command0("on", in.onCommand)
	in.command0("emit", in.emitCommand).dataToo = true
	in.dataFn("emit", 0, -1, in.emitFunction)
	about := func(name string, get func(*eventInfo) Value) {
		in.dataFn(name, 0, -1, func(*Call, []Value) (Value, error) {
			if in.event == nil {
				return Str(""), nil
			}
			return get(in.event), nil
		})
	}
	about("event_data", func(e *eventInfo) Value { return e.data })
	about("event_lane", func(e *eventInfo) Value { return Str(e.lane) })
	about("event_source", func(e *eventInfo) Value { return Str(e.source) })
}

// A user's own on and emit raise no CONFLICT, nor do the other new names.
func init() {
	for _, name := range [...]string{"on", "emit", "throw", "await", "async"} {
		quietRedefine[name] = true
	}
}

// Emit raises an event for guest code of another language (PROP-34), with no
// more authority than the context has. data is a result as a Runtime gives it.
// It returns the number of handlers run.
func (x *InteropContext) Emit(name string, data any) (n int, err error) {
	v, err := x.in.fromForeign(data)
	if err != nil {
		return 0, err
	}
	if derr := x.Do(func() { n, err = x.in.Emit(name, "", v) }); derr != nil {
		return 0, derr
	}
	return n, err
}
