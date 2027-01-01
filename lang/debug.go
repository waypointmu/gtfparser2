package lang

// Hooks for a debugger (docs/specification/core/debugging.md). There is no UI and no
// protocol here: an application attaches from Go and serves its own. Nothing
// in this file is reachable from script.
//
// Cost with nothing attached: a nil test at a macro call, a frame drop, a
// trigger test, a suspension and a diagnostic. Statements are reported through
// the Tracer, which the check point already has.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Viewer is who is looking: the host decides it, never script or page text.
type Viewer struct {
	Lane string // "" is user
	Name string
}

// BreakKind says what a breakpoint matches.
type BreakKind string

const (
	BreakLine    BreakKind = "location" // File and Line
	BreakMacro   BreakKind = "tfMacro"  // entry to the macro Name
	BreakRow     BreakKind = "row"      // statement Row of the macro Name
	BreakCommand BreakKind = "tfCommand"
	// BreakVariable stops before the first statement after the global Name
	// changed; BreakEvent on entry to a hook of the event Name; BreakError at
	// an error or refusal whose text has Name in it, "" for any. An error
	// cannot be paused at: DebugAbort ends the run.
	BreakVariable BreakKind = "variable"
	BreakEvent    BreakKind = "event"
	BreakError    BreakKind = "error"
)

// Breakpoint is one place to stop. Conditions, hit counts and log messages
// are the application's: it answers Stop with Continue.
type Breakpoint struct {
	Kind   BreakKind `json:"kind"`
	File   string    `json:"file,omitempty"`
	Line   int       `json:"line,omitempty"`
	Column int       `json:"column,omitempty"` // 0: the first statement on the line
	Name   string    `json:"name,omitempty"`
	Row    int       `json:"row,omitempty"`
}

// BreakState is a breakpoint as set. Verified false means it is pending.
type BreakState struct {
	ID       int  `json:"id"`
	At       int  `json:"at,omitempty"` // the line it landed on
	Verified bool `json:"verified"`
	Breakpoint
}

// StopEvent is given to Stop before a statement runs.
type StopEvent struct {
	Reason   string `json:"reason"` // "breakpoint", "step", "pause"
	Hits     []int  `json:"hits,omitempty"`
	Frame    Frame  `json:"frame"` // the innermost; Frames has all
	CanPause bool   `json:"canPause"`
	WhyNot   string `json:"whyNot,omitempty"`
}

// DebugAction is the answer to a stop.
type DebugAction int

const (
	DebugContinue DebugAction = iota
	DebugPause
	DebugAbort
)

// StepMode says how to go on from a pause.
type StepMode int

const (
	Continue StepMode = iota
	StepInto
	StepOver
	StepOut
)

// DebugHooks are called on the engine goroutine. Any may be nil. Inside them
// the debugger's read and evaluate methods may be used; script must not be run
// by any other route, and the queue must not be pumped.
type DebugHooks struct {
	Stop       func(StopEvent) DebugAction // nil: pause wherever possible
	Resumed    func()                      // exactly once after every pause
	WouldPause func(StopEvent)             // Stop asked to pause where it cannot
	Resolved   func(BreakState)            // a pending breakpoint found its code
	Trace      func(TraceEvent)
	Diagnostic func(Diagnostic)
	// Event hears of every event and hook raised, handled or not (DT-61).
	Event func(SeenEvent)
}

// SeenEvent is an event or hook that was raised.
type SeenEvent struct {
	Name    string `json:"name"`
	World   string `json:"world,omitempty"`
	Text    string `json:"text,omitempty"` // the arguments
	User    bool   `json:"user,omitempty"` // emitted, not an engine hook
	Source  string `json:"source,omitempty"`
	Handled bool   `json:"handled"`
}

// Debugger is the one debugger of an Interp.
type Debugger struct {
	s      *debugState
	in     *Interp
	viewer Viewer
	rank   int
	hooks  DebugHooks

	bps    []*breakpoint
	lastBP int

	pauseReq atomic.Bool

	paused, notice bool
	pausedAt       time.Time
	step           StepMode
	stepDepth      int
	stepRoot       *frame // the run being stepped
	stepFrame      *frame
	stepLeft       bool // stepFrame has returned

	traceMask TraceKind
	traceName string
	secrets   []string
	captured  *[]string // diagnostics of an evaluation

	// StopRun ends the suspended run; the engine package replaces it.
	StopRun func()
}

type breakpoint struct {
	BreakState
	path   string // the file as loaded
	static int    // the line it resolves to by reading the file
	last   string // a variable breakpoint's value when last looked at
}

// debugState exists while a debugger or the profiler is on. It is the Tracer.
type debugState struct {
	in    *Interp
	d     *Debugger
	prof  *profiler
	prev  Tracer
	calls map[*frame]*callInfo
	event string // of the hook being entered
	quiet int    // evaluation and inspection raise no events
}

type callInfo struct {
	m       *Macro
	name    string
	entered bool
}

func (in *Interp) debugOn() *debugState {
	if in.dbg == nil {
		in.dbg = &debugState{in: in, prev: in.Tracer, calls: map[*frame]*callInfo{}}
		in.Tracer = in.dbg
	}
	// From the next statement, also in a run that is suspended.
	in.nextCheck = in.count
	if in.held != nil {
		in.held.left = 0
	}
	return in.dbg
}

func (in *Interp) debugOff() {
	if s := in.dbg; s != nil && s.d == nil && s.prof == nil {
		in.Tracer, in.dbg = s.prev, nil
	}
}

// AttachDebugger attaches the host's debugger. Only one may be attached.
func (in *Interp) AttachDebugger(v Viewer, h DebugHooks) (*Debugger, error) {
	if in.dbg != nil && in.dbg.d != nil {
		return nil, errors.New("a debugger is already attached")
	}
	if v.Lane == "" {
		v.Lane = perm.User
	}
	rank := -1
	for _, l := range in.Policy.Lanes() {
		if l.Name == v.Lane {
			rank = l.Rank
		}
	}
	if rank < 0 {
		return nil, fmt.Errorf("unknown lane %q", v.Lane)
	}
	d := &Debugger{in: in, viewer: v, rank: rank, hooks: h}
	d.s = in.debugOn()
	d.s.d = d
	d.StopRun = in.Abort
	return d, nil
}

func (d *Debugger) attached() bool { return d.s != nil && d.s.d == d }

// Detach removes breakpoints and subscriptions and lets a paused run go on.
func (d *Debugger) Detach() {
	if !d.attached() {
		return
	}
	d.bps, d.step, d.traceMask = nil, Continue, 0
	d.pauseReq.Store(false)
	d.resumed()
	d.s.d = nil
	d.in.debugOff()
}

// Paused reports a run stopped at a statement and not yet told to go on.
func (d *Debugger) Paused() bool {
	in := d.in
	return d.attached() && d.paused && in.held != nil && !in.held.stop && !in.interrupted.Load()
}

// Pause asks for a stop at the next statement where one is possible. It is safe
// from any goroutine.
func (d *Debugger) Pause() { d.pauseReq.Store(true) }

// Resume arms the way on; the host then continues the run (Pump or
// Interp.Resume).
func (d *Debugger) Resume(m StepMode) error {
	if !d.Paused() {
		return errors.New("not paused")
	}
	fr := d.in.held.ex.frames
	d.paused, d.step, d.stepLeft = false, m, false
	d.stepDepth, d.stepRoot, d.stepFrame = len(fr), fr[0], fr[len(fr)-1]
	return nil
}

// Abort ends the paused run, unwinding it completely.
func (d *Debugger) Abort() {
	d.paused, d.step = false, Continue
	if d.in.held != nil {
		d.StopRun()
	}
}

func (d *Debugger) resumed() {
	d.paused = false
	if !d.notice {
		return
	}
	d.notice = false
	// Timers that fell due while paused run once and go on from there.
	in, now := d.in, d.in.Now()
	for _, p := range in.procs {
		if p.Next.Before(now) && !p.Next.Before(d.pausedAt) {
			p.Next = now
		}
	}
	// The clocks of waiting operations stood still.
	if a := in.async; a != nil {
		for _, o := range a.ops {
			if !o.done && !o.limit.IsZero() {
				o.limit = o.limit.Add(now.Sub(d.pausedAt))
			}
		}
	}
	if d.hooks.Resumed != nil {
		d.hooks.Resumed()
	}
}

// Breakpoints.

// SetBreakpoint adds one. A line in a file moves to the first statement at or
// after it; one whose code is not there yet is pending.
func (d *Debugger) SetBreakpoint(b Breakpoint) (BreakState, error) {
	bp := &breakpoint{BreakState: BreakState{Breakpoint: b}}
	switch b.Kind {
	case BreakLine:
		if b.File == "" || b.Line < 1 {
			return BreakState{}, errors.New("a line breakpoint needs a file and a line")
		}
		bp.path = b.File
		d.resolve(bp)
	case BreakMacro, BreakRow, BreakCommand:
		bp.Name = strings.ToLower(strings.TrimPrefix(b.Name, "/"))
		if bp.Name == "" {
			return BreakState{}, errors.New("a name is needed")
		}
		bp.Verified = b.Kind == BreakCommand || d.in.Macro(bp.Name) != nil
	case BreakVariable:
		if bp.Name = b.Name; bp.Name == "" {
			return BreakState{}, errors.New("a name is needed")
		}
		bp.last, bp.Verified = d.watched(bp.Name), true
	case BreakEvent:
		bp.Name = strings.ToUpper(b.Name)
		if eventIndex(bp.Name) < 0 {
			return BreakState{}, fmt.Errorf("unknown event %q", b.Name)
		}
		bp.Verified = true
	case BreakError:
		bp.Name, bp.Verified = b.Name, true
	default:
		return BreakState{}, fmt.Errorf("unknown breakpoint kind %q", b.Kind)
	}
	d.lastBP++
	bp.ID = d.lastBP
	d.bps = append(d.bps, bp)
	return bp.BreakState, nil
}

// watched is what a variable breakpoint compares: the global, "\x00" unset.
func (d *Debugger) watched(name string) string {
	v, ok := d.in.Var(name)
	if !ok {
		return "\x00"
	}
	return v.String()
}

// errorHit is the error breakpoints that a diagnostic stops at.
func (d *Debugger) errorHit(text string) {
	var ids []int
	for _, b := range d.bps {
		if b.Kind == BreakError && strings.Contains(text, b.Name) {
			ids = append(ids, b.ID)
		}
	}
	x := &d.in.ex
	if len(ids) == 0 || d.hooks.Stop == nil || len(x.frames) == 0 || d.visibility(x.top()) != shown {
		return
	}
	ev := StopEvent{Reason: "error", Hits: ids, WhyNot: d.redact(text), Frame: d.describeFrame(x.frames, len(x.frames)-1)}
	d.s.quiet++
	action := d.hooks.Stop(ev)
	d.s.quiet--
	if action == DebugAbort {
		d.in.interrupted.Store(true)
	}
}

// resolve finds the statement a line breakpoint lands on by reading the file.
func (d *Debugger) resolve(bp *breakpoint) {
	in := d.in
	id := in.fileNamed(bp.File)
	if id == 0 {
		return
	}
	bp.path = in.reg.files[id].Name
	if d.fileHidden(id) {
		return
	}
	for _, p := range in.statementsOf(id) {
		if p.Line >= bp.Line {
			bp.static, bp.At, bp.Verified = p.Line, p.Line, true
			return
		}
	}
}

// Breakpoints lists what is set.
func (d *Debugger) Breakpoints() []BreakState {
	out := make([]BreakState, len(d.bps))
	for i, b := range d.bps {
		out[i] = b.BreakState
	}
	return out
}

// RemoveBreakpoint removes one; ClearBreakpoints all.
func (d *Debugger) RemoveBreakpoint(id int) bool {
	n := len(d.bps)
	d.bps = slices.DeleteFunc(d.bps, func(b *breakpoint) bool { return b.ID == id })
	return len(d.bps) != n
}

// ClearBreakpoints removes every breakpoint.
func (d *Debugger) ClearBreakpoints() { d.bps = nil }

// eventsWatched reports that a debugger wants every event.
func (in *Interp) eventsWatched() bool {
	return in.dbg != nil && in.dbg.d != nil && in.dbg.d.hooks.Event != nil && in.dbg.quiet == 0
}

func (in *Interp) seeEvent(e SeenEvent) {
	if in.eventsWatched() {
		d := in.dbg.d
		e.Text = d.redact(cut(e.Text))
		d.hooks.Event(e)
	}
}

// Producer is what is running now, for an application asking from Output or
// Send (DT-62); false for the engine's own notices.
func (d *Debugger) Producer() (Frame, bool) {
	if f := d.Frames(); len(f) > 0 {
		return f[0], true
	}
	return Frame{}, false
}

// sourceFile is the file a position is in; "" for typed and built text.
func (in *Interp) sourceFile(src *Source) string {
	if src == nil || src.Parent != nil {
		return ""
	}
	if src.Name != "" {
		return src.Name
	}
	if f := src.File; f != 0 && int(f) < len(in.reg.files) && in.reg.files[f].Loads > 0 {
		return in.reg.files[f].Name
	}
	return ""
}

// position of the current statement of f.
func (f *frame) position() Position { return f.p.smap.Position(f.p.stmtOff(f.stmt)).Real() }

// hits is the breakpoints that stop at f's current statement.
func (d *Debugger) hits(f *frame, at Position, entry bool) (ids []int) {
	file, command, haveCommand := d.in.sourceFile(at.Source), "", false
	macro := ""
	if f.kind == fMacro {
		macro = strings.ToLower(f.name)
		if c := d.s.calls[f]; c != nil {
			macro = strings.ToLower(c.name)
		}
	}
	for _, b := range d.bps {
		hit := false
		switch b.Kind {
		case BreakVariable:
			if v := d.watched(b.Name); v != b.last {
				hit, b.last = true, v
			}
		case BreakEvent:
			hit = entry && d.s.event == b.Name
		case BreakLine:
			hit = file != "" && file == b.path && d.lineHit(b, f, at)
		case BreakMacro:
			hit = entry && macro == b.Name
		case BreakRow:
			hit = f.kind == fMacro && macro == b.Name && f.stmt == b.Row
		case BreakCommand:
			if !haveCommand {
				command, haveCommand = f.commandName(), true
			}
			hit = command == b.Name
		}
		if !hit {
			continue
		}
		ids = append(ids, b.ID)
		if !b.Verified || b.Kind == BreakLine && b.At == 0 {
			b.Verified, b.At = true, at.Line
			if d.hooks.Resolved != nil {
				d.hooks.Resolved(b.BreakState)
			}
		}
	}
	return ids
}

// lineHit: the statement is the first on its line in its body, and the line is
// the one asked for or the first at or after it, either within this body or by
// the file's text.
func (d *Debugger) lineHit(b *breakpoint, f *frame, at Position) bool {
	if at.Line < b.Line || b.Column != 0 && at.Column != b.Column {
		return false
	}
	covered := f.p.smap.Position(0).Real().Line <= b.Line
	for i := 0; i < f.p.nstmt; i++ {
		if i == f.stmt {
			continue
		}
		p := f.p.smap.Position(f.p.stmtOff(i)).Real()
		if b.Column == 0 && i < f.stmt && p.Line == at.Line {
			return false
		}
		if p.Line >= b.Line && p.Line < at.Line {
			covered = false
		}
	}
	// The file has a statement on the line itself: no other line will do.
	if b.static == b.Line && at.Line != b.Line {
		return false
	}
	return covered || at.Line == b.static
}

// commandName is the command the current statement runs, when it is written
// out; read from the code so that nothing is kept for it.
func (f *frame) commandName() string {
	code := f.p.code
	for pc := f.pc; pc < len(code); pc++ {
		switch ins := code[pc]; ins.op() {
		case opCmd, opShift, opGuard:
			return strings.ToLower(f.p.cmds[ins.a()].name)
		case opStmt, opStmtGuard, opSend, opCmdDyn, opMark:
			return ""
		case opCall:
			pc++
		}
	}
	return ""
}

// Statement is the Tracer hook: it is called before every statement while a
// debugger or the profiler is on.
func (s *debugState) Statement(at Position, macro string, depth int) {
	if s.prev != nil {
		s.prev.Statement(at, macro, depth)
	}
	x := &s.in.ex
	if s.quiet > 0 || len(x.frames) == 0 {
		return
	}
	f := x.top()
	if f.p == nil || f.kind == fNative {
		return
	}
	if s.prof != nil {
		s.prof.statement(f)
	}
	d := s.d
	if d == nil {
		return
	}
	info := s.calls[f]
	entry := info != nil && !info.entered
	if info != nil {
		info.entered = true
	}
	// Code above the viewer's lane is run through, never stopped in.
	if d.visibility(f) != shown {
		return
	}
	if d.traceMask&(TraceStatement|TraceCommand) != 0 {
		d.traceStatement(f, at)
	}
	var hits []int
	if len(d.bps) > 0 {
		hits = d.hits(f, at, entry)
	}
	if entry {
		s.event = ""
	}
	can := s.in.slicing
	reason := ""
	switch {
	case d.pauseReq.Load() && can:
		reason = "pause"
	case d.step != Continue && can && x.frames[0] == d.stepRoot &&
		(d.step == StepInto || len(x.frames) <= d.stepDepth && (d.step == StepOver || d.stepLeft)):
		reason = "step"
	case len(hits) > 0:
		reason = "breakpoint"
	default:
		return
	}
	ev := StopEvent{Reason: reason, Hits: hits, CanPause: can, Frame: d.describeFrame(x.frames, len(x.frames)-1)}
	if !can {
		ev.WhyNot = s.in.whyNoPause()
	}
	action := DebugPause
	if d.hooks.Stop != nil {
		action = d.hooks.Stop(ev)
	}
	if s.d != d {
		return // detached meanwhile
	}
	if reason == "pause" {
		d.pauseReq.Store(false)
	}
	switch action {
	case DebugContinue:
		if reason == "step" {
			d.step = Continue
		}
	case DebugPause:
		if !can {
			if d.hooks.WouldPause != nil {
				d.hooks.WouldPause(ev)
			}
			return
		}
		d.pauseReq.Store(false)
		d.step, d.paused, d.notice, d.pausedAt = Continue, true, true, s.in.Now()
		s.in.suspending = true
	case DebugAbort:
		in := s.in
		d.step = Continue
		in.ended(EndInterrupted)
		in.thrown = nil
		if in.floor > 0 {
			in.interrupted.Store(true)
		}
		in.unwind(false)
	}
}

func (in *Interp) whyNoPause() string {
	if in.held != nil {
		return "another run is paused"
	}
	for i := len(in.ex.frames) - 1; i >= 0; i-- {
		if in.ex.frames[i].hook != nil {
			return "inside a hook or a synchronous call"
		}
	}
	if in.nest > 1 {
		return "nested call (hook raised by the engine, /trigger -h, /quote `, -E condition, Go, Lua or JS)"
	}
	return "synchronous call, not work given to Submit and Pump"
}

// The hooks called from the interpreter.

func (s *debugState) entered(f *frame, m *Macro) {
	if s.quiet > 0 {
		return
	}
	name := m.Name
	if name == "" {
		name = fmt.Sprintf("#%d", m.Num)
	}
	s.calls[f] = &callInfo{m: m, name: name}
	if s.prof != nil {
		s.prof.enter(f, name)
	}
	if d := s.d; d != nil && d.traceMask&TraceMacro != 0 {
		d.traceCall(f, name, "call", "")
	}
}

func (s *debugState) dropping(f *frame) {
	if d := s.d; d != nil && s.quiet == 0 {
		if f == d.stepFrame {
			d.stepLeft, d.stepFrame = true, nil
		}
		if len(s.in.ex.frames) == 1 && f == d.stepRoot {
			d.step, d.stepRoot, d.stepFrame = Continue, nil, nil
		}
	}
	c := s.calls[f]
	if c == nil {
		return
	}
	if d := s.d; d != nil && d.traceMask&TraceMacro != 0 && s.quiet == 0 {
		result := f.status
		if f.isFunc {
			result = f.value
		}
		d.traceCall(f, c.name, "return", result.String())
	}
	if s.prof != nil {
		s.prof.leave(f)
	}
	delete(s.calls, f)
}

// holding and resuming surround the time frames are not running; abandoned
// frames never run again.
func (s *debugState) holding(frames []*frame) {
	if s.prof != nil {
		s.prof.hold(frames)
	}
}

func (s *debugState) resuming(frames []*frame) {
	if s.prof != nil {
		s.prof.unhold(frames)
	}
	if d := s.d; d != nil && d.notice {
		d.resumed()
	}
}

func (s *debugState) abandoned(frames []*frame) {
	for i := len(frames) - 1; i >= 0; i-- {
		f := frames[i]
		if d := s.d; d != nil && f == d.stepRoot {
			d.step, d.stepRoot, d.stepFrame = Continue, nil, nil
		}
		if c := s.calls[f]; c != nil {
			if d := s.d; d != nil && d.traceMask&TraceMacro != 0 {
				d.traceCall(f, c.name, "return", "")
			}
			if s.prof != nil {
				s.prof.leave(f)
			}
			delete(s.calls, f)
		}
	}
}

// keepText keeps the text of a loaded file, for a debugger that attaches later
// (SEAM-DT-04, -52). It costs memory only.
func (in *Interp) keepText(id FileID, text string) {
	if in.loadedText == nil {
		in.loadedText = map[FileID]string{}
	}
	in.loadedText[id] = text
	in.resolvePending(id)
}

// keepCompiled notes that a file is loaded from compiled code.
func (in *Interp) keepCompiled(id FileID, u *codeUnit) {
	if in.compiledFiles == nil {
		in.compiledFiles = map[FileID]*codeUnit{}
	}
	in.compiledFiles[id] = u
	delete(in.loadedText, id)
	in.resolvePending(id)
}

// resolvePending places the breakpoints that waited for a file.
func (in *Interp) resolvePending(id FileID) {
	if in.dbg == nil || in.dbg.d == nil {
		return
	}
	d := in.dbg.d
	for _, b := range d.bps {
		if b.Kind == BreakLine && !b.Verified {
			if d.resolve(b); b.Verified && d.hooks.Resolved != nil {
				d.hooks.Resolved(b.BreakState)
			}
		}
	}
}
