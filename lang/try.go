package lang

// Block forms that a user's macro can still take over:
//
//	/try %; ... %; /catch [var] %; ... %; /endtry     (PROP-20 to -23)
//	/foreach name[,value] in expr %; ... %; /done     (DATA-55, foreach.go)
//
// A block exists only where the text has its closing word, and only while no
// macro of its names is visible; otherwise the words are ordinary commands, as
// they were. /@try and /@foreach force the block form. Nothing is done while
// no error happens: a handler is found from a table in the compiled code.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// block describes one block. Positions are instruction indexes.
type block struct {
	start   int // the first instruction of the block
	body    int // try: the last pc (instruction after the one running) covered
	handler int // try: where a caught error goes on: the catch body, or end
	end     int // after the block
	other   int // where the form for a user's macro is
	name    int // catch variable or loop variable, as a string index; -1 none
	name2   int // foreach: the second name; -1 none
	cmds    [3]int32
	forced  bool // written /@try or /@foreach
	catches bool
}

// tryMark is a /try block a frame is inside.
type tryMark struct {
	block, vals, saved int
	caught             bool
}

// thrownError is an error on its way to a handler.
type thrownError struct {
	f                   *frame
	kind, message, file string
	line                int
}

var blockWords = [...]string{"try", "catch", "endtry", "foreach"}

// markerAt reads "/word" or "/@word" at i, for the words of these blocks.
func (c *compiler) markerAt(i int) (word string, end int, at bool) {
	s := c.s
	if i >= len(s) || s[i] != '/' {
		return "", 0, false
	}
	i++
	if i < len(s) && s[i] == '@' {
		at = true
		i++
	}
	j := i
	for j < len(s) && isAlpha(s[j]) {
		j++
	}
	for _, w := range blockWords {
		if strings.EqualFold(s[i:j], w) && wordEnds(s, j) {
			return w, j, at
		}
	}
	return "", 0, false
}

func wordEnds(s string, j int) bool {
	if j >= len(s) || s[j] == ' ' || s[j] == '\t' || s[j] == ')' {
		return true
	}
	return s[j] == '%' && j+1 < len(s) && (s[j+1] == ';' || s[j+1] == '|' || s[j+1] == '\\')
}

// blockKeyword is "try" or "foreach" where a block opens, and "catch" or
// "endtry" inside a /try.
func (c *compiler) blockKeyword(i int) string {
	// Most statements are none of these: say so by two letters.
	if i+2 >= len(c.s) || c.s[i] != '/' {
		return ""
	}
	switch a, b := c.s[i+1]|0x20, c.s[i+2]|0x20; {
	case a == 't' && b == 'r', a == 'c' && b == 'a', a == 'e' && b == 'n', a == 'f' && b == 'o', c.s[i+1] == '@':
	default:
		return ""
	}
	word, end, _ := c.markerAt(i)
	switch word {
	case "try":
		// "/try %;" with its /endtry further on.
		j := c.skipBlanks(end)
		if j+1 < len(c.s) && c.s[j] == '%' && (c.s[j+1] == ';' || c.s[j+1] == '\\') && hasEndtry(c.s, j) {
			return word
		}
	case "foreach":
		if c.opensForeach(end) {
			return word
		}
	case "catch", "endtry":
		if c.tries > 0 {
			return word
		}
	}
	return ""
}

// statementWord finds the next "/word" at or after i that starts a statement.
func statementWord(s string, i int) (word string, at int) {
	for ; ; i++ {
		k := strings.IndexByte(s[i:], '/')
		if k < 0 {
			return "", len(s)
		}
		i += k
		j := i + 1
		if j < len(s) && s[j] == '@' {
			j++
		}
		e := j
		for e < len(s) && isAlpha(s[e]) {
			e++
		}
		if e > j && wordEnds(s, e) && startsStatement(s[:i]) {
			return strings.ToLower(s[j:e]), i
		}
	}
}

// hasEndtry looks for the /endtry that closes a /try whose text goes on at i.
func hasEndtry(s string, i int) bool {
	for depth := 1; ; i++ {
		var word string
		switch word, i = statementWord(s, i); word {
		case "":
			return false
		case "try":
			depth++
		case "endtry":
			if depth--; depth == 0 {
				return true
			}
		}
	}
}

func startsStatement(before string) bool {
	t := strings.TrimRight(before, " \t")
	if t == "" || t[len(t)-1] == ')' {
		return true
	}
	if n := len(t); n >= 2 && (t[n-1] == ';' || t[n-1] == '\\') && t[n-2] == '%' {
		return n == 2 || t[n-3] != '%'
	}
	for _, w := range [...]string{"/then", "/do", "/else"} {
		if len(t) >= len(w) && strings.EqualFold(t[len(t)-len(w):], w) {
			return true
		}
	}
	return false
}

// marker compiles the text of /try, /catch or /endtry as the command it may be,
// ending in the block's instruction.
func (c *compiler) marker(o op, n int, word string, end int) {
	c.stmt(c.i)
	c.i = c.skipBlanks(end)
	ref := c.commandRef(word)
	mark := len(c.p.code)
	c.template(tmplStatement)
	b := &c.p.blocks[n]
	b.cmds[o-opTry] = ref
	if o == opCatch && len(c.p.code) == mark+1 && c.p.code[mark].op() == opStr {
		if name := strings.TrimSpace(c.p.strs[c.p.code[mark].a()]); validName(name) {
			b.name = int(c.str(name))
		}
	}
	c.emit(o, int32(n))
}

// endMarker passes the separator after a marker.
func (c *compiler) endMarker() {
	if c.separator(c.i) == ';' {
		c.i += 2
	}
}

func (c *compiler) newBlock(forced bool) int {
	c.p.blocks = append(c.p.blocks, block{name: -1, name2: -1, cmds: [3]int32{-1, -1, -1}, forced: forced})
	return len(c.p.blocks) - 1
}

// tryStatement compiles a block; c.i is at its /try.
func (c *compiler) tryStatement() {
	_, end, at := c.markerAt(c.i)
	n := c.newBlock(at)
	c.marker(opTry, n, "try", end)
	c.p.blocks[n].start = len(c.p.code) - 1
	c.endMarker()
	c.tries++
	got := c.block("endtry", "catch", "endtry")
	body := len(c.p.code)
	c.p.blocks[n].body = body
	if got == "catch" {
		c.marker(opCatch, n, "catch", c.i)
		c.p.blocks[n].catches = true
		c.p.blocks[n].handler = len(c.p.code)
		c.endMarker()
		c.block("endtry", "endtry")
		c.marker(opEndTry, n, "endtry", c.i)
	} else {
		c.marker(opEndTry, n, "endtry", c.i)
		c.p.blocks[n].handler = len(c.p.code)
	}
	c.p.blocks[n].end = len(c.p.code)
	c.tries--
}

// literalBlock compiles a file or typed line that opens with a block: the
// block, or, while a macro has one of the names, the line as it is.
func (c *compiler) literalBlock(start int) {
	word, _, at := c.markerAt(start)
	n := c.newBlock(at)
	if word == "try" {
		c.p.blocks[n].cmds = [3]int32{c.commandRef("try"), c.commandRef("catch"), c.commandRef("endtry")}
	} else {
		c.p.blocks[n].cmds[0] = c.commandRef(word)
	}
	guard := c.emit(opBlockLit, int32(n))
	c.structured = true
	if word := c.statements(); word != "" {
		c.fail("unexpected /%s in outer block", strings.ToUpper(word))
	}
	if c.i < len(c.s) {
		c.fail("unmatched )")
	}
	over := c.emit(opJump, 0)
	c.structured = false
	c.p.blocks[n].start = guard
	c.p.blocks[n].other = len(c.p.code)
	c.literalLine()
	c.patch(over)
}

// shiftBlocks moves positions when an instruction is inserted at at.
func (c *compiler) shiftBlocks(at int) {
	for i := range c.p.blocks {
		b := &c.p.blocks[i]
		for _, p := range [...]*int{&b.start, &b.body, &b.handler, &b.end, &b.other} {
			if *p > at {
				*p++
			}
		}
	}
}

// shadowed reports that a macro has one of the block's names.
func (in *Interp) shadowed(f *frame, b *block) bool {
	if b.forced {
		return false
	}
	for _, ref := range b.cmds {
		if ref >= 0 && in.lookup(f.p.cmds[ref].cell, f.who) != nil {
			return true
		}
	}
	return false
}

// blockOp runs one of the instructions of a block.
func (in *Interp) blockOp(f *frame, o op, n int) {
	b := &f.p.blocks[n]
	switch o {
	case opBlockLit:
		if in.shadowed(f, b) {
			f.pc = b.other
		}
		return
	case opForGuard, opForInit, opForNext, opForBack:
		in.forOp(f, o, n, b)
		return
	}
	args := in.ex.pop()
	x := f.more()
	m := slices.IndexFunc(x.tries, func(m tryMark) bool { return m.block == n })
	if m >= 0 {
		caught := x.tries[m].caught
		x.tries = slices.Delete(x.tries, m, m+1)
		switch {
		case o == opCatch && !caught:
			f.pc = b.end
			return
		case o == opEndTry:
			return
		}
	}
	if o == opTry && !in.shadowed(f, b) {
		x.tries = append(x.tries, tryMark{block: n, vals: len(in.ex.vals), saved: len(f.saved)})
		return
	}
	in.command(f, &f.p.cmds[b.cmds[o-opTry]], strings.TrimLeft(args.String(), " \t"), nil, rCmd)
}

// covering is the innermost /try block of f that covers its running code.
func covering(f *frame) int {
	x := f.ext
	if x == nil {
		return -1
	}
	for k := len(x.tries) - 1; k >= 0; k-- {
		b := &f.p.blocks[x.tries[k].block]
		if !x.tries[k].caught && f.pc > b.start && f.pc <= b.body+1 { // +1: the check at the next statement
			return k
		}
	}
	return -1
}

// newThrown records an error if a block covers the running code. Events are
// apart: an error in a trigger or hook is not the raiser's.
func (in *Interp) newThrown(kind, message string) bool {
	for i := len(in.ex.frames) - 1; i >= in.floor; i-- {
		f := in.ex.frames[i]
		if f.kind == fNative && (f.pass != nil || f.hook != nil) {
			break
		}
		if covering(f) >= 0 {
			if in.thrown == nil { // the first error wins
				at := in.Location(in.site())
				in.thrown = &thrownError{f: f, kind: kind, message: message, file: at.File, line: at.Line}
			}
			return true
		}
	}
	return false
}

// throwNow goes to the handler at once. It reports false if there is none.
func (in *Interp) throwNow(kind, message string) bool {
	return in.newThrown(kind, message) && in.catchThrown()
}

// catchable says which diagnostics are errors a block catches.
func catchable(a any) (kind string, ok bool) {
	err, is := a.(error)
	if !is {
		return "", false
	}
	var refusal *perm.Refusal
	var syntax *SyntaxError
	switch {
	case errors.As(err, &refusal), errors.Is(err, perm.ErrRestricted):
		return "permission", true
	case errors.As(err, &syntax):
		return "expression", true
	}
	return "", false
}

// deferThrow takes a diagnostic that is a catchable error. The statement goes
// on; the handler is entered at the next one.
func (in *Interp) deferThrow(format string, args []any) bool {
	for _, a := range args {
		if kind, ok := catchable(a); ok {
			if !in.newThrown(kind, fmt.Sprintf(format, args...)) {
				return false
			}
			in.nextCheck = in.count
			return true
		}
	}
	return false
}

// unknownName reports a name that is nothing, or throws it.
func (in *Interp) unknownName(format string, args ...any) {
	if in.newThrown("unknown", fmt.Sprintf(format, args...)) {
		in.nextCheck = in.count
		return
	}
	in.report("", format, args...)
}

// catchThrown unwinds to the handler of the pending error and reports whether
// it did.
func (in *Interp) catchThrown() bool {
	e := in.thrown
	at := slices.Index(in.ex.frames, e.f)
	if at < 0 || at < in.floor {
		return false // a run inside the run: the outer one takes it
	}
	f := e.f
	x := f.ext
	k := covering(f)
	in.thrown = nil
	if k < 0 {
		// The block has been left (/return in the statement that failed).
		in.report("", "%s", e.message)
		return false
	}
	for len(in.ex.frames) > at+1 {
		in.drop()
	}
	m := &x.tries[k]
	for i := len(f.saved) - 1; i >= m.saved; i-- {
		s := f.saved[i]
		if s.capture && s.scope != f.scope {
			f.scope.close()
			f.scope = s.scope
		}
		f.out, f.input = s.out, s.input
	}
	f.saved = f.saved[:m.saved]
	in.ex.vals = in.ex.vals[:m.vals]
	b := &f.p.blocks[m.block]
	f.pc = b.handler
	f.status, f.value = Int(0), Int(0)
	m.caught = true
	if !b.catches {
		x.tries = slices.Delete(x.tries, k, k+1)
		in.logScript(fmt.Sprintf("%s:%d: error ignored: %s", e.file, e.line, e.message))
	} else if b.name >= 0 {
		v := in.scriptMap("message", Str(e.message), "kind", Str(e.kind), "file", Str(e.file), "line", Int(int64(e.line)))
		in.letVar(f, in.varCell(f.p.strs[b.name]), f.scope, v)
	}
	return true
}

// scriptMap is a map made for a script: the caught error of /catch and the result
// of an operation.
func (in *Interp) scriptMap(pairs ...any) Value {
	es := make([]entry, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		es = append(es, entryOf(pairs[i].(string), pairs[i+1].(Value)))
	}
	v, err := in.build(KMap, nil, es)
	if err != nil {
		in.report("", "%s", err)
		return Str("")
	}
	return v
}

// ScriptLogger is a Host that keeps a log of what is not shown on screen.
type ScriptLogger interface{ LogScript(line string) }

func (in *Interp) logScript(line string) {
	if l, ok := in.Host.(ScriptLogger); ok {
		l.LogScript(line)
	}
}

// throwCommand is /throw text.
func (in *Interp) throwCommand(c *Call) Value {
	c.done = true
	if !in.throwNow("throw", c.Args) {
		in.report("THROW", "%s", c.Args)
		in.abandon()
	}
	return Int(0)
}
