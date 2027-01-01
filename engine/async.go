package engine

// Events, asynchronous operations and variable watching, as an application
// sees them.

import (
	"slices"

	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type (
	// Event is an emitted event as a listener hears it.
	Event = lang.Event
	// OpRequest is work a script asks the host to do.
	OpRequest = lang.OpRequest
	// Operator is a Host that performs operations. Without it they end with
	// reason "error".
	Operator = lang.OpHost
	// ScriptLogger is a Host that keeps a log of what is not shown.
	ScriptLogger = lang.ScriptLogger
)

var (
	_ lang.OpHost       = bridge{}
	_ lang.ScriptLogger = bridge{}
)

func (b bridge) StartOp(r lang.OpRequest) error {
	if h, ok := b.e.host.(Operator); ok {
		return h.StartOp(r)
	}
	return errNoOperations
}

func (b bridge) CancelOp(id int) {
	if h, ok := b.e.host.(Operator); ok {
		h.CancelOp(id)
	}
}

func (b bridge) LogScript(line string) {
	if h, ok := b.e.host.(ScriptLogger); ok {
		h.LogScript(line)
	}
}

type noOperations struct{}

func (noOperations) Error() string { return "not supported by this client" }

var errNoOperations error = noOperations{}

// CompleteOp ends an operation the host was asked for. result is JSON. It is
// called on the engine goroutine; then NextDue says when to run what waited.
func (e *Engine) CompleteOp(id int, reason, result string) bool {
	return e.in.CompleteOp(id, reason, result)
}

// CompleteOpData is CompleteOp with the result as Go data, not JSON.
func (e *Engine) CompleteOpData(id int, reason string, result any) bool {
	return e.in.CompleteOpData(id, reason, result)
}

// NewValue makes a list, map or scalar value of Go data ([]any,
// map[string]any, Object, ...). Value.Native is the way back.
func (e *Engine) NewValue(x any) (Value, error) { return e.in.FromNative(x) }

// Listen calls fn for each emitted event of name ("" for all). See
// lang.Interp.Listen. An event this application emitted has FromHost set.
func (e *Engine) Listen(name string, fn func(Event)) (cancel func()) { return e.in.Listen(name, fn) }

// Emit raises an event and runs its handlers to the end. data is JSON ("" for
// none) and source says whose authority it has, as for Input. It returns the
// number of handlers run. Work{Emit: ...} queues the same, so that handlers
// can yield and /await.
func (e *Engine) Emit(name, world, data string, source Source) (n int, err error) {
	v, err := e.data(data)
	if err != nil {
		return 0, err
	}
	return e.emit(name, world, v, source)
}

// EmitData is Emit with the data as Go data, not JSON.
func (e *Engine) EmitData(name, world string, data any, source Source) (n int, err error) {
	v, err := e.in.FromNative(data)
	if err != nil {
		return 0, err
	}
	return e.emit(name, world, v, source)
}

func (e *Engine) emit(name, world string, v Value, source Source) (n int, err error) {
	defer e.enter(0, "/emit "+name)()
	e.from(source, func() { n, err = e.in.Emit(name, world, v) })
	return n, err
}

func (e *Engine) data(s string) (Value, error) {
	if s == "" {
		return Str(""), nil
	}
	return e.in.DecodeJSON(s)
}

// Emission is an event to queue. Data is JSON, "" for none.
type Emission struct{ Name, World, Data string }

// TaskWait is a script waiting on an operation, or a callback to come. Its N
// is the number /kill takes.
const TaskWait TaskKind = 16

func (e *Engine) awaiting() []Task {
	var out []Task
	for _, w := range e.in.WaitingTasks() {
		what := "await " + w.Operation
		if w.Callback != "" {
			what = "async " + w.Operation + " " + w.Callback
		}
		out = append(out, Task{ID: TaskID{TaskWait, w.PID}, State: StateWaiting, What: what, At: w.At})
	}
	return out
}

// Variable watching (SEAM-EXEC-32). Nothing is done when a script writes a
// variable: changes are found when the application calls PollVars.

type watcher struct {
	fns  []func(name, old, new string)
	all  bool
	seen map[string]string // the watched variables that were set, at the last poll
	list map[string]bool
}

func (e *Engine) watch() *watcher {
	if e.watching == nil {
		e.watching = &watcher{seen: map[string]string{}, list: map[string]bool{}}
	}
	return e.watching
}

// OnVarChange adds a callback for changes to watched variables. An unset
// variable reads as "".
func (e *Engine) OnVarChange(fn func(name, old, new string)) {
	w := e.watch()
	w.fns = append(w.fns, fn)
}

// WatchVar chooses a variable to watch, from its present value.
func (e *Engine) WatchVar(name string) {
	w := e.watch()
	w.list[name] = true
	if v, ok := e.in.Var(name); ok {
		w.seen[name] = v.String()
	}
}

// UnwatchVar stops watching one variable chosen with WatchVar.
func (e *Engine) UnwatchVar(name string) {
	if w := e.watching; w != nil {
		delete(w.list, name)
		if !w.all {
			delete(w.seen, name)
		}
	}
}

// WatchAllVars watches every global, from the present values. It is off at
// first.
func (e *Engine) WatchAllVars(on bool) {
	w := e.watch()
	if w.all == on {
		return
	}
	w.all = on
	if on {
		for _, name := range e.in.VarNames() {
			if _, ok := w.seen[name]; !ok {
				v, _ := e.in.Var(name)
				w.seen[name] = v.String()
			}
		}
		return
	}
	for name := range w.seen {
		if !w.list[name] {
			delete(w.seen, name)
		}
	}
}

// PollVars calls the callbacks for each watched variable that differs from the
// last poll, in name order. Several changes between polls are one.
func (e *Engine) PollVars() {
	w := e.watching
	if w == nil {
		return
	}
	var names []string
	if w.all {
		names = e.in.VarNames()
	}
	for name := range w.list {
		names = append(names, name)
	}
	for name := range w.seen {
		names = append(names, name)
	}
	slices.Sort(names)
	type change struct{ name, old, new string }
	var changes []change
	for _, name := range slices.Compact(names) {
		old, was := w.seen[name]
		v, is := e.in.Var(name)
		new := ""
		if is {
			new = v.String()
			w.seen[name] = new
		} else {
			delete(w.seen, name)
		}
		if old != new || w.all && was != is {
			changes = append(changes, change{name, old, new})
		}
	}
	for _, c := range changes {
		for _, fn := range w.fns {
			fn(c.name, c.old, c.new)
		}
	}
}

// SetReadOnly makes a variable one scripts read and cannot set or unset; the
// application still sets it with SetVar. It cannot be undone.
func (e *Engine) SetReadOnly(name string) error {
	p := e.in.Policy
	return p.Lockset(p.Enter(perm.Source{Channel: perm.Builtin}), name, false)
}

// translation and lines under others: an application hosting the engine by
// lang's interfaces offers them itself.
func (b bridge) CanTranslate() bool {
	h, ok := b.e.host.(lang.TranslateHost)
	return ok && h.CanTranslate()
}

func (b bridge) StartTranslation(r lang.TranslateRequest) error {
	if h, ok := b.e.host.(lang.TranslateHost); ok {
		return h.StartTranslation(r)
	}
	return ErrUnsupported
}

func (b bridge) CancelTranslation(id int) {
	if h, ok := b.e.host.(lang.TranslateHost); ok {
		h.CancelTranslation(id)
	}
}

func (b bridge) EchoUnder(ref uint64, line, attrs string, spans []HistorySpan, world string) {
	if h, ok := b.e.host.(lang.UnderHost); ok {
		h.EchoUnder(ref, line, attrs, spans, world)
		return
	}
	b.EchoAttr(line, attrs, spans, world)
}
