package lang

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"
)

// mode says how text is read.
type mode struct {
	literal   bool // file and typed lines: no substitution (LEX-13)
	backslash bool // %backslash
}

type compiler struct {
	trimEnd bool // drop written blanks at the end of the text being compiled
	in      *Interp
	buf     *compileBuf
	p       *Code
	s       string
	i       int
	mode    mode
	loops   []int // enclosing loops, outermost first
	capt    int   // depth of $(...)
	tries   int   // depth of /try blocks
	// structured is set while compiling a control structure in literal mode,
	// where %; separates but nothing is substituted (LEX-14).
	structured bool
	// The token at peeked-1, so that it is scanned once.
	token  string
	peeked int
	// attrs are the attributes of parts of s (D-08): /eval of substituted
	// text. nil for source text.
	attrs []HistorySpan
	// Made only for a text with many names.
	strIdx map[string]int32
	varIdx map[uint32]int32
}

// compileBuf is one compilation's result, with room for a short text's code
// and its linked form, so that compiling such a text (the usual /eval) makes
// one allocation, or none when the buffer of text that has run is free.
type compileBuf struct {
	code    Code
	proto   Proto
	ins     [16]instr
	strs    [3]string
	vars    [2]uint32
	cmdE    [2]uint32
	callE   [1]uint32
	lines   [8]byte
	cells   [2]*VarCell
	refs    [2]cmdRef
	sitesOf [1]callSite
	sites   [2]SiteID
}

// generated is the source map of text built at run time: all of it is placed at
// the statement that made it. It is not changed once made, so the texts one
// statement builds share it.
type generated struct {
	src Source
	pos Position
	seg [1]Segment
}

func (in *Interp) place(pos Position) SourceMap {
	g := in.lastGen
	if g == nil || g.pos != pos {
		g = &generated{pos: pos, seg: [1]Segment{{0, 1, 1}}}
		g.src.Parent = &g.pos
		in.lastGen = g
	}
	return SourceMap{Source: &g.src, Segs: g.seg[:]}
}

// newCompiler starts a compilation. The compiler itself is used again for the
// next one; only the buffer it fills is kept.
func (in *Interp) newCompiler(src string, smap SourceMap, m mode) *compiler {
	return in.compilerFor(&compileBuf{}, src, smap, m)
}

func (in *Interp) compilerFor(b *compileBuf, src string, smap SourceMap, m mode) *compiler {
	c := in.freeCompiler
	if c == nil {
		c = &compiler{}
	}
	in.freeCompiler = nil
	*c = compiler{in: in, s: src, mode: m, buf: b, p: &b.code, attrs: in.compiling}
	b.code = Code{smap: smap, code: b.ins[:0], strs: b.strs[:0], vars: b.vars[:0],
		cmds: b.cmdE[:0], calls: b.callE[:0], lines: b.lines[:0]}
	return c
}

// verifyCompiled also checks the compiler's own output, as code loaded from
// elsewhere would have to be. The tests set it.
var verifyCompiled = false

// finish links what was compiled.
func (c *compiler) finish() (*Proto, error) {
	in := c.in
	if verifyCompiled {
		if err := c.p.verifyWith(&in.verifyBuf); err != nil {
			return nil, err
		}
	}
	p, err := in.link(c.p, c.buf)
	*c = compiler{}
	in.freeCompiler = c
	return p, err
}

func (c *compiler) fail(format string, args ...any) {
	panic(&SyntaxError{Msg: fmt.Sprintf(format, args...), Offset: c.i})
}

func catch(err *error) {
	if r := recover(); r != nil {
		e, ok := r.(*SyntaxError)
		if !ok {
			panic(r)
		}
		*err = e
	}
}

// compileBody compiles a macro body, or a file or typed line.
func (in *Interp) compileBody(src string, smap SourceMap, m mode) (*Proto, error) {
	return in.newCompiler(src, smap, m).body()
}

func (c *compiler) body() (p *Proto, err error) {
	defer catch(&err)
	c.p.text = c.s
	if c.mode.literal {
		if at := c.skipBlanks(0); c.blockKeyword(at) != "" {
			c.literalBlock(at)
			return c.finish()
		}
		if c.keywordAt(c.skipBlanks(0)) == "" {
			c.literalLine()
			return c.finish()
		}
	}
	c.structured = c.mode.literal
	if word := c.statements(); word != "" {
		c.fail("unexpected /%s in outer block", strings.ToUpper(word))
	}
	if c.i < len(c.s) {
		c.fail("unmatched )")
	}
	return c.finish()
}

// literalLine compiles one command line without substitution or splitting.
func (c *compiler) literalLine() {
	start := c.skipBlanks(0)
	if start >= len(c.s) {
		return
	}
	c.stmt(start)
	line := c.s[start:]
	if strings.HasPrefix(line, "/(") {
		open := start + 1
		end := c.closingParen(open)
		if c.skipBlanks(end+1) < len(c.s) {
			c.fail("/( syntax error: found '%.20s' after the closing ')'.", c.s[c.skipBlanks(end+1):])
		}
		c.emitConst(c.literal(strings.Trim(c.s[open+1:end], " \t")))
		c.emit(opCmd, c.commandRef("@test"))
		return
	}
	if line[0] != '/' {
		c.emitConst(c.literal(line))
		c.emit(opSend, 0)
		return
	}
	end := 1
	for end < len(line) && line[end] != ' ' && line[end] != '\t' {
		end++
	}
	ref := c.commandRef(line[1:end])
	args := strings.TrimLeft(line[end:], " \t")
	if assigns(strings.ToLower(strings.TrimPrefix(line[1:end], "@"))) {
		args = bareName(args)
	}
	c.emitConst(c.literal(args))
	c.emit(opCmd, ref)
}

func (c *compiler) operand(a int) int32 {
	if a < minOperand || a > maxOperand {
		c.fail("body too large")
	}
	return int32(a)
}

func (c *compiler) emit(o op, a int32) int {
	c.p.code = append(c.p.code, word(o, c.operand(int(a))))
	return len(c.p.code) - 1
}

// emitWide emits an instruction with a second word.
func (c *compiler) emitWide(o op, a, b int32) int {
	at := c.emit(o, a)
	c.p.code = append(c.p.code, instr(b))
	return at
}

// setA changes the operand of the instruction at at.
func (c *compiler) setA(at, a int) { c.p.code[at] = word(c.p.code[at].op(), c.operand(a)) }

// patch makes the jump at instruction at go to the next instruction emitted.
func (c *compiler) patch(at int) { c.setA(at, len(c.p.code)-at-1) }

// str is the index of s in the string table.
func (c *compiler) str(s string) int32 {
	if c.strIdx != nil {
		if i, ok := c.strIdx[s]; ok && int(i) < len(c.p.strs) && c.p.strs[i] == s {
			return i
		}
	} else {
		for i, x := range c.p.strs {
			if x == s {
				return int32(i)
			}
		}
	}
	c.p.strs = append(c.p.strs, s)
	i := int32(len(c.p.strs) - 1)
	switch {
	case c.strIdx != nil:
		c.strIdx[s] = i
	case len(c.p.strs) > 16:
		c.strIdx = map[string]int32{}
		for k, x := range c.p.strs {
			c.strIdx[x] = int32(k)
		}
	}
	return i
}

func (c *compiler) emitConst(v Value) {
	switch {
	case v.kind == KString && v.ref == nil:
		c.emit(opStr, c.str(v.s))
	case v.kind == KInt && v.s == "" && v.n >= minOperand && v.n <= maxOperand:
		c.emit(opInt, int32(v.n))
	default:
		c.p.consts = append(c.p.consts, v)
		c.emit(opConst, int32(len(c.p.consts)-1))
	}
}

func (c *compiler) variable(name string) int32 {
	s := uint32(c.str(name))
	if c.varIdx != nil {
		if i, ok := c.varIdx[s]; ok {
			return i
		}
	} else {
		for i, n := range c.p.vars {
			if n == s {
				return int32(i)
			}
		}
	}
	c.p.vars = append(c.p.vars, s)
	i := int32(len(c.p.vars) - 1)
	switch {
	case c.varIdx != nil:
		c.varIdx[s] = i
	case len(c.p.vars) > 16:
		c.varIdx = map[uint32]int32{}
		for k, n := range c.p.vars {
			c.varIdx[n] = int32(k)
		}
	}
	return i
}

func (c *compiler) stmt(off int) {
	c.p.addStmt(off)
	c.emit(opStmt, int32(c.p.nstmt-1))
}

// ref encodes a name: a built-in's number if it is written as registered.
func (c *compiler) ref(name string, numbers map[string]int, flags uint32) uint32 {
	if n, ok := numbers[name]; ok {
		return uint32(n)<<refShift | flags | refNumbered
	}
	return uint32(c.str(name))<<refShift | flags
}

func (c *compiler) commandRef(name string) int32 {
	flags := uint32(0)
	for len(name) > 0 && strings.IndexByte("!@/", name[0]) >= 0 {
		// An extra slash is ignored, as in tf (LMAC-15).
		switch name[0] {
		case '!':
			flags |= refNegate
		case '@':
			flags |= refBuiltin
		}
		name = name[1:]
	}
	c.p.cmds = append(c.p.cmds, c.ref(name, commandNumber, flags))
	return int32(len(c.p.cmds) - 1)
}

func (c *compiler) skipBlanks(i int) int {
	for i < len(c.s) && (c.s[i] == ' ' || c.s[i] == '\t') {
		i++
	}
	return i
}

var keywords = []string{"if", "while", "then", "do", "elseif", "else", "endif", "done"}

// keywordAt returns the control keyword written at i, or "" (LCTL-1).
func (c *compiler) keywordAt(i int) string {
	s := c.s
	if i >= len(s) || s[i] != '/' {
		return ""
	}
	j := i + 1
	for j < len(s) && isAlpha(s[j]) {
		j++
	}
	// /if and /while need a blank before "(" (LCTL-2).
	if j < len(s) && s[j] == '(' {
		if w := s[i+1 : j]; strings.EqualFold(w, "if") || strings.EqualFold(w, "while") {
			return ""
		}
	}
	if j < len(s) {
		switch s[j] {
		case ' ', '\t', '(', ')':
		case '%':
			if j+1 >= len(s) || s[j+1] != ';' && s[j+1] != '|' {
				return ""
			}
		default:
			return ""
		}
	}
	word := s[i+1 : j]
	for _, k := range keywords {
		if strings.EqualFold(word, k) {
			return k
		}
	}
	return ""
}

// separator reports %; (also written %\) or %| at i.
func (c *compiler) separator(i int) byte {
	if (!c.mode.literal || c.structured) && i+1 < len(c.s) && c.s[i] == '%' && (c.s[i+1] == ';' || c.s[i+1] == '|' || c.s[i+1] == '\\') {
		if c.s[i+1] == '|' {
			return '|'
		}
		return ';'
	}
	return 0
}

// atEnd reports the end of the current statement list.
func (c *compiler) atEnd(i int) bool {
	return i >= len(c.s) || c.capt > 0 && c.s[i] == ')'
}

// statements compiles statements until the end of the list or a keyword that
// closes a block, which is consumed and returned.
func (c *compiler) statements() string {
	pipes := 0
	pendingPipe := false
	for {
		c.i = c.skipBlanks(c.i)
		if c.atEnd(c.i) {
			if pendingPipe {
				c.fail("'%%|' must be followed by another command.")
			}
			return ""
		}
		start := c.i
		kw := c.keywordAt(c.i)
		if kw == "" {
			kw = c.blockKeyword(c.i)
		}
		switch kw {
		case "catch", "endtry":
			if pendingPipe {
				c.fail("'%%|' must be followed by another command.")
			}
			_, c.i, _ = c.markerAt(c.i)
			return kw
		case "then", "do", "elseif", "else", "endif", "done":
			if pendingPipe {
				c.fail("'%%|' must be followed by another command.")
			}
			c.i += 1 + len(kw)
			return kw
		}
		if sep := c.separator(c.i); sep == ';' {
			// An empty statement sends an empty line (LEX-18).
			c.stmt(start)
			c.emitConst(Str(""))
			c.emit(opSend, 0)
			c.i += 2
			continue
		} else if sep == '|' {
			c.fail("Piping output of a server command is not allowed.")
		}
		mark := len(c.p.code)
		isCommand := c.s[c.i] == '/'
		if pendingPipe && !isCommand {
			c.fail("Piping input to a server command is not allowed.")
		}
		special := ""
		switch kw {
		case "try":
			c.tryStatement()
			special = kw
		case "foreach":
			c.foreachStatement(start)
			special = kw
		case "if":
			c.ifStatement(start)
			special = kw
		case "while":
			c.whileStatement(start)
			special = kw
		default:
			special = c.simple(start)
		}
		if kw != "" {
			c.i = c.skipBlanks(c.i)
			if !c.atEnd(c.i) && c.separator(c.i) == 0 {
				end := "endif"
				switch kw {
				case "while", "foreach":
					end = "done"
				case "try":
					end = "endtry"
				}
				c.fail("macro syntax error: expected end of statement after /%s, found '%.20s'.  (Possibly missing '%%;')", end, c.s[c.i:])
			}
		}
		switch c.separator(c.i) {
		case '|':
			if !isCommand {
				c.fail("Piping output of a server command is not allowed.")
			}
			if special != "" {
				c.fail("Piping output of a special command is not allowed.\nmacro syntax error: expected end of statement, found '%%'.")
			}
			c.i += 2
			if !pendingPipe {
				c.insert(mark, word(opPipeBegin, 0))
				pipes++
			} else {
				c.insert(mark, word(opPipeNext, 0))
			}
			pendingPipe = true
			continue
		case ';':
			c.i += 2
		}
		if pendingPipe {
			c.insert(mark, word(opPipeLast, 0))
			c.emit(opPipeEnd, 0)
			pendingPipe = false
		}
	}
}

// insert places an instruction before the code of the last statement. Only a
// statement's own code follows, and its jumps are relative.
func (c *compiler) insert(at int, in instr) {
	c.shiftBlocks(at)
	c.p.code = append(c.p.code, 0)
	copy(c.p.code[at+1:], c.p.code[at:])
	c.p.code[at] = in
}

// block expects one of the closing words.
func (c *compiler) block(want string, closers ...string) string {
	got := c.statements()
	for _, w := range closers {
		if got == w {
			return got
		}
	}
	if got == "" {
		c.fail("macro syntax error: expected /%s, found end of body.", want)
	}
	c.fail("unexpected /%s in %s block", strings.ToUpper(got), strings.ToUpper(want))
	return ""
}

// condition compiles a (expression) or a statement list followed by opener.
// It returns the index of the jump to patch for a false condition.
func (c *compiler) condition(word, opener string, warnName string) int {
	c.i = c.skipBlanks(c.i)
	if c.i < len(c.s) && c.s[c.i] == '(' {
		c.i++
		c.parenExpression()
		jump := c.emit(opCondFalse, 0)
		c.i = c.skipBlanks(c.i)
		if kw := c.keywordAt(c.i); kw == "then" || kw == "do" {
			c.fail("unexpected /%s in %s body", strings.ToUpper(kw), word2(warnName))
		}
		c.blankWarning(warnName)
		return jump
	}
	got := c.statements()
	if got != opener {
		if got == "" {
			c.fail("macro syntax error: expected /%s, found end of body.", opener)
		}
		c.fail("unexpected /%s in %s block\nmacro syntax error: expected /%s, found end of body.", strings.ToUpper(got), strings.ToUpper(word), opener)
	}
	return c.emit(opStatFalse, 0)
}

// word2 is the statement a condition belongs to.
func word2(name string) string {
	if name == "WHILE" {
		return name
	}
	return "IF"
}

// blankWarning is LCTL-7.
func (c *compiler) blankWarning(name string) {
	if c.separator(c.skipBlanks(c.i)) == ';' {
		c.p.warns = append(c.p.warns, fmt.Sprintf("Warning: \"%%;\" following \"/%s%s\" sends blank line to server, which is probably not what was intended.",
			name, map[string]string{"IF": " (...)", "WHILE": " (...)", "ELSEIF": " (...)"}[name]))
	}
}

func (c *compiler) ifStatement(start int) {
	c.stmt(start)
	c.i += len("/if")
	falseJump := c.condition("if", "then", "IF")
	var ends []int
	for {
		got := c.block("endif", "elseif", "else", "endif")
		switch got {
		case "elseif":
			ends = append(ends, c.emit(opJump, 0))
			c.patch(falseJump)
			c.stmt(c.i - len("/elseif"))
			falseJump = c.condition("elseif", "then", "ELSEIF")
			continue
		case "else":
			ends = append(ends, c.emit(opJump, 0))
			c.patch(falseJump)
			c.blankWarning("ELSE")
			c.block("endif", "endif")
		default: // endif without else
			ends = append(ends, c.emit(opJump, 0))
			c.patch(falseJump)
		}
		break
	}
	for _, j := range ends {
		c.patch(j)
	}
	c.emit(opMark, 0)
}

func (c *compiler) whileStatement(start int) {
	top := len(c.p.code)
	c.stmt(start)
	c.i += len("/while")
	falseJump := c.condition("while", "do", "WHILE")
	loop := len(c.p.loops)
	c.p.loops = append(c.p.loops, 0)
	c.loops = append(c.loops, loop)
	c.block("done", "done")
	c.loops = c.loops[:len(c.loops)-1]
	back := c.emit(opJump, 0)
	c.setA(back, top-back-1)
	c.patch(falseJump)
	c.p.loops[loop] = len(c.p.code)
	c.emit(opMark, 1)
}

// simple compiles a command or a line to send. It returns the command name if
// its output may not be piped.
func (c *compiler) simple(start int) (special string) {
	c.stmt(start)
	s := c.s
	if s[c.i] != '/' {
		c.template(tmplStatement)
		c.emit(opSend, 0)
		return ""
	}
	if c.i+1 < len(s) && s[c.i+1] == '(' {
		c.exprStatement()
		return "test"
	}
	// A literal name is bound to its cell now.
	j := c.i + 1
	for j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != '%' && s[j] != '$' && s[j] != '\\' && !c.atEnd(j) {
		j++
	}
	static := c.atEnd(j) || s[j] == ' ' || s[j] == '\t' || c.separator(j) != 0 || c.mode.literal
	if !static {
		c.template(tmplStatement)
		c.emit(opCmdDyn, 0)
		return ""
	}
	name := s[c.i+1 : j]
	c.i = c.skipBlanks(j)
	lower := strings.ToLower(name)
	switch lower {
	case "let", "set", "setenv", "test", "return", "result":
		special = lower
		if c.capt > 0 && (lower == "return" || lower == "result") {
			c.fail("/%s may be called only directly from a macro, not in $() command substitution.\nunmatched (", strings.ToUpper(lower))
		}
	}
	if lower == "break" {
		mark := len(c.p.code)
		c.template(tmplStatement)
		if len(c.p.code) == mark+1 && c.p.code[mark].op() == opStr {
			// A count that is written out is checked before anything runs.
			arg := strings.TrimSpace(c.p.strs[c.p.code[mark].a()])
			if n, err := strconv.Atoi(arg); arg != "" && (err != nil || n < 1) {
				c.fail("/BREAK syntax error: expected positive integer, found '%s'.", arg)
			}
		}
		site := breakSite{}
		for k := len(c.loops) - 1; k >= 0; k-- {
			site.loops = append(site.loops, c.loops[k])
		}
		c.p.breaks = append(c.p.breaks, site)
		c.emit(opBreak, int32(len(c.p.breaks)-1))
		return "break"
	}
	ref := c.commandRef(name)
	if (lower == "set" || lower == "let") && c.inlineSet(ref, lower == "let") {
		return special
	}
	mark, at := len(c.p.code), c.i
	c.trimEnd = assigns(lower)
	c.template(tmplStatement)
	c.trimEnd = false
	if lower == "shift" && !c.mode.literal && len(c.p.code) == mark+1 && c.p.code[mark].op() == opStr && c.p.strs[c.p.code[mark].a()] == "" {
		c.p.code = c.p.code[:mark]
		c.emit(opShift, ref)
		return special
	}
	if kind, ok := testKinds[lower]; ok && c.inlineTest(ref, kind, mark, at) {
		return special
	}
	c.emit(opCmd, ref)
	return special
}

// assigns reports a command for which "name " sets name to nothing: written
// blanks at the end of its text are not one of them (tf trims them).
func assigns(name string) bool {
	return name == "set" || name == "let" || name == "setenv"
}

// bareName is args without its trailing blanks when it is only a name; blanks
// at the end of a value are part of it.
func bareName(args string) string {
	if t := strings.TrimRight(args, " \t"); !strings.ContainsAny(t, "= \t") {
		return t
	}
	return args
}

// inlineSet compiles "/set name=value" and /let when the name is written out,
// so that running it neither parses the line nor looks the name up.
func (c *compiler) inlineSet(ref int32, local bool) bool {
	if c.mode.literal {
		return false
	}
	eq := c.i
	for eq < len(c.s) && isIdent(c.s[eq]) {
		eq++
	}
	name := c.s[c.i:eq]
	if eq >= len(c.s) || c.s[eq] != '=' || !validName(name) || selectorName(name) {
		return false
	}
	start := c.i
	guard := c.emitWide(opGuard, ref, 0)
	c.i = eq + 1
	c.template(tmplStatement)
	after := c.i
	set := opSetVar
	if local {
		set = opSetLocal
	}
	c.emit(set, c.variable(name))
	over := c.emit(opJump, 0)
	c.p.code[guard+1] = instr(len(c.p.code) - guard - 2)
	// The general command, for a host that replaces the built-in.
	nwarn := len(c.p.warns)
	c.i = start
	c.template(tmplStatement)
	c.p.warns = c.p.warns[:nwarn]
	c.emit(opCmd, ref)
	c.patch(over)
	c.i = after
	return true
}

const (
	testValue = iota
	testReturn
	testResult
)

var testKinds = map[string]int32{"test": testValue, "return": testReturn, "result": testResult}

// inlineTest compiles the argument of /test, /return or /result into the body
// when it is fixed text, so that running it parses and allocates nothing. The
// general command stays behind a guard, for a host that replaces the built-in.
// Text that does not compile is left to the command, which reports it.
func (c *compiler) inlineTest(ref, kind int32, mark, at int) (ok bool) {
	if len(c.p.code) != mark+1 || c.p.code[mark].op() != opStr {
		return false
	}
	arg := c.p.code[mark]
	text := c.p.strs[arg.a()]
	end := at + len(text)
	if text == "" || end > len(c.s) || c.s[at:end] != text {
		return false
	}
	c.p.code = c.p.code[:mark]
	guard := c.emitWide(opGuard, ref, 0)
	// The expression is compiled by this compiler, set up for it.
	body := *c
	defer func() {
		if r := recover(); r != nil {
			if _, syntax := r.(*SyntaxError); !syntax {
				panic(r)
			}
			body.strIdx, body.varIdx = c.strIdx, c.varIdx
			*c = body
			c.p.code = append(c.p.code[:mark], arg)
			ok = false
		}
	}()
	e := c
	*e = compiler{in: c.in, buf: c.buf, s: c.s[:end], i: at, mode: mode{backslash: true}, p: c.p, strIdx: c.strIdx, varIdx: c.varIdx}
	e.blanks()
	if e.i >= len(e.s) {
		e.fail("empty")
	}
	e.comma()
	e.blanks()
	if e.i < len(e.s) {
		e.expected("end of expression")
	}
	// A wrong argument count fails this statement only, as a syntax error does.
	if msg := badArity(c.p.code[guard+2:], func(i int) *Function {
		x := c.p.calls[i]
		if x&refNumbered == 0 {
			return c.in.funcs[c.p.strs[x>>refShift]]
		}
		return c.in.fnSlots[x>>refShift]
	}); msg != "" {
		e.fail("%s", msg)
	}
	e.emit(opDeref, 0)
	e.emit(opTest, kind)
	body.strIdx, body.varIdx = c.strIdx, c.varIdx
	*c = body
	over := c.emit(opJump, 0)
	c.p.code[guard+1] = instr(len(c.p.code) - guard - 2)
	c.p.code = append(c.p.code, arg)
	c.emit(opCmd, ref)
	// opCmd is the last instruction of the statement.
	c.patch(over)
	return true
}

type tmplKind uint8

const (
	tmplStatement tmplKind = iota // ends at %; %| or the end of the list
	tmplWord                      // unbraced default: also ends at a blank
	tmplBrace                     // braced default: ends at }
)

// parts collects the pieces of one substituted string. A literal piece that is
// one run of the source is a slice of it, not a copy.
type parts struct {
	c    *compiler
	lit  string
	keep int // length of lit that trailing-blank trimming may not remove
	n    int
}

func (p *parts) add(s string) {
	if p.c.attrs != nil {
		// Each run stays a slice of the source, so that it can be placed.
		p.flush()
	}
	if p.lit == "" {
		p.lit = s
		return
	}
	p.lit += s
}

// literal is a run of the text as a value: with the attributes of its place in
// attributed source.
func (c *compiler) literal(lit string) Value {
	if c.attrs == nil {
		return Str(lit)
	}
	at := int(uintptr(unsafe.Pointer(unsafe.StringData(lit))) - uintptr(unsafe.Pointer(unsafe.StringData(c.s))))
	if at < 0 || at+len(lit) > len(c.s) {
		return Str(lit)
	}
	return styled(lit, cutSpans(c.attrs, at, at+len(lit)))
}

func (p *parts) flush() {
	if p.lit != "" {
		p.c.emitConst(p.c.literal(p.lit))
		p.lit = ""
		p.n++
	}
	p.keep = 0
}

// escaped adds text that is never trimmed.
func (p *parts) escaped(s string) {
	p.add(s)
	p.keep = len(p.lit)
}

func (p *parts) end() {
	if p.n == 0 && p.lit == "" {
		p.c.emitConst(Str(""))
		return
	}
	p.flush()
	if p.n > 1 {
		p.c.emit(opConcat, int32(p.n))
	}
}

// ordinary returns the end of the run of bytes from c.i that stand for
// themselves; the byte at c.i is one.
func (c *compiler) ordinary(kind tmplKind) int {
	s := c.s
	j := c.i + 1
	for ; j < len(s); j++ {
		switch s[j] {
		case '%':
			return j
		case '$', '\\':
			if !c.mode.literal {
				return j
			}
		case ')':
			if c.capt > 0 && kind != tmplBrace {
				return j
			}
		case '}':
			if kind == tmplBrace {
				return j
			}
		case ' ', '\t':
			if kind == tmplWord {
				return j
			}
		}
	}
	return j
}

// template compiles text with substitutions; it leaves one value on the stack.
func (c *compiler) template(kind tmplKind) {
	p := parts{c: c}
	s := c.s
	trimEnd := c.trimEnd && kind == tmplStatement
	c.trimEnd = false
	for c.i < len(s) {
		if kind == tmplBrace {
			if s[c.i] == '}' {
				break
			}
		} else {
			if c.separator(c.i) != 0 || c.capt > 0 && s[c.i] == ')' {
				// Blanks before a separator or the end of $() are dropped.
				t := len(p.lit)
				for t > p.keep && (p.lit[t-1] == ' ' || p.lit[t-1] == '\t') {
					t--
				}
				p.lit = p.lit[:t]
				break
			}
		}
		ch := s[c.i]
		if kind == tmplWord && (ch == ' ' || ch == '\t') {
			break
		}
		if !c.mode.literal {
			switch ch {
			case '%':
				c.percent(&p)
				continue
			case '$':
				c.dollar(&p)
				continue
			case '\\':
				c.backslash(&p)
				continue
			}
		}
		j := c.ordinary(kind)
		p.add(s[c.i:j])
		c.i = j
	}
	if trimEnd && c.i >= len(s) && p.n == 0 && p.keep == 0 {
		p.lit = bareName(p.lit)
	}
	p.end()
}

func (c *compiler) backslash(p *parts) {
	s := c.s
	if !c.mode.backslash || c.i+1 >= len(s) {
		p.escaped("\\")
		c.i++
		return
	}
	c.i++
	if isDigit(s[c.i]) {
		j := c.i
		for j < len(s) && isDigit(s[j]) && j-c.i < 7 {
			j++
		}
		n, _ := strconv.Atoi(s[c.i:j])
		p.escaped(charString(int64(n)))
		c.i = j
		return
	}
	_, size := utf8.DecodeRuneInString(s[c.i:])
	p.escaped(s[c.i : c.i+size])
	c.i += size
}

func charString(n int64) string {
	switch {
	case n <= 0 || n > utf8.MaxRune:
		return ""
	case n < 256:
		return string([]byte{byte(n)})
	}
	return string(rune(n))
}

// run returns the number of ch repeated at i.
func (c *compiler) run(ch byte) int {
	n := 0
	for c.i+n < len(c.s) && c.s[c.i+n] == ch {
		n++
	}
	return n
}

func (c *compiler) percent(p *parts) {
	s := c.s
	if n := c.run('%'); n > 1 { // SUB-17
		p.escaped(s[c.i : c.i+n-1])
		c.i += n
		return
	}
	c.i++
	if c.i >= len(s) || s[c.i] == ' ' || s[c.i] == '\t' {
		p.add("%") // SUB-11
		return
	}
	ch := s[c.i]
	switch {
	case ch == '{':
		p.flush()
		c.i++
		c.braced()
		p.n++
	case ch == '?':
		p.flush()
		c.emit(opStatus, 0)
		c.i++
		p.n++
	case ch == '#':
		p.flush()
		c.selectorCode(selector{kind: selCount})
		c.i++
		p.n++
	case isIdent(ch) || ch == '*' || ch == '-':
		p.flush()
		c.value(true)
		p.n++
	}
	// Before other punctuation the % is dropped.
}

// value compiles an unbraced selector or variable at c.i, with its default.
func (c *compiler) value(defaults bool) {
	c.operandSelector()
	if defaults && c.i < len(c.s) && c.s[c.i] == '-' {
		c.i++
		jump := c.emit(opJumpEmpty, 0)
		c.template(tmplWord)
		c.patch(jump)
	}
}

// operandSelector reads a selector or variable name and pushes its value.
func (c *compiler) operandSelector() {
	s := c.s
	number := func() (int, bool) {
		j := c.i
		for j < len(s) && isDigit(s[j]) {
			j++
		}
		if j == c.i {
			return 0, false
		}
		n, err := strconv.Atoi(s[c.i:j])
		if err != nil {
			n = 1 << 30
		}
		c.i = j
		return n, true
	}
	switch {
	case c.i >= len(s):
		c.fail("unmatched { or illegal character '%%'")
	case s[c.i] == '*':
		c.i++
		c.selectorCode(selector{kind: selStar})
		return
	case s[c.i] == '#':
		c.i++
		c.selectorCode(selector{kind: selCount})
		return
	case s[c.i] == '?':
		c.i++
		c.emit(opStatus, 0)
		return
	case s[c.i] == '-':
		c.i++
		if n, ok := number(); ok && n > 0 {
			c.selectorCode(selector{kind: selFrom, n: n})
			return
		}
		if c.i < len(s) && s[c.i] == 'L' {
			c.i++
			n, ok := number()
			if !ok {
				n = 1
			}
			c.selectorCode(selector{kind: selButLst, n: n})
			return
		}
		c.fail("illegal character '-' in substitution")
	case isDigit(s[c.i]):
		n, _ := number()
		if n == 0 {
			c.selectorCode(selector{kind: selName})
		} else {
			c.selectorCode(selector{kind: selArg, n: n})
		}
		return
	case s[c.i] == 'P' && c.i+1 < len(s) && isDigit(s[c.i+1]):
		c.i++
		n, _ := number()
		c.selectorCode(selector{kind: selCap, n: n})
		return
	case s[c.i] == 'L' && c.i+1 < len(s) && isDigit(s[c.i+1]):
		c.i++
		n, _ := number()
		c.selectorCode(selector{kind: selLast, n: n})
		return
	}
	j := c.i
	for j < len(s) && isIdent(s[j]) {
		j++
	}
	name := s[c.i:j]
	if name == "" {
		c.fail("unmatched { or illegal character '%%'")
	}
	c.i = j
	switch name {
	case "L":
		c.selectorCode(selector{kind: selLast, n: 1})
	case "R":
		c.selectorCode(selector{kind: selRandom})
	case "PL":
		c.selectorCode(selector{kind: selCapL})
	case "PR":
		c.selectorCode(selector{kind: selCapR})
	default:
		c.emit(opVar, c.variable(name))
	}
}

func (c *compiler) selectorCode(sel selector) {
	c.emit(opSel, sel.pack())
}

// braced compiles {selector} or {selector-default}, after the brace.
func (c *compiler) braced() {
	if c.i < len(c.s) && c.s[c.i] == '}' {
		c.i++
		c.emitConst(Str("")) // %{} is nothing
		return
	}
	c.operandSelector()
	s := c.s
	if c.i < len(s) && s[c.i] == '-' {
		c.i++
		jump := c.emit(opJumpEmpty, 0)
		saved := c.mode.literal
		c.mode.literal = false
		c.template(tmplBrace)
		c.mode.literal = saved
		c.patch(jump)
	}
	if c.i >= len(s) || s[c.i] != '}' {
		c.fail("unmatched { or illegal character '%%'")
	}
	c.i++
}

func (c *compiler) dollar(p *parts) {
	s := c.s
	if n := c.run('$'); n > 1 {
		p.escaped(s[c.i : c.i+n-1])
		c.i += n
		return
	}
	var next byte
	if c.i+1 < len(s) {
		next = s[c.i+1]
	}
	switch next {
	case '[':
		p.flush()
		c.i += 2
		c.bracketExpression()
		p.n++
	case '(':
		p.flush()
		c.i += 2
		c.capture()
		p.n++
	case '{':
		p.flush()
		c.i += 2
		c.bodyOf()
		p.n++
	default:
		// $name is the body of macro name, up to a blank (SUB-18).
		j := c.i + 1
		for j < len(s) && s[j] != ' ' && s[j] != '\t' && !c.atEnd(j) && c.separator(j) == 0 {
			j++
		}
		p.flush()
		c.emit(opBodyOf, c.str(s[c.i+1:j]))
		c.i = j
		p.n++
	}
}

func (c *compiler) capture() {
	c.emit(opCaptureBegin, 0)
	loops, structured := c.loops, c.structured
	c.loops = nil
	c.capt++
	word := c.statements()
	if word != "" {
		c.fail("unexpected /%s in $() block", strings.ToUpper(word))
	}
	c.capt--
	c.loops, c.structured = loops, structured
	if c.i >= len(c.s) {
		c.fail("unmatched (")
	}
	c.i++
	c.emit(opCaptureEnd, 0)
}

func (c *compiler) bodyOf() {
	end := strings.IndexByte(c.s[c.i:], '}')
	if end < 0 {
		c.fail("unmatched ${")
	}
	name := c.s[c.i : c.i+end]
	c.i += end + 1
	c.emit(opBodyOf, c.str(name))
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func isIdent(c byte) bool { return isAlpha(c) || isDigit(c) }

// closingParen finds the ")" matching the "(" at open (ENH-24). Parentheses in
// strings do not count. The statement may not end first; a separator inside
// "$(...)" or "$[...]" does not end it (LEX-19, LEX-20).
func (c *compiler) closingParen(open int) int {
	depth := 0
	var quote byte
	for i := open; i < len(c.s); i++ {
		switch b := c.s[i]; {
		case b == '\\' || b == '%' && i+1 < len(c.s) && c.s[i+1] == '%':
			i++
		case c.separator(i) != 0:
			c.fail("/( syntax error: unmatched '('.")
		case b == '$' && i+1 < len(c.s) && (c.s[i+1] == '(' || c.s[i+1] == '['):
			i = c.substitutionEnd(i + 1)
		case quote != 0:
			if b == quote {
				quote = 0
			}
		case b == '"' || b == '\'' || b == '`':
			quote = b
		case b == '(':
			depth++
		case b == ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	c.fail("/( syntax error: unmatched '('.")
	return 0
}

// substitutionEnd is the end of the "$(" or "$[" whose bracket is at i, or the
// end of the text; the substitution reports what is wrong inside.
func (c *compiler) substitutionEnd(i int) int {
	open, shut, depth := c.s[i], byte(')'), 0
	if open == '[' {
		shut = ']'
	}
	for ; i < len(c.s); i++ {
		switch c.s[i] {
		case '\\':
			i++
		case open:
			depth++
		case shut:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(c.s)
}

// exprStatement compiles "/( expressions )": /test of what the parentheses
// enclose, substituted and run as that is.
func (c *compiler) exprStatement() {
	open := c.i + 1
	end := c.closingParen(open)
	s, capt := c.s, c.capt
	last := end
	for last > open+1 && (s[last-1] == ' ' || s[last-1] == '\t') {
		last--
	}
	c.s, c.capt = s[:last], 0
	c.i = c.skipBlanks(open + 1)
	ref := c.commandRef("@test")
	mark, at := len(c.p.code), c.i
	c.template(tmplStatement)
	if !c.inlineTest(ref, testValue, mark, at) {
		c.emit(opCmd, ref)
	}
	c.s, c.capt = s, capt
	c.i = c.skipBlanks(end + 1)
	if !c.atEnd(c.i) && c.separator(c.i) == 0 {
		c.fail("/( syntax error: found '%.20s' after the closing ')'.", c.s[c.i:])
	}
}
