package lang

import (
	"strconv"
	"strings"
)

// forRange is /for_range name first last body: body is run for each integer
// from first to last, with name local to the loop. The body is compiled once
// and each pass is like /eval of it, so a loop costs about as much as /while.
// Its status is the variable's final value, or 1 if there is no pass.
func (in *Interp) forRange(c *Call) Value {
	var word [3]string
	rest := c.Args
	for i := range word {
		rest = strings.TrimLeft(rest, " \t")
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		word[i], rest = rest[:end], rest[end:]
	}
	name := word[0]
	first, err1 := strconv.ParseInt(word[1], 10, 64)
	last, err2 := strconv.ParseInt(word[2], 10, 64)
	if !validName(name) || err1 != nil || err2 != nil {
		return c.err("usage: /for_range name first last body")
	}
	if first > last {
		return Int(1)
	}
	if in.full() || in.tooDeep() {
		return Int(0)
	}
	body := strings.TrimLeft(rest, " \t")
	p, ok := c.evalProto(body, false)
	smap, mapped := c.mapped(body)
	if !mapped {
		smap = c.here(body)
	}
	if ok {
		// A frame gives the buffers of code that is not cached back when it
		// ends, and every pass runs this code.
		p.buf = nil
	}

	loop := in.newFrame(fNative, c.ret)
	loop.through = true
	reported := !ok // by evalProto, for the first pass
	in.enter(loop, true)
	cell, at := in.varCell(name), in.site()
	cell.let(&loop.own, Int(first), at) // a new scope: never a reference
	next, started := first, false
	loop.native = func(f *frame) bool {
		if started {
			v := in.read(f, cell)
			next = v.Int() + 1
			in.letVar(f, cell, &f.own, Int(next))
		}
		started = true
		if next > last {
			f.status = Int(next)
			return false
		}
		// An empty body has no statement to be stopped at.
		in.count++
		if in.count >= in.nextCheck || in.interrupted.Load() {
			depth := len(in.ex.frames)
			if in.check(); len(in.ex.frames) < depth {
				return true
			}
		}
		if !ok {
			// A body that does not compile is reported on every pass, as
			// /eval would.
			if reported {
				reported = false
			} else if _, err := in.body(body, smap, false); err != nil {
				in.report("", "%s", err)
			}
			return true
		}
		pass := in.newFrame(fEval, rNone)
		pass.p = p
		in.enter(pass, true)
		return true
	}
	c.deferred = true
	return Value{}
}
