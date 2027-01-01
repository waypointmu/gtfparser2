// Package engine is the API a client application embeds: construction, host
// interfaces, input and game lines, queued runs, stop, tasks and the source
// registry. It is built on package lang.
//
// # Threading
//
// One goroutine owns an Engine and makes every call, with one exception:
// Interrupt is safe from any goroutine. The engine starts no goroutine. It
// calls the host on the owning goroutine, before the call that caused it
// returns, and the host may call back into the Engine from there.
//
// # Running script
//
// There are two ways. The direct calls (Type, Exec, ProcessLine, FireHook,
// RunDue, LoadFile ...) run to the end before they return. Submit queues the
// same work and Pump runs the queue a time slice at a time, so that a
// single-threaded host (js/wasm) can return to its event loop between slices
// and stop it. A script that runs longer than a slice is suspended at a
// statement and goes on at the next Pump; meanwhile direct calls run apart
// from it, in global scope.
package engine

import (
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Types shared with package lang.
type (
	Value       = lang.Value
	Line        = lang.Line
	LineResult  = lang.LineResult
	HookEvent   = lang.HookEvent
	HookResult  = lang.HookResult
	HookMessage = lang.HookMessage
	FS          = lang.FS
	// WriteFS is an FS that can also write; give one to WithFS so that
	// scripts can open files for writing.
	WriteFS     = lang.WriteFS
	StatusField = lang.StatusField
	// Source says where host input comes from. The zero Source names
	// nothing, and gets the engine's default for unnamed host input.
	Source = perm.Source
)

// Value constructors.
var (
	Str  = lang.Str
	Int  = lang.Int
	Bool = lang.Bool
)

// Typed is the Source of a line the person entered at the keyboard. A host
// must use it for nothing else.
var Typed = Source{Channel: perm.Typed, Typed: true}

// Host is what every application provides.
type Host interface {
	// Echo shows a line of output.
	Echo(line string)
	// Send sends a line to a world and reports whether it could. world is
	// the one the running script is for; "" means the foreground one.
	Send(world, line string) bool
}

// The optional interfaces are found by type assertion on the value given to
// New, so a host that embeds another and adds methods is honoured.
type (
	// Warner shows diagnostics apart from output; without it they are echoed.
	Warner interface{ Warn(line string) }
	// HookDisplayer shows event messages itself; without it they are echoed.
	HookDisplayer interface{ HookMessage(HookMessage) }
	// Worlds knows the host's worlds; /def -w and -T use it.
	Worlds interface {
		HasWorld(name string) bool
		WorldType(name string) string
	}
	// Sheller runs shell commands, for /quote !.
	Sheller interface {
		Shell(command string) (lines []string, status int, err error)
	}
	// WorldAdder lets a script define worlds (/addworld).
	WorldAdder = lang.WorldAdder
	// Disconnecter lets a script close connections (/dc).
	Disconnecter = lang.Disconnecter
	// HistorySupplier gives /recall the client's own history.
	HistorySupplier = lang.HistorySupplier
	// HistoryReceiver hears of every line the engine records.
	HistoryReceiver = lang.HistoryReceiver
	// RecallDisplayer shows recalled lines with their attributes.
	RecallDisplayer = lang.RecallDisplayer
	// Featurer says which features of /features the client has; known is
	// false to leave the engine's answer.
	Featurer interface {
		Feature(name string) (on, known bool)
	}
	// Keyboard gives the bytes a named terminal key sends, for keycode().
	Keyboard interface{ Keycode(name string) string }
	// StatusDrawer draws the status line and hears of layout changes;
	// Engine.StatusFields has the layout.
	StatusDrawer interface{ StatusChanged(row int) }
)

// Option configures New.
type Option func(*Engine)

// WithFS gives the engine its file system: every file a script names goes
// through it. Give a vfs.FS (see that package); then the permission layer
// reads through it too.
func WithFS(fs FS) Option {
	return func(e *Engine) {
		if fs != nil {
			e.in.FS, e.fsGiven = fs, true
		}
	}
}

// WithPolicy sets the permission rules.
func WithPolicy(p *perm.Policy) Option {
	return func(e *Engine) {
		if p != nil {
			e.in.Policy = p
		}
	}
}

// WithLibDirs sets where relative file names are searched, in order.
func WithLibDirs(dirs ...string) Option {
	return func(e *Engine) { e.in.LibDirs = append([]string(nil), dirs...) }
}

// WithClock replaces time.Now, for timers and time slices.
func WithClock(now func() time.Time) Option { return func(e *Engine) { e.in.Now = now } }

// Engine is one script engine.
type Engine struct {
	in    *lang.Interp
	host  Host
	seams *seamHost // made by Open; nil for New

	locations Locations
	fsGiven   bool

	before func(*Line) bool // SetLineFilters
	after  func(Line, *LineResult)

	depth   int         // script-running calls now on the Go stack
	stopped atomic.Bool // Interrupt since the outermost call began
	current Task        // the outermost run, while depth > 0

	queue   []*item
	lastRun RunID

	watching *watcher  // variable watching; nil until used
	dbg      *Debugger // debug.go; nil unless attached

	active *active       // the queued work now running or suspended
	start  time.Time     // of this Pump
	limit  time.Duration // its slice; 0 is none
}

// New returns an engine. It does nothing outside itself: no file is read, no
// variable taken from the environment and no host method called.
func New(h Host, opts ...Option) *Engine {
	if h == nil {
		h = nullHost{}
	}
	e := &Engine{host: h}
	e.in = lang.New(bridge{e})
	e.in.NameUnsent = true // ENH-14
	if w, ok := h.(Worlds); ok {
		e.in.WorldType = w.WorldType
	}
	for _, o := range opts {
		o(e)
	}
	// After the options, so that it holds whichever policy was set.
	if e.fsGiven {
		e.in.SetFS(e.in.FS)
	}
	if e.in.Policy.Home == "" {
		e.in.Policy.Home = e.in.Home
	}
	// Only Pump's runs can be suspended; other calls never ask.
	e.in.SetYield(e.expired)
	return e
}

// Policy returns the permission rules in force.
func (e *Engine) Policy() *perm.Policy { return e.in.Policy }

// LiftRestriction lowers the restriction raised on the code of one origin, a
// peer's say, to level (0 to 3), when the owner asks. It reports whether it was
// higher. Scripts cannot reach it, so call it only for the owner's own action.
func (e *Engine) LiftRestriction(origin string, level int) bool {
	defer e.direct("lift restriction")()
	return e.in.Policy.LiftOrigin(origin, level)
}

// SetWorld names the world in front: where input that names none goes, and
// whose context timers without -w run in. No running script moves with it.
func (e *Engine) SetWorld(name string) { e.in.SetFront(name) }

// StatusFields is the layout of a status row, as a copy.
func (e *Engine) StatusFields(row int) []StatusField { return e.in.StatusFields(row) }

// World is the world script is now running for, or else the one in front.
func (e *Engine) World() string { return e.in.Current() }

type nullHost struct{}

func (nullHost) Echo(string)              {}
func (nullHost) Send(string, string) bool { return false }

// bridge is the Host lang sees.
type bridge struct{ e *Engine }

var (
	_ lang.ShellHost       = bridge{}
	_ lang.TranslateHost   = bridge{}
	_ lang.UnderHost       = bridge{}
	_ lang.HookDisplayHost = bridge{}
	_ lang.WorldHost       = bridge{}
	_ lang.FeatureHost     = bridge{}
	_ lang.KeyHost         = bridge{}
	_ lang.StatusHost      = bridge{}
	_ lang.WorldAdder      = bridge{}
	_ lang.Disconnecter    = bridge{}
	_ lang.HistorySupplier = bridge{}
	_ lang.HistoryReceiver = bridge{}
	_ lang.RecallDisplayer = bridge{}
)

func (b bridge) Echo(line string) { b.e.host.Echo(line) }

func (b bridge) Warn(line string) {
	if w, ok := b.e.host.(Warner); ok {
		w.Warn(line)
		return
	}
	b.e.host.Echo(line)
}

func (b bridge) Send(world, line string) bool {
	// With Seams a line with no world goes nowhere; a Host chooses.
	if world == "" && b.e.seams == nil {
		world = b.e.in.Front()
	}
	return b.e.host.Send(world, line)
}

func (b bridge) HookMessage(m HookMessage) {
	if h, ok := b.e.host.(HookDisplayer); ok {
		h.HookMessage(m)
	} else if !m.Gag {
		b.e.host.Echo(m.Text)
	}
}

func (b bridge) HasWorld(name string) bool {
	w, ok := b.e.host.(Worlds)
	return !ok || w.HasWorld(name)
}

var errUnsupported = lang.ErrUnsupported

func (b bridge) AddWorld(w lang.WorldDef) (bool, error) {
	if h, ok := b.e.host.(WorldAdder); ok {
		return h.AddWorld(w)
	}
	return false, errUnsupported
}

func (b bridge) Disconnect(world string) (bool, error) {
	if h, ok := b.e.host.(Disconnecter); ok {
		return h.Disconnect(world)
	}
	return false, errUnsupported
}

func (b bridge) History(id HistoryID) ([]HistoryLine, bool) {
	if h, ok := b.e.host.(HistorySupplier); ok {
		return h.History(id)
	}
	return nil, false
}

func (b bridge) Recorded(r HistoryRecord) {
	if h, ok := b.e.host.(HistoryReceiver); ok {
		h.Recorded(r)
	}
}

func (b bridge) EchoRecalled(prefix string, l HistoryLine) {
	if h, ok := b.e.host.(RecallDisplayer); ok {
		h.EchoRecalled(prefix, l)
		return
	}
	b.e.host.Echo(prefix + l.Text)
}

func (b bridge) Shell(command string) ([]string, int, error) {
	if s, ok := b.e.host.(Sheller); ok {
		return s.Shell(command)
	}
	return nil, 0, errUnsupported
}

// Feature also keeps "process" off when the host cannot run commands: the
// bridge itself always has a Shell method.
func (b bridge) Feature(name string) (on, known bool) {
	if f, ok := b.e.host.(Featurer); ok {
		if on, known = f.Feature(name); known {
			return on, true
		}
	}
	if name == "process" {
		_, ok := b.e.host.(Sheller)
		return ok, true
	}
	return false, false
}

func (b bridge) Keycode(name string) string {
	if k, ok := b.e.host.(Keyboard); ok {
		return k.Keycode(name)
	}
	return ""
}

func (b bridge) StatusChanged(row int) {
	if d, ok := b.e.host.(StatusDrawer); ok {
		d.StatusChanged(row)
	}
}
