package lang

import (
	"errors"
	"fmt"
	"hash/maphash"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// Call is one invocation of a built-in command or function.
type Call struct {
	In   *Interp
	Args string // commands: the argument text
	// spans are the attributes of parts of Args (D-08).
	spans []HistorySpan
	Name  string

	f        *frame
	ret      retKind
	negate   bool
	deferred bool // the result comes from a pushed frame
	done     bool // the frame stack was already dealt with
}

// Out prints a line of output.
func (c *Call) Out(line string) { c.f.out.add(line) }

// OutStyled prints a line whose parts have attributes.
func (c *Call) OutStyled(line string, spans []HistorySpan) { c.f.out.addStyled(line, spans) }

// ArgSpans are the attributes of parts of Args, nil for none.
func (c *Call) ArgSpans() []HistorySpan { return c.spans }

// text is a piece of Args as a value, with its attributes.
func (c *Call) text(piece string) Value {
	if c.spans == nil {
		return Str(piece)
	}
	at := strings.LastIndex(c.Args, piece)
	if at < 0 {
		return Str(piece)
	}
	return styled(piece, cutSpans(c.spans, at, at+len(piece)))
}

// report prints a diagnostic under the command's name, also inside a macro, and
// returns a failed status. A warning names the macro instead (Interp.report).
func (c *Call) report(format string, args ...any) Value {
	c.In.reportIn(strings.ToUpper(c.Name), format, args...)
	return Int(0)
}

// fail abandons the calling body.
func (c *Call) fail(format string, args ...any) Value {
	if c.In.throwNow("expression", fmt.Sprintf(format, args...)) {
		c.done = true
		return Int(0)
	}
	c.In.report(c.In.fileLevel(strings.ToUpper(c.Name)), format, args...)
	c.In.abandon()
	c.done = true
	return Int(0)
}

// CmdFunc is a command registered by the host or another package.
type CmdFunc = func(in *Interp, args string) Value

type builtin struct {
	name    string
	noValue bool // gives a status but no function value (/set, /let)
	inline  bool // the engine's own built-in that compiled code may do itself (opGuard)
	dataToo bool // the name is also a function that gets values (interop)
	fn      func(*Call) Value
	host    bool // added by the host
	// replaced: the application gave its own for a built-in name.
	replaced bool
}

// Function is a built-in function. It cannot be replaced by a macro.
type Function struct {
	Name     string
	Min, Max int  // Max < 0: no limit
	Refs     bool // receives variable references unread
	borrows  bool // reads its first argument and keeps no hold on it
	Fn       func(c *Call, args []Value) (Value, error)
}

func (f *Function) arity(n int) string {
	if n >= f.Min && (f.Max < 0 || n <= f.Max) {
		return ""
	}
	want := "expected " + strconv.Itoa(f.Min)
	if f.Max < 0 {
		want = "expected at least " + strconv.Itoa(f.Min)
	} else if f.Max != f.Min {
		want = "expected between " + strconv.Itoa(f.Min) + " and " + strconv.Itoa(f.Max)
	}
	return "found " + strconv.Itoa(n) + " arguments, " + want
}

// RegisterFunction adds a built-in function. Register before loading scripts.
func (in *Interp) RegisterFunction(f *Function) {
	in.funcs[f.Name] = f
	if n, ok := functionNumber[f.Name]; ok {
		in.fnSlots[n] = f
	}
}

// RegisterCommand adds or replaces /name.
func (in *Interp) RegisterCommand(name string, fn CmdFunc) {
	cell := in.cmdCell(name)
	// A name the engine did not have is the host's own (CAP-80); a replaced
	// built-in stays open to the code that had it.
	own := cell.builtin == nil || cell.builtin.host || stubCapability[name] != ""
	cell.builtin = &builtin{name: name, host: own, replaced: true, fn: func(c *Call) Value {
		// A client that supplies a stub keeps the stub's permission.
		if need := stubCapability[name]; need != "" {
			if err := c.In.Policy.Check(c.f.who, need); err != nil {
				return c.err("%s", err)
			}
		}
		if own && c.f.who.Restricted() {
			if err := c.In.Policy.Check(c.f.who, "command:"+name); err != nil {
				return c.err("%s", err)
			}
		}
		return fn(c.In, c.Args)
	}}
}

// Command returns the current built-in implementation of /name, so that a
// host can wrap it.
func (in *Interp) Command(name string) (CmdFunc, bool) {
	c := in.cmds[strings.ToLower(name)]
	if c == nil || c.builtin == nil {
		return nil, false
	}
	b := c.builtin
	return func(in *Interp, args string) Value {
		var direct Value
		var immediate bool
		v := in.entry(in.principal(), func() {
			f := in.newFrame(fLine, rCmd)
			f.p = in.empty()
			in.enter(f, false)
			call := Call{In: in, f: f, Args: args, Name: b.name, ret: rCmd}
			direct = b.fn(&call)
			immediate = !call.done && !call.deferred
		})
		if immediate {
			return direct
		}
		return v
	}, true
}

func (in *Interp) command0(name string, fn func(*Call) Value) *builtin {
	b := &builtin{name: name, fn: fn}
	in.cmdCell(name).builtin = b
	return b
}

// evalProto compiles text as /eval does, reporting a syntax error.
func (c *Call) evalProto(text string, literal bool) (*Proto, bool) {
	in := c.In
	var p *Proto
	var err error
	if spans := c.text(text).spans(); spans != nil && !literal {
		// Not cached: the same text may come with other attributes.
		in.compiling = spans
		p, err = in.compileBody(text, c.here(text), in.mode(literal))
		in.compiling = nil
	} else if smap, ok := c.mapped(text); ok {
		p, err = in.body(text, smap, literal)
	} else {
		p, err = c.compiled(text, false, literal)
	}
	if err != nil {
		in.report("", "%s", err)
		return nil, false
	}
	return p, true
}

// compileBuf is room to compile text that may run only once.
func (in *Interp) compileBuf() *compileBuf {
	if n := len(in.freeBufs); n > 0 {
		buf := in.freeBufs[n-1]
		in.freeBufs = in.freeBufs[:n-1]
		return buf
	}
	return &compileBuf{}
}

// here is the source map for text built by the running statement.
func (c *Call) here(text string) SourceMap {
	m, ok := c.literalTail(text)
	if !ok {
		pos := c.f.p.smap.Position(c.f.p.stmtOff(c.f.stmt))
		m = c.In.place(pos)
	}
	return m
}

// literalTail is the map of text that is written in the source: the input of a
// host call, or the tail of a literal line, whose positions are exact.
func (c *Call) literalTail(text string) (SourceMap, bool) {
	f := c.f
	if f.p == nil || f.p.nstmt == 0 {
		return c.In.typed(), true
	}
	if f.kind == fLine && f.p.text != "" && strings.HasSuffix(f.p.text, text) {
		return f.p.smap.Slice(len(f.p.text) - len(text)), true
	}
	return SourceMap{}, false
}

// compiled is the compiled form of text built by the running statement. The
// source map is made only on a cache miss.
func (c *Call) compiled(text string, expr, literal bool) (*Proto, error) {
	in := c.In
	k := cacheKey{text: text, expr: expr, literal: literal, at: in.site()}
	if hit := in.cache[k]; hit != nil {
		return hit.p, hit.err
	}
	buf := in.compileBuf()
	smap := c.here(text)
	var p *Proto
	var err error
	if expr {
		p, err = in.compilerFor(buf, text, smap, mode{backslash: true}).expression()
	} else if p, err = in.compilerFor(buf, text, smap, in.mode(literal)).body(); p != nil {
		for _, w := range p.warns {
			in.report("", "%s", w)
		}
	}
	h := maphash.Comparable(in.seed, k)
	if in.seen == nil {
		in.seen = new([seenSlots]uint64)
	}
	if slot := &in.seen[h%seenSlots]; *slot != h && err == nil && len(p.warns) == 0 {
		*slot = h
		p.buf = buf
		return p, err
	}
	if len(in.cache) >= cacheLimit {
		clear(in.cache)
	}
	in.cache[k] = &cached{p, err}
	return p, err
}

var errEmptyExpr = errors.New("expression syntax error: expected operand, found end of body.")

// substituted reports that the running command's arguments came from
// substitution rather than being written out.
func (c *Call) substituted() bool {
	f := c.f
	return f.p != nil && f.pc >= 2 && f.pc <= len(f.p.code) && f.p.code[f.pc-2].op() != opStr
}

// expr runs text as an expression in the caller's scope.
func (c *Call) expr(text string, ret retKind) Value {
	in := c.In
	if in.full() {
		c.done = true
		in.abandon()
		return Str("")
	}
	p, err := c.compiled(text, true, false)
	// Text that was substituted away is a syntax error; text that was never
	// written is not.
	if err == nil && len(p.code) == 0 && c.substituted() {
		err = errEmptyExpr
	}
	if err != nil {
		// The expression is not evaluated; the body goes on (EXP-9), except
		// for an assignment to what cannot be assigned (EXP-18). /return and
		// /result still leave theirs, with 0.
		in.report(in.fileLevel(""), "%s", err)
		if err.Error() == "illegal object of assignment" {
			c.done = true
			in.abandon()
			return Str("")
		}
		switch ret {
		case rReturn, rResult:
			c.done = true
			in.doReturn(Int(0), ret == rResult)
		}
		return Int(0)
	}
	if len(p.code) == 0 { // empty
		switch ret {
		case rReturn, rResult:
			c.done = true
			in.doReturn(Int(0), ret == rResult)
		}
		return Str("")
	}
	f := in.newFrame(fExpr, ret)
	f.p, f.negate = p, c.negate
	in.enter(f, false)
	c.deferred = true
	return Value{}
}

// assignment splits "name", "name=value" or "name value". A blank after the
// name makes it an assignment even of nothing: written blanks at the end of a
// statement are trimmed, so one is left only when a substitution gave nothing.
func assignment(args string) (name, value string, has, spacedEq bool) {
	i := 0
	for i < len(args) && args[i] != '=' && args[i] != ' ' && args[i] != '\t' {
		i++
	}
	name = args[:i]
	switch {
	case i >= len(args):
		return name, "", false, false
	case args[i] == '=':
		return name, args[i+1:], true, false
	}
	value = strings.TrimLeft(args[i:], " \t")
	return name, value, true, strings.HasPrefix(value, "=")
}

func (c *Call) set(local bool) Value {
	in := c.In
	args := strings.TrimLeft(c.Args, " \t")
	if args == "" {
		return Int(0)
	}
	if !local && strings.HasPrefix(args, "-w") {
		return c.setWorkspace(args)
	}
	name, value, has, spacedEq := assignment(args)
	if !validName(name) {
		return c.report("illegal variable name: %s", name)
	}
	cell := in.varCell(name)
	if has && !cell.exists() && selectorName(name) {
		c.In.report(strings.ToUpper(c.Name), "Warning: %q conflicts with the name of a special substitution, so it will not be accessible with a \"%%%s\" or \"{%s}\" substitution.", name, name, name)
	}
	if !has {
		if local {
			if len(cell.locals) > 0 {
				c.Out("% " + name + "=" + in.read(c.f, cell).String())
				return Int(1)
			}
			c.Out("% " + name + " not set locally")
			return Int(0)
		}
		// One that is kept from the caller answers as one that is not set.
		if !cell.isSet || (cell.hidden != 0 || c.f.who.Jailed()) && !in.mayReadGlobal(c.f.who, cell) {
			c.Out("% " + name + " not set globally")
			return Int(0)
		}
		c.Out("% " + name + "=" + in.read(c.f, cell).String())
		return Int(1)
	}
	if spacedEq {
		in.report(in.fileLevel("SET"), "Warning: '=' following space is part of value.")
	}
	if in.tooBig(c.text(value)) {
		return Int(0)
	}
	if local {
		shadows, ok := in.letVar(c.f, cell, c.f.scope, c.text(value))
		if !ok {
			return Int(0)
		}
		if shadows {
			in.raise(evSHADOW, name, func() {
				c.In.report(strings.ToUpper(c.Name), "Warning:  Local variable %q overshadows global variable of same name.", name)
			})
		}
		return c.f.status
	}
	if cell.scoped != nil {
		in.warnShadowed(cell)
	}
	if err := in.setGlobal(c.f.who, cell, c.text(value), in.site()); err != nil {
		in.report("", "%s", err)
		return Int(0)
	}
	return c.f.status
}

// tooBig reports a string over the ceiling: one built by substitution passes
// no function that checks (RES-05).
func (in *Interp) tooBig(v Value) bool {
	limit := in.stringLimit()
	if len(v.s) <= limit {
		return false
	}
	in.report("SET", "%s", tooLong(limit))
	return true
}

// setText is the compiled form of /set and /let.
func (in *Interp) setText(f *frame, cell *VarCell, v Value, local bool) {
	// Success leaves %? as it was.
	if in.tooBig(v) {
		f.status = Int(0)
		return
	}
	if local {
		var shadows bool
		if !cell.isRef() {
			shadows = cell.let(f.scope, v, in.site())
		} else if s, ok := in.letVar(f, cell, f.scope, v); ok {
			shadows = s
		} else {
			f.status = Int(0)
		}
		if shadows {
			in.raise(evSHADOW, cell.name, func() {
				in.report("LET", "Warning:  Local variable %q overshadows global variable of same name.", cell.name)
			})
		}
		return
	}
	if cell.scoped != nil {
		in.warnShadowed(cell)
	}
	if err := in.setGlobal(f.who, cell, v, in.site()); err != nil {
		in.report("", "%s", err)
		f.status = Int(0)
	}
}

// selectorName reports a variable name that a selector hides (L, R, PL, PR,
// P<n>, L<n>).
func selectorName(s string) bool {
	switch s {
	case "L", "R", "PL", "PR":
		return true
	}
	if len(s) < 2 || s[0] != 'P' && s[0] != 'L' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

// stripEnd removes a "-" or "--" that ends /echo's options.
func stripEnd(s string) string {
	for _, end := range []string{"--", "-"} {
		if s == end {
			return ""
		}
		if rest, ok := strings.CutPrefix(s, end+" "); ok {
			return rest
		}
	}
	return s
}

func (in *Interp) registerCommands() {
	for name, local := range map[string]bool{"set": false, "let": true} {
		b := in.command0(name, func(c *Call) Value { return c.set(local) })
		b.noValue, b.inline = true, true
	}
	in.command0("ref", (*Call).refCommand).noValue = true
	in.command0("setenv", func(c *Call) Value {
		v := c.set(false)
		if name, _, has, _ := assignment(c.Args); has && v.Bool() {
			if c.f.who.Restricted() && c.In.Policy.Check(c.f.who, "process") != nil {
				return v
			}
			c.In.varCell(name).export = true
		}
		return v
	}).noValue = true
	in.command0("unset", func(c *Call) Value {
		if a := strings.TrimLeft(c.Args, " \t"); strings.HasPrefix(a, "-w") {
			return c.unsetWorkspace(a)
		}
		cell := c.In.lookupVar(strings.TrimSpace(c.Args))
		if cell == nil {
			return Int(0)
		}
		ok, err := c.In.unset(c.f.who, cell)
		if err != nil {
			return c.report("%s", err)
		}
		return Bool(ok)
	})
	in.command0("test", func(c *Call) Value { return c.expr(c.Args, c.ret) }).inline = true
	in.command0("return", func(c *Call) Value { return c.expr(c.Args, rReturn) }).inline = true
	in.command0("result", func(c *Call) Value { return c.expr(c.Args, rResult) }).inline = true
	in.command0("loadcall", in.loadCall)
	in.command0("exit", func(c *Call) Value {
		// Stop the innermost file being loaded (CTL-05). Outside one, tf
		// goes on.
		in := c.In
		if !slices.ContainsFunc(in.ex.frames[in.floor:], func(f *frame) bool { return f.load != nil }) {
			return Int(1)
		}
		c.done = true
		for len(in.ex.frames) > in.floor {
			if f := in.drop(); f.load != nil {
				in.deliver(f, Int(1))
				return Int(1)
			}
		}
		in.result = Int(1)
		return Int(1)
	})
	in.command0("shift", func(c *Call) Value {
		n := 1
		if a := strings.TrimSpace(c.Args); a != "" {
			v := parseNumber(a)
			n = int(v.n)
		}
		return Bool(c.f.args.shift(n))
	}).inline = true
	in.command0("eval", func(c *Call) Value {
		text, literal := c.Args, false
		if strings.HasPrefix(text, "-s") {
			word, rest, _ := strings.Cut(text, " ")
			switch word {
			case "-s0", "-soff", "-sliteral":
				literal = true
			}
			text = strings.TrimLeft(rest, " \t")
		}
		in := c.In
		if in.full() || in.tooDeep() {
			return Int(0)
		}
		p, ok := c.evalProto(text, literal)
		if !ok {
			return Int(0)
		}
		f := in.newFrame(fEval, c.ret)
		f.p = p
		in.enter(f, true)
		c.In.ex.top().negate = c.negate
		c.deferred = true
		return Value{}
	})
	in.command0("for_range", in.forRange)
	in.command0("def", func(c *Call) Value {
		in := c.In
		m, bad := parseDef(c.Args)
		if m == nil {
			letter, msg := bad[:1], bad[1:]
			if msg == "" {
				in.reportIn("DEF -"+letter, "invalid option")
				in.reportIn("DEF", "options: -p<integer> -c<integer> -b<string> -B<string> -E<string> -t<string> -w<string> -h<string> -A<string> -a<string> -f<string> -P<string> -T<string> -FiI -n<integer> -1 -m<string> -q")
			} else {
				in.reportIn("DEF -"+letter, "%s", msg)
			}
			return Int(0)
		}
		m.smap, m.Site = c.here(m.Body), in.site()
		m.pre = m.smap.storedCode(m.Body)
		if m.option('B') != "" && in.enumOn(in.vars["warn_def_B"]) {
			in.reportIn("DEF -B", "Warning: /def -B is deprecated.  See /help keys.")
		}
		if !in.define(m, c.f.who) {
			return Int(0)
		}
		return Int(int64(m.Num))
	})
	in.command0("undef", func(c *Call) Value {
		if err := c.In.Policy.Check(c.f.who, "define"); err != nil {
			return c.report("%s", err)
		}
		n := 0
		for _, name := range strings.Fields(c.Args) {
			var found bool
			var err error
			if n, ok := strings.CutPrefix(name, "#"); ok {
				found, err = c.In.undefineNumber(n, c.f.who)
			} else {
				found, err = c.In.undefine(name, c.f.who)
			}
			switch {
			case err == nil && found:
				n++
			case err != nil:
				c.report("%s", err)
			case !found:
				c.In.reportIn("UNDEF", "Macro \"%s\" was not defined.", name)
			}
		}
		return Int(int64(n))
	})
	in.command0("undefn", func(c *Call) Value {
		if err := c.In.Policy.Check(c.f.who, "define"); err != nil {
			return c.report("%s", err)
		}
		ok := true
		for _, n := range strings.Fields(c.Args) {
			found, err := c.In.undefineNumber(n, c.f.who)
			switch {
			case err != nil:
				c.report("%s", err)
				ok = false
			case !found:
				c.report("no macro with number %s", n)
				ok = false
			}
		}
		return Bool(ok)
	})
	// The options of /echo, /send and /load, and the rest of the built-ins,
	// are wave 3.
	in.command0("echo", func(c *Call) Value {
		c.Out(strings.TrimRight(stripEnd(c.Args), " \t"))
		return Int(1)
	})
	in.command0("send", func(c *Call) Value { return Bool(c.In.send(c.Args)) })
	in.command0("load", func(c *Call) Value {
		in := c.In
		name, quiet, silent, once := strings.TrimSpace(c.Args), false, false, false
		for strings.HasPrefix(name, "-") {
			word, rest, _ := strings.Cut(name, " ")
			switch word {
			case "-q":
				quiet = true
			case "-s":
				silent = true
			case "-o":
				once = true
			default:
				return Int(0)
			}
			name = strings.TrimSpace(rest)
		}
		if name == "" {
			return c.report("missing filename")
		}
		if in.full() || in.loadsFull() {
			return Int(0)
		}
		if (once || strings.EqualFold(c.Name, "require")) && in.skipsUnread(c, name, once) {
			return Int(1)
		}
		fl, err := in.open(name, c.f.who)
		if err != nil && errors.Is(err, fs.ErrNotExist) && name == "color.tf" {
			return Int(1) // the engine has the colors now (colors.go)
		}
		if err != nil {
			reason := loadError(name, err)
			in.raise(evLOADFAIL, name+" "+strings.TrimPrefix(reason, name+": "), func() {
				// Inside /try the failure goes to /catch: the silent way to
				// load a file that may be missing. -q does not hide it.
				if in.newThrown("load", reason) {
					in.nextCheck = in.count
					return
				}
				in.reportIn("LOAD", "%s", reason)
			})
			return Int(0)
		}
		path := in.fileKey(fl.path)
		// -o skips a file that was loaded. /require skips one that was and is
		// a library file or recorded by -o: neither needs a /loaded line
		// (ENH-04).
		if in.skipsLoad(c, path, fl.who, once) {
			return Int(1)
		}
		pushed := in.pushLoad(fl, c.ret, quiet)
		if silent {
			pushed.load.silence()
		}
		if once {
			in.recordLoaded(path, fl.who)
		}
		c.deferred = true
		return Value{}
	})
	// /break inside a loop is compiled inline; elsewhere it does nothing.
	in.command0("break", func(*Call) Value { return Int(1) })
	in.command0(":", func(*Call) Value { return Int(1) })
	in.command0("true", func(*Call) Value { return Int(1) })
	in.command0("false", func(*Call) Value { return Int(0) })
}

// warnShadowed says, once, that /set writes a global that this world does not see.
func (in *Interp) warnShadowed(c *VarCell) {
	if c.scoped.here() != nil && !c.scoped.warned {
		c.scoped.warned = true
		in.report("SET", "Warning: %q has a value for this world, which hides the global one.", c.name)
	}
}
