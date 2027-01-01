package lang

// Output, attributes, screen, sending and the stubs
// (core/18-functions-world-screen.md). Attributes carried by values are in
// styled.go.

import (
	"strings"

	"github.com/waypointmu/gtfparser2/v2/attr"
)

// decodeAttr takes the @{...} codes out of s; "@@" is "@". The result has no
// attributes: it is for a prompt's text.
func decodeAttr(s string) (string, bool) {
	text, _, err := markup(s)
	return text, err == nil
}

// hasWorld: without a way to ask, only the current world is known.
func (in *Interp) hasWorld(name string) bool {
	if name == "" {
		return false
	}
	if h, ok := in.Host.(WorldHost); ok {
		return h.HasWorld(name)
	}
	return strings.EqualFold(name, in.Here()) || strings.EqualFold(name, in.foreground())
}

// say is one line of echo() and /echo. dest is "o", "e", "a", "r" or
// "w<world>".
func (in *Interp) say(c *Call, text, attrs, dest string, spans []HistorySpan) bool {
	world := ""
	switch {
	case dest == "" || dest == "o" || dest == "r" || dest == "a":
	case dest == "e":
		in.warn(text)
		return true
	case dest[0] == 'w':
		if world = dest[1:]; world == "" {
			world = in.Here()
		}
		if !in.hasWorld(world) {
			in.reportIn("echo", "No world %s", dest[1:])
			return false
		}
		if err := in.Policy.CheckWorld(c.f.who, world); err != nil {
			c.err("%s", err)
			return false
		}
	default:
		c.err("invalid destination")
		return false
	}
	_, screen := c.f.out.(screenSink)
	if !screen && world == "" && attrs != "" {
		// Kept in the capture or pipe, the line's attributes go with its text.
		spans = overLine(text, attr.Merge(attrs, ""), spans)
	}
	if h, ok := in.Host.(AttrEchoer); ok && (world != "" || (attrs != "" || len(spans) > 0) && screen) {
		var a lineAttrs
		if attrs != "" {
			a, _ = parseAttrs(attrs, in.text("hiliteattr"))
		}
		in.recordMessage(text, world, a, spans)
		h.EchoAttr(text, attrs, spans, world)
	} else if world == "" || strings.EqualFold(world, in.foreground()) {
		c.OutStyled(text, spans)
	}
	return true
}

// echoCommand is /echo [-a<attr>] [-p] [-o|-e|-A|-r] [-w[<world>]] text.
func (in *Interp) echoCommand(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	attrs, dest, decode := "", "", false
	rank := 0
	setDest := func(d string, r int) {
		if r >= rank {
			dest, rank = d, r
		}
	}
	for strings.HasPrefix(args, "-") {
		word, rest, err := cutOption(args, "aw")
		if err != nil {
			return in.reportOption("ECHO", err)
		}
		if word == "-" || word == "--" {
			args = rest
			break
		}
		switch word[1] {
		case 'a':
			if _, ok := parseAttrs(word[2:], in.text("hiliteattr")); !ok {
				c.err("invalid display attribute '%s'", word[2:])
				return Int(0)
			}
			attrs = word[2:]
		case 'p':
			decode = true
		case 'o':
			setDest("o", 1)
		case 'r':
			setDest("r", 1)
		case 'A':
			setDest("a", 2)
		case 'e':
			setDest("e", 3)
		case 'w':
			setDest("w"+word[2:], 4)
		default:
			c.err("invalid option")
			return Int(0)
		}
		args = rest
	}
	var spans []HistorySpan
	if c.spans != nil {
		spans = cutSpans(c.spans, len(c.Args)-len(args), len(c.Args)-len(args)+len(strings.TrimRight(args, " \t")))
	}
	args = strings.TrimRight(args, " \t")
	if decode {
		var err error
		if args, spans, err = markupStyled(args, spans); err != nil {
			c.err("invalid display attribute")
			return Int(0)
		}
	}
	return Bool(in.say(c, args, attrs, dest, spans))
}

// sendTo sends one line to world, "" for the run context's.
func (in *Interp) sendTo(c *Call, world, text string, raw, hooks bool) bool {
	if err := in.Policy.Check(c.f.who, "send"); err != nil {
		in.report("", "%s", err)
		return false
	}
	if world == "" {
		world = in.Here()
	}
	if err := in.Policy.CheckWorld(c.f.who, world); err != nil {
		in.report("", "%s", err)
		return false
	}
	if hooks && (len(in.hooks[evSEND]) > 0 || in.dbg != nil) && in.raise(evSEND, text, nil) > 0 {
		return true
	}
	if !in.jailSend(c.f.who) {
		return false
	}
	// The context of a world that is gone sends nowhere (CTX-05).
	if in.heldSend(world) {
		return true
	}
	if world == "" && in.ctx != nil && in.ctx.gone {
		in.reportIn("send", "%s", in.notConnected(world, text))
		return false
	}
	if raw {
		if h, ok := in.Host.(RawSender); ok && h.SendRaw(world, text) {
			return true
		}
		if in.strict() && !in.canSendRaw() {
			in.reportIn("send -n", "%s", errUnsupported)
			return false
		}
	}
	if in.Host.Send(world, text) {
		in.echoIf(EchoSent, text)
		return true
	}
	in.reportIn("send", "%s", in.notConnected(world, text))
	return false
}

// sendCommand is /send [-n] [-h] [-W] [-T<type>] [-w<world>] text.
func (in *Interp) sendCommand(c *Call) Value {
	text := c.Args
	raw, hooks, all := false, false, false
	world, kind := "", ""
	for strings.HasPrefix(text, "-") {
		word, rest, err := cutOption(text, "wT")
		if err != nil {
			return c.In.reportOption("SEND", err)
		}
		text = rest
		if word == "-" || word == "--" {
			break
		}
		switch word[1] {
		case 'n':
			raw = true
		case 'h':
			hooks = true
		case 'W':
			all = true
		case 'T':
			kind = word[2:]
		case 'w':
			if world = word[2:]; world == "" {
				world = in.Here()
			}
		default:
			return c.err("invalid option")
		}
	}
	if !all && kind == "" {
		return Bool(in.sendTo(c, world, text, raw, hooks))
	}
	list, known := in.socketList()
	if !known {
		return c.err("%s", errUnsupported)
	}
	var match Matcher
	if !all {
		m, err := in.matcher(MatchGlob, kind)
		if err != nil {
			return c.err("%s", err)
		}
		match = m
	}
	sent := false
	for _, s := range list {
		if match != nil {
			if in.WorldType == nil {
				continue
			}
			if _, ok := match.Match(in.WorldType(s.World)); !ok {
				continue
			}
		}
		sent = in.sendTo(c, s.World, text, raw, hooks) || sent
	}
	return Bool(sent)
}

func (in *Interp) screenSize() (columns, lines, winlines int) {
	if h, ok := in.Host.(ScreenHost); ok {
		columns, lines, winlines = h.ScreenSize()
	}
	if columns <= 0 {
		columns = 80
	}
	if lines <= 0 {
		lines = 24
	}
	if winlines <= 0 {
		winlines = lines - 1
	}
	return
}

// stubs are what only some clients have (STUB-01). A host replaces them with
// RegisterCommand and RegisterFunction.
var (
	stubCommands = []string{"calllua", "loadlua", "purgelua", "python", "python_call", "python_kill", "python_load",
		"control", "squat"}
	stubFunctions = []struct{ name, capability string }{
		{"atcp", "send"}, {"calllua", "script.lua"}, {"gmcp", "send"}, {"msdp", "send"}, {"option102", "send"},
		{"python", "process"},
	}
)

func (in *Interp) registerOutput() {
	in.command0("echo", in.echoCommand)
	in.command0("send", in.sendCommand)
	in.def("echo", 1, 4, func(c *Call, a []Value) (Value, error) {
		text, attrs := a[0].String(), arg(a, 1)
		if attrs != "" {
			if _, ok := parseAttrs(attrs, in.text("hiliteattr")); !ok {
				in.reportIn("echo", "invalid display attribute '%s'", attrs)
				return Int(0), nil
			}
		}
		spans := a[0].spans()
		if len(a) > 2 && a[2].Bool() {
			var err error
			if text, spans, err = markupStyled(text, spans); err != nil {
				in.reportIn("echo", "invalid display attribute")
				return Int(0), nil
			}
		}
		c.Name = "echo"
		return Bool(in.say(c, text, attrs, arg(a, 3), spans)), nil
	})
	in.def("send", 1, 3, func(c *Call, a []Value) (Value, error) {
		return Bool(in.sendTo(c, arg(a, 1), a[0].String(), false, strings.Contains(arg(a, 2), "h"))), nil
	})

	in.def("decode_attr", 1, 3, func(_ *Call, a []Value) (Value, error) {
		text, spans := a[0].String(), a[0].spans()
		if len(a) < 3 || a[2].Bool() {
			var err error
			if text, spans, err = markupStyled(text, spans); err != nil {
				in.reportIn("decode_attr", "invalid display attribute")
				return Str(""), nil
			}
		}
		if len(a) > 1 && a[1].String() != "" {
			x, ok := parseAttrs(a[1].String(), in.text("hiliteattr"))
			if !ok {
				in.reportIn("decode_attr", "invalid display attribute")
				return Str(""), nil
			}
			spans = underline(text, x.style, mergeColours(x.style, spans))
		}
		return styled(text, spans), nil
	})
	in.def("encode_attr", 1, 1, func(_ *Call, a []Value) (Value, error) {
		s := a[0].String()
		if len(s)+strings.Count(s, "@") > maxString {
			return Value{}, errTooLong
		}
		return Str(encodeAttr(s, a[0].spans())), nil
	})
	in.def("decode_ansi", 1, 1, func(_ *Call, a []Value) (Value, error) {
		return styled(attr.FromANSI(a[0].String())), nil
	})
	in.def("encode_ansi", 1, 1, func(_ *Call, a []Value) (Value, error) {
		// The reset is written the short way, as tf does.
		return Str(strings.ReplaceAll(attr.ToANSI(a[0].String(), "", a[0].spans()), "\x1b[0m", "\x1b[m")), nil
	})
	in.def("strip_attr", 1, 1, func(_ *Call, a []Value) (Value, error) { return Str(a[0].String()), nil })
	in.def("strcmpattr", 2, 2, func(_ *Call, a []Value) (Value, error) {
		return Int(int64(attrDiff(a[0], a[1]))), nil
	})

	in.def("columns", 0, 0, func(*Call, []Value) (Value, error) {
		n, _, _ := in.screenSize()
		return Int(int64(n)), nil
	})
	in.def("lines", 0, 0, func(*Call, []Value) (Value, error) {
		_, n, _ := in.screenSize()
		return Int(int64(n)), nil
	})
	in.def("winlines", 0, 0, func(*Call, []Value) (Value, error) {
		_, _, n := in.screenSize()
		return Int(int64(n)), nil
	})
	in.def("isatty", 0, 0, func(*Call, []Value) (Value, error) {
		h, ok := in.Host.(ScreenHost)
		return Bool(ok && h.IsTerminal()), nil
	})
	in.def("morepaused", 0, 1, func(c *Call, a []Value) (Value, error) {
		if err := in.Policy.CheckWorld(c.f.who, arg(a, 0)); err != nil {
			return Int(0), nil
		}
		h, ok := in.Host.(PagerHost)
		return Bool(ok && h.MorePaused(arg(a, 0))), nil
	})
	in.gated("ui:world", Int(0), "morescroll", 1, 1, func(_ *Call, a []Value) (Value, error) {
		if h, ok := in.Host.(PagerHost); ok {
			return Int(int64(h.MoreScroll(int(a[0].Int())))), nil
		}
		return Int(0), nil
	})

	unsupported := func(name string) Value {
		in.reportIn(name, "%s", errUnsupported)
		return Int(0)
	}
	for _, name := range stubCommands {
		in.command0(name, func(*Call) Value { return unsupported(name) })
	}
	for _, s := range stubFunctions {
		in.gated(s.capability, Int(0), s.name, 1, -1, func(*Call, []Value) (Value, error) { return unsupported(s.name), nil })
	}
}
