package lang

// Trace, profile, diagnostics and redaction (SEAM-DT-25, -60, -64, -65).

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// TraceKind is a set of things to trace.
type TraceKind uint8

const (
	TraceMacro   TraceKind = 1 << iota // call and return of each macro body
	TraceCommand                       // each statement that is a command
	TraceStatement
	TraceMatch // a trigger that matched
)

// TraceEvent is one thing that happened.
type TraceEvent struct {
	Kind   string   `json:"kind"` // tf.macro, tf.command, tf.statement, tf.match
	Phase  string   `json:"phase,omitempty"`
	Name   string   `json:"name,omitempty"`
	Text   string   `json:"text,omitempty"`
	Args   []string `json:"args,omitempty"`
	Result string   `json:"result,omitempty"`
	Depth  int      `json:"depth"`
	World  string   `json:"world,omitempty"`
	File   string   `json:"file,omitempty"`
	Line   int      `json:"line,omitempty"`
}

// Trace subscribes to kinds, for names containing name (any if ""). No kinds
// turns tracing off. A status row is redrawn all the time, so what drawing it
// runs is traced only when a name asks for it.
func (d *Debugger) Trace(kinds TraceKind, name string) {
	d.traceMask, d.traceName = kinds, strings.ToLower(name)
	if d.attached() {
		d.in.debugOn()
	}
}

func (d *Debugger) emit(e TraceEvent) {
	if d.in.drawing > 0 && d.traceName == "" {
		return
	}
	if d.hooks.Trace != nil && strings.Contains(strings.ToLower(e.Name), d.traceName) {
		d.hooks.Trace(e)
	}
}

func (d *Debugger) traceCall(f *frame, name, phase, result string) {
	if d.visibility(f) != shown {
		return
	}
	e := TraceEvent{Kind: "tf.macro", Phase: phase, Name: name, Depth: d.in.depth, World: d.in.Here(),
		Result: d.redact(cut(result))}
	if phase == "call" && f.args != nil {
		for n := 1; n <= f.args.count() && n <= debugItemLimit; n++ {
			e.Args = append(e.Args, d.redact(cut(f.args.word(n))))
		}
	}
	d.emit(e)
}

func (d *Debugger) traceStatement(f *frame, at Position) {
	e := TraceEvent{Depth: d.in.depth, World: d.in.Here(), File: d.in.sourceFile(at.Source), Line: at.Line}
	command := f.commandName()
	if d.traceMask&TraceStatement != 0 {
		e.Kind, e.Name, e.Text = "tf.statement", d.in.macroName(), d.redact(cut(d.statementText(f, at)))
		d.emit(e)
	}
	if d.traceMask&TraceCommand != 0 && command != "" {
		e.Kind, e.Name, e.Text = "tf.command", command, d.redact(cut(d.statementText(f, at)))
		d.emit(e)
	}
}

// Diagnostic is an error or warning with where it happened.
type Diagnostic struct {
	Text  string  `json:"text"`
	World string  `json:"world,omitempty"`
	Stack []Frame `json:"stack,omitempty"`
}

// report is called with every diagnostic. The text script sees is unchanged.
func (s *debugState) report(text string) bool {
	d := s.d
	if d == nil {
		return false
	}
	if d.captured != nil {
		*d.captured = append(*d.captured, text)
		return true // an evaluation's error is its result
	}
	if s.quiet == 0 && len(d.bps) > 0 {
		d.errorHit(text)
	}
	if s.quiet == 0 && d.hooks.Diagnostic != nil {
		d.hooks.Diagnostic(Diagnostic{Text: d.redact(text), World: s.in.Here(), Stack: d.Frames()})
	}
	return false
}

const redacted = "<redacted>"

// Secret names a text that must not be shown, and a variable name by "$name".
func (d *Debugger) Secret(s string) { d.secrets = append(d.secrets, s) }

func (d *Debugger) isSecretName(name string) bool { return slices.Contains(d.secrets, "$"+name) }

// redact removes world passwords and what the host marked secret.
func (d *Debugger) redact(s string) string {
	if s == "" {
		return s
	}
	for _, w := range d.in.worldList() {
		if len(w.Password) >= 3 {
			s = strings.ReplaceAll(s, w.Password, redacted)
		}
	}
	for _, x := range d.secrets {
		if x != "" && x[0] != '$' {
			s = strings.ReplaceAll(s, x, redacted)
		}
	}
	return s
}

// Redact applies the debugger's redaction to a text the application holds.
func (d *Debugger) Redact(s string) string { return d.redact(s) }

// ProfileRow is the figures of one macro, or one trigger pattern.
type ProfileRow struct {
	Name       string        `json:"name"`
	Calls      uint64        `json:"calls,omitempty"`
	Total      time.Duration `json:"totalNs,omitempty"`
	Own        time.Duration `json:"ownNs,omitempty"`
	Statements uint64        `json:"statements,omitempty"`
	Tries      uint64        `json:"tries,omitempty"`
	Matches    uint64        `json:"matches,omitempty"`
	MatchTime  time.Duration `json:"matchNs,omitempty"`
}

// Profile is what was counted since profiling was turned on.
type Profile struct {
	Macros   []ProfileRow `json:"macros"`
	Patterns []ProfileRow `json:"patterns"`
	Dropped  uint64       `json:"dropped,omitempty"`
}

const profileRows = 2000

type profiler struct {
	now     func() time.Time
	macros  map[string]*ProfileRow
	matches map[string]*ProfileRow
	open    map[*frame]*profEntry
	stack   []*frame
	dropped uint64
}

type profEntry struct {
	row         *ProfileRow
	start, held time.Time
	child, gap  time.Duration
	outermost   bool
}

// SetProfiling turns the profiler on, with fresh figures, or off.
func (in *Interp) SetProfiling(on bool) {
	if !on {
		if s := in.dbg; s != nil {
			s.prof = nil
			in.debugOff()
		}
		return
	}
	in.debugOn().prof = &profiler{now: in.Now, macros: map[string]*ProfileRow{},
		matches: map[string]*ProfileRow{}, open: map[*frame]*profEntry{}}
}

func (p *profiler) row(m map[string]*ProfileRow, name string) *ProfileRow {
	r := m[name]
	if r == nil {
		if len(m) >= profileRows {
			p.dropped++
			return nil
		}
		r = &ProfileRow{Name: name}
		m[name] = r
	}
	return r
}

func (p *profiler) enter(f *frame, name string) {
	r := p.row(p.macros, name)
	if r == nil {
		return
	}
	r.Calls++
	e := &profEntry{row: r, start: p.now(), outermost: true}
	for _, o := range p.open {
		if o.row == r {
			e.outermost = false
		}
	}
	p.open[f] = e
	p.stack = append(p.stack, f)
}

func (p *profiler) leave(f *frame) {
	e := p.open[f]
	if e == nil {
		return
	}
	delete(p.open, f)
	total := p.now().Sub(e.start) - e.gap
	e.row.Own += total - e.child
	if e.outermost {
		e.row.Total += total
	}
	if i := slices.Index(p.stack, f); i >= 0 {
		p.stack = slices.Delete(p.stack, i, i+1)
		if i > 0 {
			if caller := p.open[p.stack[i-1]]; caller != nil {
				caller.child += total
			}
		}
	}
}

func (p *profiler) statement(f *frame) {
	for i := len(p.stack) - 1; i >= 0; i-- {
		if e := p.open[p.stack[i]]; e != nil {
			e.row.Statements++
			return
		}
	}
}

// hold and unhold keep time not spent running out of the figures.
func (p *profiler) hold(frames []*frame) {
	now := p.now()
	for _, f := range frames {
		if e := p.open[f]; e != nil {
			e.held = now
		}
	}
}

func (p *profiler) unhold(frames []*frame) {
	now := p.now()
	for _, f := range frames {
		if e := p.open[f]; e != nil && !e.held.IsZero() {
			e.gap += now.Sub(e.held)
			e.held = time.Time{}
		}
	}
}

// matched tests a trigger while a debugger or the profiler is on.
func (s *debugState) matched(p *pass, m *Macro) bool {
	var start time.Time
	if s.prof != nil {
		start = s.prof.now()
	}
	ok := s.in.matches(p, m)
	if s.quiet > 0 {
		return ok
	}
	name := m.Name
	if name == "" {
		name = "#" + strconv.Itoa(m.Num) // not the pattern: it is code
	}
	if s.prof != nil {
		if r := s.prof.row(s.prof.matches, name); r != nil {
			r.Tries++
			r.MatchTime += s.prof.now().Sub(start)
			if ok {
				r.Matches++
			}
		}
	}
	if d := s.d; ok && d != nil && d.traceMask&TraceMatch != 0 && d.macroVisibility(m) == shown {
		d.emit(TraceEvent{Kind: "tf.match", Name: name, Text: d.redact(cut(p.text)), World: s.in.Here(), Depth: s.in.depth})
	}
	return ok
}

// Profile is the figures, for what the viewer may see.
func (d *Debugger) Profile() Profile {
	out := Profile{Macros: []ProfileRow{}, Patterns: []ProfileRow{}}
	p := d.s.prof
	if p == nil {
		return out
	}
	hidden := func(name string) bool {
		m := d.in.Macro(name)
		return m != nil && d.macroVisibility(m) != shown
	}
	for name, r := range p.macros {
		if !hidden(name) {
			out.Macros = append(out.Macros, *r)
		}
	}
	for name, r := range p.matches {
		if !hidden(name) {
			out.Patterns = append(out.Patterns, *r)
		}
	}
	by := func(a, b ProfileRow) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(out.Macros, by)
	slices.SortFunc(out.Patterns, by)
	out.Dropped = p.dropped
	return out
}

// Profiling turns the profiler on or off for the debugger's Interp.
func (d *Debugger) Profiling(on bool) {
	d.in.SetProfiling(on)
}
