package lang

// The echoes of what goes in and out (VAR-kecho, -secho, -qecho): a line
// typed, a line sent, a line a /quote makes.

// EchoKind says which echo a line is.
type EchoKind uint8

// The kinds of echo.
const (
	EchoTyped  EchoKind = iota // %kecho
	EchoSent                   // %secho
	EchoQuoted                 // %qecho
)

// EchoHost is a Host that shows echoes itself, apart from script output.
type EchoHost interface {
	EchoOf(kind EchoKind, world, line, attrs string)
}

var echoNames = [...]struct{ on, prefix, attr string }{
	EchoTyped:  {"kecho", "kprefix", "kecho_attr"},
	EchoSent:   {"secho", "sprefix", "secho_attr"},
	EchoQuoted: {"qecho", "qprefix", "qecho_attr"},
}

// echoIf shows line with its prefix if the echo of its kind is on. A typed or
// sent line is not shown while the server has echo off (ENH-09).
func (in *Interp) echoIf(kind EchoKind, line string) {
	n := echoNames[kind]
	if c := in.vars[n.on]; c == nil || !in.enumOn(c) || kind != EchoQuoted && in.secretInput() {
		return
	}
	line = in.text(n.prefix) + line
	attrs := in.text(n.attr)
	switch h := in.Host.(type) {
	case EchoHost:
		h.EchoOf(kind, in.Here(), line, attrs)
	case AttrEchoer:
		if attrs != "" {
			h.EchoAttr(line, attrs, nil, "")
			return
		}
		in.Host.Echo(line)
	default:
		in.Host.Echo(line)
	}
}

// inputPresence is a Host that stands for another which may have no input line.
type inputPresence interface{ HasInput() bool }

func (in *Interp) hasInput() bool {
	if h, ok := in.Host.(inputPresence); ok {
		return h.HasInput()
	}
	_, ok := in.Host.(InputHost)
	return ok
}

// submit takes the input line as typed, for /dokey newline on a host that
// leaves it to the engine. It runs as part of the running script, so that it
// may wait (ASYNC).
func (in *Interp) submit(c *Call) Value {
	line, _ := in.inputLine()
	in.setInput("", 0)
	secret := in.secretInput()
	in.recordTyped(line)
	in.echoIf(EchoTyped, line)
	switch {
	case len(line) > 0 && line[0] == '/':
		if !in.pushText(fLine, line, in.typed(), !in.enumOn(in.vSub), c.ret, true) {
			return Int(0)
		}
		in.ex.top().negate = c.negate
		c.deferred = true
		return Value{}
	case secret:
		return Bool(in.send(line))
	}
	return Bool(in.sendText(line))
}
