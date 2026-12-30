package lang

import "errors"

// Optional host interfaces of the built-ins that act on the screen, the input
// line, worlds and the client. Without one, the built-in gives the fallback of
// its spec.

import "time"

// ErrUnsupported is a host's answer for what it does not do.
var ErrUnsupported = errUnsupported

// ScreenHost has a screen. A size of 0 takes the default (80, 24, lines-1).
type ScreenHost interface {
	ScreenSize() (columns, lines, winlines int)
	IsTerminal() bool
}

// PagerHost pauses output at "more".
type PagerHost interface {
	MorePaused(world string) bool
	MoreScroll(lines int) int // lines moved
}

// AttrEchoer shows a line with attributes (as /def -a writes them), on a
// world's screen if world is set.
type AttrEchoer interface {
	EchoAttr(line, attrs string, spans []HistorySpan, world string)
}

// ReceivedHost shows a line that fake_recv() ran through the triggers. Without
// it the line is echoed unless gagged.
type ReceivedHost interface {
	Received(world string, r LineResult)
}

// RawSender sends text with no end of line (/send -n).
type RawSender interface{ SendRaw(world, text string) bool }

// PromptHost sets a world's prompt.
type PromptHost interface{ SetPrompt(world, text string) bool }

// Beller rings the bell; false if it has none.
type Beller interface{ Bell() bool }

// InputHost has an input line. The cursor is a byte offset.
type InputHost interface {
	InputLine() (text string, point int)
	SetInputLine(text string, point int)
}

// DokeyHost does the /dokey functions that are not plain editing (REDRAW,
// PAGE, RECALLB ...). handled is false for one it does not have.
type DokeyHost interface {
	Dokey(name string, n int) (result int, handled bool)
}

// KeyIdler knows when a key was last pressed, for idle().
type KeyIdler interface{ KeyIdle() time.Duration }

// LimitHost filters the screen (/limit). op is "limit", "relimit", "unlimit"
// or "active".
type LimitHost interface {
	Limit(op, args string) (bool, error)
}

// LogHost writes logs. selector is "-l", "-i", "-g", "-w<world>" or "";
// target is "" to stop logging.
type LogHost interface {
	Logs() []string // one description per open log, "output to FILE"
	Log(selector, target string) error
}

// ClientHost does what only the application can: action is "quit", "suspend",
// "reboot", "core", "help" or "localecho".
type ClientHost interface {
	Client(action, arg string) error
}

// ControlHost knows who controls a world.
type ControlHost interface {
	Control(world string) (label string, mine bool)
}

// ShellContextHost runs shell commands in the engine's /lcd directory ("" if
// none) with the exported variables, "NAME=value". ShellHost is used
// otherwise.
type ShellContextHost interface {
	ShellIn(command, dir string, env []string) (lines []string, status int, err error)
}

// DirFS is an FS that can say whether a directory exists, for /lcd.
type DirFS interface{ CheckDir(path string) error }

// WorldLister is a Host that knows its world definitions, in the order they
// were made.
type WorldLister interface{ WorldList() []WorldDef }

// WorldRemover removes a world (/unworld). ErrWorldInUse refuses it.
type WorldRemover interface{ RemoveWorld(name string) error }

// WorldRenamer renames a world, keeping its connection (/renameworld).
type WorldRenamer interface{ RenameWorld(old, name string) error }

// Socket is one connection.
type Socket struct {
	World     string
	Label     string // what /listsockets shows as the name; "" is World
	Connected bool   // fully
	TLS       bool
	Current   bool // the foreground one
	Unseen    int
	Idle      time.Duration // since the last receive
	SendIdle  time.Duration // since the last send; 0 if never
	Sent      bool

	// What an application's own list shows. A SocketHost fills what it knows;
	// Engine.Sockets completes State, Host and Port.
	State      SocketState
	Host, Port string
	Address    string // what the name resolved to
	LoggedIn   bool   // the login was sent
}

// SocketState is how far a connection has got.
type SocketState uint8

// The states of a socket; SocketUnknown leaves it to Connected.
const (
	SocketUnknown SocketState = iota
	SocketResolving
	SocketConnecting
	SocketConnected
)

// SocketHost lists the open connections. known is false if it cannot, and the
// engine then has only its current world.
type SocketHost interface {
	Sockets() (list []Socket, known bool)
}

// Foregrounder brings a connection to the front; "" is none.
type Foregrounder interface{ Foreground(world string) error }

// QuietForegrounder is a Host told when the move is /fg -q: no announcement of
// the world shown is wanted.
type QuietForegrounder interface{ ForegroundQuiet(world string) error }

// ConnectRequest is one /connect.
type ConnectRequest struct {
	World      WorldDef // Name "" is a temporary world for Host and Port
	NoLogin    bool
	Quiet      bool
	TLS        bool
	Background bool
	Additional bool // another socket for a world already open
	// Session is the key the connection is to be known by: the world's name,
	// or "name#2" and up for another socket. "" if the world has no name yet.
	Session string
}

// Connector starts connections.
type Connector interface{ Connect(ConnectRequest) error }

// RelayConnector is a Connector that can also open a connection through a
// relay, for /connect -r. relay is the name given, "" for the usual one.
type RelayConnector interface {
	ConnectRelay(relay string, r ConnectRequest) error
}

// ErrNoRelay is what ConnectRelay returns where there is no relay.
var ErrNoRelay = errors.New("relay connections are not supported")
