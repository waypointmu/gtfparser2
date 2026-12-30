package engine

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// RunID numbers a run: one piece of host input and the script it causes.
type RunID uint64

// Work is input for the queue. Exactly one of Line, Prompt, Input, Hook, Load
// and Due is set.
type Work struct {
	Line   *Line      // a line from a game: triggers
	Prompt *Line      // a prompt from a game (Attrs unused)
	Input  *Input     // a line as typed; with Source Typed if it was
	Hook   *HookEvent // an event
	Load   string     // a script file
	Due    bool       // timers and processes that are due
	Emit   *Emission  // an event of the application's (with Source)
	// Key is a key sequence, as written in /bind. Unlike PressKey, what it
	// runs may /await. Outcome.Handled says there was a binding.
	Key string
	// Expr is Eval as queued work: Outcome.Value has the result, Outcome.Err
	// a syntax error.
	Expr *Input

	// Source applies to Input, Load, Emit, Key and Expr. Game input always has the server's
	// authority, and hooks and timers their definers'.
	Source Source
	// Done is called once, on the engine goroutine, when the run has ended
	// or been dropped.
	Done func(Outcome)
}

// Input is a command or a line to send. World, if set, is the current world
// while it runs.
type Input struct{ Text, World string }

// StopReason says why a run did not end by itself.
type StopReason uint8

const (
	NotStopped  StopReason = iota
	Dropped                // stopped before it ran
	Interrupted            // Interrupt was called while it ran
)

// Outcome is what a run produced.
type Outcome struct {
	Run      RunID
	Value    Value       // Input
	Line     *LineResult // Line
	Hook     *HookResult // Hook
	Handled  bool        // Prompt: a hook took it
	Err      error       // Load: the file could not be read
	Handlers int         // Emit: how many ran
	Aborted  StopReason
	// Late: the line was shown while a debugger held it; do not show it again,
	// and ignore gag and substitution.
	Late bool
}

// Slice limits one Pump. The zero Slice has no limit.
type Slice struct{ MaxTime time.Duration }

// PumpState is what is left after Pump.
type PumpState uint8

const (
	PumpIdle PumpState = iota // the queue is empty
	PumpMore                  // call Pump again
)

type item struct {
	id   RunID
	work Work
	done []func(Outcome) // more than one when timer work was coalesced

	held, late bool // waits for a pause to end; already shown (debug.go)
}

// Submit queues work. Runs happen one at a time, in the order submitted, in
// Pump. Timer work already queued is not queued again: both Done functions are
// called when it has run. Submit may be called from a host method or a Done.
func (e *Engine) Submit(w Work) (RunID, error) {
	n := 0
	for _, set := range []bool{w.Line != nil, w.Prompt != nil, w.Input != nil, w.Hook != nil, w.Load != "", w.Due, w.Emit != nil, w.Key != "", w.Expr != nil} {
		if set {
			n++
		}
	}
	if n != 1 {
		return 0, errors.New("work must be exactly one thing")
	}
	if w.Due {
		if i := slices.IndexFunc(e.queue, func(q *item) bool { return q.work.Due }); i >= 0 {
			q := e.queue[i]
			if w.Done != nil {
				q.done = append(q.done, w.Done)
			}
			return q.id, nil
		}
	}
	// The queue keeps copies: the host may reuse what it passed.
	if w.Line != nil {
		c := *w.Line
		w.Line = &c
	}
	if w.Prompt != nil {
		c := *w.Prompt
		w.Prompt = &c
	}
	if w.Input != nil {
		c := *w.Input
		w.Input = &c
	}
	if w.Expr != nil {
		c := *w.Expr
		w.Expr = &c
	}
	if w.Emit != nil {
		c := *w.Emit
		w.Emit = &c
	}
	if w.Hook != nil {
		c := *w.Hook
		c.Args = slices.Clone(c.Args)
		w.Hook = &c
	}
	e.lastRun++
	q := &item{id: e.lastRun, work: w}
	if w.Done != nil {
		q.done = []func(Outcome){w.Done}
	}
	e.queue = append(e.queue, q)
	if e.dbg != nil && e.dbg.Paused() {
		e.dbg.hold(q)
	}
	return q.id, nil
}

// Pump runs queued work until the queue is empty or the slice is used up,
// always getting somewhere. A script still running then is suspended. Called
// while script is already running, it does nothing.
func (e *Engine) Pump(s Slice) PumpState {
	if e.depth == 0 {
		e.start, e.limit = e.in.Now(), s.MaxTime
		for {
			if e.dbg != nil && e.dbg.halt() {
				return PumpPaused
			}
			switch {
			case e.active != nil:
				e.resume()
			case len(e.queue) > 0:
				q := e.queue[0]
				e.queue = slices.Delete(e.queue, 0, 1)
				e.perform(q)
			default:
				return PumpIdle
			}
			if e.active != nil && e.in.Suspended() || e.expired() {
				break
			}
		}
	}
	if e.dbg != nil && e.depth == 0 && e.dbg.halt() {
		return PumpPaused
	}
	if e.active != nil || len(e.queue) > 0 {
		return PumpMore
	}
	return PumpIdle
}

func (e *Engine) expired() bool { return e.limit > 0 && e.in.Now().Sub(e.start) >= e.limit }

// active is queued work that has started.
type active struct {
	q       *item
	o       Outcome
	pids    []int // timer work: the processes still to run
	aborted bool  // stopped while suspended
	ended   bool
}

func (q *item) finish(o Outcome) {
	o.Run, o.Late = q.id, q.late
	for _, f := range q.done {
		f(o)
	}
}

func (q *item) describe() string {
	switch w := q.work; {
	case w.Line != nil:
		return w.Line.Text
	case w.Prompt != nil:
		return w.Prompt.Text
	case w.Input != nil:
		return w.Input.Text
	case w.Hook != nil:
		return strings.Join(append([]string{w.Hook.Name}, w.Hook.Args...), " ")
	case w.Load != "":
		return "/load " + w.Load
	case w.Emit != nil:
		return "/emit " + w.Emit.Name
	case w.Key != "":
		return w.Key
	case w.Expr != nil:
		return "=" + w.Expr.Text
	}
	return "timers"
}

// perform starts a piece of work. It stays e.active if it is suspended.
func (e *Engine) perform(q *item) {
	r := &active{q: q}
	w := q.work
	name := q.describe()
	if w.Input != nil {
		name = e.label(name)
	}
	end := e.enter(q.id, name)
	func() {
		defer end()
		ended := func() { r.ended = true }
		e.active = r
		switch {
		case w.Line != nil:
			line := *w.Line
			if e.before != nil && !e.before(&line) {
				r.o.Line = &LineResult{Text: line.Text, Gag: true, NoHistory: true, NoLog: true, NoActivity: true}
				ended()
				break
			}
			e.arrived(line.World)
			e.in.StartLine(e.filtered(line), func(l LineResult) {
				r.o.Line = &l
				if !q.late {
					e.shown(line, &l)
				}
				ended()
			})
		case w.Prompt != nil:
			e.in.StartPrompt(w.Prompt.World, w.Prompt.Text, func(h bool) { r.o.Handled = h; e.prompted(w.Prompt.World, w.Prompt.Text, h || q.late); ended() })
		case w.Input != nil:
			e.from(w.Source, func() {
				e.in.StartExec(w.Input.Text, w.Input.World, func(v Value) { r.o.Value = v; ended() })
			})
		case w.Emit != nil:
			data, err := e.data(w.Emit.Data)
			if err != nil {
				r.o.Err = err
				ended()
				break
			}
			e.from(w.Source, func() {
				e.in.StartEmit(w.Emit.Name, w.Emit.World, data, func(n int, err error) { r.o.Handlers, r.o.Err = n, err; ended() })
			})
		case w.Expr != nil:
			e.from(w.Source, func() {
				e.in.StartExpr(w.Expr.Text, w.Expr.World, func(v Value, err error) { r.o.Value, r.o.Err = v, err; ended() })
			})
		case w.Key != "":
			e.from(w.Source, func() {
				e.in.StartBinding(w.Key, "", func(ran bool) { r.o.Handled = ran; ended() })
			})
		case w.Hook != nil:
			e.in.StartHook(*w.Hook, func(h *HookResult) { r.o.Hook = h; ended() })
		case w.Load != "":
			e.from(w.Source, func() {
				e.in.StartLoad(w.Load, func(err error) { r.o.Err = err; ended() })
			})
		default:
			r.pids = e.in.Due()
			e.due(r)
		}
	}()
	e.settle(r)
}

// due runs the timer work left, one process at a time.
func (e *Engine) due(r *active) {
	for len(r.pids) > 0 {
		pid := r.pids[0]
		r.pids = r.pids[1:]
		if !e.in.StartProcess(pid, func(bool) {}) {
			return
		}
		if e.expired() && len(r.pids) > 0 {
			return
		}
	}
	r.ended = true
}

// resume goes on with the work at hand, or ends it if it was stopped.
func (e *Engine) resume() {
	r := e.active
	if e.stopped.Load() {
		r.aborted = true // Interrupt since the last slice
	}
	end := e.enter(r.q.id, r.q.describe())
	func() {
		defer end()
		if r.aborted {
			e.stopped.Store(true)
			e.in.Abort()
		} else {
			e.in.Resume()
		}
		// The next process of timer work.
		if r.q.work.Due && !e.in.Suspended() {
			if r.aborted {
				r.pids, r.ended = nil, true
			} else {
				e.due(r)
			}
		}
	}()
	e.settle(r)
}

// settle ends the work if it has run to its end.
func (e *Engine) settle(r *active) {
	if !r.ended {
		return
	}
	if e.active == r {
		e.active = nil
	}
	if r.aborted || e.stopped.Load() {
		r.o.Aborted = Interrupted
	}
	r.q.finish(r.o)
}

// NextDue returns when the earliest timer is to run, so the host can arm one
// clock and then Submit Work{Due: true} or call RunDue. It reports none while
// timer work is queued.
func (e *Engine) NextDue() (time.Time, bool) {
	if e.dbg != nil && e.dbg.Paused() || e.active != nil && e.active.q.work.Due ||
		slices.ContainsFunc(e.queue, func(q *item) bool { return q.work.Due }) {
		return time.Time{}, false
	}
	return e.in.NextDue()
}

// Interrupt stops the script now running or suspended, at its next statement.
// It is safe from any goroutine and does nothing when nothing runs. Queued
// work stays. During timer work that is not suspended it stops only the timer
// that is running: each due one is a run of its own.
func (e *Engine) Interrupt() {
	e.stopped.Store(true)
	e.in.Interrupt()
}
