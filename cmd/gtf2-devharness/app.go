// Command gtf2-devharness stands in for an application's /devtools, to try the
// engine's debugger hooks by hand or from a script of commands.
//
// The console is the application's: lines starting "/devtools " or "." are
// debugger commands and never reach the engine, everything else is typed into
// it. No script command exists that does any of this.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser2/v2/attr"
	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// App is the application: the seams, the debugger and what /devtools keeps for
// itself (conditions, hit counts and log messages).
type App struct {
	E     *engine.Engine
	D     *engine.Debugger // nil when detached
	out   io.Writer
	front string
	rules map[int]*rule
	fake  time.Time // zero: the real clock
	State engine.PumpState
	live  atomic.Pointer[engine.Debugger] // for Ctrl-C, from another goroutine
	busy  atomic.Bool                     // the engine is running
	quit  bool                            // .quit was typed
}

type rule struct {
	cond, log  string
	after      int // stop from this hit on
	hits       int
	condFailed bool
}

// Output is the Display seam.
func (a *App) Output(o engine.Output) {
	tag := o.Context.Name
	if tag == "" {
		tag = "-"
	}
	note := ""
	if o.Gag {
		note = " (gagged)"
	}
	fmt.Fprintf(a.out, "[%s %s] %s%s\n", tag, o.Kind, attr.ToANSI(o.Text, o.Attrs, o.Spans), note)
}

// Send is the Network seam.
func (a *App) Send(c engine.Context, line string) error {
	fmt.Fprintf(a.out, "[%s send] %s\n", c.Name, line)
	return nil
}

// Options configures New.
type Options struct {
	Files  engine.FS // nil: the OS
	Worlds []string
	Fake   bool // a clock that only .tick moves
}

// New opens an engine and attaches a debugger for the local person.
func New(out io.Writer, o Options) (*App, error) {
	a := &App{out: out, rules: map[int]*rule{}}
	opts := []engine.Option{}
	if o.Fake {
		a.fake = time.Unix(1_000_000, 0)
		opts = append(opts, engine.WithClock(func() time.Time { return a.fake }))
	}
	e, err := engine.Open(engine.Seams{Display: a, Network: a, Files: o.Files}, opts...)
	if err != nil {
		return nil, err
	}
	a.E = e
	for _, w := range o.Worlds {
		if err := e.DefineWorld(lang.WorldDef{Name: w}); err != nil {
			return nil, err
		}
		e.Connected(w)
	}
	if len(o.Worlds) > 0 {
		a.front = o.Worlds[0]
		e.SetFront(a.front)
	}
	return a, a.attach("user")
}

func (a *App) say(format string, args ...any) { fmt.Fprintf(a.out, "dbg: "+format+"\n", args...) }

func (a *App) attach(lane string) error {
	d, err := a.E.AttachDebugger(engine.Viewer{Lane: lane, Name: "local"}, engine.DebugHooks{
		DebugHooks: lang.DebugHooks{
			Stop:    a.stop,
			Resumed: func() { a.say("resumed") },
			WouldPause: func(ev engine.StopEvent) {
				a.say("would pause at %s: %s", where(ev.Frame), ev.WhyNot)
			},
			Resolved: func(b engine.BreakState) { a.say("breakpoint %d now at line %d", b.ID, b.At) },
			Trace:    a.trace,
		},
		Held: func(h engine.HeldWork) {
			// A line the engine could not show itself is the app's to show.
			shown := ""
			if h.Kind == "line" && !h.Shown {
				fmt.Fprintf(a.out, "[%s world] %s\n", h.World, h.Text)
			}
			a.say("held %s %q%s", h.Kind, h.Text, shown)
		},
	})
	if err != nil {
		return err
	}
	a.D, a.rules = d, map[int]*rule{}
	a.live.Store(d)
	return nil
}

func where(f engine.Frame) string {
	s := f.Kind
	if f.Name != "" {
		s += " " + f.Name
	}
	switch {
	case f.Hidden:
		return s + " (" + f.Lane + ", not shown)"
	case f.File != "":
		s += fmt.Sprintf(" %s:%d", f.File, f.Line)
	}
	if f.Kind == "macro" {
		s += fmt.Sprintf(" row %d", f.Row)
	}
	return s
}

// stop answers the engine: conditions, hit counts and logpoints are decided
// here, as the apps do today.
func (a *App) stop(ev engine.StopEvent) engine.DebugAction {
	if ev.Reason == "breakpoint" {
		stop := false
		for _, id := range ev.Hits {
			r := a.rules[id]
			if r == nil {
				stop = true
				continue
			}
			if r.cond != "" {
				v, err := a.D.Eval(0, r.cond)
				if err != nil && !r.condFailed {
					r.condFailed = true
					a.say("breakpoint %d condition: %v", id, err)
				}
				if err != nil || v.Value == "" || v.Value == "0" {
					continue
				}
			}
			if r.hits++; r.hits < r.after {
				continue
			}
			if r.log != "" {
				text, err := a.D.Expand(0, r.log)
				if err != nil {
					text = err.Error()
				}
				a.say("log %d: %s", id, text)
				continue
			}
			stop = true
		}
		if !stop {
			return engine.DebugContinue
		}
	}
	verb := "paused"
	if !ev.CanPause {
		verb = "stop"
	}
	a.say("%s (%s) at %s: %s", verb, ev.Reason, where(ev.Frame), ev.Frame.Statement)
	return engine.DebugPause
}

func (a *App) trace(t engine.TraceEvent) {
	switch t.Kind {
	case "tf.macro":
		if t.Phase == "call" {
			a.say("trace call %s(%s) depth %d", t.Name, strings.Join(t.Args, ", "), t.Depth)
		} else {
			a.say("trace return %s = %q", t.Name, t.Result)
		}
	case "tf.match":
		a.say("trace match %s on %q", t.Name, t.Text)
	default:
		a.say("trace %s %s: %s", strings.TrimPrefix(t.Kind, "tf."), t.Name, t.Text)
	}
}

// Pump runs queued work until there is none or a run is paused.
func (a *App) Pump() {
	for {
		a.State = a.E.Pump(engine.Slice{MaxTime: a.slice()})
		if a.State != engine.PumpMore {
			return
		}
	}
}

func (a *App) slice() time.Duration {
	if a.fake.IsZero() {
		return 20 * time.Millisecond
	}
	return 0
}

func (a *App) submit(w engine.Work) {
	if _, err := a.E.Submit(w); err != nil {
		a.say("%v", err)
	}
}

// Due queues timers whose time has come and runs the queue.
func (a *App) Due() {
	now := a.fake
	if now.IsZero() {
		now = time.Now()
	}
	if t, ok := a.E.NextDue(); ok && !t.After(now) {
		a.submit(engine.Work{Due: true})
	}
	a.Pump()
}

// Command takes one console line.
func (a *App) Command(line string) {
	if rest, ok := strings.CutPrefix(line, "/devtools "); ok {
		a.devtools(strings.TrimSpace(rest))
	} else if rest, ok := strings.CutPrefix(line, "."); ok {
		a.devtools(rest)
	} else {
		a.submit(engine.Work{Input: &engine.Input{Text: line, World: a.front}, Source: engine.Typed,
			Done: func(o engine.Outcome) {
				if o.Aborted == engine.Interrupted {
					a.say("run %d stopped", o.Run)
				}
			}})
		a.Pump()
		return
	}
	a.Pump()
}

func word(s string) (string, string) {
	w, rest, _ := strings.Cut(strings.TrimSpace(s), " ")
	return w, strings.TrimSpace(rest)
}

// frameArg reads an optional leading "#n"; frame 0 otherwise.
func frameArg(s string) (int, string) {
	if strings.HasPrefix(s, "#") {
		w, rest := word(s)
		if n, err := strconv.Atoi(w[1:]); err == nil {
			return n, rest
		}
	}
	return 0, s
}

func (a *App) json(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		a.say("%v", err)
		return
	}
	a.say("%s", b)
}

const help = `break FILE:LINE | macro NAME | command NAME | row NAME N  [if EXPR] [hit N] [log TEXT]
breaks | delete ID | pause | continue | step | next | finish | abort | stoprun ID | stopall
stack | scopes [#F] | eval [#F] EXPR | expand [#F] TEXT | exec [#F] LINE | json stack
vars [WORLD] | set global NAME VALUE | set frame F NAME VALUE | set world W NAME VALUE | show global|frame F|world W NAME [KEY...]
defs | scripts | source FILE | statements FILE | tasks | kill ID | unload FILE [stop]
trace macro,command,statement,match [NAME] | trace off | profile on|off|show
line WORLD TEXT | hook NAME WORLD [ARGS] | world NAME | tick DURATION | load FILE | interrupt | attach [LANE] | detach
leave: .quit or .exit, Ctrl-D, or Ctrl-C twice at an idle prompt (Ctrl-C while a script runs pauses it)`

func (a *App) devtools(cmd string) {
	verb, arg := word(cmd)
	// The application's own verbs work with or without a debugger.
	switch verb {
	case "quit", "exit":
		a.quit = true
		return
	case "help", "":
		a.say("%s", help)
		return
	case "line":
		w, text := word(arg)
		a.submit(engine.Work{Line: &engine.Line{World: w, Text: text}})
		return
	case "hook":
		name, rest := word(arg)
		w, args := word(rest)
		a.submit(engine.Work{Hook: &engine.HookEvent{Name: name, World: w, Args: strings.Fields(args)}})
		return
	case "world":
		a.front = arg
		a.E.SetFront(arg)
		return
	case "tick":
		d, err := time.ParseDuration(arg)
		if err != nil {
			a.say("%v", err)
			return
		}
		a.fake = a.fake.Add(d)
		a.Due()
		return
	case "load":
		a.submit(engine.Work{Load: arg, Done: func(o engine.Outcome) {
			if o.Err != nil {
				a.say("%v", o.Err)
			}
		}})
		return
	case "interrupt":
		a.E.Interrupt()
		return
	case "stopall":
		a.say("stopped %d", a.E.StopAll())
		return
	case "attach":
		if arg == "" {
			arg = "user"
		}
		if err := a.attach(arg); err != nil {
			a.say("%v", err)
		} else {
			a.say("attached as %s", arg)
		}
		return
	}
	d := a.D
	if d == nil {
		a.say("not attached")
		return
	}
	report := func(err error) {
		if err != nil {
			a.say("%v", err)
		}
	}
	switch verb {
	case "detach":
		d.Detach()
		a.D = nil
		a.live.Store(nil)
		a.say("detached")
	case "break":
		a.setBreak(arg)
	case "breaks":
		for _, b := range d.Breakpoints() {
			state := "pending"
			if b.Verified {
				state = "set"
			}
			a.say("%d %s %s%s line=%d at=%d %s", b.ID, b.Kind, b.File, b.Name, b.Line, b.At, state)
		}
	case "delete":
		n, _ := strconv.Atoi(arg)
		if d.RemoveBreakpoint(n) {
			delete(a.rules, n)
		} else {
			a.say("no breakpoint %s", arg)
		}
	case "pause":
		d.Pause()
	case "continue", "c":
		report(d.Resume(lang.Continue))
	case "step", "s":
		report(d.Resume(lang.StepInto))
	case "next", "n":
		report(d.Resume(lang.StepOver))
	case "finish", "o":
		report(d.Resume(lang.StepOut))
	case "abort":
		d.Abort()
	case "stoprun":
		n, _ := strconv.Atoi(arg)
		if !d.StopRunID(n) {
			a.say("no run %d", n)
		}
	case "stack":
		for _, f := range d.Frames() {
			s := fmt.Sprintf("#%d %s [%s", f.Index, where(f), f.Cause)
			if f.World != "" {
				s += " in " + f.World
			}
			s += "]"
			if len(f.Args) > 0 {
				s += " args=" + strings.Join(f.Args, ",")
			}
			if f.Statement != "" {
				s += " | " + f.Statement
			}
			a.say("%s", s)
		}
	case "scopes", "locals":
		n, _ := frameArg(arg)
		scopes, err := d.Scopes(n)
		report(err)
		for _, s := range scopes {
			var vs []string
			for _, v := range s.Vars {
				vs = append(vs, v.Name+"="+v.Value)
			}
			a.say("%s: %s", s.Kind, strings.Join(vs, " "))
		}
	case "eval":
		n, x := frameArg(arg)
		if len(d.Frames()) == 0 {
			n = -1
		}
		v, err := d.Eval(n, x)
		if err != nil {
			report(err)
			return
		}
		a.say("= %s (%s)", v.Value, v.Type)
	case "expand":
		n, x := frameArg(arg)
		if len(d.Frames()) == 0 {
			n = -1
		}
		s, err := d.Expand(n, x)
		report(err)
		a.say("= %s", s)
	case "exec":
		n, x := frameArg(arg)
		if len(d.Frames()) == 0 {
			n = -1
		}
		_, err := d.Exec(n, x)
		report(err)
	case "vars":
		for _, v := range d.Variables(arg) {
			// The list is long with the engine's own settings; show script's.
			if v.Builtin && arg == "" {
				continue
			}
			if v.Hidden {
				a.say("%s (%s, not shown)", v.Name, v.Lane)
			} else {
				a.say("%s=%s (%s)", v.Name, v.Value, v.Type)
			}
		}
	case "set", "show":
		ref, rest, ok := a.ref(arg)
		if !ok {
			a.say("say global NAME, frame N NAME or world W NAME")
			return
		}
		if verb == "set" {
			report(d.SetVariable(ref, rest))
			return
		}
		p, err := d.Children(ref, strings.Fields(rest), 0, 0)
		if err != nil {
			report(err)
			return
		}
		var items []string
		for _, c := range p.Items {
			items = append(items, c.Key+"="+c.Value)
		}
		a.say("%s[%d] %s", p.Type, p.Size, strings.Join(items, " "))
	case "defs":
		for _, m := range d.Definitions() {
			switch {
			case m.Hidden:
				a.say("#%d %s (%s, not shown)", m.Num, m.Name, m.Lane)
			default:
				a.say("#%d %s %s = %s", m.Num, m.Name, strings.Join(m.Options, " "), m.Body)
			}
		}
	case "scripts":
		for _, s := range d.Scripts() {
			a.say("%s lane=%s macros=%d triggers=%d hooks=%d timers=%d", s.File, s.Lane, s.Macros, s.Triggers, s.Hooks, s.Timers)
		}
	case "source":
		text, err := d.SourceText(arg)
		report(err)
		for i, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
			a.say("%3d  %s", i+1, l)
		}
	case "statements":
		s, err := d.Statements(arg)
		report(err)
		var lines []string
		for _, l := range s {
			lines = append(lines, strconv.Itoa(l.Line))
		}
		a.say("statements on lines %s", strings.Join(slices.Compact(lines), " "))
	case "tasks":
		for _, t := range d.Tasks() {
			a.say("%d %s %s world=%s left=%d next=%dms %s", t.ID, t.Kind, t.State, t.World, t.Left, t.NextMS, t.Command)
		}
	case "kill":
		n, _ := strconv.Atoi(arg)
		report(d.Kill(n))
	case "unload":
		file, how := word(arg)
		r, err := d.Unload(file, how == "stop")
		if err != nil {
			report(err)
			return
		}
		a.say("unloaded %s: %s", strings.Join(r.Files, " "), r)
	case "trace":
		kinds, name := word(arg)
		var mask engine.TraceKind
		for _, k := range strings.Split(kinds, ",") {
			mask |= map[string]engine.TraceKind{"macro": lang.TraceMacro, "command": lang.TraceCommand,
				"statement": lang.TraceStatement, "match": lang.TraceMatch}[k]
		}
		d.Trace(mask, name)
	case "profile":
		switch arg {
		case "on":
			d.Profiling(true)
		case "off":
			d.Profiling(false)
		default:
			p := d.Profile()
			for _, r := range p.Macros {
				a.say("macro %s calls=%d statements=%d total=%s own=%s", r.Name, r.Calls, r.Statements, r.Total, r.Own)
			}
			for _, r := range p.Patterns {
				a.say("pattern %s tries=%d matches=%d", r.Name, r.Tries, r.Matches)
			}
		}
	case "json":
		switch arg {
		case "stack":
			a.json(d.Frames())
		case "defs":
			a.json(d.Definitions())
		case "vars":
			a.json(d.Variables(""))
		case "tasks":
			a.json(d.Tasks())
		case "scripts":
			a.json(d.Scripts())
		}
	default:
		a.say("unknown verb %s", verb)
	}
}

func (a *App) ref(arg string) (engine.VarRef, string, bool) {
	kind, rest := word(arg)
	switch kind {
	case "global":
		name, rest := word(rest)
		return lang.Global(name), rest, true
	case "frame":
		f, rest := word(rest)
		name, rest := word(rest)
		n, err := strconv.Atoi(f)
		return engine.VarRef{Frame: n, Name: name}, rest, err == nil
	case "world":
		w, rest := word(rest)
		name, rest := word(rest)
		return engine.VarRef{Frame: -1, World: w, Name: name}, rest, true
	}
	return engine.VarRef{}, "", false
}

// setBreak reads "FILE:LINE | macro N | command N | row N I [if E] [hit N] [log T]".
func (a *App) setBreak(arg string) {
	r := &rule{}
	if spec, log, ok := strings.Cut(arg, " log "); ok {
		arg, r.log = spec, log
	}
	if spec, cond, ok := strings.Cut(arg, " if "); ok {
		arg, r.cond = spec, cond
	}
	if spec, n, ok := strings.Cut(arg, " hit "); ok {
		arg = spec
		r.after, _ = strconv.Atoi(n)
	}
	var b engine.Breakpoint
	switch kind, rest := word(arg); kind {
	case "macro":
		b = engine.Breakpoint{Kind: lang.BreakMacro, Name: rest}
	case "command":
		b = engine.Breakpoint{Kind: lang.BreakCommand, Name: rest}
	case "row":
		name, n := word(rest)
		row, _ := strconv.Atoi(n)
		b = engine.Breakpoint{Kind: lang.BreakRow, Name: name, Row: row}
	default:
		i := strings.LastIndexByte(kind, ':')
		if i < 0 {
			a.say("break FILE:LINE, macro, command or row")
			return
		}
		line, _ := strconv.Atoi(kind[i+1:])
		b = engine.Breakpoint{Kind: lang.BreakLine, File: kind[:i], Line: line}
	}
	s, err := a.D.SetBreakpoint(b)
	if err != nil {
		a.say("%v", err)
		return
	}
	if r.cond != "" || r.log != "" || r.after > 0 {
		a.rules[s.ID] = r
	}
	switch {
	case !s.Verified:
		a.say("breakpoint %d pending", s.ID)
	case s.At > 0:
		a.say("breakpoint %d at line %d", s.ID, s.At)
	default:
		a.say("breakpoint %d set", s.ID)
	}
}

// Sources a test or a person may load with a lane.
var lanes = map[string]perm.Channel{"system": perm.SystemFile, "admin": perm.AdminFile, "user": perm.UserFile}

// LoadAs loads a file with a lane, as an application's start-up does.
func (a *App) LoadAs(lane, path string) error {
	return a.E.LoadFile(path, engine.Source{Channel: lanes[lane], Path: path})
}
