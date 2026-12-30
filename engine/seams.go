package engine

// The host contract (docs/specification/host-contract.md): one list of seams,
// given to Open. An application implements Display and Network, adds what else
// it has, and makes the calls listed under "What the application calls" in
// Wiring. New(Host) still works as before; the two differ only in how the
// application is wired, not in what script may do: lanes, jails, restriction
// levels and capabilities are applied by the engine to both.
//
// What the application calls:
//
//	TypeIn        a line typed in a context's view
//	ProcessLine   a line from a world; ProcessPrompt for a prompt
//	SetFront      the person moved to another world
//	Connected, Disconnected, WorldRenamed, WorldRemoved
//	NextDue, RunDue (or Submit and Pump)
//
// and, for what uses them: SetPlatform when the platform changes, Reading,
// EndRead and CancelReads for scripts that read a typed line (TypeIn gives them
// the line), MountBundle for a library shipped with the application.
//
// Everything the engine says arrives at Display.Output, with the context it
// belongs to. Send is only called with a world: a line with nowhere to go is
// reported and not sent.

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/lang"
	"github.com/waypointmu/gtfparser2/perm"
)

// ContextKind says what a Context is.
type ContextKind uint8

const (
	KindSystem ContextKind = iota
	KindWorld
)

// Context is where something runs or belongs: a world, or the system (what an
// application may call "Home"). It gives no authority.
type Context struct {
	Kind ContextKind
	Name string // the world's name now; "" for the system
	ID   uint32 // stays with a world through renames; 0 in values the application builds
}

// System is the context of no world.
var System Context

// World is the context of a world.
func World(name string) Context {
	if name == "" {
		return System
	}
	return Context{Kind: KindWorld, Name: name}
}

// Kind says what an item of output is.
type Kind uint8

const (
	Out       Kind = iota // script output
	Error                 // a diagnostic
	Alert                 // a limit that turned something off
	Notice                // the message of an event
	WorldLine             // a line from a world, after the triggers
	Prompt                // a prompt
	Sent                  // a sent line, with %secho on
	TypedLine             // a typed line, with %kecho on
	Trace                 // what a script log keeps and no screen shows
	Debug                 // a %mecho trace line
)

var kindNames = [...]string{"out", "error", "alert", "notice", "world", "prompt", "sent", "input", "trace", "debug"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "?"
}

// Output is one item for the screen.
type Output struct {
	Context  Context
	Kind     Kind
	Text     string
	Attrs    string // as /def -a writes them
	Spans    []HistorySpan
	Styled   any    // the application's own form, returned unchanged
	Event    string // Notice: the event
	Gag      bool   // a trigger or hook suppressed it
	Recalled bool
	// Ref is what line_ref() gave a received line, 0 if nothing asked. Under
	// is the Ref of the line this one belongs under: an application that can
	// puts it there, another appends it.
	Ref, Under uint64
	// What the triggers asked of a received line beside its display.
	NoLog, NoHistory, NoActivity, Bell bool
	// File and Line are where an Error or Alert arose, if in a script.
	File string
	Line int
}

// The seams an application must have.
type (
	Display interface{ Output(Output) }
	// Network sends a line to a world. ErrNotConnected is the ordinary
	// refusal; any other error is also reported with its text.
	Network interface {
		Send(c Context, line string) error
	}
)

// ErrNotConnected is a Network's answer for a world with no connection.
var ErrNotConnected = errors.New("not connected")

// The seams an application may have. Without one, a command that needs it says
// "not supported by this client", and a query gives its default.
type (
	// Views moves the screen when script brings a world to the front; "" is
	// none.
	Views interface{ Focus(c Context) error }
	// WorldStore keeps the world definitions; without it the engine keeps
	// them in memory.
	WorldStore interface {
		HasWorld(name string) bool
		WorldType(name string) string
		WorldList() []WorldDef
		AddWorld(WorldDef) (redefined bool, err error)
		RemoveWorld(name string) error
		RenameWorld(old, name string) error
	}
	// Connections opens and closes them, for /connect and /dc. It may also be
	// a SocketHost, a RawSender and a ControlHost. Without a SocketHost the
	// engine lists what Connected and Disconnected said.
	Connections interface {
		Connect(ConnectRequest) error
		Disconnect(world string) (bool, error)
	}
	// Shell runs commands for /sh and /quote !. There is never a real shell
	// without it.
	Shell interface {
		Shell(c Context, command, dir string, env []string) (lines []string, status int, err error)
	}
	// PlatformHost says where the application runs, for %gtf_platform and the
	// rest. It is asked once, by Open; SetPlatform tells of a change.
	PlatformHost interface{ Platform() Platform }
	// IdentityHost names the application, for /version, /ver and %version. It
	// is asked once, by Open; SetIdentity tells of a change. An application
	// that wants other words replaces the command with RegisterCommand.
	IdentityHost interface{ Identity() Identity }
)

// Seams is everything an application plugs in. Display and Network are
// required. Seams are fixed at Open.
type Seams struct {
	Display Display
	Network Network

	Views       Views
	Worlds      WorldStore
	Connections Connections
	Files       FS         // best a vfs.FS; nil is the disk (vfs.Disk)
	Locations   *Locations // where files are found; nil finds only what scripts name
	Permissions *perm.Policy
	Shell       Shell
	Operations  Operator
	Translator  Translator // for op_translate(); without one it is not available
	Terminal    any        // any of Screen, Pager, InputHost, DokeyHost, Keyboard, KeyIdler, Beller, LimitHost, StatusDrawer
	History     any        // HistorySupplier, HistoryReceiver
	Logs        LogHost
	Client      ClientHost
	Platform    PlatformHost
	Storage     Storage // for store_set() and the rest; nil keeps values in memory
	Identity    IdentityHost
	Debugger    DebugHost // or AttachDebugger later
	Mail        Mail      // watches mailboxes; without it scripts are told
}

// LocationsHost says where files are found, for SeamsOf.
type LocationsHost interface{ Locations() Locations }

// SeamsOf fills each field that app implements.
func SeamsOf(app any) Seams {
	var s Seams
	s.Display, _ = app.(Display)
	s.Network, _ = app.(Network)
	s.Views, _ = app.(Views)
	s.Worlds, _ = app.(WorldStore)
	s.Connections, _ = app.(Connections)
	s.Files, _ = app.(FS)
	s.Shell, _ = app.(Shell)
	s.Operations, _ = app.(Operator)
	s.Translator, _ = app.(Translator)
	s.Terminal, s.History = app, app
	s.Logs, _ = app.(LogHost)
	s.Client, _ = app.(ClientHost)
	s.Platform, _ = app.(PlatformHost)
	s.Storage, _ = app.(Storage)
	s.Identity, _ = app.(IdentityHost)
	s.Debugger, _ = app.(DebugHost)
	s.Mail, _ = app.(Mail)
	if h, ok := app.(LocationsHost); ok {
		l := h.Locations()
		s.Locations = &l
	}
	return s
}

// Open returns an engine wired to s.
func Open(s Seams, opts ...Option) (*Engine, error) {
	if s.Display == nil {
		return nil, errors.New("engine: the Display seam is required")
	}
	if s.Network == nil {
		return nil, errors.New("engine: the Network seam is required")
	}
	h := &seamHost{s: s}
	all := []Option{WithPolicy(s.Permissions)}
	if s.Files != nil {
		all = append(all, WithFS(s.Files))
	}
	if s.Locations != nil {
		all = append(all, WithLocations(*s.Locations))
	}
	if s.Storage != nil {
		all = append(all, WithStorage(s.Storage))
	}
	e := New(h, append(all, opts...)...)
	h.e, e.seams = e, h
	if s.Platform != nil {
		e.SetPlatform(s.Platform.Platform())
	}
	if s.Identity != nil {
		e.SetIdentity(s.Identity.Identity())
	}
	if s.Debugger != nil {
		if _, err := e.AttachDebugger(s.Debugger.Debugging()); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// TypeIn runs a line typed in the view of c, as Type does: /cmd runs, other
// text goes to c's world. Typed in the system view it has no world to go to.
func (e *Engine) TypeIn(c Context, line string) (v Value) {
	defer e.direct(e.label(line))()
	if e.seams != nil {
		e.seams.typed = true
	}
	e.in.In(c.Name, func() { v = e.in.Type(line) })
	return v
}

// SetFront says which world the person is looking at. No running script moves
// with it.
func (e *Engine) SetFront(name string) {
	if e.seams != nil {
		e.seams.fronted = true
	}
	e.in.SetFront(name)
}

// Front is the world in front, "" if none.
func (e *Engine) Front() string { return e.in.Front() }

// Context is the context of the code now running.
func (e *Engine) Context() Context { return e.context(e.in.Here()) }

func (e *Engine) context(world string) Context {
	if world == "" {
		return System
	}
	return Context{Kind: KindWorld, Name: world, ID: e.in.ContextID(world)}
}

// SetWorldNameMessage words what a script is told when a world name is
// refused (/addworld, addworld(), /renameworld); words is given the name, and
// "" keeps the engine's words. The command and place stay in front. A caller of
// DefineWorld tells the refusal by errors.Is(err, ErrWorldName).
func (e *Engine) SetWorldNameMessage(words func(name string) string) {
	e.in.SetWorldNameMessage(words)
}

// DefineWorld adds or changes a world definition. A refused one gives
// ErrWorldName or ErrWorldAddress.
func (e *Engine) DefineWorld(w WorldDef) error {
	if err := lang.CheckWorldDef(w); err != nil {
		return err
	}
	h, ok := e.host.(WorldAdder)
	if !ok {
		return ErrUnsupported
	}
	_, err := h.AddWorld(w)
	return err
}

// Connected says a world's connection is up, and runs CONNECT in it.
func (e *Engine) Connected(world string) {
	if h := e.seams; h != nil {
		h.connected = true
		if base, _ := SplitSession(world); h.s.Worlds == nil && h.def(base) < 0 {
			h.defs = append(h.defs, WorldDef{Name: base, Temporary: true})
		}
		if h.open(world) < 0 {
			h.conns = append(h.conns, world)
		}
	}
	args := []string{world}
	if h := e.seams; h != nil {
		if c := h.status[strings.ToLower(world)].Cipher; c != "" {
			args = append(args, c)
		}
	}
	e.FireHook(HookEvent{Name: "CONNECT", Args: args, World: world})
}

// Disconnected says a world's connection has gone: DISCONNECT runs in it, and
// what waited for the connection ends.
func (e *Engine) Disconnected(world, reason string) {
	if h := e.seams; h != nil {
		if i := h.open(world); i >= 0 {
			h.conns = slices.Delete(h.conns, i, i+1)
		}
		delete(h.status, strings.ToLower(world))
	}
	args := []string{world}
	if reason != "" {
		args = append(args, reason)
	}
	e.FireHook(HookEvent{Name: "DISCONNECT", Args: args, World: world})
	e.in.WorldDisconnected(world)
	e.dropTemp(world)
}

// WorldRenamed says the application renamed a world.
func (e *Engine) WorldRenamed(old, name string) {
	if h := e.seams; h != nil {
		h.renamed(old, name)
	}
	e.in.WorldRenamed(old, name)
}

// WorldRemoved says the application removed a world: what belongs to it ends.
func (e *Engine) WorldRemoved(world string) {
	defer e.direct("world removed " + world)()
	if h := e.seams; h != nil {
		h.removed(world)
	}
	e.in.WorldRemoved(world)
}

// shown gives Display a received line.
func (e *Engine) shown(l Line, r *LineResult) {
	h := e.seams
	if h == nil || r == nil {
		return
	}
	h.lines = true
	o := Output{Context: e.context(l.World), Kind: WorldLine, Text: r.Text, Attrs: r.Attrs, Spans: r.Spans, Gag: r.Gag, Ref: r.Ref}
	if !r.Changed {
		o.Styled = l.Styled
	}
	h.s.Display.Output(o)
	h.added(l.World, r)
}

// arrived notes a line from a world, and says once that one the application
// never introduced is taken as it comes (SEAM-APP-34).
func (e *Engine) arrived(world string) {
	h := e.seams
	if h == nil || world == "" || h.open(world) >= 0 {
		return
	}
	key := strings.ToLower(world)
	if h.strangers[key] {
		return
	}
	if h.strangers == nil {
		h.strangers = map[string]bool{}
	}
	h.strangers[key] = true
	if !h.HasWorld(world) {
		h.out("", Output{Kind: Error, Text: "% A line arrived for the unknown world " + world + "."})
	}
}

// prompted gives Display a prompt no hook took.
func (e *Engine) prompted(world, text string, handled bool) {
	if h := e.seams; h != nil && !handled {
		h.lines = true
		h.s.Display.Output(Output{Context: e.context(world), Kind: Prompt, Text: text})
	}
}

// SeamStatus is the state of one seam.
type SeamStatus struct {
	Name     string
	Required bool
	State    string // "connected", "default" or "absent"
	Affects  string // the commands and functions that use it
	Note     string // something observed: a call never made
}

// Wiring lists every seam in the order an application would hook them up.
type Wiring []SeamStatus

func (w Wiring) String() string {
	var b strings.Builder
	for i, s := range w {
		need := "optional"
		if s.Required {
			need = "required"
		}
		fmt.Fprintf(&b, "%2d %-12s %-8s %-9s %s", i+1, s.Name, need, s.State, s.Affects)
		if s.Note != "" {
			b.WriteString("  [" + s.Note + "]")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Wiring says what is wired and what has not been called. It is empty for an
// engine made with New.
func (e *Engine) Wiring() Wiring {
	h := e.seams
	if h == nil {
		return nil
	}
	var w Wiring
	add := func(name string, on bool, fallback, affects string, note ...string) {
		state := fallback
		if on {
			state = "connected"
		}
		w = append(w, SeamStatus{Name: name, State: state, Affects: affects, Note: strings.Join(note, "; ")})
	}
	obligation := func(name string, made bool, affects string, missing ...string) {
		add(name, made, "absent", affects, missing...)
		w[len(w)-1].Required = true
	}
	when := func(ok bool, text string) []string {
		if ok {
			return nil
		}
		return []string{text}
	}
	add("display", true, "", "all output")
	add("network", true, "", "send, /send, bare lines")
	w[0].Required, w[1].Required = true, true
	input := when(h.typed || h.lines, "never called: TypeIn, ProcessLine")
	if len(h.strangers) > 0 {
		var names []string
		for n := range h.strangers {
			if h.open(n) < 0 {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		if len(names) > 0 {
			input = append(input, "lines from worlds with no Connected call: "+strings.Join(names, ", "))
		}
	}
	if n := e.Reading(); n > 0 {
		input = append(input, fmt.Sprintf("%d scripts wait for a typed line", n))
	}
	obligation("input", h.typed || h.lines, "triggers, typed commands, tfread()", input...)
	var front []string
	front = append(front, when(h.fronted, "never called: SetFront")...)
	front = append(front, when(h.connected, "never called: Connected")...)
	obligation("front", h.fronted && h.connected, "fg_world(), CONNECT hooks", front...)
	var late []string
	if at, ok := e.in.NextDue(); ok && e.in.Now().Sub(at) > 2*time.Second {
		n := e.in.Overdue(2 * time.Second)
		late = []string{fmt.Sprintf("%d timers overdue: call RunDue", max(n, 1))}
	}
	obligation("timers", late == nil, "/repeat, /quote", late...)
	s := h.s
	add("views", s.Views != nil, "default", "/fg moves the screen")
	add("worlds", s.Worlds != nil, "default", "/addworld, /unworld, world_info()")
	add("connections", s.Connections != nil, "absent", "/connect, /dc")
	if c := s.Connections; c != nil {
		add("connections.sockets", is[SocketHost](c), "default", "/listsockets, is_connected()")
		add("connections.raw", is[RawSender](c), "absent", "/send -n")
		add("connections.control", is[ControlHost](c), "default", "control()")
	}
	add("files", s.Files != nil, "default", "/load, tfopen(), /log targets")
	add("locations", s.Locations != nil, "default", "library search, %TFLIBDIR, start files, ~")
	add("permissions", s.Permissions != nil, "default", "lanes, jails, /restrict")
	add("shell", s.Shell != nil, "absent", "/sh, /quote !")
	var unended []string
	if n := h.unended; n > 0 {
		unended = []string{fmt.Sprintf("%d operations never completed", n)}
	}
	add("operations", s.Operations != nil, "absent", "op_http(), capture()", unended...)
	add("translator", s.Translator != nil, "absent", "op_translate()")
	for _, t := range []struct {
		name, affects string
		on            bool
	}{
		{"screen", "columns(), lines(), isatty()", is[Screen](s.Terminal)},
		{"pager", "morepaused(), moresize()", is[Pager](s.Terminal)},
		{"input-line", "kbhead(), kbtail(), input()", is[InputHost](s.Terminal)},
		{"dokey", "/dokey", is[DokeyHost](s.Terminal)},
		{"keycode", "keycode()", is[Keyboard](s.Terminal)},
		{"idle", "idle()", is[KeyIdler](s.Terminal)},
		{"bell", "/beep", is[Beller](s.Terminal)},
		{"limit", "/limit", is[LimitHost](s.Terminal)},
		{"status", "status line redraw", is[StatusDrawer](s.Terminal)},
	} {
		add("terminal."+t.name, t.on, "absent", t.affects)
	}
	add("history", is[HistorySupplier](s.History) || is[HistoryReceiver](s.History), "default", "/recall")
	add("logs", s.Logs != nil, "default", "/log; without it lines are written through files")
	add("client", s.Client != nil, "absent", "/quit, /suspend, /help")
	// SetPlatform may have been called since Open without the seam.
	kind, _ := e.in.Var("gtf_platform")
	name, _ := e.in.Var("app_name")
	add("identity", s.Identity != nil || name.String() != "", "absent", "/version, /ver, %version")
	add("platform", s.Platform != nil || kind.String() != "", "absent", "%gtf_platform, %gtf_os")
	add("storage", s.Storage != nil, "default", "store_get(), store_set(); without it lost on exit")
	add("mail", s.Mail != nil, "absent", "/set MAIL, %maildelay, nmail()")
	add("debugger", e.dbg != nil, "absent", "breakpoints, stepping, traces (not reachable from script)")
	var mounted []string
	for _, b := range e.Bundles() {
		mounted = append(mounted, b.Name)
	}
	var names []string
	if mounted != nil {
		names = []string{"mounted: " + strings.Join(mounted, ", ")}
	}
	add("bundles", mounted != nil, "default", "/load name:path (MountBundle)", names...)
	return w
}

func is[T any](x any) bool {
	_, ok := x.(T)
	return ok
}

// system runs fn for no world: with Seams, script the application runs and
// does not type has no world unless the call names one.
func (e *Engine) system(fn func()) {
	if e.seams == nil {
		fn()
		return
	}
	e.in.In("", fn)
}

// seamHost is the Host that Seams makes.
type seamHost struct {
	e     *Engine
	s     Seams
	defs  []WorldDef // the built-in world table
	conns []string   // connected, by Connected

	typed, lines, fronted, connected bool // calls seen, for Wiring

	strangers map[string]bool         // lines from worlds with no Connected
	status    map[string]socketStatus // by SetSocket, lower-case world
	ops       map[int]time.Time       // operations asked for, and when each is due
	unended   int                     // operations the application never completed
}

func (h *seamHost) out(world string, o Output) {
	o.Context = h.e.context(world)
	h.s.Display.Output(o)
}

// unsupported reports an action whose seam is absent.
func (h *seamHost) unsupported(what string) {
	h.out(h.e.in.Here(), Output{Kind: Error, Text: "% " + what + ": " + ErrUnsupported.Error()})
}

func (h *seamHost) Echo(line string) { h.out(h.e.in.Here(), Output{Kind: Out, Text: line}) }
func (h *seamHost) Warn(line string) { h.diagnostic(line, "") }

func (h *seamHost) diagnostic(line, attrs string) {
	o := Output{Kind: Error, Text: line, Attrs: attrs}
	if h.e.in.Alerting() {
		o.Kind = Alert
	}
	if at, ok := h.e.in.Running(); ok {
		o.File, o.Line = at.File, at.Line
	}
	h.out(h.e.in.Here(), o)
}

func (h *seamHost) EchoTrace(line, attrs string) {
	h.out(h.e.in.Here(), Output{Kind: Debug, Text: line, Attrs: attrs})
}

func (h *seamHost) WarnAttr(line, attrs string) {
	h.diagnostic(line, attrs)
}

func (h *seamHost) HookMessage(m HookMessage) {
	world := m.World
	if world == "" {
		world = h.e.in.Here()
	}
	h.out(world, Output{Kind: Notice, Text: m.Text, Attrs: m.Attrs, Event: m.Event, Gag: m.Gag})
}

func (h *seamHost) EchoAttr(line, attrs string, spans []HistorySpan, world string) {
	if world == "" {
		world = h.e.in.Here()
	}
	h.out(world, Output{Kind: Out, Text: line, Attrs: attrs, Spans: spans})
}

func (h *seamHost) Received(world string, r LineResult) {
	h.out(world, Output{Kind: WorldLine, Text: r.Text, Attrs: r.Attrs, Spans: r.Spans, Gag: r.Gag, Ref: r.Ref,
		NoLog: r.NoLog, NoHistory: r.NoHistory, NoActivity: r.NoActivity, Bell: r.Bell})
	h.added(world, &r)
}

func (h *seamHost) EchoRecalled(prefix string, l HistoryLine) {
	spans := slices.Clone(l.Spans)
	for i := range spans {
		spans[i].Start += len(prefix)
		spans[i].End += len(prefix)
	}
	h.out(h.e.in.Here(), Output{Kind: Out, Text: prefix + l.Text, Attrs: l.Attrs, Spans: spans, Styled: l.Styled, Recalled: true})
}

func (h *seamHost) SetPrompt(world, text string) bool {
	h.out(world, Output{Kind: Prompt, Text: text})
	return true
}

func (h *seamHost) Send(world, line string) bool {
	if world == "" {
		return false
	}
	err := h.s.Network.Send(h.e.context(world), line)
	if err != nil && !errors.Is(err, ErrNotConnected) {
		h.out(world, Output{Kind: Error, Text: "% send: " + err.Error()})
	}
	return err == nil
}

func (h *seamHost) SendRaw(world, text string) bool {
	r, ok := h.s.Connections.(RawSender)
	return ok && r.SendRaw(world, text)
}

func (h *seamHost) CanSendRaw() bool { return is[RawSender](h.s.Connections) }

func (h *seamHost) Strict() bool { return true }

func (h *seamHost) SeamStates() []SeamState {
	var out []SeamState
	for _, s := range h.e.Wiring() {
		out = append(out, SeamState{Name: s.Name, Required: s.Required, State: s.State, Affects: s.Affects, Note: s.Note})
	}
	return out
}

func (h *seamHost) LogScript(line string) { h.out(h.e.in.Here(), Output{Kind: Trace, Text: line}) }

func (h *seamHost) def(name string) int {
	return slices.IndexFunc(h.defs, func(w WorldDef) bool { return strings.EqualFold(w.Name, name) })
}

func (h *seamHost) open(name string) int {
	return slices.IndexFunc(h.conns, func(w string) bool { return strings.EqualFold(w, name) })
}

func (h *seamHost) HasWorld(name string) bool {
	if s := h.s.Worlds; s != nil {
		return s.HasWorld(name)
	}
	return h.def(name) >= 0
}

func (h *seamHost) WorldType(name string) string {
	if s := h.s.Worlds; s != nil {
		return s.WorldType(name)
	}
	if i := h.def(name); i >= 0 {
		return h.defs[i].Type
	}
	return ""
}

func (h *seamHost) WorldList() []WorldDef {
	if s := h.s.Worlds; s != nil {
		return s.WorldList()
	}
	return slices.Clone(h.defs)
}

func (h *seamHost) AddWorld(w WorldDef) (bool, error) {
	if s := h.s.Worlds; s != nil {
		return s.AddWorld(w)
	}
	if i := h.def(w.Name); i >= 0 {
		h.defs[i] = merge(h.defs[i], w)
		return true, nil
	}
	h.defs = append(h.defs, w)
	return false, nil
}

func (h *seamHost) RemoveWorld(name string) error {
	if s := h.s.Worlds; s != nil {
		return s.RemoveWorld(name)
	}
	if len(h.socketsOf(name)) > 0 {
		return ErrWorldInUse
	}
	h.removed(name)
	return nil
}

func (h *seamHost) RenameWorld(old, name string) error {
	if s := h.s.Worlds; s != nil {
		if err := s.RenameWorld(old, name); err != nil {
			return err
		}
	}
	h.renamed(old, name)
	return nil
}

func (h *seamHost) renamed(old, name string) {
	if i := h.def(old); i >= 0 {
		h.defs[i].Name = name
	}
	for i, k := range h.conns {
		if base, n := SplitSession(k); strings.EqualFold(base, old) {
			h.conns[i] = SessionKey(name, n)
		}
	}
	if s, ok := h.status[strings.ToLower(old)]; ok {
		delete(h.status, strings.ToLower(old))
		s.world = name
		h.status[strings.ToLower(name)] = s
	}
}

func (h *seamHost) removed(name string) {
	if i := h.def(name); i >= 0 {
		h.defs = slices.Delete(h.defs, i, i+1)
	}
	h.conns = slices.DeleteFunc(h.conns, func(k string) bool {
		base, _ := SplitSession(k)
		return strings.EqualFold(base, name) || strings.EqualFold(k, name)
	})
	delete(h.status, strings.ToLower(name))
}

// The states of a Socket.
const (
	SocketResolving  = lang.SocketResolving
	SocketConnecting = lang.SocketConnecting
	SocketConnected  = lang.SocketConnected
)

// The ways DefineWorld refuses a world.
var (
	ErrWorldName    = lang.ErrWorldName
	ErrWorldAddress = lang.ErrWorldAddress
)

// SocketStatus is what an application without a SocketHost says of a
// connection beyond that it is up.
type SocketStatus struct {
	State    SocketState // Resolving or Connecting before Connected is called
	Address  string
	LoggedIn bool
	Cipher   string // of a TLS connection, given before Connected
	Label    string // what /listsockets shows as the name; "" is the world's
}

// SetSocket records the state of a world's connection for Sockets. It does
// nothing for an application that lists its own (SocketHost).
func (e *Engine) SetSocket(world string, s SocketStatus) {
	if h := e.seams; h != nil {
		if h.status == nil {
			h.status = map[string]socketStatus{}
		}
		h.status[strings.ToLower(world)] = socketStatus{world, s}
	}
}

type socketStatus struct {
	world string
	SocketStatus
}

// Sockets is the connections open or being opened.
func (e *Engine) Sockets() []Socket { return e.in.Sockets() }

func (h *seamHost) Sockets() ([]Socket, bool) {
	if s, ok := h.s.Connections.(SocketHost); ok {
		return s.Sockets()
	}
	front := h.e.in.StoredFront()
	list := make([]Socket, len(h.conns))
	for i, w := range h.conns {
		s := h.status[strings.ToLower(w)]
		list[i] = Socket{World: w, Connected: true, Current: strings.EqualFold(w, front),
			Address: s.Address, LoggedIn: s.LoggedIn, Label: s.Label}
	}
	for _, k := range slices.Sorted(maps.Keys(h.status)) {
		s := h.status[k]
		if h.open(s.world) < 0 && (s.State == SocketResolving || s.State == SocketConnecting) {
			list = append(list, Socket{World: s.world, Label: s.Label, State: s.State, Address: s.Address,
				Current: strings.EqualFold(s.world, front)})
		}
	}
	return list, true
}

// QuietViews is Views that is told of /fg -q.
type QuietViews interface{ FocusQuiet(Context) error }

func (h *seamHost) Foreground(world string) error {
	if h.s.Views != nil {
		return h.s.Views.Focus(World(world))
	}
	return nil // the engine records the front itself
}

func (h *seamHost) Connect(r ConnectRequest) error {
	if h.s.Connections == nil {
		return ErrUnsupported
	}
	return h.connect(r, h.s.Connections.Connect)
}

// ConnectRelay is for a Connections that is a RelayConnector too.
func (h *seamHost) ConnectRelay(relay string, r ConnectRequest) error {
	rc, ok := h.s.Connections.(RelayConnector)
	if !ok {
		return ErrNoRelay
	}
	return h.connect(r, func(r ConnectRequest) error { return rc.ConnectRelay(relay, r) })
}

func (h *seamHost) connect(r ConnectRequest, dial func(ConnectRequest) error) error {
	// An address with no definition gets a temporary world, when the worlds
	// are the engine's to make.
	made := ""
	if h.s.Worlds == nil && r.World.Name == "" {
		w, err := h.e.TempWorld(r.World.Host, r.World.Port, r.World.TLS)
		if err != nil {
			return err
		}
		r.World, r.Session, made = w, w.Name, w.Name
	}
	err := dial(r)
	if err != nil && made != "" {
		h.e.dropTemp(made)
	}
	return err
}

func (h *seamHost) Disconnect(world string) (bool, error) {
	if h.s.Connections == nil {
		return false, ErrUnsupported
	}
	return h.s.Connections.Disconnect(world)
}

func (h *seamHost) Control(world string) (string, bool) {
	if c, ok := h.s.Connections.(ControlHost); ok {
		return c.Control(world)
	}
	return "", true
}

func (h *seamHost) Shell(command string) ([]string, int, error) { return h.ShellIn(command, "", nil) }

func (h *seamHost) ShellIn(command, dir string, env []string) ([]string, int, error) {
	if h.s.Shell == nil {
		return nil, 0, ErrUnsupported
	}
	return h.s.Shell.Shell(h.e.Context(), command, dir, env)
}

func (h *seamHost) Feature(name string) (on, known bool) {
	if name == "process" {
		return h.s.Shell != nil, true
	}
	return false, false
}

func (h *seamHost) StartOp(r lang.OpRequest) error {
	if h.s.Operations == nil {
		return errNoOperations
	}
	err := h.s.Operations.StartOp(r)
	if err == nil && r.Timeout > 0 {
		if h.ops == nil {
			h.ops = map[int]time.Time{}
		}
		h.ops[r.ID] = h.e.in.Now().Add(r.Timeout)
	}
	return err
}

func (h *seamHost) CancelOp(id int) {
	if due, ok := h.ops[id]; ok && !h.e.in.Now().Before(due) {
		h.unended++
	}
	delete(h.ops, id)
	if h.s.Operations != nil {
		h.s.Operations.CancelOp(id)
	}
}

func (h *seamHost) ScreenSize() (int, int, int) {
	if t, ok := h.s.Terminal.(Screen); ok {
		return t.ScreenSize()
	}
	return 0, 0, 0
}

func (h *seamHost) IsTerminal() bool {
	t, ok := h.s.Terminal.(Screen)
	return ok && t.IsTerminal()
}

func (h *seamHost) MorePaused(world string) bool {
	t, ok := h.s.Terminal.(Pager)
	return ok && t.MorePaused(world)
}

func (h *seamHost) MoreScroll(n int) int {
	if t, ok := h.s.Terminal.(Pager); ok {
		return t.MoreScroll(n)
	}
	h.unsupported("moresize")
	return 0
}

// EchoOf gives Display an echo with the kind that tells it from output.
func (h *seamHost) EchoOf(kind lang.EchoKind, world, line, attrs string) {
	o := Output{Kind: Out, Text: line, Attrs: attrs}
	switch kind {
	case lang.EchoTyped:
		o.Kind = TypedLine
	case lang.EchoSent:
		o.Kind = Sent
	}
	h.out(world, o)
}

func (h *seamHost) InputLine() (string, int) {
	if t, ok := h.s.Terminal.(InputHost); ok {
		return t.InputLine()
	}
	return "", 0
}

func (h *seamHost) SetInputLine(text string, point int) {
	if t, ok := h.s.Terminal.(InputHost); ok {
		t.SetInputLine(text, point)
		return
	}
	h.unsupported("input line")
}

func (h *seamHost) Dokey(name string, n int) (int, bool) {
	if t, ok := h.s.Terminal.(DokeyHost); ok {
		return t.Dokey(name, n)
	}
	// With an input line the engine submits it itself.
	if name == "NEWLINE" && is[InputHost](h.s.Terminal) {
		return 0, false
	}
	h.unsupported("dokey")
	return 0, true
}

func (h *seamHost) Keycode(name string) string {
	if t, ok := h.s.Terminal.(Keyboard); ok {
		return t.Keycode(name)
	}
	h.unsupported("keycode")
	return ""
}

func (h *seamHost) KeyIdle() time.Duration {
	if t, ok := h.s.Terminal.(KeyIdler); ok {
		return t.KeyIdle()
	}
	return 0
}

func (h *seamHost) Bell() bool {
	t, ok := h.s.Terminal.(Beller)
	return ok && t.Bell()
}

func (h *seamHost) Limit(op, args string) (bool, error) {
	if t, ok := h.s.Terminal.(LimitHost); ok {
		return t.Limit(op, args)
	}
	if op == "active" {
		return false, nil
	}
	return false, ErrUnsupported
}

func (h *seamHost) StatusChanged(row int) {
	if t, ok := h.s.Terminal.(StatusDrawer); ok {
		t.StatusChanged(row)
	}
}

func (h *seamHost) History(id HistoryID) ([]HistoryLine, bool) {
	if s, ok := h.s.History.(HistorySupplier); ok {
		return s.History(id)
	}
	return nil, false
}

func (h *seamHost) Recorded(r HistoryRecord) {
	if s, ok := h.s.History.(HistoryReceiver); ok {
		s.Recorded(r)
	}
}

func (h *seamHost) Logs() []string {
	if h.s.Logs != nil {
		return h.s.Logs.Logs()
	}
	return nil
}

func (h *seamHost) Log(selector, target string) error {
	if h.s.Logs == nil {
		return ErrUnsupported
	}
	return h.s.Logs.Log(selector, target)
}

func (h *seamHost) Client(action, arg string) error {
	if h.s.Client == nil {
		return ErrUnsupported
	}
	return h.s.Client.Client(action, arg)
}

// added shows the lines echo_under() put under a received one.
func (h *seamHost) added(world string, r *LineResult) {
	for _, a := range r.Added {
		h.out(world, Output{Kind: Out, Text: a.Text, Attrs: a.Attrs, Spans: a.Spans, Under: r.Ref})
	}
}

// EchoUnder is echo_under() for a line shown earlier.
func (h *seamHost) EchoUnder(ref uint64, line, attrs string, spans []HistorySpan, world string) {
	h.out(world, Output{Kind: Out, Text: line, Attrs: attrs, Spans: spans, Under: ref})
}

func (h *seamHost) CanTranslate() bool { return h.s.Translator != nil }

func (h *seamHost) StartTranslation(r lang.TranslateRequest) error {
	return h.s.Translator.Translate(r)
}

func (h *seamHost) CancelTranslation(id int) { h.s.Translator.CancelTranslation(id) }
