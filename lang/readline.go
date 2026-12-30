package lang

// Reading a line the person types: tfread() of the input stream where no pipe
// feeds it. The engine never blocks: the run is set aside, whole, and the next
// typed line goes to it instead of being run. As in tf, only what a person's
// typed line started may read; triggers, hooks, timers and host calls may not.

import "slices"

type typedRead struct {
	cell    *VarCell
	site    SiteID
	world   *workspace // where it reads; removing that world ends it
	held    *heldRun
	line    string
	eof     bool
	waiting bool
}

const maxReads = 8

// Reading is how many reads wait for a typed line; nread() in a script.
func (in *Interp) Reading() int { return len(in.add.reads) }

// SupplyLine gives the newest waiting read a line. It reports false if none
// waits, or if script is running. Type and a typed Exec do this themselves.
func (in *Interp) SupplyLine(line string) bool { return in.supply(line, false) }

// EndRead ends the newest waiting read without a line: tfread() gives -1.
func (in *Interp) EndRead() bool { return in.supply("", true) }

// CancelReads stops every script that waits for a typed line.
func (in *Interp) CancelReads() int { return in.cancelReads(func(*typedRead) bool { return true }) }

// feedsReader reports that line, coming from the current source, belongs to a
// waiting read.
func (in *Interp) feedsReader() bool {
	return len(in.add.reads) > 0 && in.source != nil && in.source.Typed && in.nest == 0 && len(in.ex.frames) == 0
}

func (in *Interp) supply(line string, eof bool) bool {
	n := len(in.add.reads)
	if n == 0 || in.nest > 0 || len(in.ex.frames) > 0 {
		return false
	}
	r := in.add.reads[n-1]
	in.add.reads = in.add.reads[:n-1]
	r.line, r.eof = line, eof
	in.resumeRead(r, false)
	return true
}

func (in *Interp) cancelReads(match func(*typedRead) bool) int {
	var out []*typedRead
	in.add.reads = slices.DeleteFunc(in.add.reads, func(r *typedRead) bool {
		if !match(r) {
			return false
		}
		out = append(out, r)
		return true
	})
	if in.nest > 0 || len(in.ex.frames) > 0 {
		// Called from script: the held frames are simply let go.
		return len(out)
	}
	for _, r := range out {
		in.resumeRead(r, true)
	}
	return len(out)
}

// resumeRead goes on with a read's run, apart from any run suspended by Pump.
// It runs to the end, or to its next read.
func (in *Interp) resumeRead(r *typedRead, stop bool) {
	other, yield := in.held, in.yield
	in.held, in.yield = r.held, nil
	in.held.stop = stop
	in.interrupted.Store(false)
	in.Resume()
	in.held, in.yield = other, yield
}

// readTyped is tfread() from the keyboard. The result comes from a frame that
// parks the run.
func (in *Interp) readTyped(c *Call, cell *VarCell) (Value, error) {
	if in.nest != 1 || in.floor != 0 || !in.typedRun() || in.current != nil || in.Reading() >= maxReads {
		return in.badStream("tfread", "keyboard can only be read from a command line command.")
	}
	if err := in.Policy.Check(c.f.who, "input"); err != nil {
		return in.badStream("tfread", "%s", err)
	}
	if in.full() {
		return Int(-1), nil
	}
	read := &typedRead{cell: cell, site: in.site(), world: in.ctx}
	f := in.newFrame(fNative, rValue)
	f.native = func(f *frame) bool {
		if !read.waiting {
			if in.interrupted.Load() {
				f.status = Int(-1)
				return false
			}
			read.waiting = true
			in.park(read)
			return true
		}
		if in.interrupted.Load() {
			in.check() // cancelled: unwinds
			return true
		}
		if read.eof {
			f.status = Int(-1)
		} else {
			in.store(f, read.cell, Str(read.line))
			f.status = Int(int64(len(read.line)))
		}
		f.value = f.status
		return false
	}
	in.enter(f, false)
	c.deferred = true
	return Value{}, nil
}

func (in *Interp) park(r *typedRead) {
	other := in.held
	in.held = nil
	in.hold(in.ctx, func(v Value) { in.last = v })
	r.held, in.held = in.held, other
	in.add.reads = append(in.add.reads, r)
}
