package lang

import (
	"cmp"
	"maps"
	"slices"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// What a host asks of the engine: how a run ended, its processes and macros.
// Each is for the goroutine that owns the Interp; only Interrupt is not.

// Ending says why the last outermost run stopped. When more than one thing
// happened the later in this list is reported.
type Ending uint8

const (
	EndNormal      Ending = iota
	EndError              // a body was abandoned (ERR-3)
	EndRecursion          // %max_recur
	EndInstrLimit         // %max_instr
	EndInterrupted        // Interrupt
)

// LastEnding is how the last outermost run, or the one going on, has ended.
func (in *Interp) LastEnding() Ending { return in.ending }

func (in *Interp) ended(how Ending) { in.ending = max(in.ending, how) }

// Processes lists the running processes in the order of their numbers.
func (in *Interp) Processes() []Process {
	out := make([]Process, 0, len(in.procs))
	for _, p := range in.procs {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Process) int { return cmp.Compare(a.PID, b.PID) })
	return out
}

// Principal is the authority the process runs with.
func (p Process) Principal() *perm.Principal { return p.who }

// Kill ends process pid for the host.
func (in *Interp) Kill(pid int) bool {
	p := in.process(pid)
	if p == nil {
		return in.CancelTask(pid)
	}
	in.endProcess(p)
	return true
}

// Due numbers the timed processes whose time has come, earliest first. A host
// that runs them one at a time, with RunProcess, can yield or stop between them.
func (in *Interp) Due() []int {
	now := in.Now()
	var due []*Process
	for _, p := range in.procs {
		if !p.OnPrompt && p.busy == 0 && !p.Next.After(now) {
			due = append(due, p)
		}
	}
	slices.SortStableFunc(due, func(a, b *Process) int { return a.Next.Compare(b.Next) })
	pids := make([]int, len(due))
	for i, p := range due {
		pids[i] = p.PID
	}
	if in.async != nil {
		return in.asyncDue(pids)
	}
	return pids
}

// RunProcess runs one step of process pid. It reports false if there is none.
func (in *Interp) RunProcess(pid int) bool {
	p := in.process(pid)
	if p == nil {
		if t := in.taskByPID(pid); t != nil {
			in.startTask(t, false, func() {})
			return true
		}
		return false
	}
	in.step(p)
	return true
}

// Macros is every definition, oldest first. The list is the caller's; the
// macros are not to be changed.
func (in *Interp) Macros() []*Macro {
	out := make([]*Macro, 0, len(in.numbered))
	for _, n := range slices.Sorted(maps.Keys(in.numbered)) {
		out = append(out, in.numbered[n])
	}
	return out
}

// MacroByNumber is macro number n, or nil.
func (in *Interp) MacroByNumber(n int) *Macro { return in.numbered[n] }

// UndefID removes macro number n for the host.
func (in *Interp) UndefID(n int) bool {
	m := in.numbered[n]
	if m == nil {
		return false
	}
	in.remove(m)
	return true
}
