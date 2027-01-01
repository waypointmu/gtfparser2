package engine_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// A breakpoint holds a run given to Submit, whichever kind of work it is, until
// Resume.
func TestDebuggerHoldsSubmittedRuns(t *testing.T) {
	a := &inputApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a, Terminal: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Exec("/def m = /test echo('ran')", engine.Source{})
	e.Exec(`/def -b"^X" go = /m`, engine.Source{})
	d, err := e.AttachDebugger(engine.Viewer{}, engine.DebugHooks{})
	if err != nil {
		t.Fatal(err)
	}
	for name, w := range map[string]engine.Work{"input": {Input: &engine.Input{Text: "/m"}}, "key": {Key: "^X"}} {
		a.out = nil
		if _, err := d.SetBreakpoint(engine.Breakpoint{Kind: engine.BreakMacro, Name: "m"}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Submit(w); err != nil {
			t.Fatal(err)
		}
		if st := e.Pump(engine.Slice{}); st != engine.PumpPaused || len(a.out) != 0 {
			t.Fatalf("%s: state %d out %q", name, st, a.out)
		}
		if err := d.Resume(engine.Continue); err != nil {
			t.Fatal(err)
		}
		for e.Pump(engine.Slice{}) != engine.PumpIdle {
		}
		if !slices.Contains(a.out, "|ran") {
			t.Errorf("%s: out %q", name, a.out)
		}
	}
}

func TestQueuedExpression(t *testing.T) {
	e, err := engine.Open(engine.Seams{Display: &worldApp{}, Network: &worldApp{}})
	if err != nil {
		t.Fatal(err)
	}
	var got []engine.Outcome
	done := func(o engine.Outcome) { got = append(got, o) }
	for _, x := range []string{"2 * 21", "1 +"} {
		if _, err := e.Submit(engine.Work{Expr: &engine.Input{Text: x}, Done: done}); err != nil {
			t.Fatal(err)
		}
	}
	for e.Pump(engine.Slice{}) != engine.PumpIdle {
	}
	if len(got) != 2 || got[0].Value.String() != "42" || got[1].Err == nil {
		t.Errorf("outcomes %+v", got)
	}
}

// The same holds for a game line's trigger, a due timer and a pause request,
// and a direct call only reports that it would pause.
func TestDebuggerHoldsLinesTimersAndPauseRequests(t *testing.T) {
	a := &worldApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Connected("w")
	e.Exec("/def m = /test echo('ran')", engine.Source{})
	e.Exec("/def t = /m", engine.Source{})
	e.Exec("/def -t'go' tr = /m", engine.Source{})
	wouldPause := 0
	h := engine.DebugHooks{}
	h.WouldPause = func(engine.StopEvent) { wouldPause++ }
	d, err := e.AttachDebugger(engine.Viewer{}, h)
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string, start func()) {
		a.out = nil
		start()
		if st := e.Pump(engine.Slice{}); st != engine.PumpPaused {
			t.Fatalf("%s: state %d out %q", name, st, a.out)
		}
		if slices.ContainsFunc(a.out, func(s string) bool { return strings.HasSuffix(s, "|ran") }) {
			t.Fatalf("%s ran while paused", name)
		}
		if err := d.Resume(engine.Continue); err != nil {
			t.Fatal(err)
		}
		for e.Pump(engine.Slice{}) != engine.PumpIdle {
		}
		if !slices.ContainsFunc(a.out, func(s string) bool { return strings.HasSuffix(s, "|ran") }) {
			t.Errorf("%s: out %q", name, a.out)
		}
	}
	submit := func(w engine.Work) func() {
		return func() {
			if _, err := e.Submit(w); err != nil {
				t.Fatal(err)
			}
		}
	}
	line := engine.Work{Line: &engine.Line{World: "w", Text: "go"}}
	run("pause request", func() { d.Pause(); submit(line)() })
	if _, err := d.SetBreakpoint(engine.Breakpoint{Kind: engine.BreakMacro, Name: "m"}); err != nil {
		t.Fatal(err)
	}
	run("line", submit(line))
	run("timer", func() {
		e.Exec("/repeat -0 1 /m", engine.Source{})
		for {
			if at, ok := e.NextDue(); ok && !at.After(time.Now()) {
				break
			}
			time.Sleep(time.Millisecond)
		}
		submit(engine.Work{Due: true})()
	})
	if wouldPause != 0 {
		t.Errorf("would pause %d times", wouldPause)
	}
	e.ProcessLine(*line.Line)
	if wouldPause == 0 {
		t.Error("a direct call said nothing")
	}
}
