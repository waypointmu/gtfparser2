package engine

// Debugger hooks for queued work: a run
// given to Submit and driven by Pump can be paused. While one is, Pump does
// nothing, timers are not due, and lines from games are shown at once,
// unprocessed; their triggers run after the pause, without showing them again.
// Every call here is the host's. Script has no way to reach any of it.

import (
	"slices"

	"github.com/waypointmu/gtfparser2/v2/lang"
)

// Types of package lang that a debugger uses.
type (
	Viewer      = lang.Viewer
	Breakpoint  = lang.Breakpoint
	BreakState  = lang.BreakState
	StopEvent   = lang.StopEvent
	DebugAction = lang.DebugAction
	StepMode    = lang.StepMode
	Frame       = lang.Frame
	Scope       = lang.Scope
	VarRef      = lang.VarRef
	TraceKind   = lang.TraceKind
	TraceEvent  = lang.TraceEvent
	Diagnostic  = lang.Diagnostic
)

// The answers to a stop, the ways on, and the kinds of breakpoint and trace.
const (
	DebugContinue = lang.DebugContinue
	DebugPause    = lang.DebugPause
	DebugAbort    = lang.DebugAbort

	Continue = lang.Continue
	StepInto = lang.StepInto
	StepOver = lang.StepOver
	StepOut  = lang.StepOut

	BreakLine    = lang.BreakLine
	BreakMacro   = lang.BreakMacro
	BreakRow     = lang.BreakRow
	BreakCommand = lang.BreakCommand

	TraceMacro     = lang.TraceMacro
	TraceCommand   = lang.TraceCommand
	TraceStatement = lang.TraceStatement
	TraceMatch     = lang.TraceMatch
)

// PumpPaused means a run is stopped at a statement; Pump does nothing until a
// Resume or a stop.
const PumpPaused PumpState = PumpMore + 1

// heldLimit bounds the lines that wait for a pause to end (SEAM-RUN-12).
const heldLimit = 10000

// HeldWork is work that will not run until the pause ends.
type HeldWork struct {
	Run   RunID
	Kind  string // line, prompt, input, hook, load, emit, timers
	World string
	Text  string
	// Shown: the engine has given the line to Display. When false, and it is a
	// line or a prompt, the application shows it now, unprocessed.
	Shown bool
}

// DebugHost is the Debugger seam: an application that has a debugger of its
// own says who looks and what it wants to be told, and Open attaches it.
type DebugHost interface{ Debugging() (Viewer, DebugHooks) }

// Debugger is the attached debugger, nil if none.
func (e *Engine) Debugger() *Debugger { return e.dbg }

// DebugHooks is what the application is told.
type DebugHooks struct {
	lang.DebugHooks
	Held func(HeldWork)
}

// Debugger is the engine's debugger: the language's, plus the queue.
type Debugger struct {
	*lang.Debugger
	e       *Engine
	held    func(HeldWork)
	warned  bool
	dropped int
}

// AttachDebugger attaches the host's debugger for viewer v.
func (e *Engine) AttachDebugger(v Viewer, h DebugHooks) (*Debugger, error) {
	hooks := h.DebugHooks
	if stop := hooks.Stop; stop != nil {
		hooks.Stop = func(ev StopEvent) DebugAction {
			a := stop(ev)
			if a == DebugAbort && ev.CanPause {
				e.stopped.Store(true) // the run's Outcome says it was stopped
			}
			return a
		}
	}
	ld, err := e.in.AttachDebugger(v, hooks)
	if err != nil {
		return nil, err
	}
	d := &Debugger{Debugger: ld, e: e, held: h.Held}
	ld.StopRun = d.stopRun
	e.dbg = d
	return d, nil
}

// Detach removes everything and lets a paused run go on.
func (d *Debugger) Detach() {
	d.Debugger.Detach()
	if d.e.dbg == d {
		d.e.dbg = nil
	}
}

func (d *Debugger) stopRun() {
	if d.e.active != nil && d.e.in.Suspended() {
		d.e.abort()
	}
}

// Paused reports a paused run that has not been told to go on or stop.
func (d *Debugger) Paused() bool {
	e := d.e
	return d.Debugger.Paused() && !e.stopped.Load() && !(e.active != nil && e.active.aborted)
}

// halt is Pump's question: if a run is paused, hold what waits.
func (d *Debugger) halt() bool {
	if !d.Paused() {
		return false
	}
	// The paused run's own line has not been shown either.
	if r := d.e.active; r != nil && r.q.work.Line != nil {
		d.hold(r.q)
	}
	for _, q := range slices.Clone(d.e.queue) {
		d.hold(q)
	}
	return true
}

func (d *Debugger) hold(q *item) {
	if q.held {
		return
	}
	q.held = true
	h := HeldWork{Run: q.id, Kind: "timers", Text: q.describe()}
	switch w := q.work; {
	case w.Line != nil:
		h.Kind, h.World, q.late = "line", w.Line.World, true
	case w.Prompt != nil:
		h.Kind, h.World, q.late = "prompt", w.Prompt.World, true
	case w.Input != nil:
		h.Kind, h.World = "input", w.Input.World
		if d.SecretInput(h.World) {
			h.Text = "<redacted>"
		}
	case w.Hook != nil:
		h.Kind, h.World = "hook", w.Hook.World
	case w.Load != "":
		h.Kind = "load"
	case w.Emit != nil:
		h.Kind, h.World = "emit", w.Emit.World
	case w.Key != "":
		h.Kind = "key"
	case w.Expr != nil:
		h.Kind, h.World = "expr", w.Expr.World
	}
	h.Text = d.Redact(h.Text)
	if s := d.e.seams; s != nil && q.late {
		o := Output{Context: d.e.context(h.World), Kind: WorldLine}
		if l := q.work.Line; l != nil {
			o.Text, o.Attrs, o.Styled = l.Text, l.Attrs, l.Styled
		} else {
			o.Kind, o.Text = Prompt, q.work.Prompt.Text
		}
		h.Shown = true
		s.s.Display.Output(o)
	}
	if d.held != nil {
		d.held(h)
	}
	d.bound()
}

// bound drops the oldest waiting line from trigger processing when there are
// too many. Typed input is never dropped.
func (d *Debugger) bound() {
	e := d.e
	if len(e.queue) <= heldLimit {
		return
	}
	i := slices.IndexFunc(e.queue, func(q *item) bool { return q.held && q.work.Line != nil })
	if i < 0 {
		return
	}
	q := e.queue[i]
	e.queue = slices.Delete(e.queue, i, i+1)
	d.dropped++
	if !d.warned {
		d.warned = true
		bridge{e}.Warn("% Too many lines waiting for the debugger; the oldest run no triggers.")
	}
	q.finish(Outcome{Aborted: Dropped})
}

// Dropped is the number of lines that will run no triggers.
func (d *Debugger) Dropped() int { return d.dropped }

// Resume arms the way on; the host then calls Pump.
func (d *Debugger) Resume(m StepMode) error {
	d.warned = false
	return d.Debugger.Resume(m)
}

// Tasks is the runs (running, paused, held) and the timers and waiting
// scripts the viewer may see.
func (d *Debugger) Tasks() []lang.DebugTask {
	var out []lang.DebugTask
	for _, t := range d.e.Tasks() {
		if t.ID.Kind != TaskRun {
			continue
		}
		state := t.State
		if d.Paused() {
			if state == StateYielded {
				state = "paused"
			} else if state == StateQueued {
				state = "held"
			}
		}
		out = append(out, lang.DebugTask{ID: t.ID.N, Kind: "run", State: state, Command: d.Redact(t.What)})
	}
	return append(out, d.Debugger.Tasks()...)
}

// StopRunID ends a run: running, paused or waiting in the queue.
func (d *Debugger) StopRunID(id int) bool { return d.e.Stop(TaskID{TaskRun, id}) }
