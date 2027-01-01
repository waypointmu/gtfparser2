package lang

// The input line, keys, histories, the screen limit and logs
// (core/12-keys-input-history-log.md). Offsets are bytes.

import (
	"fmt"
	"github.com/waypointmu/gtfparser2/v2/width"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// inputLine is the host's input line, the cursor kept inside it.
func (in *Interp) inputLine() (string, int) {
	h, ok := in.Host.(InputHost)
	if !ok {
		return "", 0
	}
	s, p := h.InputLine()
	return s, min(max(p, 0), len(s))
}

func (in *Interp) setInput(s string, p int) {
	if h, ok := in.Host.(InputHost); ok {
		h.SetInputLine(s, p)
	}
}

func (in *Interp) bell() {
	if h, ok := in.Host.(Beller); ok && in.enumOn(in.varCell("beep")) && !h.Bell() && in.strict() {
		in.reportIn("bell", "%s", errUnsupported)
	}
}

// moveTo moves the cursor; no move rings.
func (in *Interp) moveTo(p int) int {
	s, old := in.inputLine()
	p = min(max(p, 0), len(s))
	if p == old {
		in.bell()
		return p
	}
	in.setInput(s, p)
	return p
}

// deleteTo removes what is between the cursor and p.
func (in *Interp) deleteTo(p int) int {
	s, cur := in.inputLine()
	p = min(max(p, 0), len(s))
	a, b := min(p, cur), max(p, cur)
	if a == b {
		in.bell()
		return cur
	}
	in.setInput(s[:a]+s[b:], a)
	return a
}

// clusterOffset is the offset n characters from p as a reader counts them: a
// letter with its marks, or an emoji of several, is one.
func clusterOffset(s string, p int, n int64) int {
	for ; n > 0 && p < len(s); n-- {
		k, _ := width.Next(s[p:])
		p += k
	}
	for ; n < 0 && p > 0; n++ {
		p -= width.Prev(s[:p])
	}
	return p
}

// columnOffset is the offset n screen columns from p, on a character.
func (in *Interp) columnOffset(s string, p, n int) int {
	for n > 0 && p < len(s) {
		k, w := in.Width.Next(s[p:])
		if w > n {
			break
		}
		p, n = p+k, n-w
	}
	for n < 0 && p > 0 {
		k := width.Prev(s[:p])
		w := in.Width.String(s[p-k : p])
		if w > -n {
			break
		}
		p, n = p-k, n+w
	}
	return p
}

// charOffset is the offset n characters from p.
func charOffset(s string, p int, n int64) int {
	for ; n > 0 && p < len(s); n-- {
		_, k := utf8.DecodeRuneInString(s[p:])
		p += k
	}
	for ; n < 0 && p > 0; n++ {
		_, k := utf8.DecodeLastRuneInString(s[:p])
		p -= k
	}
	return p
}

// wordChar: letters, digits, non-ASCII and %wordpunct (KEY-12).
func (in *Interp) wordChar() func(rune) bool {
	punct := in.text("wordpunct")
	return func(r rune) bool {
		if strings.ContainsRune(punct, r) {
			return true
		}
		// Other alphabets are letters, their punctuation and spaces are not.
		if r >= 0x80 {
			return !unicode.IsSpace(r) && !unicode.IsPunct(r)
		}
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
}

func wordStart(s string, p int, word func(rune) bool) int {
	for p > 0 {
		r, k := utf8.DecodeLastRuneInString(s[:p])
		if word(r) {
			break
		}
		p -= k
	}
	for p > 0 {
		r, k := utf8.DecodeLastRuneInString(s[:p])
		if !word(r) {
			break
		}
		p -= k
	}
	return p
}

func wordEnd(s string, p int, word func(rune) bool) int {
	for p < len(s) {
		r, k := utf8.DecodeRuneInString(s[p:])
		if word(r) {
			break
		}
		p += k
	}
	for p < len(s) {
		r, k := utf8.DecodeRuneInString(s[p:])
		if !word(r) {
			break
		}
		p += k
	}
	return p
}

// bracketMatch is the partner of the first bracket at or after p, or -1.
func bracketMatch(s string, p int) int {
	const brackets = "()[]{}"
	i := strings.IndexAny(s[p:], brackets)
	if i < 0 {
		return -1
	}
	i += p
	k := strings.IndexByte(brackets, s[i])
	open, other, step := s[i], brackets[k^1], 1
	if k&1 == 1 {
		step = -1
	}
	depth := 0
	for ; i >= 0 && i < len(s); i += step {
		switch s[i] {
		case open:
			depth++
		case other:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// cappedKbnum holds a numeric prefix within %max_kbnum, either way.
func (in *Interp) cappedKbnum(n int) int {
	most := 999
	if c := in.vars["max_kbnum"]; c != nil && c.isSet {
		most = int(in.intValue(c))
	}
	return max(min(n, most), -most)
}

// typeText is /input: insert or overwrite at the cursor.
func (in *Interp) typeText(text string) {
	if n := int(parseNumber(in.text("kbnum")).n); n > 1 && text != "" {
		_, k := utf8.DecodeRuneInString(text)
		text = strings.Repeat(text[:k], in.cappedKbnum(n)) + text[k:]
	}
	s, p := in.inputLine()
	rest := s[p:]
	if !in.enumOn(in.varCell("insert")) {
		rest = rest[charOffset(rest, 0, int64(utf8.RuneCountInString(text))):]
	}
	if len(s)+len(text) <= maxString {
		in.setInput(s[:p]+text+rest, p+len(text))
	}
}

var (
	hostKeys = []string{"CLEAR", "REDRAW", "SELFLUSH", "REFRESH", "FLUSH", "LNEXT", "NEWLINE", "PAUSE", "RECALLB",
		"RECALLF", "RECALLBEG", "RECALLEND", "SEARCHB", "SEARCHF", "PAGE", "PGDN", "PAGEBACK", "PGUP", "HPAGE",
		"HPAGEBACK", "LINE", "LINEBACK"}
	editKeys = []string{"BSPC", "DCH", "BWORD", "DWORD", "DEOL", "DLINE", "LEFT", "RIGHT", "WLEFT", "WRIGHT", "UP",
		"DOWN", "HOME", "END"}
	alwaysBuiltin = hostKeys[:14]
)

// editKey does an editing function n times and returns the cursor.
func (in *Interp) editKey(name string, n int) int {
	s, p := in.inputLine()
	word := in.wordChar()
	columns, _, _ := in.screenSize()
	if w := in.SetWrapSize(); w > 0 {
		columns = w
	}
	n = min(max(n, -len(s)-1), len(s)+1)
	switch name {
	case "BSPC":
		return in.deleteTo(clusterOffset(s, p, int64(-n)))
	case "DCH":
		return in.deleteTo(clusterOffset(s, p, int64(n)))
	case "BWORD":
		q := p
		for ; n > 0; n-- {
			q = wordStart(s, q, func(r rune) bool { return !unicode.IsSpace(r) })
		}
		return in.deleteTo(q)
	case "DWORD":
		q := p
		for ; n > 0; n-- {
			q = wordEnd(s, q, word)
		}
		return in.deleteTo(q)
	case "DEOL":
		return in.deleteTo(len(s))
	case "DLINE":
		if s == "" {
			in.bell()
		}
		in.setInput("", 0)
		return 0
	case "LEFT":
		return in.moveTo(clusterOffset(s, p, int64(-n)))
	case "RIGHT":
		return in.moveTo(clusterOffset(s, p, int64(n)))
	case "WLEFT":
		for ; n > 0; n-- {
			p = wordStart(s, p, word)
		}
	case "WRIGHT":
		for ; n > 0; n-- {
			p = wordEnd(s, p, word)
		}
	case "UP":
		return in.moveTo(in.columnOffset(s, p, -n*columns))
	case "DOWN":
		return in.moveTo(in.columnOffset(s, p, n*columns))
	case "HOME":
		p = 0
	case "END":
		p = len(s)
	}
	return in.moveTo(p)
}

// dokey is /dokey name.
func (in *Interp) dokey(c *Call) Value {
	given := strings.TrimSpace(c.Args)
	name := strings.ToUpper(given)
	n := in.cappedKbnum(int(parseNumber(in.text("kbnum")).n))
	if n == 0 {
		n = 1
	}
	if !slices.Contains(alwaysBuiltin, name) {
		if m := in.lookup(in.cmds["dokey_"+strings.ToLower(name)], c.f.who); m != nil {
			a := in.newParams()
			a.split(m.Name, "")
			in.callMacro(m, a, c.ret, false, c.negate)
			c.deferred = true
			return Value{}
		}
	}
	if name == "SOCKETF" || name == "SOCKETB" {
		if name == "SOCKETB" {
			n = -n
		}
		return Int(int64(in.cycle(c, n)))
	}
	if slices.Contains(editKeys, name) {
		return Int(int64(in.editKey(name, n)))
	}
	if h, ok := in.Host.(DokeyHost); ok {
		if v, handled := h.Dokey(name, n); handled {
			return Int(int64(v))
		}
	}
	if name == "NEWLINE" && in.hasInput() {
		return in.submit(c)
	}
	if !slices.Contains(hostKeys, name) {
		in.reportIn("DOKEY", "No editing function %s", given)
	}
	return Int(0)
}

// bindSeq splits "seq = body".
func (in *Interp) bind(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	for strings.HasPrefix(args, "-") {
		word, rest, ok := strings.Cut(args, " ")
		if !ok && len(word) == 1 {
			break
		}
		args = strings.TrimLeft(rest, " \t")
	}
	seq, body := splitEq(args)
	if seq == "" {
		return Int(0)
	}
	m := &Macro{Body: body, Options: []DefOption{{'b', seq}}, smap: c.here(body), Site: in.site()}
	in.define(m, c.f.who)
	return Int(1)
}

// binding is the newest macro bound to a sequence that who may see.
func (in *Interp) binding(who any, seq string) *Macro {
	var best *Macro
	want := keyBytes(seq)
	for n, m := range in.numbered {
		if b := m.option('b'); b != "" && keyBytes(b) == want && !m.disabled && (best == nil || n > best.Num) {
			best = m
		}
	}
	return best
}

// keyMacro is what a key sequence runs: its binding, else the macro of the
// named key it is.
func (in *Interp) keyMacro(seq string) *Macro {
	if m := in.binding(nil, seq); m != nil {
		return m
	}
	if in.keyNames == keyNamesOff {
		return nil
	}
	_, by := namedKeys()
	want := keyBytes(seq)
	if name, ok := by[want]; ok {
		return in.keyNameMacro(name)
	}
	// A terminal with sequences of its own for the function keys.
	if h, ok := in.Host.(KeyHost); ok {
		for i := 1; i <= 19; i++ {
			name := fmt.Sprintf("f%d", i)
			if code := h.Keycode(keyNames[name]); code != "" && keyBytes(code) == want {
				return in.keyNameMacro(name)
			}
		}
	}
	return nil
}

// RunBinding runs the macro bound to a key sequence, as written in /bind, and
// reports whether there was one. %kbnum is its local (KEY-04).
func (in *Interp) RunBinding(seq string) bool {
	m := in.keyMacro(seq)
	if m == nil {
		return false
	}
	in.entry(in.principal(), in.bindingPush(m))
	return true
}

// StartBinding is RunBinding as a run that may be suspended, so that the
// binding may /await. world is the one shown; "" means the foreground. done
// is told whether there was a binding.
func (in *Interp) StartBinding(seq, world string, done func(bool)) bool {
	m := in.keyMacro(seq)
	if m == nil {
		done(false)
		return true
	}
	old := in.ctx
	if world == "" {
		world = in.foreground()
	}
	var who *perm.Principal
	in.within(in.space(world), func() { who = in.principal() })
	in.ctx = in.space(world)
	return in.begin(who, old, in.bindingPush(m), func(Value) {
		in.ctx = old
		done(true)
	})
}

// bindingPush puts a binding's macro on the stack. %kbnum is its local.
func (in *Interp) bindingPush(m *Macro) func() {
	kbnum := in.text("kbnum")
	return func() {
		who := m.Principal
		if n := len(in.ex.frames); n > in.floor {
			who = perm.Call(in.ex.frames[n-1].who, who)
		}
		m.used[usedKey]++
		if !in.pushMacro(m, splitArgs(m.Name, ""), rCmd, who) {
			return
		}
		if kbnum != "" {
			v := in.varCell("kbnum")
			v.global = Str("")
			v.let(in.ex.top().scope, Str(kbnum), m.Site)
		}
	}
}

func (in *Interp) registerInput() {
	text := func(name string, fn func(a []Value, s string, p int) Value, minArgs, maxArgs int) {
		in.gated("input", Str(""), name, minArgs, maxArgs, func(_ *Call, a []Value) (Value, error) {
			s, p := in.inputLine()
			return fn(a, s, p), nil
		})
	}
	// at is the optional position argument, else the cursor.
	at := func(a []Value, s string, p int) int {
		if len(a) > 0 {
			return int(min(max(a[0].Int(), 0), int64(len(s))))
		}
		return p
	}
	num := func(n int) Value { return Int(int64(n)) }
	text("kbhead", func(_ []Value, s string, p int) Value { return Str(s[:p]) }, 0, 0)
	text("kbtail", func(_ []Value, s string, p int) Value { return Str(s[p:]) }, 0, 0)
	text("kbpoint", func(_ []Value, _ string, p int) Value { return num(p) }, 0, 0)
	text("kblen", func(_ []Value, s string, _ int) Value { return num(len(s)) }, 0, 0)
	text("kbgoto", func(a []Value, s string, _ int) Value { return num(in.moveTo(at(a, s, 0))) }, 1, 1)
	text("kbdel", func(a []Value, s string, _ int) Value { return num(in.deleteTo(at(a, s, 0))) }, 1, 1)
	text("kbcharback", func(a []Value, s string, p int) Value {
		return num(charOffset(s, p, -min(max(a[0].Int(), -int64(len(s))), int64(len(s)))))
	}, 1, 1)
	text("kbcharfwd", func(a []Value, s string, p int) Value {
		return num(charOffset(s, p, min(max(a[0].Int(), -int64(len(s))), int64(len(s)))))
	}, 1, 1)
	text("kbwordleft", func(a []Value, s string, p int) Value { return num(wordStart(s, at(a, s, p), in.wordChar())) }, 0, 1)
	text("kbwordright", func(a []Value, s string, p int) Value { return num(wordEnd(s, at(a, s, p), in.wordChar())) }, 0, 1)
	text("kbmatch", func(a []Value, s string, p int) Value { return num(bracketMatch(s, at(a, s, p))) }, 0, 1)
	text("nread", func([]Value, string, int) Value { return Int(int64(in.Reading())) }, 0, 0)
	text("read", func([]Value, string, int) Value {
		in.reportIn("read", "read() is deprecated; use tfread()")
		return Str("")
	}, 0, 0)

	in.gatedCommand("input", func(c *Call) Value {
		in.typeText(c.Args)
		return Int(1)
	}, "input")
	in.gatedCommand("dokey", in.dokey, "input")
	in.gatedCommand("bind", in.bind, "define", "bind", "input")
	in.gatedCommand("unbind", func(c *Call) Value {
		seq := strings.TrimSpace(c.Args)
		m := in.binding(c.f.who, seq)
		if seq == "" || m == nil {
			in.reportIn("UNBIND", "No binding for %s", seq)
			return Int(0)
		}
		if err := in.Policy.CheckModify(c.f.who, m.def()); err != nil {
			return c.err("%s", err)
		}
		in.remove(m)
		return Int(1)
	}, "define", "bind", "input")

	limit := func(op string) func(*Call) Value {
		return func(c *Call) Value {
			h, ok := in.Host.(LimitHost)
			if !ok {
				return Int(0)
			}
			o := op
			if o == "limit" && strings.TrimSpace(c.Args) == "" {
				o = "active"
			}
			done, err := h.Limit(o, c.Args)
			if err != nil {
				return c.err("%s", err)
			}
			if done {
				in.noteLimit(o, c.Args)
			} else if o == "limit" || o == "relimit" {
				// The host found nothing to leave on the screen (LIM-01).
				in.report("", "No lines matched criteria.")
			}
			return Bool(done)
		}
	}
	for _, op := range []string{"limit", "relimit", "unlimit"} {
		in.gatedCommand(op, limit(op), "ui:world")
	}

	in.command0("log", func(c *Call) Value {
		h := in.logger()
		if strings.TrimSpace(c.Args) == "" {
			logs := h.Logs()
			if len(logs) == 0 {
				c.Out("% Logging disabled.")
			}
			for _, l := range logs {
				c.Out("% Logging " + l)
			}
			return Int(1)
		}
		if in.restricted(c.f.who, 2) {
			return c.err("%s", errRestricted)
		}
		if err := in.Policy.Check(c.f.who, "log"); err != nil {
			return c.err("%s", err)
		}
		opts, target, ok := c.options("w")
		if !ok {
			return Int(0)
		}
		selector := ""
		if len(opts) > 0 {
			selector = "-" + opts[len(opts)-1]
		}
		switch strings.ToUpper(target) {
		case "OFF":
			target = ""
		case "ON", "":
			m := in.lookup(in.cmds["logfile"], c.f.who)
			if m == nil {
				return c.err("missing filename, and default macro LOGFILE is not defined")
			}
			target = m.Body
		}
		if target != "" {
			p, err := in.filePath(c.f.who, target, "fs:write")
			if err != nil {
				return c.err("%s", err)
			}
			target = p
		}
		if err := h.Log(selector, target); err != nil {
			return c.err("%s", err)
		}
		if target != "" {
			in.raise(evLOG, target, func() { c.Out("% Logging to file " + target) })
		}
		return Int(1)
	})
	in.gated("log", Int(0), "nlog", 0, 0, func(*Call, []Value) (Value, error) {
		return Int(int64(len(in.logger().Logs()))), nil
	})
	// Mail files are not watched.
	in.gated("fs:read", Int(0), "nmail", 0, 0, func(*Call, []Value) (Value, error) {
		if !in.inStatus && in.mail.count == 0 {
			in.watchMail(true)
		}
		return Int(int64(in.mail.count)), nil
	})
	in.gated("fs:write", Int(0), "file_private", 1, 1, in.makePrivate)
	in.gated("fs:write", Int(0), "file_mkdir", 1, 1, in.makeDir)
}

var evLOG = eventIndex("LOG")

// SetWrapSize is %wrapsize if somebody set it, else 0: the preset is not the
// width of the application's screen.
func (in *Interp) SetWrapSize() int {
	if c := in.varCell("wrapsize"); c.set == in.reg.builtin {
		return 0
	}
	return max(int(parseNumber(in.text("wrapsize")).n), 0)
}
