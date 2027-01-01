package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// ticking gives an engine whose clock moves a millisecond at every reading, so
// that a slice ends while a script runs.
func ticking(t *testing.T) (*engine.Engine, *host) {
	t.Helper()
	h, c := &host{}, &clock{time.Unix(1000, 0)}
	e := engine.New(h, engine.WithClock(func() time.Time {
		c.t = c.t.Add(time.Millisecond)
		return c.t
	}))
	e.Type("/set max_instr=0")
	e.Type("/def long = /let i=0%;/while (i < {1}) /test ++i%;/done%;/echo %{2} %i")
	return e, h
}

var slice = engine.Slice{MaxTime: 3 * time.Millisecond}

func pump(t *testing.T, e *engine.Engine) (slices int) {
	t.Helper()
	for e.Pump(slice) != engine.PumpIdle {
		if slices++; slices > 10000 {
			t.Fatal("no end")
		}
	}
	return slices + 1
}

func TestSEAM_RUN_20_LongScriptYields(t *testing.T) {
	e, h := ticking(t)
	var o engine.Outcome
	e.Submit(input("/long 5000 first", func(r engine.Outcome) { o = r }))
	e.Submit(input("/echo second", nil))
	if e.Pump(slice) != engine.PumpMore || len(h.out) != 0 {
		t.Fatalf("%q", h.out)
	}
	tasks := e.Tasks()
	if len(tasks) != 2 || tasks[0].State != engine.StateYielded || tasks[1].State != engine.StateQueued {
		t.Fatalf("%+v", tasks)
	}
	// A direct call runs apart, to its end.
	e.Type("/long 3000 direct")
	if n := pump(t, e); n < 3 {
		t.Errorf("only %d slices", n)
	}
	want(t, h.out, "direct 3000", "first 5000", "second")
	if o.Aborted != engine.NotStopped || o.Value.String() != "1" {
		t.Errorf("%+v", o)
	}
}

func TestSEAM_RUN_31_StopYielded(t *testing.T) {
	for name, stop := range map[string]func(*engine.Engine){
		"interrupt": func(e *engine.Engine) { e.Interrupt() },
		"interrupt then a call": func(e *engine.Engine) {
			e.Interrupt()
			e.Type("/echo between")
		},
		"stop":    func(e *engine.Engine) { e.Stop(e.Tasks()[0].ID) },
		"stopall": func(e *engine.Engine) { e.StopAll() },
		"from a script": func(e *engine.Engine) {
			e.RegisterCommand("halt", func(e *engine.Engine, _ string) engine.Value {
				return engine.Int(int64(e.StopAll()))
			})
			e.Type("/halt")
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, h := ticking(t)
			var reasons []engine.StopReason
			e.Submit(input("/long 100000 never", func(r engine.Outcome) { reasons = append(reasons, r.Aborted) }))
			e.Pump(slice)
			stop(e)
			pump(t, e)
			if len(reasons) != 1 || reasons[0] != engine.Interrupted || len(e.Tasks()) != 0 {
				t.Errorf("%v %+v", reasons, e.Tasks())
			}
			if strings.Contains(strings.Join(h.out, "|"), "never") {
				t.Errorf("%q", h.out)
			}
			h.out = nil
			e.Submit(input("/long 10 after", nil))
			pump(t, e)
			want(t, h.out, "after 10")
		})
	}
}

func TestSEAM_RUN_23_LineAndTimersAcrossSlices(t *testing.T) {
	e, h := ticking(t)
	e.Type("/def -t\"go\" g = /long 2000 line%;/test substitute(\"done\")")
	var line *engine.LineResult
	e.Submit(engine.Work{Line: &engine.Line{Text: "go"}, Done: func(r engine.Outcome) { line = r.Line }})
	if e.Pump(slice) != engine.PumpMore || line != nil {
		t.Fatal("not suspended")
	}
	pump(t, e)
	if line == nil || line.Text != "done" {
		t.Errorf("%+v", line)
	}
	e.Type("/repeat -0.001 1 /long 2000 one")
	e.Type("/repeat -0.001 1 /long 2000 two")
	h.out = nil
	e.Submit(engine.Work{Due: true})
	if e.Pump(slice) != engine.PumpMore {
		t.Fatal("not suspended")
	}
	if _, ok := e.NextDue(); ok {
		t.Error("timers reported while timer work runs")
	}
	pump(t, e)
	want(t, h.out, "one 2000", "two 2000")
}
