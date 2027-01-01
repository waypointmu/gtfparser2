package engine

import (
	"slices"
	"strconv"

	"github.com/waypointmu/gtfparser2/v2/lang"
)

// TaskKind is what a task is.
type TaskKind uint8

const (
	TaskRun     TaskKind = iota // running or queued input
	TaskProcess                 // a /repeat or /quote
)

// TaskID names a task. N is a RunID, or the pid /ps and /kill use.
type TaskID struct {
	Kind TaskKind
	N    int
}

// Task states.
const (
	StateRunning = "running"
	StateYielded = "yielded" // suspended at the end of a time slice
	StateQueued  = "queued"
	StateWaiting = "waiting" // a process between runs
)

// Task is something running or going to run. It is a copy.
type Task struct {
	ID    TaskID
	State string
	What  string        // the input of a run; empty for a process
	At    lang.Location // the line that made a process
}

// Tasks lists the running run, the queued ones and the processes.
func (e *Engine) Tasks() []Task {
	var out []Task
	if e.depth > 0 {
		out = append(out, e.current)
	}
	if r := e.waiting(); r != nil {
		out = append(out, Task{ID: TaskID{TaskRun, int(r.q.id)}, State: StateYielded, What: r.q.describe()})
	}
	for _, q := range e.queue {
		out = append(out, Task{ID: TaskID{TaskRun, int(q.id)}, State: StateQueued, What: q.describe()})
	}
	return append(append(out, e.processes()...), e.awaiting()...)
}

func (e *Engine) processes() []Task {
	var out []Task
	for _, it := range e.in.Items() {
		if it.Kind != "process" {
			continue
		}
		pid, err := strconv.Atoi(it.Name)
		if err != nil {
			continue
		}
		out = append(out, Task{ID: TaskID{TaskProcess, pid}, State: StateWaiting, At: it.Defined})
	}
	return out
}

func (e *Engine) hasProcess(pid int) bool {
	return slices.ContainsFunc(e.processes(), func(t Task) bool { return t.ID.N == pid })
}

// kill removes a process through /kill's own implementation, which a macro
// cannot replace and which applies the lane rules.
func (e *Engine) kill(pid int) bool {
	kill, ok := e.in.Command("kill")
	if !ok || !e.hasProcess(pid) {
		return false
	}
	kill(e.in, strconv.Itoa(pid))
	return !e.hasProcess(pid)
}

// Stop ends one task and reports whether it did.
func (e *Engine) Stop(id TaskID) bool {
	if id.Kind == TaskProcess {
		return e.kill(id.N)
	}
	if id.Kind == TaskWait {
		return e.in.CancelTask(id.N)
	}
	if e.depth > 0 && id == e.current.ID {
		e.Interrupt()
		return true
	}
	if r := e.waiting(); r != nil && id.N == int(r.q.id) {
		e.abort()
		return true
	}
	i := slices.IndexFunc(e.queue, func(q *item) bool { return int(q.id) == id.N })
	if i < 0 {
		return false
	}
	q := e.queue[i]
	e.queue = slices.Delete(e.queue, i, i+1)
	q.finish(Outcome{Aborted: Dropped})
	return true
}

// StopAll removes every process, drops all queued work and interrupts the
// running script. It returns the number of tasks stopped.
func (e *Engine) StopAll() int {
	n := 0
	for _, t := range e.processes() {
		if e.kill(t.ID.N) {
			n++
		}
	}
	n += e.in.CancelAll()
	dropped := e.queue
	e.queue = nil
	if e.waiting() != nil {
		e.abort()
		n++
	}
	if e.depth > 0 {
		e.Interrupt()
		n++
	}
	for _, q := range dropped {
		q.finish(Outcome{Aborted: Dropped}) // may submit anew
	}
	return n + len(dropped)
}

// waiting is the started work that is not the run now executing.
func (e *Engine) waiting() *active {
	if r := e.active; r != nil && (e.depth == 0 || e.current.ID.N != int(r.q.id)) {
		return r
	}
	return nil
}

// abort ends the suspended work now, or, called from a script, marks it to end
// at the next Pump.
func (e *Engine) abort() {
	e.active.aborted = true
	if e.depth == 0 {
		e.resume()
	}
}
