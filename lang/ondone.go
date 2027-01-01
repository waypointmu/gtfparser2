package lang

// /ondone -p<pid>|-c<world>|-h<handle> = body (PROP-40 to -42): body runs once
// when the process ends, the connect attempt succeeds or fails, or the stream
// closes. It never runs at once: it becomes a process due now, so it runs at
// the scheduler's next turn, with the authority of whoever registered it.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type doneWait struct {
	kind  byte // 'p', 'c' or 'h'
	id    int
	world string // 'c': the world waited for
	pid   int    // the callback's own
	body  string
	who   *perm.Principal
	site  SiteID
	lib   string
	in    string // the world the body runs in
}

// finished is how something ended, for a registration made afterwards.
type finished struct {
	ok     bool
	reason string
	result Value
	who    *perm.Principal
}

const maxFinishedKept = 256

func remember(m *map[int]finished, id int, f finished) {
	if *m == nil {
		*m = map[int]finished{}
	}
	if len(*m) >= maxFinishedKept {
		oldest := id
		for k := range *m {
			oldest = min(oldest, k)
		}
		delete(*m, oldest)
	}
	if _, ok := (*m)[id]; !ok {
		(*m)[id] = f
	}
}

func (in *Interp) ondone(c *Call) Value {
	who := c.f.who
	if err := in.Policy.Check(who, "hook"); err != nil {
		return c.report("%s", err)
	}
	head, body := splitEq(strings.TrimLeft(c.Args, " \t"))
	head = strings.TrimSpace(head)
	if len(head) < 2 || head[0] != '-' || !strings.ContainsRune("pch", rune(head[1])) || body == "" {
		return c.report("usage: /ondone -p<pid>|-c<world>|-h<handle> = body")
	}
	arg := strings.TrimSpace(head[2:])
	w := &doneWait{kind: head[1], body: body, who: who.Stored(), site: in.site(), lib: c.f.lib, in: in.Here()}
	var done *finished
	switch w.kind {
	case 'p':
		id, err := strconv.Atoi(arg)
		f, ended := in.add.finished[id]
		p, t := in.process(id), in.taskByPID(id)
		switch {
		case err == nil && p != nil && in.mayControl(who, p):
		case err == nil && t != nil && may(who, t.who):
		case err == nil && ended && may(who, f.who):
			done = &f
		default:
			return c.report("no process %s", arg)
		}
		w.id = id
	case 'h':
		id, _ := in.handle(who, arg)
		if id == 0 {
			n, err := strconv.Atoi(arg)
			f, ended := in.add.closed[n]
			if err != nil || !ended || !may(who, f.who) {
				return c.report("%s: bad handle", arg)
			}
			id, done = n, &f
		}
		w.id = id
	case 'c':
		if w.world = arg; arg == "" {
			w.world = in.Here()
		}
		if w.world == "" {
			return c.report("no world")
		}
		if err := in.Policy.CheckWorld(who, w.world); err != nil {
			return c.report("%s", err)
		}
		if s, ok := in.socket(w.world); ok && s.Connected {
			done = &finished{ok: true, result: Str(w.world)}
		}
	}
	in.lastPID++
	w.pid = in.lastPID
	if done != nil {
		in.fireDone(w, *done)
	} else {
		if err := in.jailAdmit("callbacks", w.who); err != nil {
			return c.report("%s", err)
		}
		in.add.done = append(in.add.done, w)
	}
	return Int(int64(w.pid))
}

// fireDone makes the callback a process that is due now.
func (in *Interp) fireDone(w *doneWait, f finished) {
	if jailGone(w.who) {
		return
	}
	p := &Process{PID: w.pid, Left: 1, Command: w.body, Site: w.site, who: w.who, lib: w.lib, World: w.in,
		Next: in.Now(), event: &eventInfo{name: "ondone", lane: in.Policy.LaneName(w.who),
			source: in.Location(w.site).File,
			data:   in.scriptMap("ok", Bool(f.ok), "reason", Str(f.reason), "result", f.result)}}
	i, _ := slices.BinarySearchFunc(in.procs, p.PID, func(p *Process, n int) int { return p.PID - n })
	in.procs = slices.Insert(in.procs, i, p)
}

// settle fires the callbacks that f picks.
func (in *Interp) settle(match func(*doneWait) bool, result finished) {
	if len(in.add.done) == 0 {
		return
	}
	var fired []*doneWait
	in.add.done = slices.DeleteFunc(in.add.done, func(w *doneWait) bool {
		if !match(w) {
			return false
		}
		fired = append(fired, w)
		return true
	})
	for _, w := range fired {
		in.fireDone(w, result)
	}
}

func (in *Interp) pidDone(pid int, who *perm.Principal, ok bool) {
	f := finished{ok: ok, result: Str(""), who: who}
	if !ok {
		f.reason = "cancelled"
	}
	remember(&in.add.finished, pid, f)
	in.settle(func(w *doneWait) bool { return w.kind == 'p' && w.id == pid }, f)
}

// processEnded is told of a process as it is removed: it ended by itself if
// nothing was left for it to do.
func (in *Interp) processEnded(p *Process) {
	if !p.dead {
		in.pidDone(p.PID, p.who, p.Left == 0 || p.Quote && len(p.lines.lines) == 0)
	}
}

func (in *Interp) streamClosed(n int, s *stream1) {
	f := finished{ok: true, result: Int(int64(s.status)), who: s.who}
	remember(&in.add.closed, n, f)
	in.settle(func(w *doneWait) bool { return w.kind == 'h' && w.id == n }, f)
}

// connectEnded settles the callbacks of a connect attempt.
func (in *Interp) connectEnded(world string, ok bool, reason string) {
	f := finished{ok: ok, reason: reason, result: Str(world)}
	in.settle(func(w *doneWait) bool { return w.kind == 'c' && strings.EqualFold(w.world, world) }, f)
}

// connectEvent reads the hook events that end a connect attempt.
func (in *Interp) connectEvent(event, world string, args []string) {
	switch event {
	case "CONNECT":
		in.connectEnded(world, true, "")
	case "CONFAIL", "DISCONNECT":
		reason := "disconnected"
		if event == "CONFAIL" {
			reason = "error"
			if len(args) > 1 {
				reason = strings.Join(args[1:], " ")
			}
		}
		in.connectEnded(world, false, reason)
	}
}
