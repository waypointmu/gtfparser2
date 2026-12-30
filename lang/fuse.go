package lang

import "unsafe"

// Superinstructions. The first word of a common run of instructions is
// replaced by one that does the work of all of them; its operand is still the
// variable of the opRef it replaces, and the words after it stay as they were.
// So no offset, statement or jump target moves, and when the short way does
// not apply (a value that is not a small integer, a variable that is private)
// it only does what opRef did and the rest runs as compiled.

// Build or test with -tags nofuse to leave the code as compiled (noFuse), and
// compare results with and without the pass.

func fuse(code []instr) {
	if noFuse {
		return
	}
	for pc := 0; pc < len(code); pc++ {
		o := code[pc].op()
		if o.wide() {
			pc++
			continue
		}
		a := code[pc].a()
		switch {
		case o == opStmt && is(code, pc+1, opGuard):
			code[pc] = word(opStmtGuard, a)
		case o != opRef:
		case operand(code, pc+1) && is(code, pc+2, opBinary) && comparison(code[pc+2].a()) &&
			is(code, pc+3, opDeref) && is(code, pc+4, opCondFalse):
			code[pc] = word(opRefCompare, a)
		case operand(code, pc+1) && is(code, pc+2, opBinary) && fastOp(code[pc+2].a()):
			code[pc] = word(opRefBinary, a)
		case is(code, pc+1, opPreIncr) && testsValue(code, pc+2):
			code[pc] = word(opRefIncr, a)
		case operand(code, pc+1) && is(code, pc+2, opAssign) && code[pc+2].a() == binAdd && testsValue(code, pc+3):
			code[pc] = word(opRefAdd, a)
		}
	}
}

func is(code []instr, pc int, o op) bool { return pc < len(code) && code[pc].op() == o }

// operand reports an instruction that only reads an integer or a variable.
func operand(code []instr, pc int) bool { return is(code, pc, opInt) || is(code, pc, opRef) }

// testsValue reports "opDeref; opTest testValue" at pc: the end of /test.
func testsValue(code []instr, pc int) bool {
	return is(code, pc, opDeref) && is(code, pc+1, opTest) && code[pc+1].a() == testValue
}

func comparison(op int32) bool {
	switch op {
	case binEQ, binNE, binLT, binLE, binGT, binGE:
		return true
	}
	return false
}

// fastOp reports an operator fastBinary has.
func fastOp(op int32) bool {
	return comparison(op) || op == binAdd || op == binSub || op == binMul
}

// fastVar reads a variable as a small integer, if the running code may.
func fastVar(f *frame, c *VarCell) (int64, bool) {
	if c.hidden != 0 || f.who.Jailed() || c.isRef() {
		return 0, false
	}
	return fastInt(c.slot())
}

// fastOperand is what the opInt or opRef at pc gives.
func fastOperand(f *frame, pc int) (int64, bool) {
	ins := f.p.code[pc]
	if ins.op() == opInt {
		return int64(ins.a()), true
	}
	// The word may itself be a superinstruction by now: it has the same operand.
	return fastVar(f, f.p.vars[ins.a()])
}

// skipFallback follows the jump over the general command that ends a compiled
// /test, so that it is not dispatched.
func skipFallback(f *frame) {
	if code := f.p.code; f.pc < len(code) && code[f.pc].op() == opJump {
		f.pc += 1 + int(code[f.pc].a())
	}
}

// fuseRef runs the superinstruction o, which starts at f.pc-1.
func (in *Interp) fuseRef(f *frame, o op, c *VarCell) {
	x := &in.ex
	if n, ok := fastVar(f, c); ok {
		code := f.p.code
		switch o {
		case opRefCompare, opRefBinary:
			if k, ok := fastOperand(f, f.pc); ok {
				v, w := Int(n), Int(k)
				if fastBinary(code[f.pc+1].a(), &v, &w) {
					if o == opRefBinary {
						x.push(v)
						f.pc += 2
						return
					}
					jump := int(code[f.pc+3].a())
					f.pc += 4
					if v.n == 0 {
						f.pc += jump
					}
					return
				}
			}
		case opRefIncr:
			if by := int64(code[f.pc].a()); small(n, 1) {
				v := in.store(f, c, Int(n+by))
				f.status, f.value = v, v
				f.pc += 3
				skipFallback(f)
				return
			}
		case opRefAdd:
			if k, ok := fastOperand(f, f.pc); ok && small(n, k) {
				v := in.store(f, c, Int(n+k))
				f.status, f.value = v, v
				f.pc += 4
				skipFallback(f)
				return
			}
		}
	}
	// What opRef does.
	if (c.hidden != 0 || f.who.Jailed() || c.isRef()) && !in.mayRead(f.who, c) {
		x.push(Str(""))
		return
	}
	x.push(Value{kind: kRef, ref: unsafe.Pointer(c)})
}

// plain is the instruction that fuse() replaced by o.
func (o op) plain() op {
	switch o {
	case opRefCompare, opRefBinary, opRefIncr, opRefAdd:
		return opRef
	case opStmtGuard:
		return opStmt
	}
	return o
}
