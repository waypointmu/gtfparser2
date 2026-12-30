package lang

// Compiled bundles (docs/specification/core/32-compiled-bundles.md, CB). A compiled
// file of a bundle holds its logical lines, joined and without comments, and
// the code of every macro body that a /def on one of them writes out. Lines
// are run as lines from source are. Nothing shows that stored code is that of
// its body's text, so bodies are compiled from the text, unless the host
// vouched for the bundle (MountVouchedBundle; CB-11). Positions are numbers
// into a table that only the symbol file has (symbols.go).

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
)

// InstructionSet numbers the stored form of code: the opcodes, their
// operands, the permanent numbers of built-ins and what the compiler means by
// them. It changes whenever code already built would run differently, and an
// engine runs only its own (CB-06).
const InstructionSet = 2

const (
	compiledVersion = 1
	// maxBodyStack is how deep the value stack of stored code may go: each
	// argument of a call and each part of a joined text takes one, and a
	// table written out in a map_new() has two for every key. Code that needs
	// more is left as text by Compile.
	maxBodyStack = 256
	// maxBodyNest bounds guards, captures and the loops of one /break.
	maxBodyNest  = 64
	maxBodyCode  = 1 << 20
	maxPositions = 1 << 22

	// The mode bodies are compiled in: %backslash as it is by default.
	precompiledBackslash = true
)

var errCompiled = errors.New("invalid compiled code")

// preLine is a logical line of a compiled file. Positions are numbers into the
// file's table, from 0.
type preLine struct {
	text       string
	segs       []Segment // Line holds a position number
	start, end int
	incomplete bool
	warns      []preWarn
	notes      []string
	silent     int8 // as lineReader.silent: a ";;; /load -s" line before this one
}

type preWarn struct {
	at  int
	msg string
}

// preBody is the stored code of one macro body.
type preBody struct {
	line, off, n int // the body is this part of a line's text
	stripped     bool
	code         []byte
}

type preFile struct {
	lines  []preLine
	tail   []preWarn // warnings after the last line
	bodies []preBody
	npos   int
}

// precode is a body's code, decoded and checked.
type precode struct {
	body     string
	code     *Code
	stripped bool
}

// The writer and reader of the stored form.

type cwriter struct{ b []byte }

func (w *cwriter) num(n int)     { w.b = binary.AppendUvarint(w.b, uint64(n)) }
func (w *cwriter) int64(n int64) { w.b = binary.AppendVarint(w.b, n) }
func (w *cwriter) str(s string)  { w.num(len(s)); w.b = append(w.b, s...) }
func (w *cwriter) flag(v bool) {
	if v {
		w.b = append(w.b, 1)
	} else {
		w.b = append(w.b, 0)
	}
}

type creader struct {
	b   []byte
	bad bool
}

func (r *creader) fail() { r.bad, r.b = true, nil }

// num reads a number no larger than limit.
func (r *creader) num(limit int) int {
	v, n := binary.Uvarint(r.b)
	if n <= 0 || v > uint64(limit) {
		r.fail()
		return 0
	}
	r.b = r.b[n:]
	return int(v)
}

func (r *creader) int64() int64 {
	v, n := binary.Varint(r.b)
	if n <= 0 {
		r.fail()
		return 0
	}
	r.b = r.b[n:]
	return v
}

// count reads how many things follow, each at least one byte.
func (r *creader) count() int { return r.num(len(r.b)) }

func (r *creader) bytes() []byte {
	n := r.count()
	if n > len(r.b) {
		r.fail()
		return nil
	}
	p := r.b[:n]
	r.b = r.b[n:]
	return p
}

func (r *creader) str() string { return string(r.bytes()) }
func (r *creader) flag() bool  { return r.num(1) == 1 }

// encodeCode stores code that strictVerify accepts.
func encodeCode(c *Code) []byte {
	var w cwriter
	w.num(len(c.code))
	for pc := 0; pc < len(c.code); pc++ {
		i := c.code[pc]
		o := i.op().plain()
		w.num(int(uint32(word(o, i.a()))))
		if o.wide() {
			pc++
			w.num(int(uint32(c.code[pc])))
		}
	}
	w.num(len(c.strs))
	for _, s := range c.strs {
		w.str(s)
	}
	w.num(len(c.consts))
	for _, v := range c.consts {
		w.num(int(v.kind))
		w.int64(v.n)
		w.int64(int64(v.frac))
		w.str(v.s)
	}
	for _, list := range [][]uint32{c.vars, c.cmds, c.calls} {
		w.num(len(list))
		for _, n := range list {
			w.num(int(n))
		}
	}
	w.num(len(c.breaks))
	for _, s := range c.breaks {
		w.num(len(s.loops))
		for _, l := range s.loops {
			w.num(l)
		}
	}
	w.num(len(c.loops))
	for _, l := range c.loops {
		w.num(l)
	}
	w.num(c.nstmt)
	for i := range c.nstmt {
		w.num(c.stmtOff(i))
	}
	return w.b
}

// decodeCode reads stored code and checks that it is safe to run.
func decodeCode(data []byte) (*Code, error) {
	r := creader{b: data}
	c := &Code{}
	n := r.num(min(maxBodyCode, len(data)))
	for len(c.code) < n && !r.bad {
		i := instr(r.num(1<<32 - 1))
		c.code = append(c.code, i)
		if i.op().wide() {
			c.code = append(c.code, instr(r.num(1<<32-1)))
		}
	}
	if len(c.code) != n {
		return nil, errCompiled
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		c.strs = append(c.strs, r.str())
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		v := Value{kind: Kind(r.num(int(KFloat)))}
		v.n = r.int64()
		f := r.int64()
		v.s = r.str()
		if f <= -usec || f >= usec || v.kind == KString {
			return nil, errCompiled
		}
		v.frac = int32(f)
		c.consts = append(c.consts, v)
	}
	for _, list := range []*[]uint32{&c.vars, &c.cmds, &c.calls} {
		for k := r.count(); k > 0 && !r.bad; k-- {
			*list = append(*list, uint32(r.num(1<<32-1)))
		}
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		var s breakSite
		for j := r.count(); j > 0 && !r.bad; j-- {
			s.loops = append(s.loops, r.num(maxBodyCode))
		}
		c.breaks = append(c.breaks, s)
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		c.loops = append(c.loops, r.num(maxBodyCode))
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		c.addStmt(r.num(MaxStoredText))
	}
	if r.bad || len(r.b) != 0 {
		return nil, errCompiled
	}
	if err := c.strictVerify(); err != nil {
		return nil, err
	}
	return c, nil
}

// MaxStoredText bounds the text of one line or body.
const MaxStoredText = 4 << 20

// storable reports code of only the instructions that stored code may have.
// Pipes, /try and /foreach are left as text: their state is more than the
// check below follows.
func (c *Code) storable() bool {
	if len(c.blocks) != 0 {
		return false
	}
	for pc := 0; pc < len(c.code); pc++ {
		switch o := c.code[pc].op().plain(); {
		case o >= opPipeBegin && o <= opPipeEnd, o >= opTry && o <= opForBack, o >= opRefCompare:
			return false
		case o.wide():
			pc++
		}
	}
	return true
}

// vstate is what is known before an instruction on every way to it.
type vstate struct {
	reached bool
	depth   uint16
	capture uint8
	refs    refSet // the depths whose value may be a variable reference
	guards  string // the guarded commands entered, one byte each
}

// refSet is a set of depths of the value stack.
type refSet [(maxBodyStack + 63) / 64]uint64

func (r *refSet) add(i int) { r[i/64] |= 1 << (i % 64) }

// cut removes the depths from n up and reports whether there was one.
func (r *refSet) cut(n int) bool {
	had := false
	for i := range r {
		keep := uint64(1)<<min(max(n-i*64, 0), 64) - 1
		had = had || r[i]&^keep != 0
		r[i] &= keep
	}
	return had
}

func (r *refSet) union(o refSet) {
	for i := range r {
		r[i] |= o[i]
	}
}

func (r refSet) within(o refSet) bool {
	for i := range r {
		if r[i]&^o[i] != 0 {
			return false
		}
	}
	return true
}

const (
	guardSet = iota + 1
	guardLet
	guardTest
	guardReturn
	guardResult
	guardOther
)

func (c *Code) commandName(i int) string {
	e := c.cmds[i]
	if n := int(e >> refShift); e&refNumbered != 0 {
		return commandNumbers[n]
	} else {
		return c.strs[n]
	}
}

func guardKind(name string) byte {
	switch strings.ToLower(name) {
	case "set":
		return guardSet
	case "let":
		return guardLet
	case "test":
		return guardTest
	case "return":
		return guardReturn
	case "result":
		return guardResult
	}
	return guardOther
}

// strictVerify checks code that came from a file, which need not be anything
// a compiler made. Beyond what verify checks of the compiler's own output:
// only known instructions; every operand in range, also where not reached; a
// variable reference never goes where a value is wanted; the assigning
// shortcuts only behind the guard of their command; no jump back but to a
// statement, where a run can be interrupted; and nothing left on the stack.
func (c *Code) strictVerify() error {
	n := len(c.code)
	if n > maxBodyCode || !c.storable() {
		return errCompiled
	}
	for _, list := range [][]uint32{c.cmds, c.calls} {
		calls := len(c.calls) > 0 && len(list) > 0 && &list[0] == &c.calls[0]
		for _, e := range list {
			limit := len(c.strs)
			if e&refNumbered != 0 {
				limit = len(commandNumbers)
				if calls {
					limit = len(functionNumbers)
				}
			}
			if int(e>>refShift) >= limit {
				return errCompiled
			}
		}
	}
	for _, i := range c.vars {
		if int(i) >= len(c.strs) || !identifier(c.strs[i]) {
			return errCompiled
		}
	}
	boundary := make([]bool, n+1)
	boundary[n] = true
	for pc := 0; pc < n; pc++ {
		boundary[pc] = true
		o, a := c.code[pc].op(), int(c.code[pc].a())
		below := func(length int) bool { return a >= 0 && a < length }
		ok := true
		switch o {
		case opStmt:
			ok = below(c.nstmt)
		case opMark:
			ok = below(len(blockEnds))
		case opStr, opBodyOf, opWarnPercent, opWarnBracket:
			ok = below(len(c.strs))
		case opConst:
			ok = below(len(c.consts))
		case opConcat:
			ok = a >= 1 && a <= maxBodyStack
		case opVar, opRef, opSetVar, opSetLocal:
			ok = below(len(c.vars))
			if ok && (o == opSetVar || o == opSetLocal) {
				name := c.strs[c.vars[a]]
				ok = validName(name) && !selectorName(name)
			}
		case opSel:
			k := selKind(a & 15)
			ok = a >= 0 && k <= selCapR && (k != selArg && k != selFrom || a>>4 >= 1)
		case opUnary:
			ok = a >= unNot && a <= unMinus
		case opBinary:
			ok = a >= binAdd && a <= binNotGlob
		case opAssign:
			ok = a >= 0 && a <= binDiv
		case opPreIncr:
			ok = a == 1 || a == -1
		case opCmd, opShift, opGuard:
			ok = below(len(c.cmds))
		case opBreak:
			ok = below(len(c.breaks))
		case opTest:
			ok = a >= testValue && a <= testResult
		case opCall:
			ok = below(len(c.calls))
		case opInt, opStatus, opToText, opDeref, opPop, opCmdDyn, opSend, opJump, opJumpEmpty,
			opCondFalse, opStatFalse, opJumpFalse, opAnd, opOr, opElvis, opCaptureBegin, opCaptureEnd:
		default:
			ok = false
		}
		if o.wide() {
			if pc++; pc >= n {
				ok = false
			}
		}
		if !ok {
			return errCompiled
		}
	}
	// Bounded, as each /break is followed to every loop of its site.
	for _, s := range c.breaks {
		if len(s.loops) > maxBodyNest {
			return errCompiled
		}
	}
	for _, l := range c.loops {
		if l < 0 || l > n || !boundary[l] {
			return errCompiled
		}
	}
	for _, s := range c.breaks {
		for _, l := range s.loops {
			if l < 0 || l >= len(c.loops) {
				return errCompiled
			}
		}
	}

	at := make([]vstate, n+1)
	at[0].reached = true
	fail := false
	// reach merges s into the state at to. Every edge but a loop's goes
	// forward, so one pass in order sees each state complete.
	reach := func(from, to int, s vstate) {
		s.reached = true
		if to < 0 || to > n || !boundary[to] {
			fail = true
			return
		}
		old := at[to]
		if to <= from {
			// A loop: the start of a statement already passed, the same way.
			if to == n || c.code[to].op() != opStmt || !old.reached || old.depth != s.depth ||
				old.capture != s.capture || old.guards != s.guards || !s.refs.within(old.refs) {
				fail = true
			}
			return
		}
		if !old.reached {
			at[to] = s
			return
		}
		if old.depth != s.depth || old.capture != s.capture || old.guards != s.guards {
			fail = true
			return
		}
		at[to].refs.union(s.refs)
	}
	for pc := 0; pc < n && !fail; pc++ {
		ins := c.code[pc]
		o, a := ins.op(), int(ins.a())
		s := at[pc]
		next := pc + 1
		var second int
		if o.wide() {
			second, next = int(int32(c.code[next])), next+1
		}
		if !s.reached {
			pc = next - 1
			continue
		}
		// pop takes values; with plain, none may be a reference.
		pop := func(k int, plain bool) {
			if k < 0 || int(s.depth) < k {
				fail = true
				return
			}
			s.depth -= uint16(k)
			if s.refs.cut(int(s.depth)) && plain {
				fail = true
			}
		}
		push := func(ref bool) {
			if s.depth >= maxBodyStack {
				fail = true
				return
			}
			if ref {
				s.refs.add(int(s.depth))
			}
			s.depth++
		}
		jump := next + a
		switch o {
		case opStr, opBodyOf, opInt, opConst, opSel, opStatus, opVar:
			push(false)
		case opRef:
			push(true)
		case opConcat:
			pop(a, false)
			push(false)
		case opToText:
			pop(1, true)
			push(false)
		case opDeref, opUnary:
			pop(1, false)
			push(false)
		case opJump:
			reach(pc, jump, s)
			pc = next - 1
			continue
		case opJumpEmpty:
			pop(1, true)
			kept := s
			kept.depth++
			reach(pc, jump, kept)
		case opAnd, opOr, opElvis:
			pop(1, false)
			kept := s
			kept.depth++
			reach(pc, jump, kept)
		case opCmd, opCmdDyn, opSend:
			pop(1, true)
		case opBreak:
			pop(1, true)
			for _, l := range c.breaks[a].loops {
				if c.loops[l] <= pc {
					fail = true
				}
				reach(pc, c.loops[l], s)
			}
		case opPop:
			pop(1, false)
		case opCondFalse, opJumpFalse:
			pop(1, false)
			reach(pc, jump, s)
		case opStatFalse:
			reach(pc, jump, s)
		case opCaptureBegin:
			if s.capture >= maxBodyNest {
				fail = true
			}
			s.capture++
		case opCaptureEnd:
			if s.capture == 0 {
				fail = true
			}
			s.capture--
			push(false)
		case opBinary, opAssign:
			pop(2, false)
			push(false)
		case opPreIncr:
			pop(1, false)
			push(false)
		case opGuard:
			reach(pc, next+second, s)
			if len(s.guards) >= maxBodyNest {
				fail = true
			}
			s.guards += string([]byte{guardKind(c.commandName(a))})
		case opSetVar, opSetLocal, opTest:
			want := byte(guardSet)
			switch {
			case o == opSetLocal:
				want = guardLet
			case o == opTest:
				want = byte(guardTest + a)
			}
			if k := len(s.guards); k == 0 || s.guards[k-1] != want {
				fail = true
			} else {
				s.guards = s.guards[:k-1]
			}
			pop(1, o != opTest)
		case opCall:
			pop(second, false)
			// What a function gives is read before it is used as a value.
			push(true)
		}
		reach(pc, next, s)
		pc = next - 1
	}
	if end := at[n]; fail || end.reached && (end.depth != 0 || end.capture != 0) {
		return errCompiled
	}
	return nil
}

func identifier(s string) bool {
	for i := range len(s) {
		if !isIdent(s[i]) {
			return false
		}
	}
	return s != ""
}

// encodeFile stores a compiled file.
func encodeFile(f *preFile) []byte {
	var w cwriter
	w.b = append(w.b, compiledVersion)
	warns := func(list []preWarn) {
		w.num(len(list))
		for _, x := range list {
			w.str(x.msg)
		}
	}
	w.num(len(f.lines))
	for _, l := range f.lines {
		w.flag(l.incomplete)
		w.num(int(l.silent + 1))
		w.str(l.text)
		warns(l.warns)
		w.num(len(l.notes))
		for _, s := range l.notes {
			w.str(s)
		}
		w.num(len(l.segs))
		last := 0
		for _, g := range l.segs {
			w.num(g.Offset - last)
			last = g.Offset
		}
	}
	warns(f.tail)
	w.num(len(f.bodies))
	for _, b := range f.bodies {
		w.num(b.line)
		w.num(b.off)
		w.num(b.n)
		w.flag(b.stripped)
		w.num(len(b.code))
		w.b = append(w.b, b.code...)
	}
	return w.b
}

// decodeFile reads a compiled file. Position numbers are given in order: a
// line's warnings, its first and last line, then its parts.
func decodeFile(data []byte) (*preFile, error) {
	if len(data) == 0 || data[0] != compiledVersion {
		return nil, errCompiled
	}
	r := creader{b: data[1:]}
	f := &preFile{}
	next := func() int { f.npos++; return f.npos - 1 }
	warns := func() []preWarn {
		var out []preWarn
		for k := r.count(); k > 0 && !r.bad; k-- {
			msg := r.str()
			out = append(out, preWarn{next(), msg})
		}
		return out
	}
	for k := r.count(); k > 0 && !r.bad; k-- {
		var l preLine
		l.incomplete = r.flag()
		l.silent = int8(r.num(2)) - 1
		l.text = r.str()
		if len(l.text) > MaxStoredText || strings.Contains(l.text, "\n") {
			return nil, errCompiled
		}
		l.warns = warns()
		for j := r.count(); j > 0 && !r.bad; j-- {
			// As the line reader takes them from a source.
			s := r.str()
			if !strings.HasPrefix(s, ";;; -i") && !strings.HasPrefix(s, ";;; -x{") {
				return nil, errCompiled
			}
			l.notes = append(l.notes, s)
		}
		l.start, l.end = next(), next()
		off := 0
		for j := r.count(); j > 0 && !r.bad; j-- {
			off += r.num(MaxStoredText)
			if off > MaxStoredText {
				return nil, errCompiled
			}
			l.segs = append(l.segs, Segment{Offset: off, Line: next()})
		}
		f.lines = append(f.lines, l)
	}
	f.tail = warns()
	for k := r.count(); k > 0 && !r.bad; k-- {
		b := preBody{line: r.num(len(f.lines)), off: r.num(MaxStoredText), n: r.num(MaxStoredText), stripped: r.flag()}
		b.code = r.bytes()
		if !r.bad && (b.line >= len(f.lines) || b.off+b.n > len(f.lines[b.line].text)) {
			return nil, errCompiled
		}
		f.bodies = append(f.bodies, b)
	}
	if r.bad || len(r.b) != 0 || f.npos > maxPositions {
		return nil, errCompiled
	}
	return f, nil
}

// stripped reports a body whose text is not in the file.
func (f *preFile) stripped() bool {
	return slices.ContainsFunc(f.bodies, func(b preBody) bool { return b.stripped })
}

// decodeBodies decodes and checks all of a file's code, before any of it runs
// (CB-09).
func (f *preFile) decodeBodies() (map[string]*precode, error) {
	m := make(map[string]*precode, len(f.bodies))
	for _, b := range f.bodies {
		c, err := decodeCode(b.code)
		if err != nil {
			return nil, err
		}
		body := f.lines[b.line].text[b.off : b.off+b.n]
		c.text = body
		if old := m[body]; old != nil {
			if !bytes.Equal(encodeCode(old.code), encodeCode(c)) {
				return nil, errCompiled
			}
			continue
		}
		m[body] = &precode{body, c, b.stripped}
	}
	return m, nil
}

// storedProto links stored code for a macro defined at smap, or reports that
// the body must be compiled from its text.
func (in *Interp) storedProto(m *Macro) (*Proto, error, bool) {
	p := m.pre
	if p == nil || p.body != m.Body || !p.stripped && in.enumOn(in.vBackslash) != precompiledBackslash {
		return nil, nil, false
	}
	buf := &compileBuf{code: *p.code}
	buf.code.code = slices.Clone(p.code.code) // link rewrites it
	buf.code.smap, buf.code.marks = m.smap, nil
	proto, err := in.link(&buf.code, buf)
	return proto, err, true
}

// storedCode is the code a vouched compiled file holds for a body defined by
// text of that file. Code for text that was stripped is only for a line of the
// file itself, not for text made at run time.
func (m SourceMap) storedCode(body string) *precode {
	for s := m.Source; s != nil; {
		if s.unit != nil {
			p := s.unit.bodies[body]
			if p != nil && p.stripped && s != m.Source {
				return nil
			}
			return p
		}
		if s.Parent == nil {
			break
		}
		s = s.Parent.Source
	}
	return nil
}
