package lang

// Asynchronous operations (core/21-async.md, ASYNC). The engine starts no
// goroutine and never blocks. An operation is a record: a sleep the engine
// times itself, or work the host is asked for and reports with CompleteOp. A
// script that waits is a task: its frames are kept, lifted off the run, and put
// back by a later step of the scheduler (Due, RunProcess, StartProcess), so
// that hosts drive tasks as they drive timers.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

const (
	defaultOpTime   = 30 * time.Second
	maxPending      = 64 // operations, and waiting scripts, per lane and jail
	maxFinished     = 128
	maxFinishedSize = 16 << 20
)

// asyncState is made on first use.
type asyncState struct {
	ops      map[int]*operation
	lastOp   int
	finished []int // ops ended and not yet claimed, oldest first
	tasks    []*task
	ready    []*task
}

type operation struct {
	id          int
	kind        string // sleep, capture, http, call, eval
	who         *perm.Principal
	world       *workspace
	wake, limit time.Time // sleep: when it ends; when it times out
	done        bool
	reason      string
	result      Value
	size        int
	waiter      *task // who has claimed it
	hostHasIt   bool
	cancel      func() // gives up a waiting interop call
}

// due is when the engine must end o by itself; zero is never.
func (o *operation) due() time.Time {
	if o.limit.IsZero() || !o.wake.IsZero() && !o.wake.After(o.limit) {
		return o.wake
	}
	return o.limit
}

// task is a script waiting on an operation, or a callback that will run.
type task struct {
	pid    int
	op     *operation
	who    *perm.Principal
	world  *workspace
	source *perm.Source
	proc   *Process
	at     SiteID
	event  *eventInfo

	callback     string // /async: the macro
	onDisconnect bool   // -d: cancel
	auto         bool   // started by a trigger, hook or timer (ENH-10)

	// order is set by /async -o: the callbacks of one order run as the
	// operations were started. answered: this one's has ended; queued: its
	// turn has come.
	order            string
	answered, queued bool

	frames []*frame
	vals   []Value
	locals []heldLocal
	caps   captures
	depth  int
	used   uint64

	waiting, running, dead bool
}

func (in *Interp) asyn() *asyncState {
	if in.async == nil {
		in.async = &asyncState{ops: map[int]*operation{}}
	}
	return in.async
}

// sameBucket: limits are per lane and jail (ASYNC-43).
func (in *Interp) sameBucket(a, b *perm.Principal) bool {
	return a.Jail().Root() == b.Jail().Root() && in.Policy.LaneName(a) == in.Policy.LaneName(b)
}

// may reports whether who may use a task or operation of owner.
func may(who, owner *perm.Principal) bool {
	if who.Jailed() {
		return owner.Jail() == who.Jail()
	}
	return who.Rank() >= owner.Rank()
}

func jailGone(who *perm.Principal) bool { j := who.Jail(); return j != nil && j.Dead() }

// newOp makes an operation for the running code. refusal is why it cannot start.
func (in *Interp) newOp(c *Call, kind string, limit time.Duration, refusal error) (*operation, bool) {
	a := in.asyn()
	a.lastOp++
	o := &operation{id: a.lastOp, kind: kind, who: c.f.who.Stored(), world: in.ctx}
	if limit > 0 {
		o.limit = in.Now().Add(limit)
	}
	pending := 0
	for _, p := range a.ops {
		if !p.done && in.sameBucket(p.who, o.who) {
			pending++
		}
	}
	a.ops[o.id] = o
	switch {
	case refusal != nil:
		in.logScript(refusal.Error())
		in.endOp(o, "refused", Str(""))
	case pending >= maxPending:
		in.logScript("too many pending operations")
		in.endOp(o, "error", Str(""))
	default:
		return o, true
	}
	return o, false
}

// endOp ends an operation, exactly once (ASYNC-03).
func (in *Interp) endOp(o *operation, reason string, result Value) {
	if o.done {
		return
	}
	a := in.async
	o.done, o.reason, o.result = true, reason, result
	if f := o.cancel; f != nil {
		o.cancel = nil
		f()
	}
	if o.hostHasIt {
		o.hostHasIt = false
		if o.kind == "translate" {
			if h, ok := in.Host.(TranslateHost); ok {
				h.CancelTranslation(o.id)
			}
		} else if h, ok := in.Host.(OpHost); ok {
			h.CancelOp(o.id)
		}
	}
	if t := o.waiter; t != nil {
		delete(a.ops, o.id)
		if !t.dead {
			a.makeReady(t)
		}
		return
	}
	// Kept for a later /await, within bounds (ASYNC-16).
	if reason != "" {
		in.logScript(fmt.Sprintf("op:%d (%s) failed: %s", o.id, o.kind, reason))
	}
	a.finished = append(slices.DeleteFunc(a.finished, func(id int) bool { return a.ops[id] == nil }), o.id)
	size := 0
	for i := len(a.finished) - 1; i >= 0; i-- {
		size += a.ops[a.finished[i]].size
		if len(a.finished)-i > maxFinished || size > maxFinishedSize {
			for _, id := range a.finished[:i+1] {
				delete(a.ops, id)
			}
			a.finished = slices.Delete(a.finished, 0, i+1)
			break
		}
	}
}

// timeUp ends an operation whose sleep or time limit has come.
func (in *Interp) timeUp(o *operation) {
	if !o.wake.IsZero() && o.due().Equal(o.wake) {
		in.endOp(o, "", Str(""))
	} else {
		in.endOp(o, "timeout", Str(""))
	}
}

// expireOps ends the sleeps and time limits that have come.
func (in *Interp) expireOps(now time.Time) {
	var due []*operation
	for _, o := range in.async.ops {
		if t := o.due(); !o.done && !t.IsZero() && !t.After(now) {
			due = append(due, o)
		}
	}
	slices.SortFunc(due, func(a, b *operation) int {
		return cmp.Or(a.due().Compare(b.due()), cmp.Compare(a.id, b.id))
	})
	for _, o := range due {
		in.timeUp(o)
	}
}

// claim gives the operation a handle names to t (ASYNC-11). A finished one
// does not put t on the ready list.
func (in *Interp) claim(handle string, t *task, limit time.Duration) (*operation, error) {
	digits, isOp := strings.CutPrefix(handle, "op:")
	n, err := strconv.Atoi(digits)
	if err != nil || !isOp {
		return nil, fmt.Errorf("not an operation: %s", handle)
	}
	a := in.asyn()
	o := a.ops[n]
	if o == nil || o.waiter != nil || !may(t.who, o.who) {
		return nil, fmt.Errorf("%s: no such operation, or already used", handle)
	}
	t.op = o
	if !o.done {
		if limit >= 0 {
			if at := in.Now().Add(limit); o.limit.IsZero() || at.Before(o.limit) {
				o.limit = at
			}
		}
		if d := o.due(); !d.IsZero() && !d.After(in.Now()) {
			in.timeUp(o) // already over: no wait
		}
	}
	o.waiter = t
	if o.done {
		delete(a.ops, n)
	}
	return o, nil
}

func (in *Interp) waitingCount(who *perm.Principal) (n int) {
	for _, t := range in.asyn().tasks {
		if in.sameBucket(t.who, who) {
			n++
		}
	}
	return n
}

// newTask describes the running code, to be gone on with later.
func (in *Interp) newTask(who *perm.Principal) *task {
	t := &task{who: who.Stored(), world: in.ctx, at: in.site(), event: in.event}
	if in.source != nil {
		s := *in.source
		t.source = &s
	}
	return t
}

func (in *Interp) addTask(t *task) {
	t.auto = t.auto || in.automatic()
	in.lastPID++
	t.pid = in.lastPID
	if t.proc != nil {
		t.proc.busy++
	}
	a := in.asyn()
	a.tasks = append(a.tasks, t)
}

// makeReady queues a task whose operation has ended; an ordered one waits for
// its turn.
func (a *asyncState) makeReady(t *task) {
	if t.order == "" {
		a.ready = append(a.ready, t)
		return
	}
	t.answered = true
	a.release(t.order)
}

// release queues the answered tasks at the head of an order. tasks is in the
// order they were started.
func (a *asyncState) release(order string) {
	for _, t := range a.tasks {
		if t.order != order || t.queued {
			continue
		}
		if !t.answered {
			return
		}
		t.queued = true
		a.ready = append(a.ready, t)
	}
}

// endTask forgets a task and aborts the operation it was waiting on.
func (in *Interp) endTask(t *task) {
	a := in.async
	i := slices.Index(a.tasks, t)
	if i < 0 {
		return
	}
	a.tasks = slices.Delete(a.tasks, i, i+1)
	a.ready = slices.DeleteFunc(a.ready, func(r *task) bool { return r == t })
	t.dead = true
	if t.order != "" && !t.queued {
		a.release(t.order) // those behind it need not wait for it
	}
	in.pidDone(t.pid, t.who, false)
	if o := t.op; o != nil && !o.done {
		in.endOp(o, "cancelled", Str(""))
	}
	if in.dbg != nil {
		in.dbg.abandoned(t.frames)
	}
	t.frames, t.vals, t.locals, t.op = nil, nil, nil, nil
	if p := t.proc; p != nil {
		// Its repeat starts again from now if it is late (ASYNC-24).
		if p.busy--; p.busy == 0 && p.Next.Before(in.Now()) {
			p.Next = in.Now()
		}
	}
}

// waitFrame is the native frame of /await and /async: the expression runs
// above it and leaves the handle.
type waitFrame struct {
	await        bool
	name         string // /await name := ; /async macro
	limit        time.Duration
	onDisconnect bool
	ordered      bool  // /async -o
	t            *task // set once the wait has started
}

// cannotWait reports whether the running code may not be taken off the run
// (ASYNC-30, -31). base is the first frame that would wait.
func (in *Interp) cannotWait() (base int, no bool) {
	if in.waitNest == 0 || in.nest != in.waitNest || in.floor != 0 {
		return 0, true
	}
	for i, f := range in.ex.frames {
		if len(f.saved) > 0 {
			return 0, true
		}
		// A trigger, hook or event body waits alone; the event goes on.
		if f.kind == fNative && (f.pass != nil || f.hook != nil) {
			base = i + 1
		}
	}
	for _, f := range in.ex.frames[base:] {
		if f.isFunc || f.ret == rValue {
			return 0, true
		}
	}
	for _, p := range in.passes {
		if p.out.gag || p.changed {
			return 0, true
		}
	}
	return base, false
}

// startWait is the command part of /await and /async.
func (in *Interp) startWait(c *Call, w *waitFrame, expression string) Value {
	if in.full() {
		return Int(0)
	}
	f := in.newFrame(fNative, c.ret)
	f.more().wait, f.negate = w, c.negate
	f.native = in.waitStep
	in.enter(f, false)
	c.deferred = true
	c.expr(expression, rValue)
	return Value{}
}

func (in *Interp) waitStep(f *frame) bool {
	w := f.ext.wait
	if t := w.t; t != nil { // resumed
		return in.waited(f, t.op)
	}
	name := "async"
	if w.await {
		name = "await"
	}
	if len(in.ex.vals) == f.base {
		// The expression failed and has said so.
		in.drop()
		in.abandon()
		return true
	}
	handle := in.deref(in.ex.pop()).String()
	t := in.newTask(f.who)
	t.onDisconnect = w.onDisconnect
	base := 0
	if w.await {
		var no bool
		if base, no = in.cannotWait(); no {
			in.fail("await: cannot wait here")
			return true
		}
		// A callback or continuation that waits again is the same task.
		if cur := in.current; cur != nil && base == 0 {
			cur.who, cur.world, cur.at, cur.onDisconnect = t.who, t.world, t.at, t.onDisconnect
			t = cur
		}
	} else {
		t.callback = w.name
		if w.ordered {
			t.order = strings.ToLower(w.name + "\x00" + t.world.String())
		}
	}
	if t != in.current && in.waitingCount(t.who) >= maxPending {
		in.fail("%s: too many waiting scripts", name)
		return true
	}
	o, err := in.claim(handle, t, w.limit)
	if err != nil {
		in.fail("%s: %s", name, err)
		return true
	}
	if !w.await {
		in.addTask(t)
		if o.done {
			in.async.makeReady(t)
		}
		f.status = Int(1)
		return false
	}
	if o.done {
		return in.waited(f, o)
	}
	if t != in.current {
		t.proc = in.curProc
		in.addTask(t)
	}
	w.t = t
	in.detach(t, base)
	return true
}

func (in *Interp) resultMap(o *operation) Value {
	return in.scriptMap("ok", Bool(o.reason == ""), "reason", Str(o.reason), "result", o.result)
}

// waited gives /await its result.
func (in *Interp) waited(f *frame, o *operation) bool {
	w := f.ext.wait
	if w.name != "" {
		in.store(f, in.varCell(w.name), in.resultMap(o))
	}
	f.status = Bool(o.reason == "")
	f.value = f.status
	return false
}

// detach takes the frames from base up off the run and keeps them in t.
func (in *Interp) detach(t *task, base int) {
	x := &in.ex
	moved := x.frames[base:]
	bottom := moved[0].base
	t.frames = slices.Clone(moved)
	t.vals = slices.Clone(x.vals[bottom:])
	t.caps = captures{in.caps.text, slices.Clone(in.caps.groups), in.caps.spans}
	t.depth, t.used = 0, in.count-in.countBase
	t.event = in.event
	t.waiting = true
	if in.dbg != nil {
		in.dbg.holding(moved)
	}
	scopes := map[*scope]bool{}
	for _, f := range moved {
		scopes[&f.own] = true
	}
	in.leave(moved, scopes)
	// Their bindings are the topmost of each cell.
	t.locals = t.locals[:0]
	for _, f := range moved {
		f.base -= bottom
		if f.kind <= fEval {
			t.depth++
		}
		for _, c := range f.own.cells {
			i := len(c.locals)
			for i > 0 && scopes[c.locals[i-1].owner] {
				i--
			}
			if i < len(c.locals) {
				t.locals = append(t.locals, heldLocal{c, slices.Clone(c.locals[i:])})
				c.locals = c.locals[:i]
			}
		}
	}
	in.depth -= t.depth
	x.vals = x.vals[:bottom]
	clear(moved)
	x.frames = x.frames[:base]
}

// attach puts a task's frames back on the empty stack.
func (in *Interp) attach(t *task) {
	for _, l := range t.locals {
		l.cell.locals = append(l.cell.locals, l.locals...)
	}
	if in.dbg != nil {
		in.dbg.resuming(t.frames)
	}
	in.ex.frames = append(in.ex.frames, t.frames...)
	in.ex.vals = append(in.ex.vals, t.vals...)
	in.depth += t.depth
	in.countBase, in.nextCheck = in.count-t.used, in.count+1
	in.jailResumed()
	clear(t.locals)
	t.frames, t.vals, t.locals = nil, nil, t.locals[:0]
}

func (in *Interp) taskByPID(pid int) *task {
	if a := in.async; a != nil {
		for _, t := range a.tasks {
			if t.pid == pid {
				return t
			}
		}
	}
	return nil
}

// startTask runs a ready task, as a run that may be suspended if yield is set.
// While another run is going on or suspended it stays ready.
func (in *Interp) startTask(t *task, yield bool, done func()) bool {
	a := in.async
	i := slices.Index(a.ready, t)
	if i < 0 || in.nest > 0 || len(in.ex.frames) > 0 || in.held != nil {
		done()
		return true
	}
	a.ready = slices.Delete(a.ready, i, i+1)
	if jailGone(t.who) {
		in.endTask(t)
		done()
		return true
	}
	old, source, caps, fired := in.ctx, in.source, in.caps, in.fired
	in.ctx, in.source, in.caps, in.fired = t.world, t.source, t.caps, false
	in.current, in.event = t, t.event
	t.running, t.waiting = true, false
	push := func() {
		if t.callback == "" {
			in.attach(t)
			return
		}
		// The callback runs as whoever asked for it (ASYNC-40), its event
		// data the result.
		o := t.op
		in.event = &eventInfo{lane: in.Policy.LaneName(t.who), source: in.Location(t.at).File, data: in.resultMap(o)}
		f := in.newFrame(fLine, rCmd)
		f.p, f.who, f.args = in.empty(), t.who, &argList{}
		in.enter(f, true)
		ref := cmdRef{cell: in.cmdCell(t.callback), name: t.callback}
		t.callback = ""
		ok := "0"
		if o.reason == "" {
			ok = "1"
		}
		in.command(f, &ref, ok, nil, rCmd)
	}
	finished := func(Value) {
		in.ctx, in.source, in.caps, in.fired = old, source, caps, fired
		in.current, in.event = nil, nil
		t.running = false
		if !t.waiting || t.dead {
			in.pidDone(t.pid, t.who, !t.dead)
			in.endTask(t)
		}
		done()
	}
	if !yield {
		y := in.yield
		in.yield = nil
		defer func() { in.yield = y }()
	}
	return in.begin(t.who, old, push, finished)
}

// cancel ends a task: a waiting one does not resume.
func (in *Interp) cancel(t *task) {
	if t.running && !t.waiting {
		t.dead = true // it goes on to its next wait, and no further
		return
	}
	in.endTask(t)
}

// cancelTasks ends every task f picks and returns how many.
func (in *Interp) cancelTasks(f func(*task) bool) int {
	if in.async == nil {
		return 0
	}
	n := 0
	for _, t := range slices.Clone(in.async.tasks) {
		if !t.dead && f(t) {
			in.cancel(t)
			n++
		}
	}
	return n
}

// CancelTask ends the waiting script pid (ASYNC-25).
func (in *Interp) CancelTask(pid int) bool {
	return in.cancelTasks(func(t *task) bool { return t.pid == pid }) == 1
}

// CancelAll ends every waiting script and pending operation (stop all).
func (in *Interp) CancelAll() int {
	n := in.cancelTasks(func(*task) bool { return true })
	n += in.CancelReads()
	in.cancelOps(func(*operation) bool { return true })
	return n
}

// CancelSource ends what code in the named file is waiting for (ASYNC-26) and
// withdraws what it offered to guest code. It counts the waiting scripts.
func (in *Interp) CancelSource(file string) int {
	in.dropOffers(file)
	return in.cancelTasks(func(t *task) bool { return in.Location(t.at).File == file })
}

func (in *Interp) cancelOps(f func(*operation) bool) {
	if in.async == nil {
		return
	}
	for _, o := range in.async.ops {
		if !o.done && f(o) {
			in.endOp(o, "cancelled", Str(""))
		}
	}
}

// WorldDisconnected ends the captures of a world (ASYNC-28). The engine calls
// it when the host fires DISCONNECT.
func (in *Interp) WorldDisconnected(world string) {
	if in.async == nil {
		return
	}
	in.cancelTasks(func(t *task) bool { return t.onDisconnect && strings.EqualFold(t.world.String(), world) })
	for _, o := range in.async.ops {
		if !o.done && o.kind == "capture" && strings.EqualFold(o.world.String(), world) {
			in.endOp(o, "disconnected", Str(""))
		}
	}
}

// cancelWorld cancels what waits for a world that is gone (ASYNC-27).
func (in *Interp) cancelWorld(world string) {
	in.connectEnded(world, false, "cancelled")
	in.cancelReads(func(r *typedRead) bool { return strings.EqualFold(r.world.String(), world) })
	in.cancelTasks(func(t *task) bool { return strings.EqualFold(t.world.String(), world) })
	in.cancelOps(func(o *operation) bool { return strings.EqualFold(o.world.String(), world) })
}

// asyncNext is when a task or operation next needs the scheduler.
func (in *Interp) asyncNext(t time.Time, ok bool) (time.Time, bool) {
	a := in.async
	if len(a.ready) > 0 && in.held == nil {
		return in.Now(), true
	}
	for _, o := range a.ops {
		if d := o.due(); !o.done && !d.IsZero() && (!ok || d.Before(t)) {
			t, ok = d, true
		}
	}
	return t, ok
}

// asyncDue adds the tasks ready to run.
func (in *Interp) asyncDue(pids []int) []int {
	in.expireOps(in.Now())
	// A removed jail takes its waiting scripts with it.
	in.cancelTasks(func(t *task) bool { return jailGone(t.who) })
	for _, t := range in.async.ready {
		pids = append(pids, t.pid)
	}
	return pids
}

// Waiting describes a waiting script for a task list (ASYNC-50).
type Waiting struct {
	PID       int
	Operation string // sleep, capture, http, call
	Callback  string // /async: the macro to be run
	At        Location
	Lane      string
	World     string
	Ready     bool // its operation has ended; it runs at the next step
}

// WaitingTasks lists the waiting scripts and callbacks, oldest first.
func (in *Interp) WaitingTasks() []Waiting {
	if in.async == nil {
		return nil
	}
	var out []Waiting
	for _, t := range in.async.tasks {
		if t.running && !t.waiting {
			continue
		}
		w := Waiting{PID: t.pid, Callback: t.callback, At: in.Location(t.at), Lane: in.Policy.LaneName(t.who), World: t.world.String(),
			Ready: slices.Contains(in.async.ready, t)}
		if t.op != nil {
			w.Operation = t.op.kind
		}
		out = append(out, w)
	}
	return out
}
