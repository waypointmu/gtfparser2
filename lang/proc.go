package lang

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/perm"
)

// Processes and timers (/repeat, /quote). The host owns the clock: Interp.Now
// gives the time, NextDue says when to call RunDue, and nothing runs by itself.

// ShellHost is a Host that can run shell commands, for /quote !.
type ShellHost interface {
	Shell(command string) (lines []string, status int, err error)
}

// Process is one /repeat or /quote.
type Process struct {
	PID      int
	Quote    bool
	World    string
	Interval time.Duration
	Next     time.Time
	Left     int // runs left; -1 is no limit
	Command  string
	OnPrompt bool
	Site     SiteID // where it was created
	who      *perm.Principal
	lib      string    // library that made it
	lines    lineQueue // /quote: what is left to produce
	prefix   string
	disp     disposition
	echoDisp bool
	dead     bool
	killed   bool // the KILL hook has run
	busy     int  // waiting scripts that a run of it started
	// event is what an /ondone callback's event_data() gives.
	event *eventInfo
}

type disposition uint8

const (
	dispSend disposition = iota
	dispExec
	dispEcho
)

func (in *Interp) process(pid int) *Process {
	i, ok := slices.BinarySearchFunc(in.procs, pid, func(p *Process, n int) int { return cmp.Compare(p.PID, n) })
	if !ok {
		return nil
	}
	return in.procs[i]
}

// processKilled runs the KILL hook, once, when a process has ended or has been
// killed. A process that ends by itself runs it after its last step.
func (in *Interp) processKilled(p *Process) {
	if p.killed || len(in.hooks[evKILL]) == 0 && in.dbg == nil {
		return
	}
	p.killed = true
	if len(in.hooks[evKILL]) == 0 {
		in.seeEvent(SeenEvent{Name: "KILL", World: in.Here(), Text: strconv.Itoa(p.PID)})
		return
	}
	in.fireHooks(evKILL, strconv.Itoa(p.PID), in.Here(), p.who, nil)
}

// endProcess is removeProcess for one that ends now, with no step of it left to run.
func (in *Interp) endProcess(p *Process) {
	in.removeProcess(p)
	in.processKilled(p)
}

// mayControl: a task is seen and stopped by its own lane and higher ones
// (SEAM-RUN-41).
func (in *Interp) mayControl(who *perm.Principal, p *Process) bool {
	if who.Jailed() {
		return p.who.Jail() == who.Jail()
	}
	return who.Rank() >= p.who.Rank()
}

// Overdue counts the timers more than by late.
func (in *Interp) Overdue(by time.Duration) int {
	n := 0
	for _, p := range in.procs {
		if !p.OnPrompt && p.busy == 0 && in.Now().Sub(p.Next) > by {
			n++
		}
	}
	return n
}

// NextDue returns when the earliest timed process is to run.
func (in *Interp) NextDue() (time.Time, bool) {
	var t time.Time
	ok := false
	for _, p := range in.procs {
		if !p.OnPrompt && p.busy == 0 && (!ok || p.Next.Before(t)) {
			t, ok = p.Next, true
		}
	}
	if in.async != nil {
		return in.asyncNext(t, ok)
	}
	return t, ok
}

// RunDue runs, once each, the processes whose time has come. Delays count from
// the scheduled time, so a late one is due again at once and catches up
// (PROC-01).
func (in *Interp) RunDue() {
	for _, pid := range in.Due() {
		in.RunProcess(pid)
	}
}

// SetPrompt records a world's prompt and gives the processes that wait for one
// their step. No hook runs: it is for an application that has already dealt
// with the prompt, or that made it.
func (in *Interp) SetPrompt(world, text string) {
	if w := in.space(world); w != nil {
		w.prompt = text
	}
	in.promptWaiters(world)
}

// Prompt is the last prompt recorded for a world.
func (in *Interp) Prompt(world string) string {
	if w := in.spaces[strings.ToLower(world)]; w != nil {
		return w.prompt
	}
	return ""
}

func (in *Interp) promptWaiters(world string) {
	for _, p := range slices.Clone(in.procs) {
		if p.OnPrompt && (p.World == "" || sameWorld(p.World, world)) {
			in.step(p)
		}
	}
}

// ProcessPrompt runs the PROMPT hooks and the processes that step on prompts.
// handled reports that a hook took the prompt (SEAM-HOOK-02).
func (in *Interp) ProcessPrompt(world, text string) (handled bool) {
	res := in.fireHooks(evPROMPT, text, world, nil, nil)
	if w := in.space(world); w != nil && res.Count == 0 {
		w.prompt = text
	}
	in.promptWaiters(world)
	return res.Count > 0
}

func (in *Interp) removeProcess(p *Process) {
	in.processEnded(p)
	p.dead = true
	if i := slices.Index(in.procs, p); i >= 0 {
		in.procs = slices.Delete(in.procs, i, i+1)
	}
}

func (in *Interp) step(p *Process) {
	line, ok := in.advance(p)
	if !ok {
		if p.dead {
			in.processKilled(p)
		}
		return
	}
	old := in.ctx
	in.ctx = in.processContext(p)
	src := in.processSource(p)
	in.app.stepping++
	outer := in.event
	if p.event != nil {
		in.event = p.event
	}
	in.entry(p.who, func() { in.stepPush(p, line, src) })
	in.event = outer
	in.app.stepping--
	in.ctx = old
	if p.dead {
		in.processKilled(p)
	}
}

// processContext is where a step of p runs: its -w world, else the world in
// front at the time; a jail's process stays in the jail's.
func (in *Interp) processContext(p *Process) *workspace {
	world := p.World
	if j := p.who.Jail(); j != nil {
		world = j.World
	} else if world == "" {
		world = in.foreground()
	}
	return in.space(world)
}

// startStep is step as a run that may be suspended.
func (in *Interp) startStep(p *Process, done func()) bool {
	line, ok := in.advance(p)
	if !ok {
		if p.dead {
			in.processKilled(p)
		}
		done()
		return true
	}
	old := in.ctx
	in.ctx = in.processContext(p)
	src := in.processSource(p)
	in.curProc = p
	outer := in.event
	if p.event != nil {
		in.event = p.event
	}
	return in.begin(p.who, old, func() { in.stepPush(p, line, src) }, func(Value) {
		in.ctx, in.curProc, in.event = old, nil, outer
		if p.dead {
			in.processKilled(p)
		}
		done()
	})
}

// advance counts a step of p and returns the text it runs.
func (in *Interp) advance(p *Process) (text Value, ok bool) {
	if p.dead || p.busy > 0 {
		return text, false
	}
	p.Next = p.Next.Add(p.Interval)
	// A revoked timer capability applies at once (LANE-81).
	if p.event == nil && in.Policy.Check(p.who, "timer") != nil {
		in.removeProcess(p)
		return text, false
	}
	text = Str(p.Command)
	if p.Quote {
		var more bool
		if text, more = p.lines.next(); !more {
			in.removeProcess(p)
			return text, false
		}
		if len(p.lines.lines) == 0 {
			in.removeProcess(p)
		}
	} else if p.Left > 0 {
		if p.Left--; p.Left == 0 {
			in.removeProcess(p)
		}
	}
	return text, true
}

// stepPush runs the text of a step. It has no access to any caller's locals
// (PRC-12); errors and definitions are traced to the line that made the
// process.
func (in *Interp) stepPush(p *Process, text Value, src SourceMap) {
	if p.Quote {
		in.quoted(quoteLine(p.prefix, text), p.disp, src, rNone)
	} else {
		in.pushText(fLine, text.s, src, false, rNone, true)
	}
	if len(in.ex.frames) > in.floor {
		in.ex.top().lib = p.lib
	}
}

// processSource maps a process's text to the statement that created it.
func (in *Interp) processSource(p *Process) SourceMap {
	at := in.reg.sites[p.Site]
	pos := Position{Source: &Source{File: at.file}, Line: int(at.line), Column: 1}
	return SourceMap{Source: &Source{Parent: &pos}, Segs: []Segment{{0, 1, 1}}}
}

// quoteLine is a line of /quote with its prefix, its attributes moved along.
func quoteLine(prefix string, v Value) Value {
	return styled(prefix+v.s, addSpans(nil, v.spans(), len(prefix)))
}

// quoted disposes of one line of /quote.
func (in *Interp) quoted(v Value, d disposition, src SourceMap, ret retKind) {
	line := v.s
	in.echoIf(EchoQuoted, line)
	switch d {
	case dispEcho:
		if len(in.ex.frames) > in.floor {
			in.ex.top().out.addStyled(line, v.spans())
		} else {
			in.outer.addStyled(line, v.spans())
		}
	case dispExec:
		in.pushStyled(fEval, v, src, true, ret, true)
	default:
		in.send(line)
	}
}

// delay reads "-<seconds>" or "-h:m[:s]".
func delayOption(s string) (time.Duration, bool) {
	x, n := scanNumber(s)
	if n == 0 || n != len(s) {
		return 0, false
	}
	if x.kind == KFloat {
		return time.Duration(x.f * float64(time.Second)), x.f < 1e9
	}
	us, ok := micro(x)
	return time.Duration(us) * time.Microsecond, ok && us < 1e15
}

func (in *Interp) ptime() time.Duration {
	us, _ := micro(in.vPtime.global.num())
	return time.Duration(us) * time.Microsecond
}

// schedule adds a process for the running code.
func (in *Interp) schedule(c *Call, p *Process, delay time.Duration, now bool) Value {
	if delay <= 0 {
		delay = time.Millisecond
	}
	if in.testing != nil {
		in.testing.add("timer", p.World, p.Command)
		return Int(0)
	}
	kind := "timers"
	if p.Quote {
		kind = "processes"
	}
	err := in.admit(kind, in.site())
	if err == nil {
		err = in.jailAdmit(kind, c.f.who)
	}
	if err != nil {
		in.report("", "%s", err)
		return Int(0)
	}
	in.lastPID++
	p.PID, p.Interval, p.Site, p.who = in.lastPID, delay, in.site(), c.f.who.Stored()
	p.lib = c.f.lib
	p.Next = in.Now()
	if !now {
		p.Next = p.Next.Add(delay)
	}
	in.procs = append(in.procs, p)
	in.raise(evPROCESS, strconv.Itoa(p.PID), nil)
	return Int(int64(p.PID))
}

type procOptions struct {
	world             string
	now, sync, prompt bool
	delay             time.Duration
	disp              disposition
	hasDisp           bool
}

// options reads the options common to /repeat and /quote.
func (in *Interp) procOptions(c *Call, quote bool) (o procOptions, rest string, ok bool) {
	rest = strings.TrimLeft(c.Args, " \t")
	o.delay = -1
	for strings.HasPrefix(rest, "-") && len(rest) > 1 {
		word, r, err := cutOption(rest, "wd")
		if err != nil {
			in.reportOption(strings.ToUpper(c.Name), err)
			return o, "", false
		}
		rest = strings.TrimLeft(r, " \t")
		if word == "--" {
			break
		}
		switch arg := word[2:]; word[1] {
		case 'n':
			o.now = true
		case 'S':
			o.sync = true
		case 'P':
			o.prompt = true
		case 'w':
			if o.world = arg; arg == "" {
				if o.world = in.Here(); o.world == "" {
					c.In.reportIn(strings.ToUpper(c.Name)+" -w", "No world %s", arg)
					return o, "", false
				}
			}
		case 's':
			if !quote {
				c.report("invalid option")
				return o, "", false
			}
		case 'd':
			d := slices.Index([]string{"send", "exec", "echo"}, arg)
			if !quote || d < 0 {
				c.report("invalid disposition %q", arg)
				return o, "", false
			}
			o.disp, o.hasDisp = disposition(d), true
		default:
			d, good := delayOption(word[1:])
			if !good {
				c.report("invalid option")
				return o, "", false
			}
			o.delay = d
		}
	}
	if o.world != "" {
		if err := in.Policy.CheckWorld(c.f.who, o.world); err != nil {
			c.report("%s", err)
			return o, "", false
		}
	}
	if o.delay < 0 {
		o.delay = in.ptime()
	}
	if in.vLpquote.isSet && in.vLpquote.global.n != 0 {
		o.prompt = true
	}
	return o, rest, true
}

// syncRun is the native frame of /repeat -S and /quote -S.
type syncRun struct {
	command string
	left    int
	lines   lineQueue
	pid     int
	quote   bool
	result  Value // what /quote -S leaves in %?
	disp    disposition
	src     SourceMap
	world   string
	// /repeat -S keeps its compiled command, as of cacheEpoch.
	p     *Proto
	epoch uint32
}

// pushAgain is pushText for the command of a /repeat -S, which is looked up
// only for its first run and after the compile cache is dropped.
func (in *Interp) pushAgain(s *syncRun) bool {
	if in.full() || in.tooDeep() {
		return false
	}
	if s.p == nil || s.epoch != in.cacheEpoch {
		p, err := in.body(s.command, s.src, false)
		if err != nil {
			in.report("", "%s", err)
			return false
		}
		// One with warnings is looked up again, so that they are told again
		// when it is compiled again.
		if len(p.warns) > 0 {
			s.p = nil
		} else {
			s.p, s.epoch = p, in.cacheEpoch
		}
		f := in.newFrame(fEval, rCmd)
		f.p = p
		in.enter(f, true)
		return true
	}
	f := in.newFrame(fEval, rCmd)
	f.p = s.p
	in.enter(f, true)
	return true
}

func (in *Interp) syncStep(f *frame) bool {
	s := f.sync
	if in.interrupted.Load() {
		return false
	}
	in.count++
	if in.count >= in.nextCheck {
		depth := len(in.ex.frames)
		in.check()
		if len(in.ex.frames) < depth {
			return true
		}
	}
	if s.quote {
		line, more := s.lines.next()
		if !more {
			in.syncEnded(s)
			f.status, f.value = s.result, s.result
			return false
		}
		in.quoted(line, s.disp, s.src, rCmd)
		return true
	}
	if s.left == 0 {
		in.syncEnded(s)
		return false
	}
	s.left--
	return in.pushAgain(s)
}

// syncEnded is KILL of a -S run that did all of its steps.
func (in *Interp) syncEnded(s *syncRun) {
	in.raise(evKILL, strconv.Itoa(s.pid), nil)
}

func (in *Interp) pushSync(c *Call, s *syncRun) Value {
	if in.full() {
		return Int(0)
	}
	// Numbered like the reference, which gives -S runs a pid too.
	in.lastPID++
	s.pid = in.lastPID
	in.raise(evPROCESS, strconv.Itoa(s.pid), nil)
	f := in.newFrame(fNative, c.ret)
	f.sync, f.negate = s, c.negate
	f.native = in.syncFn
	if s.world != "" {
		in.switchFrame(f, in.space(s.world))
	}
	in.enter(f, false)
	c.deferred = true
	return Value{}
}

func (in *Interp) repeat(c *Call) Value {
	if err := in.Policy.Check(c.f.who, "timer"); err != nil {
		return c.report("%s", err)
	}
	o, rest, ok := in.procOptions(c, false)
	if !ok {
		return Int(0)
	}
	word, command, _ := strings.Cut(rest, " ")
	command = strings.TrimLeft(command, " \t")
	left := -1
	if word != "i" {
		digits := 0
		for digits < len(word) && isDigit(word[digits]) {
			digits++
		}
		switch {
		case digits == 0:
			return c.report("invalid repeat count (%s)", rest[:min(5, len(rest))])
		case digits < len(word):
			return c.report("repeat count followed by garbage (%s)", word)
		}
		n, err := strconv.ParseInt(word, 10, 32)
		if err != nil {
			return c.report("integer value too large")
		}
		if n <= 0 {
			return c.report("invalid repeat count (%d)", n)
		}
		left = int(n)
	}
	if command == "" {
		return c.report("missing command")
	}
	if o.sync {
		if left < 0 {
			return c.report("-S i would cause an infinite busy loop.")
		}
		return in.pushSync(c, &syncRun{command: command, left: left, src: c.here(command), world: o.world})
	}
	return in.schedule(c, &Process{Command: command, Left: left, World: o.world, OnPrompt: o.prompt}, o.delay, o.now)
}

// quoteSource reads the lines of /quote's source.
// The result is what /quote -S leaves in %?: the shell's exit status for "!",
// 0 for history, else 1.
func (in *Interp) quoteSource(c *Call, kind byte, source string) (out lineQueue, result int, err error) {
	who := c.f.who
	split := func(s string) lineQueue {
		s = strings.TrimSuffix(s, "\n")
		if s == "" {
			return lineQueue{}
		}
		return lineQueue{lines: strings.Split(s, "\n")}
	}
	switch kind {
	case '\'':
		source, err := in.filePath(who, source, "fs:read")
		if err != nil {
			return out, 1, err
		}
		in.flushWrites()
		data, err := in.FS.ReadFile(source)
		if err != nil {
			return out, 1, errors.New(loadError(source, err))
		}
		return split(strings.ReplaceAll(string(data), "\r\n", "\n")), 1, nil
	case '!':
		if err := in.Policy.Check(who, "process"); err != nil {
			return out, 1, err
		}
		sh, ok := in.Host.(ShellHost)
		if !ok {
			return out, 1, errUnsupported
		}
		lines, status, err := sh.Shell(source)
		in.dirs = nil // it may have changed links
		return lineQueue{lines: lines}, status, err
	case '`':
		// The command runs with substitution, now, with its output kept.
		if in.full() {
			return out, 1, errors.New("too many nested calls")
		}
		src := c.here(source)
		buf := &bufSink{}
		args := c.f.args
		text := c.text(source)
		in.entry(who, func() {
			if in.pushStyled(fEval, text, src, false, rNone, true) {
				f := in.ex.top()
				f.out, f.args = buf, args
			}
		})
		return buf.lineQueue, 1, nil
	}
	_, found, _, err := in.recallLines(c, source)
	for _, r := range found {
		if r.sep {
			out.add("--")
		} else {
			out.addStyled(r.prefix+r.line.Text, addSpans(nil, r.line.Spans, len(r.prefix)))
		}
	}
	return out, 0, err
}

func (in *Interp) quote(c *Call) Value {
	if err := in.Policy.Check(c.f.who, "timer"); err != nil {
		return c.report("%s", err)
	}
	o, rest, ok := in.procOptions(c, true)
	if !ok {
		return Int(0)
	}
	i := 0
	for i < len(rest) && !strings.ContainsRune("'!#`", rune(rest[i])) {
		if rest[i] == '\\' {
			i++
		}
		i++
	}
	if i >= len(rest) {
		return c.report("missing command character")
	}
	var prefix strings.Builder
	for k := 0; k < i; k++ {
		if rest[k] == '\\' && k+1 < i {
			k++
		}
		prefix.WriteByte(rest[k])
	}
	kind, source := rest[i], strings.Trim(rest[i+1:], " \t")
	if strings.HasPrefix(source, "\"") { // the closing quote may be left out
		source = strings.TrimSuffix(source[1:], "\"")
	}
	if !o.hasDisp && prefix.Len() > 0 {
		o.disp = dispExec
	}
	if o.disp == dispExec {
		if err := in.Policy.Check(c.f.who, "eval"); err != nil {
			return c.report("%s", err)
		}
	}
	lines, result, err := in.quoteSource(c, kind, source)
	if err != nil {
		return c.report("%s", err)
	}
	if o.sync {
		for k := range lines.lines {
			lines.lines[k] = prefix.String() + lines.lines[k]
		}
		for k := range lines.attrs {
			lines.attrs[k] = addSpans(nil, lines.attrs[k], prefix.Len())
		}
		return in.pushSync(c, &syncRun{quote: true, result: Int(int64(result)), lines: lines, disp: o.disp, src: c.here(rest), world: o.world})
	}
	shown := prefix.String() + string(kind) + source
	return in.schedule(c, &Process{Quote: true, Command: shown, lines: lines, prefix: prefix.String(), disp: o.disp,
		echoDisp: o.disp == dispEcho, Left: -1, World: o.world, OnPrompt: o.prompt}, o.delay, o.now)
}

func (in *Interp) kill(c *Call) Value {
	words := strings.Fields(c.Args)
	all := true
	for _, w := range words {
		pid, err := strconv.Atoi(w)
		if err != nil {
			c.report("invalid or missing numeric argument")
			return Int(0)
		}
		if p := in.process(pid); p != nil && in.mayControl(c.f.who, p) {
			in.endProcess(p)
		} else if t := in.taskByPID(pid); t != nil && may(c.f.who, t.who) {
			in.cancel(t)
		} else {
			c.report("no process %d", pid)
			all = false
		}
	}
	return Bool(all && len(words) > 0)
}

// psTime is h:mm:ss from a minute up, else seconds with three decimals.
func psTime(d time.Duration) string {
	d = max(d, 0)
	if d >= time.Minute {
		s := int64(d / time.Second)
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	ms := int64(d / time.Millisecond)
	return fmt.Sprintf("%d.%03d", ms/1000, ms%1000)
}

func (in *Interp) ps(c *Call) Value {
	short, repeats, quotes := false, false, false
	for _, w := range strings.Fields(c.Args) {
		switch w {
		case "-s":
			short = true
		case "-r":
			repeats = true
		case "-q":
			quotes = true
		default:
			return c.report("invalid option")
		}
	}
	if !short {
		c.Out("  PID     NEXT T D WORLD       PTIME COUNT COMMAND")
	}
	now := in.Now()
	for _, p := range in.procs {
		if repeats && p.Quote || quotes && !p.Quote || !in.mayControl(c.f.who, p) {
			continue
		}
		if short {
			c.Out(strconv.Itoa(p.PID))
			continue
		}
		kind, d, count := 'r', ' ', "i"
		if p.Quote {
			kind = 'q'
		}
		if p.echoDisp {
			d = 'e'
		}
		if p.Left >= 0 {
			count = strconv.Itoa(p.Left)
		}
		next := psTime(p.Next.Sub(now))
		if p.OnPrompt {
			next = "prompt"
		}
		c.Out(fmt.Sprintf("%5d %8s %c %c %s %9s %5s %s", p.PID, next, kind, d, in.Width.Pad(p.World, -7), psTime(p.Interval), count, p.Command))
	}
	return Int(1)
}

func (in *Interp) registerProcesses() {
	in.syncFn, in.hookFn = in.syncStep, in.hookStep
	in.command0("repeat", in.repeat)
	in.command0("quote", in.quote)
	in.command0("kill", in.kill)
	in.command0("ps", in.ps)
	in.command0("hook", in.hookCommand)
}
