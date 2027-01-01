package lang

// Following a line and the test feed (DBG-20, DBG-21): a debugger asks what a
// line would do. Nothing leaves the engine while it does: sends, output,
// timers and file writes are listed, and calls into other languages refused.
// What the triggers set or define stays.

import (
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// Effect is one thing a test would have done.
type Effect struct {
	Kind  string `json:"kind"` // send, echo, warn, file, timer, expand
	World string `json:"world,omitempty"`
	Text  string `json:"text"`
}

// Candidate is a trigger and what became of it for a line.
type Candidate struct {
	Num     int    `json:"num"`
	Name    string `json:"name,omitempty"`
	Pattern string `json:"pattern"`
	Matched bool   `json:"matched"`
	// Reason is why it did not match, or did not run; "" if it matched in a
	// dry run or ran in a feed.
	Reason   string   `json:"reason,omitempty"`
	Ran      bool     `json:"ran,omitempty"`
	Priority int      `json:"priority"`
	Captures []string `json:"captures,omitempty"`
}

// TestResult is what a test feed found.
type TestResult struct {
	Line       LineResult  `json:"-"`
	Text       string      `json:"text"` // as it would be shown
	Gag        bool        `json:"gag,omitempty"`
	Candidates []Candidate `json:"candidates,omitempty"`
	Effects    []Effect    `json:"effects,omitempty"`
}

type testRun struct {
	effects []Effect
	ran     map[int]bool
}

func (t *testRun) add(kind, world, text string) {
	if len(t.effects) < 1000 {
		t.effects = append(t.effects, Effect{kind, world, cut(text)})
	}
}

// testingHost takes the place of the application: it has none of the optional
// interfaces, so nothing else is reached.
type testingHost struct {
	in *Interp
	t  *testRun
}

func (h testingHost) Echo(s string) { h.t.add("echo", h.in.Here(), s) }
func (h testingHost) Warn(s string) { h.t.add("warn", h.in.Here(), s) }
func (h testingHost) Send(world, line string) bool {
	h.t.add("send", world, line)
	return true
}
func (h testingHost) HasWorld(name string) bool { return h.in.HasWorld(name) }

// testingFS reads and does not write.
type testingFS struct {
	FS
	t *testRun
}

func (f testingFS) OpenWrite(p string, _ bool) (io.WriteCloser, error) {
	f.t.add("file", "", p)
	return discardFile{}, nil
}

func (f testingFS) Stat(p string) (vfs.Info, error) {
	if v, ok := f.FS.(vfs.FS); ok {
		return v.Stat(p)
	}
	return vfs.Info{}, vfs.ErrReadOnly
}

type discardFile struct{}

func (discardFile) Write(b []byte) (int, error) { return len(b), nil }
func (discardFile) Close() error                { return nil }

// Testing reports that a test feed is running: test_mode().
func (in *Interp) Testing() bool { return in.testing != nil }

var errBusy = errors.New("a script is running or suspended; test when it has ended")

// inTest runs fn with the application out of reach.
func (in *Interp) inTest(fn func(t *testRun)) error {
	if len(in.ex.frames) > 0 || in.held != nil || in.testing != nil {
		return errBusy
	}
	in.flushWrites()
	t := &testRun{ran: map[int]bool{}}
	host, fsys, trigRate, ctxRates := in.Host, in.FS, in.trigRate, map[*workspace][2]rate{}
	for _, w := range in.spaces {
		ctxRates[w] = [2]rate{w.trigRate, w.hookRate}
		w.trigRate.at, w.hookRate.at = slices.Clone(w.trigRate.at), slices.Clone(w.hookRate.at)
	}
	hookRate, last, borg := in.hookRate, in.last, in.vBorg.global
	in.trigRate.at, in.hookRate.at = slices.Clone(in.trigRate.at), slices.Clone(in.hookRate.at)
	in.testing, in.Host, in.FS = t, testingHost{in, t}, testingFS{fsys, t}
	defer func() {
		in.testing, in.Host, in.FS = nil, host, fsys
		in.trigRate, in.hookRate, in.last, in.vBorg.global = trigRate, hookRate, last, borg
		for w, r := range ctxRates {
			w.trigRate, w.hookRate = r[0], r[1]
		}
	}()
	fn(t)
	return nil
}

// testCandidates tries every trigger against the line, without running a body.
func (in *Interp) testCandidates(l Line, visible func(*Macro) bool) []Candidate {
	var in1 lineAttrs
	if l.Attrs != "" {
		in1, _ = parseAttrs(l.Attrs, "")
	}
	var out []Candidate
	for _, m := range in.Macros() {
		s := &m.spec
		if !m.isTrigger() || !visible(m) {
			continue
		}
		c := Candidate{Num: m.Num, Name: m.Name, Pattern: m.option('t'), Priority: s.priority}
		groups, ok := s.pattern.Match(l.Text)
		switch {
		case m.disabled:
			c.Reason = "disabled"
		case s.world != "" && !sameWorld(s.world, l.World):
			c.Reason = "world"
		case m.Principal.Jail() != nil && !strings.EqualFold(m.Principal.Jail().World, l.World):
			c.Reason = "jail world"
		case s.worldType != nil && (in.WorldType == nil || !matchOK(s.worldType, in.WorldType(l.World))):
			c.Reason = "world type"
		case s.req != nil && *s.req != in1:
			c.Reason = "attributes"
		case !ok:
			c.Reason = "pattern"
		case in.Policy.Check(m.Principal, "lines") != nil:
			c.Reason = "permission"
		case s.cond != nil && !in.evalSync(m.Principal, s.cond).Bool():
			c.Reason = "condition"
		case !(s.chance > 0 && in.enumOn(in.vBorg)) && !(s.attrs.gag && in.enumOn(in.vGag)) &&
			!(s.attrs != (lineAttrs{gag: s.attrs.gag}) && in.enumOn(in.vHilite)):
			c.Reason = "%borg, %gag or %hilite off, or chance 0"
		default:
			c.Matched = true
			if s.isRegexp {
				for i := 0; i+1 < len(groups); i += 2 {
					if groups[i] >= 0 {
						c.Captures = append(c.Captures, l.Text[groups[i]:groups[i+1]])
					} else {
						c.Captures = append(c.Captures, "")
					}
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func matchOK(m Matcher, s string) bool {
	_, ok := m.Match(s)
	return ok
}

// DryRun only matches: which triggers take the line, and why not the others.
func (d *Debugger) DryRun(l Line) (out []Candidate, err error) {
	err = d.in.inTest(func(*testRun) {
		old := d.in.ctx
		d.in.ctx = d.in.space(l.World)
		out = d.in.testCandidates(l, func(m *Macro) bool { return d.macroVisibility(m) == shown })
		d.in.ctx = old
	})
	return out, err
}

// TestLine feeds a line as received from a game: triggers and hooks run, and
// what they would have done is listed. trace adds each statement as expanded.
func (d *Debugger) TestLine(l Line, trace bool) (r TestResult, err error) {
	in := d.in
	err = in.inTest(func(t *testRun) {
		old := in.ctx
		in.ctx = in.space(l.World)
		r.Candidates = in.testCandidates(l, func(m *Macro) bool { return d.macroVisibility(m) == shown })
		in.ctx = old
		d.traced(trace, func() { r.Line = in.ProcessLine(l) })
		r.Text, r.Gag, r.Effects = r.Line.Text, r.Line.Gag, t.effects
		ran := map[int]int{} // priority of those that ran without -F
		for _, c := range r.Candidates {
			if m := in.numbered[c.Num]; t.ran[c.Num] && (m == nil || !m.spec.fall) {
				ran[c.Priority]++
			}
		}
		for i := range r.Candidates {
			c := &r.Candidates[i]
			switch {
			case t.ran[c.Num]:
				c.Ran, c.Reason = true, ""
			case !c.Matched:
			case ran[c.Priority] > 0:
				c.Reason = "lost random pick"
			case anyAbove(ran, c.Priority):
				c.Reason = "priority floor"
			default:
				c.Reason = "chance"
			}
		}
	})
	return r, err
}

func anyAbove(ran map[int]int, p int) bool {
	for q := range ran {
		if q > p {
			return true
		}
	}
	return false
}

// TestType runs a line as typed in a world, as a test.
func (d *Debugger) TestType(line, world string, trace bool) (r TestResult, err error) {
	in := d.in
	err = in.inTest(func(t *testRun) {
		old := in.ctx
		if world != "" {
			in.ctx = in.space(world)
		}
		d.traced(trace, func() {
			if strings.HasPrefix(line, "/") {
				in.Exec(line)
			} else {
				in.sendText(line)
			}
		})
		in.ctx = old
		r.Text, r.Effects = line, t.effects
	})
	return r, err
}

// traced runs fn with %mecho on if trace.
func (d *Debugger) traced(trace bool, fn func()) {
	in := d.in
	if trace {
		old := in.vMecho.global
		in.setSpecial(in.vMecho, "on")
		defer func() {
			in.vMecho.global = old
			in.nextCheck = in.count
		}()
	}
	fn()
}
