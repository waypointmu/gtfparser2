package lang

import (
	"errors"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Suspension (SEAM-RUN-05, -20 to -23). A run begun by a Start call may stop
// at a statement and give control back to the host: its frames are kept and no
// Go stack is held. Every other call runs to the end (SEAM-RUN-02).
//
// While a run is suspended the engine looks idle: the run's local variables are
// lifted off their cells, so reads answer with global scope and other calls run
// apart from it (SEAM-RUN-06). Only the built-ins that call back into the
// engine from Go cannot be suspended: hooks the engine itself raises (SEND,
// REDEF, ...), /trigger -h, /quote ` and -E conditions.

// SetYield registers f, asked every few hundred statements of a run begun by a
// Start call; true suspends the run there. nil turns suspension off.
func (in *Interp) SetYield(f func() bool) { in.yield = f }

// Suspended reports a run that waits for Resume.
func (in *Interp) Suspended() bool { return in.held != nil }

type heldLocal struct {
	cell   *VarCell
	locals []binding
}

// heldRun is what a suspended run takes away with it.
type heldRun struct {
	ex         exec
	locals     []heldLocal
	passes     []*pass
	caps       captures
	result     Value
	last       Value
	outer      sink
	entryWho   *perm.Principal
	source     *perm.Source
	ctx, base  *workspace // the run's context, and the one before it
	used, left uint64     // statements counted, and to the next check
	ending     Ending
	depth      int
	stop       bool // Interrupt or Abort while held
	then       func(Value)
}

// begin starts a run that may be suspended. base is the context to show while
// it is; then gets the result when the run has ended. It reports whether
// it has. A run that cannot be suspended is run to the end.
func (in *Interp) begin(who *perm.Principal, base *workspace, push func(), then func(Value)) bool {
	if in.nest > 0 || in.held != nil || len(in.ex.frames) > 0 {
		then(in.entry(who, push))
		return true
	}
	in.floor, in.outer, in.entryWho, in.result = 0, screenSink{in}, who, Int(1)
	in.interrupted.Store(false)
	in.ending = EndNormal
	in.countBase, in.nextCheck = in.count, in.count
	return in.slice(base, push, then)
}

// slice runs the frames until the run ends or yields.
func (in *Interp) slice(base *workspace, push func(), then func(Value)) bool {
	func() {
		if in.nest == 0 {
			in.wd, in.dirs = "", nil
		}
		in.nest++
		outer := in.waitNest
		in.waitNest = in.nest // /await is possible here, not in calls within
		defer func() { in.nest--; in.slicing, in.waitNest = false, outer }()
		if push != nil {
			push()
		}
		in.slicing = in.yield != nil
		in.run()
		if in.nest == 1 {
			in.flushWrites()
		}
	}()
	if in.suspending {
		in.suspending = false
		in.hold(base, then)
		return false
	}
	result := in.result
	in.entryWho, in.outer = nil, nil
	then(result)
	return true
}

func (in *Interp) hold(base *workspace, then func(Value)) {
	if in.dbg != nil {
		in.dbg.holding(in.ex.frames)
	}
	h := in.spare
	if h == nil {
		h = &heldRun{}
	}
	in.spare = nil
	locals := h.locals[:0]
	// Whatever is bound belongs to this run, the only one going.
	for _, c := range in.vars {
		if len(c.locals) > 0 {
			locals = append(locals, heldLocal{c, c.locals})
			c.locals = nil
		}
	}
	idle := h.ex
	*h = heldRun{
		ex: in.ex, locals: locals, passes: in.passes, caps: in.caps, result: in.result, last: in.last,
		outer: in.outer, entryWho: in.entryWho, source: in.source, ctx: in.ctx, base: base,
		used: in.count - in.countBase, left: in.nextCheck - in.count, ending: in.ending, depth: in.depth, then: then,
	}
	in.ex = idle
	in.passes, in.caps, in.depth, in.ctx = nil, captures{}, 0, base
	in.entryWho, in.outer = nil, nil
	in.held = h
}

// Resume goes on with the suspended run and reports whether it has ended. With
// no run suspended it does nothing and reports true. Called while script is
// running it does nothing.
func (in *Interp) Resume() bool {
	h := in.held
	if h == nil {
		return true
	}
	if in.nest > 0 || len(in.ex.frames) > 0 {
		return false
	}
	in.held = nil
	if in.dbg != nil {
		in.dbg.resuming(h.ex.frames)
	}
	current, source := in.ctx, in.source
	stop := h.stop || in.interrupted.Load()
	idle := in.ex
	in.ex, in.passes, in.caps, in.depth = h.ex, h.passes, h.caps, h.depth
	in.floor, in.result, in.last, in.outer, in.entryWho = 0, h.result, h.last, h.outer, h.entryWho
	in.source, in.ctx, in.ending = h.source, h.ctx, h.ending
	in.countBase, in.nextCheck = in.count-h.used, in.count+h.left
	in.jailResumed()
	in.interrupted.Store(stop)
	for _, l := range h.locals {
		l.cell.locals = l.locals
	}
	clear(h.locals)
	base, then := h.base, h.then
	h.ex, h.then, h.passes = idle, nil, nil
	in.spare = h
	if stop {
		// Not one more statement.
		in.ended(EndInterrupted)
		in.unwind(false)
	}
	in.slice(base, nil, then)
	in.ctx, in.source = current, source
	return in.held == nil
}

// Abort ends the suspended run: it is unwound, its locals closed and its done
// function called (SEAM-RUN-31). From inside another run it only marks the run,
// which then ends at the next Resume.
func (in *Interp) Abort() {
	if in.held == nil {
		return
	}
	in.held.stop = true
	if in.nest == 0 && len(in.ex.frames) == 0 {
		in.Resume()
	}
}

// StartExec is Exec as a run that may be suspended; world, if given, is the
// current world while it runs. It and the other Start calls call done when the
// run has ended, and report whether it has.
func (in *Interp) StartExec(line, world string, done func(Value)) bool {
	if in.feedsReader() {
		in.supply(line, false)
		done(Int(1))
		return true
	}
	old := in.ctx
	if world == "" {
		world = in.foreground()
	}
	var who *perm.Principal
	in.within(in.space(world), func() { who = in.principal() })
	in.ctx = in.space(world)
	return in.begin(who, old, func() { in.execPush(line) }, func(v Value) {
		in.ctx = old
		in.last = v
		done(v)
	})
}

// StartLoad is LoadFile as a run that may be suspended.
func (in *Interp) StartLoad(path string, done func(error)) bool {
	return in.startLoad(path, false, done)
}

// StartLoadQuiet is LoadFileQuiet as a run that may be suspended.
func (in *Interp) StartLoadQuiet(path string, done func(error)) bool {
	return in.startLoad(path, true, done)
}

func (in *Interp) startLoad(path string, quiet bool, done func(error)) bool {
	in.hostContext()
	var caller *perm.Principal
	if in.source != nil || len(in.ex.frames) > 0 || in.interop.as != nil {
		caller = in.principal()
	}
	fl, err := in.open(path, caller)
	if err != nil {
		done(errors.New(loadError(path, err)))
		return true
	}
	return in.begin(fl.who, in.ctx, func() { in.pushLoad(fl, rCmd, true).load.quiet = quiet }, func(Value) { done(nil) })
}

// StartLine is ProcessLine as a run that may be suspended.
func (in *Interp) StartLine(l Line, done func(LineResult)) bool {
	p, r := in.linePass(l)
	if p == nil {
		done(r)
		return true
	}
	old := in.ctx
	in.ctx = in.space(l.World)
	return in.begin(in.server(), old, func() { in.pushPass(p, rCmd) }, func(Value) {
		in.ctx = old
		done(in.lineResult(p))
	})
}

// StartHook is FireHook as a run that may be suspended.
func (in *Interp) StartHook(e HookEvent, done func(*HookResult)) bool {
	ev, text, world, show, ok := in.hostHook(e)
	if !ok {
		done(&HookResult{})
		return true
	}
	if events[ev] == "DISCONNECT" {
		return in.startHooks(ev, text, world, show, func(r *HookResult) {
			in.sessionEnded(world)
			done(r)
		})
	}
	return in.startHooks(ev, text, world, show, done)
}

func (in *Interp) startHooks(ev int, text, world string, show func(lineAttrs), done func(*HookResult)) bool {
	res := &HookResult{}
	h, who := in.prepareHooks(ev, text, world, nil, show, res)
	if h == nil {
		done(res)
		return true
	}
	old := in.ctx
	in.ctx = in.space(world)
	return in.begin(who, old, func() { in.pushHooks(h, who) }, func(Value) {
		in.ctx = old
		done(res)
	})
}

// StartProcess is RunProcess as a run that may be suspended.
func (in *Interp) StartProcess(pid int, done func(found bool)) bool {
	p := in.process(pid)
	if p == nil {
		if t := in.taskByPID(pid); t != nil {
			return in.startTask(t, true, func() { done(true) })
		}
		done(false)
		return true
	}
	return in.startStep(p, func() { done(true) })
}

// StartPrompt is ProcessPrompt: the hooks, then each process that steps on
// prompts, any of which may be suspended.
func (in *Interp) StartPrompt(world, text string, done func(handled bool)) bool {
	ended := false
	finished := func(handled bool) {
		ended = true
		done(handled)
	}
	in.startHooks(evPROMPT, text, world, nil, func(res *HookResult) {
		var next func([]*Process)
		next = func(rest []*Process) {
			for i, p := range rest {
				if in.ending == EndInterrupted {
					break // the rest of a stopped run
				}
				if !p.OnPrompt || p.World != "" && !strings.EqualFold(p.World, world) {
					continue
				}
				// A step that does not end at once goes on from here later.
				now := true
				stepped := false
				in.startStep(p, func() {
					stepped = true
					if !now {
						next(rest[i+1:])
					}
				})
				now = false
				if !stepped {
					return
				}
			}
			finished(res.Count > 0)
		}
		next(slices.Clone(in.procs))
	})
	return ended
}
