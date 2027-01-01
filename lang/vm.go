package lang

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unsafe"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

const (
	quantum   = 256
	maxFrames = 100000 // memory guard when %max_recur is raised or unset
)

// newFrame returns a cleared frame that inherits the streams, scope and
// authority of the caller.
func (in *Interp) newFrame(kind frameKind, ret retKind) *frame {
	x := &in.ex
	var f *frame
	if n := len(x.free); n > 0 {
		f, x.free = x.free[n-1], x.free[:n-1]
		cells, saved := f.own.cells[:0], f.saved[:0]
		*f = frame{}
		f.own.cells, f.saved = cells, saved
	} else {
		f = &frame{}
	}
	f.kind, f.ret, f.base = kind, ret, len(x.vals)
	f.status, f.value = in.last, Str("")
	f.scope = &f.own
	if len(x.frames) > in.floor {
		p := x.top()
		f.out, f.input, f.args, f.scope, f.who = p.out, p.input, p.args, p.scope, p.who
		f.lib, f.unnamed = p.lib, p.unnamed
		f.status = p.status
		f.hush, f.unseen = p.hush, p.unseen
	} else {
		f.out, f.args, f.who = in.outer, &argList{}, in.entryWho
		if n := len(x.frames); n > 0 {
			// A nested run does not see the locals of one with other authority.
			if from := x.frames[n-1].who; from != f.who && f.who != nil {
				in.cross(f, from, f.who)
			}
		}
	}
	f.unnamed = f.unnamed || kind == fEval
	return f
}

// enter pushes a frame made by newFrame. ownScope opens a new local scope.
func (in *Interp) enter(f *frame, ownScope bool) {
	if ownScope {
		f.scope = &f.own
	}
	if f.kind <= fEval {
		in.depth++
	}
	in.ex.frames = append(in.ex.frames, f)
}

// drop removes the top frame and undoes what it opened.
func (in *Interp) drop() *frame {
	x := &in.ex
	f := x.top()
	if in.dbg != nil {
		in.dbg.dropping(f)
	}
	if in.thrown != nil && in.thrown.f == f {
		// Left before the handler was reached: say it after all.
		e := in.thrown
		in.thrown = nil
		in.report("", "%s", e.message)
	}
	for i := len(f.saved) - 1; i >= 0; i-- {
		s := f.saved[i]
		if s.capture {
			f.scope.close()
			f.scope = s.scope
		}
		f.out, f.input = s.out, s.input
	}
	f.saved = f.saved[:0]
	f.own.close()
	if f.hook != nil {
		in.caps = f.hook.caps
	}
	if f.bound != nil {
		in.uncross(f.bound)
		f.bound = nil
	}
	if f.switched {
		in.ctx, f.switched = f.from, false
	}
	if f.pass != nil {
		in.caps = f.pass.caps
		in.passes = in.passes[:len(in.passes)-1]
	}
	if f.kind <= fEval {
		in.depth--
	}
	if f.params != nil {
		in.params = append(in.params, f.params)
		f.params = nil
	}
	if p := f.p; p != nil && p.buf != nil {
		in.freeBufs = append(in.freeBufs, p.buf)
		p.buf = nil
	}
	x.frames = x.frames[:len(x.frames)-1]
	x.vals = x.vals[:f.base]
	x.free = append(x.free, f)
	return f
}

// deliver gives a finished frame's result to its caller.
func (in *Interp) deliver(f *frame, result Value) {
	if f.negate {
		result = Bool(!result.Bool())
	}
	if len(in.ex.frames) <= in.floor {
		in.result = result
		return
	}
	c := in.ex.top()
	switch f.ret {
	case rCmd:
		c.status, c.value = result, result
	case rValue:
		in.ex.push(result)
	case rReturn, rResult:
		in.doReturn(result, f.ret == rResult)
	}
}

// finish ends the top frame normally.
func (in *Interp) finish() {
	if in.thrown != nil && in.catchThrown() {
		return
	}
	f := in.ex.top()
	var result Value
	switch {
	case f.kind == fExpr:
		result = in.deref(in.ex.pop())
	case f.isFunc:
		result = f.value
	default:
		result = f.status
	}
	in.drop()
	in.deliver(f, result)
}

// doReturn implements /return and /result (LCTL-14 to LCTL-16).
func (in *Interp) doReturn(v Value, print bool) {
	for len(in.ex.frames) > in.floor {
		f := in.ex.top()
		if f.kind.body() {
			if print && !f.isFunc {
				f.out.addStyled(v.String(), v.spans())
			}
			if in.dbg != nil {
				f.status, f.value = v, v // for the return trace
			}
			in.drop()
			in.deliver(f, v)
			return
		}
		if f.kind == fNative {
			break
		}
		in.drop()
	}
	in.result = v
}

// abandon drops the innermost body after a run-time error (ERR-3).
func (in *Interp) abandon() {
	if in.thrown != nil && in.catchThrown() {
		return
	}
	in.ended(EndError)
	for len(in.ex.frames) > in.floor {
		if in.ex.top().kind == fNative {
			return
		}
		f := in.drop()
		if f.kind.body() && f.ret != rReturn && f.ret != rResult {
			// A macro leaves %? empty; /eval itself has failed, so 0.
			v := Str("")
			if f.kind == fEval {
				v = Int(0)
			}
			f.negate = false
			in.deliver(f, v)
			return
		}
	}
	in.result = Str("")
}

// unwind drops frames down to the innermost file load (not dropping it), or
// all of them.
func (in *Interp) unwind(toLoad bool) {
	for len(in.ex.frames) > in.floor {
		if toLoad && in.ex.top().load != nil {
			return
		}
		in.drop()
	}
	in.result = Int(0)
}

// check is the slow path of the per-statement check point.
func (in *Interp) check() {
	if in.interrupted.Load() {
		in.ended(EndInterrupted)
		in.thrown = nil
		in.unwind(false)
		return
	}
	if in.thrown != nil {
		in.catchThrown()
	}
	limit := uint64(0)
	if in.vMaxInstr.isSet {
		limit = uint64(max(in.intValue(in.vMaxInstr), 0))
	}
	if c := in.app.ceil.Statements; c > 0 && (limit == 0 || limit > c) {
		limit = c
	}
	if limit > 0 && in.count-in.countBase > limit {
		in.ended(EndInstrLimit)
		in.report("", "instruction count exceeded %%max_instr (%d).", limit)
		in.unwind(true)
		in.countBase = in.count
		if in.floor > 0 { // a run inside a run: the outer one stops too
			in.interrupted.Store(true)
		}
		return
	}
	next := in.count + quantum
	if len(in.jails) > 0 {
		if in.jailOver() {
			return
		}
		next = in.count + 16
	}
	if in.scripts.budgeted {
		if in.overBudget() {
			return
		}
		next = in.count + 16
	}
	if h, ok := in.Host.(LongRunHost); ok {
		in.longRun(h)
	}
	if limit > 0 && limit < 1<<62 {
		next = min(next, in.countBase+limit+1)
	}
	if in.Tracer != nil || in.enumOn(in.vMecho) {
		next = in.count + 1
	}
	in.nextCheck = next
	if in.slicing && in.yield() {
		in.suspending = true
	}
}

// intValue reads a setting, keeping its parse.
func (in *Interp) intValue(c *VarCell) int64 {
	if v := &c.global; v.kind == KInt || v.kind == KString && v.cache == ncInt {
		return v.n
	}
	c.global.num()
	return c.global.Int()
}

func (in *Interp) deref(v Value) Value {
	if v.kind == kRef {
		return in.loadRef(v)
	}
	return v
}

// operand reads a value for an arithmetic use, keeping the parsed number with
// the variable.
func (in *Interp) operand(v Value) Value {
	if v.kind == kRef {
		if v.cell().isRef() {
			w := in.loadRef(v)
			w.num()
			return w
		}
		p := v.cell().value()
		p.num()
		return *p
	}
	return v
}

// mayRead reports whether who sees what running code finds under the name,
// which may be a local or what a reference reaches (LANE-57, JAIL-07). Code
// that then reads c.global asks mayReadOwn instead.
func (in *Interp) mayRead(who *perm.Principal, c *VarCell) bool {
	if n := len(c.locals); n > 0 {
		b := &c.locals[n-1]
		if b.to == nil {
			return true
		}
		cell, at, ok := b.follow()
		if !ok || at != nil {
			return ok
		}
		c = cell
	}
	return in.mayReadGlobal(who, c)
}

// mayReadGlobal is mayRead for the variable with no local in the way.
func (in *Interp) mayReadGlobal(who *perm.Principal, c *VarCell) bool {
	if c.scoped != nil && c.scoped.here() != nil {
		return in.visibleName(who, c)
	}
	return in.mayReadOwn(who, c)
}

// mayReadOwn is mayRead for the global itself, whatever locals, references or
// a world's value stand in front of it under the same name.
func (in *Interp) mayReadOwn(who *perm.Principal, c *VarCell) bool {
	// A private variable is not there for lower lanes (LANE-57).
	if c.hidden != 0 && who.SelfRank() < c.hidden {
		return false
	}
	if !who.Jailed() || !c.isSet || c.owner != nil && perm.CanCall(who, c.owner, false, false) {
		return true
	}
	j := who.Jail()
	return j != nil && j.Exposed(c.name)
}

// read is the variable as the running code may see it.
func (in *Interp) read(f *frame, c *VarCell) Value {
	if (c.hidden != 0 || f.who.Jailed() || c.isRef()) && !in.mayRead(f.who, c) {
		return Str("")
	}
	return *c.value()
}

// run executes frames until the stack is back at in.floor, or until the check
// point asks to suspend (suspend.go); it then returns with the stacks as they
// are.
func (in *Interp) run() {
	x := &in.ex
	for len(x.frames) > in.floor {
		f := x.top()
		if f.kind == fNative {
			if !f.native(f) {
				in.finish()
			}
			if in.suspending {
				return
			}
			continue
		}
		if f.pc >= len(f.p.code) {
			in.finish()
			continue
		}
		ins := f.p.code[f.pc]
		f.pc++
		arg := ins.a()
		switch ins.op() {
		case opStmtGuard:
			// opStmt and the opGuard after it, when there is nothing to check.
			if n := in.count + 1; n < in.nextCheck && !in.interrupted.Load() {
				f.stmt, in.count = int(arg), n
				ref := &f.p.cmds[f.p.code[f.pc].a()]
				if b := ref.cell.builtin; b != nil && b.inline && !ref.negate && in.Policy.CheckCommand(f.who, ref.cell.name) == nil {
					f.pc += 2
				} else {
					f.pc += 2 + int(int32(f.p.code[f.pc+1]))
				}
				continue
			}
			fallthrough
		case opStmt:
			f.stmt = int(arg)
			in.count++
			// Interrupt is seen at the next statement.
			if in.count >= in.nextCheck || in.interrupted.Load() {
				depth := len(x.frames)
				in.check()
				if len(x.frames) < depth {
					continue
				}
				if in.Tracer != nil {
					in.Tracer.Statement(f.p.smap.Position(f.p.stmtOff(f.stmt)).Real(), in.macroName(), len(x.frames))
				}
				if in.enumOn(in.vMecho) {
					in.mecho(f)
				}
				if in.suspending {
					return
				}
			}
		case opMark:
			if in.enumOn(in.vMecho) {
				in.mechoLine(f, blockEnds[arg])
			}
		case opStr:
			x.push(Str(f.p.strs[arg]))
		case opInt:
			x.push(Int(int64(arg)))
		case opConst:
			x.push(f.p.consts[arg])
		case opConcat:
			parts := x.vals[len(x.vals)-int(arg):]
			for i := range parts {
				parts[i] = in.deref(parts[i])
			}
			if anyStyled(parts) {
				v := concatStyled(parts)
				x.vals = x.vals[:len(x.vals)-len(parts)]
				x.push(v)
				continue
			}
			n := 0
			for i := range parts {
				parts[i] = Str(parts[i].String())
				n += len(parts[i].s)
			}
			var b strings.Builder
			b.Grow(n)
			for i := range parts {
				b.WriteString(parts[i].s)
			}
			x.vals = x.vals[:len(x.vals)-len(parts)]
			x.push(Str(b.String()))
		case opVar:
			x.push(in.read(f, f.p.vars[arg]))
		case opSel:
			if selKind(arg&15) == selArg { // a parameter, the common case
				x.push(f.args.value(int(arg >> 4)))
				continue
			}
			x.push(in.selectorValue(f, unpackSelector(arg)))
		case opStatus:
			x.push(f.status)
		case opBodyOf:
			name := f.p.strs[arg]
			if m := in.lookup(in.cmds[strings.ToLower(name)], f.who); m != nil {
				x.push(Str(m.Body))
			} else if field, ok := strings.CutPrefix(name, "world_"); ok && worldFields[field] {
				x.push(in.worldInfo(f.who, "", field))
			} else {
				in.reportIn("", "macro not defined: %s", name)
				x.push(Str(""))
			}
		case opToText:
			v := &x.vals[len(x.vals)-1]
			*v = asText(*v)
		case opJump:
			f.pc += int(arg)
		case opJumpEmpty:
			if x.vals[len(x.vals)-1].String() != "" {
				f.pc += int(arg)
			} else {
				x.pop()
			}
		case opCmd:
			v := x.pop()
			s := v.String()
			args, spans := strings.TrimLeft(s, " \t"), v.spans()
			if spans != nil {
				spans = cutSpans(spans, len(s)-len(args), len(s))
			}
			in.command(f, &f.p.cmds[arg], args, spans, rCmd)
		case opShift:
			ref := &f.p.cmds[arg]
			// The general command when anything stands in the way of the
			// built-in: a macro, a replacement, /! or a lane rule.
			if b := ref.cell.builtin; b == nil || !b.inline || ref.negate || len(ref.cell.defs) != 0 ||
				in.Policy.CheckCommand(f.who, ref.cell.name) != nil {
				in.command(f, ref, "", nil, rCmd)
				continue
			}
			v := Bool(f.args.shift(1))
			f.status, f.value = v, v
		case opGuard:
			ref := &f.p.cmds[arg]
			skip := int(int32(f.p.code[f.pc]))
			f.pc++
			if b := ref.cell.builtin; b == nil || !b.inline || ref.negate || in.Policy.CheckCommand(f.who, ref.cell.name) != nil {
				f.pc += skip
			}
		case opSetVar, opSetLocal:
			v := asText(x.pop())
			in.setText(f, f.p.vars[arg], v, ins.op() == opSetLocal)
		case opTest:
			v := in.deref(x.pop())
			switch arg {
			case testReturn:
				in.doReturn(v, false)
			case testResult:
				in.doReturn(v, true)
			default:
				f.status, f.value = v, v
			}
		case opCmdDyn:
			v := x.pop()
			in.dynamicCommand(f, v.String(), v.spans())
		case opSend:
			ok := Bool(in.sendText(x.pop().String()))
			f.status, f.value = ok, ok
		case opBreak:
			in.breakOut(f, f.p.breaks[arg], strings.TrimSpace(x.pop().String()))
		case opCondFalse:
			if n := len(x.vals) - 1; x.vals[n].kind == KInt {
				if x.vals[n].n == 0 {
					f.pc += int(arg)
				}
				x.vals = x.vals[:n]
				continue
			}
			if v := x.pop(); !in.deref(v).Bool() {
				f.pc += int(arg)
			}
		case opStatFalse:
			if !f.status.Bool() {
				f.pc += int(arg)
			}
		case opCaptureBegin:
			f.saved = append(f.saved, savedIO{out: f.out, input: f.input, scope: f.scope, capture: true})
			f.out = &bufSink{}
		case opCaptureEnd:
			s := f.saved[len(f.saved)-1]
			f.saved = f.saved[:len(f.saved)-1]
			text := f.out.(*bufSink).joined()
			f.out, f.input = s.out, s.input
			x.push(text)
		case opPipeBegin:
			f.saved = append(f.saved, savedIO{out: f.out, input: f.input, scope: f.scope})
			f.out = &bufSink{}
		case opPipeNext:
			f.input = &stream{f.out.(*bufSink).lineQueue}
			f.out = &bufSink{}
		case opPipeLast:
			f.input = &stream{f.out.(*bufSink).lineQueue}
			f.out = f.saved[len(f.saved)-1].out
		case opPipeEnd:
			f.input = f.saved[len(f.saved)-1].input
			f.saved = f.saved[:len(f.saved)-1]

		case opRefCompare, opRefBinary, opRefIncr, opRefAdd:
			in.fuseRef(f, ins.op(), f.p.vars[arg])

		case opRef:
			c := f.p.vars[arg]
			if (c.hidden != 0 || f.who.Jailed() || c.isRef()) && !in.mayRead(f.who, c) {
				x.push(Str(""))
				continue
			}
			x.push(Value{kind: kRef, ref: unsafe.Pointer(c)})
		case opDeref:
			if v := &x.vals[len(x.vals)-1]; v.kind == kRef {
				*v = in.loadRef(*v)
			}
		case opUnary:
			v := &x.vals[len(x.vals)-1]
			a := in.operand(*v)
			switch arg {
			case unNot:
				*v = Bool(!a.Bool())
			case unMinus:
				*v = negate(a, in.sigfigs())
			default:
				*v = numberValue(a.num(), a)
			}
		case opBinary:
			if n := len(x.vals); fastBinary(arg, &x.vals[n-2], &x.vals[n-1]) {
				x.vals = x.vals[:n-1]
				continue
			}
			b := x.pop()
			a := x.pop()
			v, err := in.binary(arg, a, b)
			if err != nil {
				in.fail("%s", err)
				continue
			}
			x.push(v)
		case opPreIncr:
			if v := &x.vals[len(x.vals)-1]; v.kind == kRef {
				if n, ok := fastInt(v); ok && small(n, 1) {
					*v = in.store(f, v.cell(), Int(n+int64(arg)))
					continue
				}
			}
			ref := x.pop()
			if ref.kind != kRef {
				in.fail("illegal object of assignment")
				continue
			}
			old := in.operand(ref)
			// + on the largest integer gives a float; ++ is an error.
			if n := old.num(); n.kind == KInt && (arg > 0 && n.n == math.MaxInt64 || arg < 0 && n.n == math.MinInt64) {
				op := "++"
				if arg < 0 {
					op = "--"
				}
				in.fail("integer overflow in %s%s", op, ref.cell().name)
				continue
			}
			v, err := arithmetic(binAdd, old, Int(int64(arg)), in.sigfigs())
			if err != nil {
				in.fail("%s", err)
				continue
			}
			x.push(in.store(f, ref.cell(), v))
		case opAssign:
			if n := len(x.vals); arg == binAdd && x.vals[n-2].kind == kRef {
				dst := &x.vals[n-2]
				c := dst.cell()
				if fastBinary(binAdd, dst, &x.vals[n-1]) {
					x.vals = x.vals[:n-1]
					x.vals[n-2] = in.store(f, c, x.vals[n-2])
					continue
				}
			}
			v := in.deref(x.pop())
			ref := x.pop()
			if ref.kind != kRef {
				in.fail("illegal object of assignment")
				continue
			}
			if arg != 0 {
				var err error
				v, err = arithmetic(arg, in.operand(ref), v, in.sigfigs())
				if err != nil {
					in.fail("%s", err)
					continue
				}
			}
			x.push(in.store(f, ref.cell(), v))
		case opAnd, opOr:
			v := &x.vals[len(x.vals)-1]
			*v = in.operand(*v)
			if v.Bool() == (ins.op() == opOr) {
				f.pc += int(arg)
			} else {
				x.pop()
			}
		case opElvis:
			v := &x.vals[len(x.vals)-1]
			*v = in.operand(*v)
			if v.Bool() {
				f.pc += int(arg)
			} else {
				x.pop()
			}
		case opJumpFalse:
			if v := x.pop(); !in.deref(v).Bool() {
				f.pc += int(arg)
			}
		case opPop:
			x.pop()
		case opTry, opCatch, opEndTry, opBlockLit, opForGuard, opForInit, opForNext, opForBack:
			in.blockOp(f, ins.op(), int(arg))
		case opCall:
			n := int(f.p.code[f.pc])
			f.pc++
			in.call(f, &f.p.calls[arg], n)
		case opWarnPercent, opWarnBracket:
			if bit := uint8(1) << (ins.op() - opWarnPercent); in.warned&bit == 0 {
				in.warned |= bit
				in.report("", "%s", f.p.strs[arg])
			}
		}
	}
}

// numberValue is unary plus: the operand as a number.
func numberValue(n number, v Value) Value {
	if v.isData() {
		return Int(0)
	}
	if v.kind != KString && v.kind != KEnum {
		return v
	}
	switch n.kind {
	case KInt:
		return Int(n.n)
	case KFloat:
		return floatValue(n.f, 15)
	}
	return fixed(KDecimal, n.n, n.frac)
}

// calledAsFunction are the built-ins "/!name" does not reach.
var calledAsFunction = map[string]bool{"send": true, "test": true, "substitute": true, "world": true,
	"replace": true, "strip": true, "undeft": true}

// worldFields are those ${world_<field>} names.
var worldFields = map[string]bool{"name": true, "type": true, "character": true, "password": true,
	"host": true, "port": true, "mfile": true}

// store is assignment by an expression (LVAR-10). It gives what the variable
// then holds.
func (in *Interp) store(f *frame, c *VarCell, v Value) Value {
	if v.kind == kRef {
		v.ref = nil
	}
	if n := len(c.locals); n > 0 {
		if b := &c.locals[n-1]; b.to == nil {
			b.val, b.set = v, in.site()
			return v
		}
		cell, at, ok := c.real()
		if !ok {
			in.report("", "%s: the referenced variable is gone", c.name)
			return Str("")
		}
		if at != nil {
			at.val, at.set = v, in.site()
			return v
		}
		c = cell
	}
	// An expression writes the binding a read finds (CTX-31).
	var err error
	if c.scoped != nil && c.scoped.here() != nil {
		err = in.setScoped(f.who, c, in.ctx, v)
	} else {
		err = in.setGlobal(f.who, c, v, in.site())
	}
	if err != nil {
		in.report("", "%s", err)
		if (c.hidden != 0 || f.who.Jailed()) && !in.mayReadGlobal(f.who, c) {
			return Str("")
		}
		s := c.globalSlot()
		s.share()
		return *s
	}
	return v
}

// storeOK is store, reporting whether it wrote.
func (in *Interp) storeOK(f *frame, c *VarCell, v Value) bool {
	if v.kind == kRef {
		v.ref = nil
	}
	cell, at, ok := c.real()
	var err error
	switch {
	case !ok:
		in.report("", "%s: the referenced variable is gone", c.name)
		return false
	case at != nil:
		at.val, at.set = v, in.site()
	case cell.scoped != nil && cell.scoped.here() != nil:
		err = in.setScoped(f.who, cell, in.ctx, v)
	default:
		err = in.setGlobal(f.who, cell, v, in.site())
	}
	if err != nil {
		in.report("", "%s", err)
		return false
	}
	return true
}

func (in *Interp) binary(op int32, a, b Value) (Value, error) {
	switch op {
	case binAdd, binSub, binMul, binDiv:
		return arithmetic(op, in.operand(a), in.operand(b), in.sigfigs())
	case binStrEQ, binStrNE:
		x, y := in.deref(a), in.deref(b)
		return Bool((x.String() == y.String()) == (op == binStrEQ)), nil
	case binGlob, binNotGlob:
		x, y := in.deref(a), in.deref(b)
		m, err := in.matcher(MatchGlob, y.String())
		if err != nil {
			in.report("", "%s", err)
			return Int(0), nil // both operators give 0 (EXP-13)
		}
		_, ok := m.Match(x.String())
		return Bool(ok == (op == binGlob)), nil
	}
	return Bool(compare(op, in.operand(a), in.operand(b))), nil
}

func (in *Interp) send(line string) bool {
	who := in.who()
	if err := in.Policy.Check(who, "send"); err != nil {
		in.report("", "%s", err)
		return false
	}
	world := in.Here()
	if j := who.Jail(); j != nil {
		world = j.World
	}
	if !in.jailSend(who) {
		return false
	}
	if in.heldSend(world) {
		return true
	}
	// The context of a world that is gone sends nowhere (CTX-05).
	if (in.ctx == nil || !in.ctx.gone) && in.Host.Send(world, line) {
		in.echoIf(EchoSent, line)
		return true
	}
	in.report("", "%s", in.notConnected(world, line))
	return false
}

func (in *Interp) breakOut(f *frame, site breakSite, arg string) {
	n := 1
	if arg != "" {
		v, err := strconv.Atoi(arg)
		if err != nil || v < 1 {
			in.report("", "/BREAK syntax error: expected positive integer, found '%s'.", arg)
			f.status = Int(0)
			return
		}
		n = v
	}
	if n <= len(site.loops) {
		f.pc = f.p.loops[site.loops[n-1]]
		return
	}
	f.pc = len(f.p.code) // ends the body (CTL-03)
}

// mayUse reports whether a built-in is still available to the running code.
func (in *Interp) mayUse(name string) bool {
	if in.Policy.HasPrivate() {
		if lv, _ := in.Policy.Level(in.who().SelfRank(), perm.Def{Name: name, Core: true}); lv == perm.Private {
			in.report("", "%s: no such command or macro", name)
			return false
		}
	}
	if err := in.Policy.CheckCommand(in.who(), name); err != nil {
		in.report("", "%s", err)
		return false
	}
	return true
}

// command runs /name with its argument text. A macro replaces a built-in
// command; /@name reaches the built-in.
func (in *Interp) command(f *frame, ref *cmdRef, args string, spans []HistorySpan, ret retKind) {
	if !ref.builtin {
		m := in.lookup(ref.cell, f.who)
		name := ref.name
		if m != nil {
			name = m.Name
		} else if strings.HasPrefix(ref.name, "#") {
			n, _ := strconv.Atoi(ref.name[1:])
			m = in.numbered[n]
			if m != nil && !in.sees(f.who, m) {
				m = nil
			}
		}
		if m != nil && !(m.yields && ref.cell.builtin != nil) {
			if m.Body == "" && ret != rValue {
				// An empty body sends an empty line (LMAC-12).
				ok := Bool(in.sendText(""))
				f.status = Bool(ok.Bool() != ref.negate)
				return
			}
			a := in.newParams()
			a.splitStyled(name, args, spans)
			in.callMacro(m, a, ret, false, ref.negate)
			return
		}
	}
	b := ref.cell.builtin
	if b == nil && ref.builtin && in.Policy.Protected() {
		if m := in.protectedDef(ref.cell, f.who); m != nil {
			a := in.newParams()
			a.splitStyled(m.Name, args, spans)
			in.callMacro(m, a, ret, false, ref.negate)
			return
		}
	}
	// "/!name" negates a macro or a built-in command, but not one of the names
	// that tf runs as a function, unless /!@name says the built-in.
	if b == nil || ref.negate && !ref.builtin && calledAsFunction[b.name] {
		if ref.builtin {
			// The rest of the body is not run (LMAC-14).
			in.unknownName("%s: not a builtin command", ref.name)
			f.pc = len(f.p.code)
			return
		} else {
			missing := ref.name
			in.raise(evNOMACRO, missing, func() { in.unknownName("%s: no such command or macro", missing) })
		}
		// An unknown command leaves %? as it was (LMAC-11).
		switch {
		case ret == rValue:
			in.ex.push(Int(0))
		case ref.negate:
			f.status = Bool(!f.status.Bool())
		}
		return
	}
	if !in.mayUse(ref.cell.name) {
		in.setResult(f, ret, Int(0))
		return
	}
	// Call records are reused: a command is run without allocating.
	call := in.newCall()
	negate := ref.negate // ref may be given back with its text's buffers
	*call = Call{In: in, f: f, Args: args, spans: spans, Name: b.name, ret: ret, negate: negate}
	depth := len(in.ex.frames)
	v := b.fn(call)
	handled := call.done || call.deferred || len(in.ex.frames) != depth
	in.freeCall(call)
	if handled {
		// A command that goes on in a frame of its own is negated there.
		if negate && len(in.ex.frames) > depth {
			in.ex.frames[depth].negate = true
		}
		return
	}
	if negate {
		v = Bool(!v.Bool())
	}
	if ret == rValue {
		in.ex.push(v)
		return
	}
	f.status = v
	if !b.noValue {
		f.value = v
	}
}

func (in *Interp) setResult(f *frame, ret retKind, v Value) {
	if ret == rValue {
		in.ex.push(v)
		return
	}
	f.status, f.value = v, v
}

// dynamicCommand runs a line whose command name came from substitution.
func (in *Interp) dynamicCommand(f *frame, line string, spans []HistorySpan) {
	whole := len(line)
	line = strings.TrimPrefix(line, "/")
	name, args := line, ""
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		name, args = line[:i], strings.TrimLeft(line[i:], " \t")
	}
	ref := cmdRef{}
	for len(name) > 0 && strings.IndexByte("!@/", name[0]) >= 0 {
		ref.negate = ref.negate || name[0] == '!'
		ref.builtin = ref.builtin || name[0] == '@'
		name = name[1:]
	}
	ref.name = name
	if ref.cell = in.cmds[strings.ToLower(name)]; ref.cell == nil {
		ref.cell = &CmdCell{name: strings.ToLower(name)}
	}
	if spans != nil {
		spans = cutSpans(spans, whole-len(args), whole)
	}
	in.command(f, &ref, args, spans, rCmd)
}

// newParams returns a record for a call's parameters; the frame that gets it
// gives it back when dropped.
func (in *Interp) newParams() *argList {
	if n := len(in.params); n > 0 {
		a := in.params[n-1]
		in.params = in.params[:n-1]
		return a
	}
	return &argList{}
}

func (in *Interp) newCall() *Call {
	if n := len(in.calls); n > 0 {
		c := in.calls[n-1]
		in.calls = in.calls[:n-1]
		return c
	}
	return new(Call)
}

func (in *Interp) freeCall(c *Call) {
	*c = Call{}
	in.calls = append(in.calls, c)
}

// callMacro pushes the frame for a macro call. The body runs with the
// authority of both the caller and the definer.
func (in *Interp) callMacro(m *Macro, args *argList, ret retKind, isFunc, negate bool) {
	// A body that does not compile leaves %? as it was (ERR-3).
	broken := false
	failed := func() {
		if ret == rValue {
			in.ex.push(Str(""))
		} else if !broken && len(in.ex.frames) > in.floor {
			in.ex.top().status = Int(0)
		}
	}
	caller := in.who()
	if err := in.Policy.CheckCall(caller, m.def()); err != nil {
		in.report("", "%s", err)
		failed()
		return
	}
	var who *perm.Principal
	if m.exported {
		var err error
		if who, err = in.Policy.CallExported(caller, m.Principal, m.Name); err != nil {
			in.report("", "%s", err)
			failed()
			return
		}
	} else {
		who = perm.Call(caller, m.Principal)
	}
	m.used[usedName]++
	if !in.pushMacro(m, args, ret, who) {
		broken = m.err != nil
		failed()
		return
	}
	f := in.ex.top()
	f.isFunc, f.negate, f.params = isFunc, negate, args
}

// pushMacro pushes a body to run as who.
func (in *Interp) pushMacro(m *Macro, args *argList, ret retKind, who *perm.Principal) bool {
	if len(in.jails) > 0 && in.jailStopped(m, who) || in.tooDeep() {
		return false
	}
	p, err := in.macroProto(m)
	if err != nil {
		in.reportIn(m.Name, "%s", err)
		return false
	}
	f := in.newFrame(fMacro, ret)
	prev := f.who
	f.p, f.args, f.name, f.who, f.lib, f.unnamed = p, args, m.Name, who, m.lib, false
	if in.enumOn(in.vMecho) {
		f.hush, f.unseen = m.has('i'), !in.sees(in.entryWho, m)
	}
	if prev != who {
		in.cross(f, prev, who)
	}
	in.enter(f, true)
	if in.dbg != nil {
		in.dbg.entered(f, m)
	}
	return true
}

// tooDeep reports, and says, that one more macro body or evaluated text would
// pass %max_recur.
func (in *Interp) tooDeep() bool {
	limit := maxFrames + 1
	if in.vMaxRecur.isSet {
		if n := in.intValue(in.vMaxRecur); n > 0 && n < maxFrames {
			limit = int(n)
		}
	}
	if c := in.app.ceil.Recursion; c > 0 && c < limit {
		limit = c
	}
	// %max_recur allows one level less than it says (LMAC-18).
	if in.depth < limit-1 && len(in.ex.frames) < maxFrames {
		return false
	}
	in.ended(EndRecursion)
	in.report("", "recursion count exceeded %%max_recur (%d)", limit)
	return true
}

// call runs a function call in an expression.
func (in *Interp) call(f *frame, site *callSite, n int) {
	x := &in.ex
	fn := site.fn
	// A data function gives way to a macro or command of its name.
	var own *Macro
	if fn == nil && site.data != nil {
		own = in.override(site.cell, f)
	}
	if fn == nil && site.data != nil && own == nil && (site.cell.builtin == nil || site.cell.builtin.dataToo) {
		if msg := site.data.arity(n); msg != "" {
			x.vals = x.vals[:len(x.vals)-n]
			in.fail("%s: %s", site.name, msg)
			return
		}
		fn = site.data
	}
	if fn != nil {
		var args []Value
		if k := len(in.argBufs); k > 0 {
			args, in.argBufs = in.argBufs[k-1][:0], in.argBufs[:k-1]
		}
		args = append(args, x.vals[len(x.vals)-n:]...)
		x.vals = x.vals[:len(x.vals)-n]
		if !in.mayUse(fn.Name) {
			x.push(Str(""))
			return
		}
		if !fn.Refs {
			i := 0
			// A variable only looked into stays its own (data_value.go).
			if fn.borrows && len(args) > 0 && args[0].kind == kRef {
				if c := args[0].cell(); c.isRef() && !in.mayRead(f.who, c) {
					args[0] = Str("")
				} else {
					args[0] = *c.slot()
					args[0].share()
				}
				i = 1
			}
			for ; i < len(args); i++ {
				args[i] = in.deref(args[i])
			}
		}
		call := in.newCall()
		*call = Call{In: in, f: f, Name: fn.Name, ret: rValue}
		v, err := fn.Fn(call, args)
		handled := call.done || call.deferred
		in.freeCall(call)
		clear(args)
		in.argBufs = append(in.argBufs, args)
		if err != nil {
			in.fail("%s: %s", fn.Name, err)
			return
		}
		// An error a /try takes leaves the statement at once: nothing is
		// assigned from what the function could not give.
		if in.thrown != nil && !handled && in.catchThrown() {
			return
		}
		if !handled {
			x.push(v)
		}
		return
	}
	args := x.vals[len(x.vals)-n:]
	for i := range args {
		args[i] = in.deref(args[i])
	}
	m := own
	if m == nil {
		m = in.lookup(site.cell, f.who)
	}
	if m != nil {
		a := in.newParams()
		a.join(m.Name, args)
		x.vals = x.vals[:len(x.vals)-n]
		in.callMacro(m, a, rValue, true, false)
		return
	}
	var a Value
	if n > 0 {
		a = args[0]
	}
	x.vals = x.vals[:len(x.vals)-n]
	if site.cell.builtin != nil {
		if n > 1 {
			in.fail("%s: command called as function must have 0 or 1 argument", site.name)
			return
		}
		in.command(f, &cmdRef{cell: site.cell, name: site.name, builtin: true}, a.String(), a.spans(), rValue)
		return
	}
	in.fail("%s: no such function", site.name)
}

// macroName is the name of the macro whose code is running, or "".
func (in *Interp) macroName() string {
	for i := len(in.ex.frames) - 1; i >= 0; i-- {
		switch f := in.ex.frames[i]; f.kind {
		case fMacro:
			return f.name
		case fNative:
			if !f.through {
				return ""
			}
		case fLine:
			return ""
		}
	}
	return ""
}

// who is the authority of the running code, or of the host input.
func (in *Interp) who() *perm.Principal {
	if n := len(in.ex.frames); n > 0 {
		return in.ex.frames[n-1].who
	}
	return in.entryWho
}

// location is the file and line being loaded, for diagnostics (ERR-2).
func (in *Interp) location() string {
	for i := len(in.ex.frames) - 1; i >= 0; i-- {
		if l := in.ex.frames[i].load; l != nil {
			start, end := in.line(l.line.start), in.line(l.line.end)
			switch {
			case start == 0:
				return l.src.Name + ": "
			case start == end:
				return fmt.Sprintf("%s, line %d: ", l.src.Name, start)
			}
			return fmt.Sprintf("%s, lines %d-%d: ", l.src.Name, start, end)
		}
	}
	return ""
}

// fileLevel is the command name used for an expression error: LOAD while a
// file's own line runs (ERR-2).
func (in *Interp) fileLevel(cmd string) string {
	if in.macroName() == "" && in.location() != "" {
		return "LOAD"
	}
	return cmd
}

// reportIn prints a diagnostic under a macro or command name.
func (in *Interp) reportIn(name, format string, args ...any) {
	if in.deferThrow(format, args) {
		return
	}
	if name != "" {
		name += ": "
	}
	// A diagnostic may be several messages, one per line.
	in.countError()
	loc := in.location()
	for _, line := range strings.Split(fmt.Sprintf(format, args...), "\n") {
		if in.dbg != nil && in.dbg.report("% "+loc+name+line) {
			continue
		}
		in.warn("% " + loc + name + line)
	}
}

// report prints a diagnostic for the running code. cmd names a built-in
// command, used when no macro is running.
func (in *Interp) report(cmd, format string, args ...any) {
	name := in.macroName()
	if name == "" {
		name = cmd
	}
	in.reportIn(name, format, args...)
}

// fail reports a run-time error and abandons the running body.
func (in *Interp) fail(format string, args ...any) {
	if msg := fmt.Sprintf(format, args...); in.thrown == nil {
		kind := "expression"
		if strings.HasSuffix(msg, "no such function") {
			kind = "unknown"
		}
		for _, a := range args {
			if k, ok := catchable(a); ok {
				kind = k
			}
		}
		if in.throwNow(kind, msg) {
			return
		}
	} else if in.catchThrown() {
		return
	}
	in.report("", format, args...)
	in.abandon()
}
