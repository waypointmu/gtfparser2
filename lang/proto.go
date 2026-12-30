package lang

import (
	"encoding/binary"
	"fmt"
)

type op uint8

// Instructions are 32-bit words: an 8-bit opcode and a signed 24-bit operand
// a. opGuard and opCall take one more word, b. Jump offsets are relative to the
// following instruction, so a block of code can be moved.
const (
	opStmt   op = iota // a: statement index; the check point
	opStr              // a: string; push it
	opInt              // a: the integer to push
	opConst            // a: constant (a number that opInt cannot hold)
	opConcat           // a: parts
	opVar              // a: variable; push its value
	opSel              // a: selector (packed)
	opStatus           // push %?
	opBodyOf           // a: string (macro name); ${name}
	opToText           // turn the top value into text

	opJump      // a: offset
	opJumpEmpty // a: offset; jump if top is non-empty, else pop (defaults)

	opCmd       // a: command; pops the argument text
	opCmdDyn    // pops the whole command line
	opSend      // pops the line
	opBreak     // a: break site; pops the argument text
	opCondFalse // a: offset; pops a value
	opStatFalse // a: offset; jumps if status is false

	opCaptureBegin
	opCaptureEnd
	opPipeBegin
	opPipeNext
	opPipeLast
	opPipeEnd

	// Expressions.
	opRef       // a: variable; push a reference
	opDeref     // read a reference on top
	opUnary     // a: operator
	opBinary    // a: operator
	opPreIncr   // a: +1 or -1
	opAssign    // a: operator (0 is :=)
	opAnd       // a: offset
	opOr        // a: offset
	opElvis     // a: offset
	opJumpFalse // a: offset; pops
	opPop
	// /test, /return and /result of fixed text, compiled into the body.
	opGuard       // a: command, b: offset; jump if the command is not the built-in
	opSetVar      // a: variable; pops the value (/set)
	opSetLocal    // the same for /let
	opTest        // a: testValue, testReturn or testResult; pops the value
	opCall        // a: call site, b: argument count
	opWarnPercent // a: string; "%{v}" used inside an expression
	opWarnBracket // a: string; $[...] used inside an expression
	opShift       // a: command; "/shift" with no argument
	// Blocks (try.go, foreach.go); a: the block. The first three pop their
	// text, opForInit the value.
	opTry
	opCatch
	opEndTry
	opBlockLit
	opForGuard
	opForInit
	opForNext
	opForBack
	// The end of a block, for %mecho alone; a: 0 for /endif, 1 for /done.
	opMark
	// Superinstructions, made by fuse() from code already compiled.
	opRefCompare
	opRefBinary
	opRefIncr
	opRefAdd
	opStmtGuard

	opCount
)

// instr is one instruction word.
type instr uint32

const (
	maxOperand = 1<<23 - 1
	minOperand = -1 << 23
)

func word(o op, a int32) instr { return instr(uint32(o) | uint32(a)<<8) }

func (i instr) op() op   { return op(i) }
func (i instr) a() int32 { return int32(i) >> 8 }

// wide reports that the instruction has a second word.
func (o op) wide() bool { return o == opGuard || o == opCall }

type breakSite struct{ loops []int } // innermost first

type selKind uint8

const (
	selArg    selKind = iota // %n
	selStar                  // %*
	selCount                 // %#
	selName                  // %0
	selFrom                  // %-n
	selLast                  // %L, %Ln
	selButLst                // %-L, %-Ln
	selRandom                // %R
	selCap                   // %Pn
	selCapL                  // %PL
	selCapR                  // %PR
)

type selector struct {
	kind selKind
	n    int
}

// A selector fits the operand. No list is near 2^18 long, so a larger number
// means the same as the largest that fits.
func (s selector) pack() int32        { return int32(min(s.n, 1<<18))<<4 | int32(s.kind) }
func unpackSelector(a int32) selector { return selector{kind: selKind(a & 15), n: int(a >> 4)} }

// Entries of Code.cmds and Code.calls: a string index, or the permanent number
// of a built-in (numbers.go), above the flag bits.
const (
	refBuiltin  = 1 << iota // /@name
	refNegate               // /!name
	refNumbered             // the rest is a built-in's number
	refShift    = iota
)

// Code is compiled text. It is plain data: names and positions, no pointers
// into an engine, so it can be stored and loaded elsewhere. It is linked to an
// engine before it runs.
type Code struct {
	code   []instr
	strs   []string // the one string table: text, and names not numbered
	consts []Value  // numbers; never references
	vars   []uint32 // variable names, as string indices
	cmds   []uint32 // command references
	calls  []uint32 // function call references
	breaks []breakSite
	loops  []int // index of the instruction after each loop
	warns  []string
	blocks []block

	// The statements' offsets in the body, each the difference from the one
	// before, as zig-zag varints.
	lines   []byte
	nstmt   int
	lastOff int

	smap SourceMap
	text string // literal lines: the text compiled

	// marks lets stmtOff start near its statement. It is made from lines
	// when first wanted, and is no part of the stored code.
	marks []stmtMark
}

// stmtMark is where the reading of lines can start for statement n*markEvery.
type stmtMark struct{ off, at int } // offset before it, and its byte in lines

const markEvery = 32

func (c *Code) addStmt(off int) {
	c.lines = binary.AppendVarint(c.lines, int64(off-c.lastOff))
	c.lastOff = off
	c.nstmt++
}

// stmtOff is the body offset of statement i. A long body is not read from the
// start each time.
func (c *Code) stmtOff(i int) int {
	off, b, from := 0, c.lines, 0
	if i >= markEvery {
		if c.marks == nil {
			c.mark()
		}
		if k := min(i/markEvery, len(c.marks)-1); k >= 0 {
			m := c.marks[k]
			off, b, from = m.off, c.lines[m.at:], k*markEvery
		}
	}
	for ; from <= i && len(b) > 0; from++ {
		d, n := binary.Varint(b)
		if n <= 0 {
			break
		}
		off, b = off+int(d), b[n:]
	}
	return off
}

func (c *Code) mark() {
	c.marks = make([]stmtMark, 0, c.nstmt/markEvery+1)
	off, at := 0, 0
	for n := 0; at < len(c.lines); n++ {
		if n%markEvery == 0 {
			c.marks = append(c.marks, stmtMark{off, at})
		}
		d, w := binary.Varint(c.lines[at:])
		if w <= 0 {
			return
		}
		off, at = off+int(d), at+w
	}
}

type cmdRef struct {
	cell    *CmdCell
	name    string
	builtin bool
	negate  bool
}

type callSite struct {
	name string
	fn   *Function // built-in function, or nil
	cell *CmdCell  // command or macro used as a function
	data *Function // data function, used when no macro has the name
}

// Proto is Code linked to an engine.
type Proto struct {
	*Code
	vars  []*VarCell
	cmds  []cmdRef
	calls []callSite
	sites []SiteID // per statement, filled when it first records a place
	// buf is set for text that runs once: its buffers are used again when the
	// frame that runs it ends.
	buf *compileBuf
}

// link resolves the names of verified code. Built-in functions cannot be
// replaced, so they are bound here.
func (in *Interp) link(c *Code, buf *compileBuf) (*Proto, error) {
	fuse(c.code)
	p := &buf.proto
	*p = Proto{Code: c, vars: buf.cells[:0], cmds: buf.refs[:0], calls: buf.sitesOf[:0]}
	if c.nstmt <= len(buf.sites) {
		p.sites = buf.sites[:c.nstmt]
		clear(p.sites)
	}
	for _, n := range c.vars {
		p.vars = append(p.vars, in.varCell(c.strs[n]))
	}
	for _, e := range c.cmds {
		r := cmdRef{builtin: e&refBuiltin != 0, negate: e&refNegate != 0}
		if i := e >> refShift; e&refNumbered != 0 {
			r.cell, r.name = in.cmdSlots[i], commandNumbers[i]
		} else {
			r.name = c.strs[i]
			r.cell = in.cmdCell(r.name)
		}
		p.cmds = append(p.cmds, r)
	}
	for _, e := range c.calls {
		var site callSite
		if i := e >> refShift; e&refNumbered != 0 {
			site.name, site.fn = functionNumbers[i], in.fnSlots[i]
		} else {
			site.name = c.strs[i]
			site.fn = in.funcs[site.name]
		}
		if site.fn == nil {
			site.cell = in.cmdCell(site.name)
			site.data = in.dataFns[site.name]
		}
		p.calls = append(p.calls, site)
	}
	// Argument counts of built-ins reject the whole text (FN-C03).
	if msg := badArity(c.code, func(i int) *Function { return p.calls[i].fn }); msg != "" {
		return nil, &SyntaxError{Msg: msg}
	}
	// So does /@ with the name of no built-in (LMAC-14).
	for i, r := range p.cmds {
		if r.builtin && c.cmds[i]&refNumbered == 0 && r.cell.builtin == nil && !in.Policy.Protected() {
			return nil, &SyntaxError{Msg: r.name + ": not a builtin command"}
		}
	}
	return p, nil
}

// badArity is the complaint about the first call in code that gives a built-in
// the wrong number of arguments, or "".
func badArity(code []instr, fn func(call int) *Function) string {
	for pc := 0; pc < len(code); pc++ {
		o := code[pc].op()
		if o == opCall {
			if f := fn(int(code[pc].a())); f != nil {
				if msg := f.arity(int(code[pc+1])); msg != "" {
					return f.Name + ": " + msg
				}
			}
		}
		if o.wide() {
			pc++
		}
	}
	return ""
}

// verify checks that code is safe to run: every index and jump is in range and
// the value stack and the capture and pipe blocks balance on every path.
func (c *Code) verify() error { return c.verifyWith(&verifyBuf{}) }

type verifyState struct {
	depth, blocks int
	reached       bool
	second        bool // the second word of an instruction
}

// verifyBuf is scratch space, reused between compilations.
type verifyBuf struct {
	seen []verifyState
	work []int
}

func (c *Code) verifyWith(b *verifyBuf) error {
	n := len(c.code)
	if cap(b.seen) < n+1 {
		b.seen = make([]verifyState, n+1)
	}
	seen := b.seen[:n+1]
	clear(seen)
	work := b.work[:0]
	defer func() { b.work = work[:0] }()
	bad := func(pc int, what string) error { return fmt.Errorf("invalid code at %d: %s", pc, what) }
	var fail error
	reach := func(pc int, s verifyState) {
		switch {
		case fail != nil:
		case pc < 0 || pc > n:
			fail = bad(pc, "jump out of range")
		case seen[pc].second:
			fail = bad(pc, "jump into an instruction")
		case !seen[pc].reached:
			s.reached = true
			seen[pc] = s
			work = append(work, pc)
		case seen[pc].depth != s.depth || seen[pc].blocks != s.blocks:
			fail = bad(pc, "stack differs between paths")
		}
	}
	reach(0, verifyState{})
	for _, l := range c.loops {
		if l < 0 || l > n {
			return bad(l, "loop end out of range")
		}
	}
	for _, list := range [][]uint32{c.cmds, c.calls} {
		for i, e := range list {
			limit := len(c.strs)
			if e&refNumbered != 0 {
				limit = len(commandNumbers)
				if i < len(c.calls) && &list[0] == &c.calls[0] {
					limit = len(functionNumbers)
				}
			}
			if int(e>>refShift) >= limit {
				return bad(0, "name")
			}
		}
	}
	for _, n := range c.vars {
		if int(n) >= len(c.strs) {
			return bad(0, "name")
		}
	}
	for _, v := range c.consts {
		if v.kind >= kRef || v.ref != nil {
			return bad(0, "constant")
		}
	}
	for len(work) > 0 && fail == nil {
		pc := work[len(work)-1]
		work = work[:len(work)-1]
		if pc == n {
			continue
		}
		s := seen[pc]
		o, a := c.code[pc].op(), c.code[pc].a()
		if o >= opCount {
			return bad(pc, "opcode")
		}
		// A superinstruction stands for the word it replaced; the rest of
		// its run is verified as it is written.
		o = o.plain()
		next, b2 := pc+1, int32(0)
		if o.wide() {
			if next >= n || seen[next].reached {
				return bad(pc, "operand word")
			}
			seen[next].second = true
			b2 = int32(c.code[next])
			next++
		}
		index := func(length int) {
			if a < 0 || int(a) >= length {
				fail = bad(pc, "index out of range")
			}
		}
		pop := func(k int) {
			if k < 0 || s.depth < k {
				fail = bad(pc, "stack underflow")
				return
			}
			s.depth -= k
		}
		jump := next + int(a)
		switch o {
		case opStmt:
			index(c.nstmt)
		case opMark:
			index(len(blockEnds))
		case opStr, opBodyOf:
			index(len(c.strs))
			s.depth++
		case opInt:
			s.depth++
		case opConst:
			index(len(c.consts))
			s.depth++
		case opWarnPercent, opWarnBracket:
			index(len(c.strs))
		case opConcat:
			if a < 1 {
				return bad(pc, "concat")
			}
			pop(int(a))
			s.depth++
		case opVar, opRef:
			index(len(c.vars))
			s.depth++
		case opSel:
			if a < 0 || selKind(a&15) > selCapR {
				return bad(pc, "selector")
			}
			s.depth++
		case opStatus:
			s.depth++
		case opToText, opDeref, opUnary:
			pop(1)
			s.depth++
		case opJump:
			reach(jump, s)
			continue
		case opJumpEmpty, opAnd, opOr, opElvis: // keep the value when jumping
			pop(1)
			reach(jump, verifyState{depth: s.depth + 1, blocks: s.blocks})
		case opShift:
			index(len(c.cmds))
		case opCmd:
			index(len(c.cmds))
			pop(1)
		case opBreak:
			index(len(c.breaks))
			if fail == nil {
				for _, l := range c.breaks[a].loops {
					if l < 0 || l >= len(c.loops) {
						return bad(pc, "loop index")
					}
					reach(c.loops[l], verifyState{depth: s.depth - 1, blocks: s.blocks})
				}
			}
			pop(1)
		case opCmdDyn, opSend, opPop:
			pop(1)
		case opCondFalse, opJumpFalse:
			pop(1)
			reach(jump, s)
		case opStatFalse:
			reach(jump, s)
		case opCaptureBegin, opPipeBegin:
			s.blocks++
		case opCaptureEnd, opPipeEnd:
			if s.blocks--; s.blocks < 0 {
				return bad(pc, "block")
			}
			if o == opCaptureEnd {
				s.depth++
			}
		case opPipeNext, opPipeLast:
			if s.blocks < 1 {
				return bad(pc, "pipe")
			}
		case opBinary, opAssign:
			pop(2)
			s.depth++
		case opPreIncr:
			pop(1)
			s.depth++
		case opGuard:
			index(len(c.cmds))
			reach(next+int(b2), s)
		case opSetVar, opSetLocal:
			index(len(c.vars))
			pop(1)
		case opTest:
			if a < testValue || a > testResult {
				return bad(pc, "test kind")
			}
			pop(1)
		case opTry, opCatch, opEndTry, opBlockLit, opForGuard, opForInit, opForNext, opForBack:
			index(len(c.blocks))
			if fail != nil {
				break
			}
			b := c.blocks[a]
			for _, r := range b.cmds {
				if int(r) >= len(c.cmds) {
					return bad(pc, "block command")
				}
			}
			if b.name >= len(c.strs) || b.name2 >= len(c.strs) {
				return bad(pc, "block name")
			}
			switch o {
			case opTry, opCatch, opEndTry:
				if b.cmds[o-opTry] < 0 {
					return bad(pc, "block")
				}
				pop(1)
				if o == opCatch {
					reach(b.end, s)
				}
			case opBlockLit, opForGuard:
				reach(b.other, s)
			case opForInit:
				pop(1)
			case opForNext:
				if b.name < 0 {
					return bad(pc, "loop")
				}
				reach(b.end, s)
			case opForBack:
				reach(b.body, s)
			}
		case opCall:
			index(len(c.calls))
			pop(int(b2))
			s.depth++
		}
		reach(next, s)
	}
	return fail
}

// SyntaxError is a body or expression that cannot be compiled. Nothing of it
// runs (ERR-3).
type SyntaxError struct {
	Msg    string
	Offset int
}

func (e *SyntaxError) Error() string { return e.Msg }
