package engine

// Optional host interfaces of the screen, input line, world and client
// built-ins, and their forwarding. A host implements the ones it has; the
// comments in package lang say what each is for.

import (
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/lang"
)

type (
	Screen       = lang.ScreenHost
	Pager        = lang.PagerHost
	AttrEchoer   = lang.AttrEchoer
	Receiver     = lang.ReceivedHost
	RawSender    = lang.RawSender
	PromptHost   = lang.PromptHost
	Beller       = lang.Beller
	InputHost    = lang.InputHost
	DokeyHost    = lang.DokeyHost
	KeyIdler     = lang.KeyIdler
	LimitHost    = lang.LimitHost
	LogHost      = lang.LogHost
	ClientHost   = lang.ClientHost
	ControlHost  = lang.ControlHost
	ShellContext = lang.ShellContextHost
	WorldLister  = lang.WorldLister
	WorldRemover = lang.WorldRemover
	WorldRenamer = lang.WorldRenamer
	SocketHost   = lang.SocketHost
	Foregrounder = lang.Foregrounder
	Connector    = lang.Connector
	// RelayConnector is a Connector for /connect -r.
	RelayConnector = lang.RelayConnector

	Socket         = lang.Socket
	WorldDef       = lang.WorldDef
	SocketState    = lang.SocketState
	ConnectRequest = lang.ConnectRequest
)

var (
	// ErrUnsupported is a host's answer for what it does not do.
	ErrUnsupported = lang.ErrUnsupported
	// ErrWorldInUse is a WorldRemover's refusal.
	ErrWorldInUse = lang.ErrWorldInUse
)

var (
	_ lang.ScreenHost       = bridge{}
	_ lang.PagerHost        = bridge{}
	_ lang.AttrEchoer       = bridge{}
	_ lang.ReceivedHost     = bridge{}
	_ lang.RawSender        = bridge{}
	_ lang.PromptHost       = bridge{}
	_ lang.Beller           = bridge{}
	_ lang.InputHost        = bridge{}
	_ lang.DokeyHost        = bridge{}
	_ lang.KeyIdler         = bridge{}
	_ lang.LimitHost        = bridge{}
	_ lang.LogHost          = bridge{}
	_ lang.ClientHost       = bridge{}
	_ lang.ControlHost      = bridge{}
	_ lang.ShellContextHost = bridge{}
	_ lang.WorldLister      = bridge{}
	_ lang.WorldRemover     = bridge{}
	_ lang.WorldRenamer     = bridge{}
	_ lang.SocketHost       = bridge{}
	_ lang.Foregrounder     = bridge{}
	_ lang.Connector        = bridge{}
	_ lang.RelayConnector   = bridge{}
)

// PressKey runs what /bind gave a key sequence, and reports whether there was
// anything.
func (e *Engine) PressKey(seq string) bool {
	defer e.direct(seq)()
	return e.in.RunBinding(seq)
}

// Exported is the exported variables as "NAME=value".
func (e *Engine) Exported() []string { return e.in.Exported() }

// hostAs is the host as T, or T's zero.
func hostAs[T any](b bridge) (T, bool) {
	h, ok := b.e.host.(T)
	return h, ok
}

func (b bridge) ScreenSize() (int, int, int) {
	if h, ok := hostAs[Screen](b); ok {
		return h.ScreenSize()
	}
	return 0, 0, 0
}

func (b bridge) IsTerminal() bool {
	h, ok := hostAs[Screen](b)
	return ok && h.IsTerminal()
}

func (b bridge) MorePaused(world string) bool {
	h, ok := hostAs[Pager](b)
	return ok && h.MorePaused(world)
}

func (b bridge) MoreScroll(n int) int {
	if h, ok := hostAs[Pager](b); ok {
		return h.MoreScroll(n)
	}
	return 0
}

// current says whether output for world belongs on the plain screen.
func (b bridge) current(world string) bool {
	return world == "" || strings.EqualFold(world, b.e.in.Front())
}

// WarnAttr styles a diagnostic where the host can, else it is a plain one.
func (b bridge) WarnAttr(line, attrs string) {
	if h, ok := hostAs[lang.AttrWarner](b); ok {
		h.WarnAttr(line, attrs)
	} else {
		b.Warn(line)
	}
}

func (b bridge) EchoAttr(line, attrs string, spans []HistorySpan, world string) {
	if h, ok := hostAs[AttrEchoer](b); ok {
		h.EchoAttr(line, attrs, spans, world)
	} else if b.current(world) {
		b.e.host.Echo(line)
	}
}

func (b bridge) Received(world string, r LineResult) {
	if h, ok := hostAs[Receiver](b); ok {
		h.Received(world, r)
	} else if !r.Gag && b.current(world) {
		b.e.host.Echo(r.Text)
	}
}

func (b bridge) SendRaw(world, text string) bool {
	if world == "" {
		world = b.e.in.Front()
	}
	h, ok := hostAs[RawSender](b)
	return ok && h.SendRaw(world, text)
}

func (b bridge) SetPrompt(world, text string) bool {
	h, ok := hostAs[PromptHost](b)
	return ok && h.SetPrompt(world, text)
}

func (b bridge) Bell() bool {
	h, ok := hostAs[Beller](b)
	return ok && h.Bell()
}

// EchoOf shows an echo the application's way, or as output.
func (b bridge) EchoOf(kind lang.EchoKind, world, line, attrs string) {
	if h, ok := hostAs[lang.EchoHost](b); ok {
		h.EchoOf(kind, world, line, attrs)
		return
	}
	if attrs != "" {
		b.EchoAttr(line, attrs, nil, "")
		return
	}
	b.Echo(line)
}

func (b bridge) HasInput() bool {
	if h := b.e.seams; h != nil {
		return is[InputHost](h.s.Terminal)
	}
	_, ok := hostAs[InputHost](b)
	return ok
}

func (b bridge) InputLine() (string, int) {
	if h, ok := hostAs[InputHost](b); ok {
		return h.InputLine()
	}
	return "", 0
}

func (b bridge) SetInputLine(text string, point int) {
	if h, ok := hostAs[InputHost](b); ok {
		h.SetInputLine(text, point)
	}
}

func (b bridge) Dokey(name string, n int) (int, bool) {
	if h, ok := hostAs[DokeyHost](b); ok {
		return h.Dokey(name, n)
	}
	return 0, false
}

func (b bridge) KeyIdle() time.Duration {
	if h, ok := hostAs[KeyIdler](b); ok {
		return h.KeyIdle()
	}
	return 0
}

func (b bridge) Limit(op, args string) (bool, error) {
	if h, ok := hostAs[LimitHost](b); ok {
		return h.Limit(op, args)
	}
	return false, nil
}

// NoLogs has the engine write the logs itself, through the file system.
func (b bridge) NoLogs() bool {
	if h := b.e.seams; h != nil {
		return h.s.Logs == nil
	}
	_, ok := hostAs[LogHost](b)
	return !ok
}

func (b bridge) Logs() []string {
	if h, ok := hostAs[LogHost](b); ok {
		return h.Logs()
	}
	return nil
}

func (b bridge) Log(selector, target string) error {
	if h, ok := hostAs[LogHost](b); ok {
		return h.Log(selector, target)
	}
	return errUnsupported
}

func (b bridge) Client(action, arg string) error {
	if h, ok := hostAs[ClientHost](b); ok {
		return h.Client(action, arg)
	}
	return errUnsupported
}

func (b bridge) Control(world string) (string, bool) {
	if h, ok := hostAs[ControlHost](b); ok {
		return h.Control(world)
	}
	return "", true
}

func (b bridge) ShellIn(command, dir string, env []string) ([]string, int, error) {
	if h, ok := hostAs[ShellContext](b); ok {
		return h.ShellIn(command, dir, env)
	}
	return b.Shell(command)
}

func (b bridge) WorldList() []WorldDef {
	if h, ok := hostAs[WorldLister](b); ok {
		return h.WorldList()
	}
	return nil
}

func (b bridge) RemoveWorld(name string) error {
	if h, ok := hostAs[WorldRemover](b); ok {
		return h.RemoveWorld(name)
	}
	return errUnsupported
}

func (b bridge) RenameWorld(old, name string) error {
	if h, ok := hostAs[WorldRenamer](b); ok {
		return h.RenameWorld(old, name)
	}
	return errUnsupported
}

func (b bridge) Sockets() ([]Socket, bool) {
	if h, ok := hostAs[SocketHost](b); ok {
		return h.Sockets()
	}
	return nil, false
}

func (b bridge) Foreground(world string) error {
	if h, ok := hostAs[Foregrounder](b); ok {
		return h.Foreground(world)
	}
	return errUnsupported
}

func (b bridge) ForegroundQuiet(world string) error {
	if h := b.e.seams; h != nil {
		if v, ok := h.s.Views.(QuietViews); ok {
			return v.FocusQuiet(World(world))
		}
		return h.Foreground(world)
	}
	if h, ok := hostAs[lang.QuietForegrounder](b); ok {
		return h.ForegroundQuiet(world)
	}
	return b.Foreground(world)
}

// ErrNoRelay is what ConnectRelay returns where there is no relay.
var ErrNoRelay = lang.ErrNoRelay

func (b bridge) ConnectRelay(relay string, r ConnectRequest) error {
	if h, ok := hostAs[RelayConnector](b); ok {
		return h.ConnectRelay(relay, r)
	}
	return ErrNoRelay
}

func (b bridge) Connect(r ConnectRequest) error {
	if h, ok := hostAs[Connector](b); ok {
		return h.Connect(r)
	}
	return errUnsupported
}

var (
	_ lang.SeamHost    = bridge{}
	_ lang.StrictHost  = bridge{}
	_ lang.RawPresence = bridge{}
)

func (b bridge) SeamStates() []lang.SeamState {
	if h, ok := hostAs[lang.SeamHost](b); ok {
		return h.SeamStates()
	}
	return nil
}

func (b bridge) Strict() bool {
	h, ok := hostAs[lang.StrictHost](b)
	return ok && h.Strict()
}

func (b bridge) CanSendRaw() bool {
	h, ok := hostAs[lang.RawPresence](b)
	return !ok || h.CanSendRaw()
}
