package main

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

const deep = `/def c = /let z=c%; /echo c %1
/def b = /let y=b%; /c %1%; /echo b
/def a = /let x=a%; /b %1%; /echo a
/def boom = /a 1%; /throw bad
/def caught = /try%; /boom%; /catch e%; /echo caught %e%; /endtry
/def -t"go *" tg = /a %2
/def aw = /await op_sleep(1)%; /a 2
`

// Every call the trace reports has its return, however the run ends.
func TestCallReturnBalance(tt *testing.T) {
	ends := map[string][]string{
		"runs":      {"/a 1"},
		"abort":     {".break macro c", "/a 1", ".abort"},
		"stopall":   {".break macro c", ".line alpha go 1", ".stopall"},
		"throw":     {"/boom"},
		"caught":    {"/caught"},
		"limit":     {"/set max_instr=5", "/a 1"},
		"killwait":  {"/aw", ".stopall"},
		"await":     {"/aw", ".tick 2s"},
		"unload":    {".break macro c", "/a 1", ".unload deep.tf stop"},
		"interrupt": {".break macro c", "/aw", ".tick 2s", ".interrupt"},
	}
	for name, lines := range ends {
		t := start(tt)
		t.load("deep.tf", deep)
		t.run(".trace macro")
		out := t.run(lines...)
		calls, returns := strings.Count(out, "trace call "), strings.Count(out, "trace return ")
		if calls == 0 || calls != returns {
			t.Errorf("%s: %d calls, %d returns\n%s", name, calls, returns, out)
		}
		if t.paused() {
			t.Errorf("%s: left paused", name)
		}
		if s := t.a.E.Pump(engine.Slice{}); s != engine.PumpIdle {
			t.Errorf("%s: state %d", name, s)
		}
	}
}

// Attaching in the middle of a run that has yielded.
func TestAttachMidRun(tt *testing.T) {
	// A real clock, so that a tiny slice makes the run yield.
	out := &strings.Builder{}
	a, err := New(out, Options{Files: files{}, Worlds: []string{"alpha"}})
	if err != nil {
		tt.Fatal(err)
	}
	t := &sess{tt, a, out, files{}}
	a.E.Policy().FS = secFS{t.f}
	t.load("/m.tf", "/def spin = /set i=0%; /while (i < 2000) /set i=$[i+1]%; /done%; /echo spun %i\n")
	t.run(".detach")
	if _, err := t.a.E.Submit(engine.Work{Input: &engine.Input{Text: "/spin"}, Source: engine.Typed}); err != nil {
		tt.Fatal(err)
	}
	if s := t.a.E.Pump(engine.Slice{MaxTime: time.Nanosecond}); s != engine.PumpMore {
		tt.Fatalf("state %d", s)
	}
	t.has(t.run(".attach"), "attached")
	// run() pumped the rest; do it again with a pause asked for in the middle.
	t.a.E.Submit(engine.Work{Input: &engine.Input{Text: "/spin"}, Source: engine.Typed})
	t.a.E.Pump(engine.Slice{MaxTime: time.Nanosecond})
	t.a.D.Pause()
	t.out.Reset()
	t.a.Pump()
	t.has(t.out.String(), "paused (pause) at macro spin")
	t.has(t.run(".detach"), "detached", "spun 2000")
}

// A breakpoint in a macro reached through /quote and through /eval.
func TestQuoteAndEval(tt *testing.T) {
	t := start(tt)
	t.load("q.tf", "/def row = /echo row %*\n/def go = /quote -S /row `/echo x%; /echo after\n/def m = /eval /row 1%%; /row 2%; /echo after\n")
	t.run(".break macro row")
	t.has(t.run("/go"), "paused (breakpoint) at macro row")
	t.has(t.run(".continue"), "row x", "after")
	t.has(t.run("/m"), "paused (breakpoint) at macro row")
	t.has(t.run(".continue"), "row 1", "paused (breakpoint)")
	t.has(t.run(".continue"), "row 2", "after")
}
