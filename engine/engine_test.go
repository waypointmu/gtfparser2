package engine_test

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type host struct {
	out, warn, sent []string
	echo            func(string)
}

func (h *host) Echo(s string) {
	h.out = append(h.out, s)
	if h.echo != nil {
		h.echo(s)
	}
}
func (h *host) Send(w, s string) bool { h.sent = append(h.sent, w+":"+s); return true }

// wrapper adds optional interfaces to an embedded host.
type wrapper struct{ *host }

func (w wrapper) Warn(s string) { w.warn = append(w.warn, s) }

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type files map[string]string

func (f files) ReadFile(p string) ([]byte, error) {
	if s, ok := f[p]; ok {
		return []byte(s), nil
	}
	return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
}

func setup(opts ...engine.Option) (*engine.Engine, *host, *clock) {
	h, c := &host{}, &clock{time.Unix(1000, 0)}
	return engine.New(h, append([]engine.Option{engine.WithClock(c.now)}, opts...)...), h, c
}

func want(t *testing.T, got []string, exp ...string) {
	t.Helper()
	if !slices.Equal(got, exp) {
		t.Errorf("got %q, want %q", got, exp)
	}
}

func input(s string, done func(engine.Outcome)) engine.Work {
	return engine.Work{Input: &engine.Input{Text: s}, Source: engine.Typed, Done: done}
}

func TestSEAM_LIFE_03_NewCallsNothing(t *testing.T) {
	h := &host{}
	engine.New(h)
	engine.New(nil).Type("/echo x")
	if len(h.out)+len(h.sent) != 0 {
		t.Fatal("host called")
	}
}

func TestSEAM_HOST_01_EmbeddedOptional(t *testing.T) {
	h := &host{}
	engine.New(wrapper{h}).Type("/nosuch")
	if len(h.warn) != 1 || len(h.out) != 0 {
		t.Errorf("warn %q out %q", h.warn, h.out)
	}
}

func TestSEAM_HOST_02_MissingOptional(t *testing.T) {
	e, h, _ := setup()
	e.Type("/nosuch")
	e.Type("/quote -S !ls")
	e.Type("/def -wfoo x = y")
	if len(h.out) != 2 {
		t.Errorf("out %q", h.out)
	}
}

func TestSEAM_HOST_03_SendCarriesWorld(t *testing.T) {
	e, h, _ := setup()
	e.Type(`/def -t"ping" p = pong`)
	e.SetWorld("front")
	e.Type("hello")
	e.ProcessLine(engine.Line{World: "back", Text: "ping"})
	want(t, h.sent, "front:hello", "back:pong")
}

func TestSEAM_TEXT_01_Line(t *testing.T) {
	e, _, _ := setup()
	e.Type(`/def -ag -t"spam" g`)
	if r := e.ProcessLine(engine.Line{Text: "spam"}); r == nil || !r.Gag {
		t.Errorf("%+v", r)
	}
	if r := e.ProcessLine(engine.Line{Text: "ham"}); r == nil || r.Gag || r.Text != "ham" {
		t.Errorf("%+v", r)
	}
}

func TestSEAM_HOOK_01_NeverNil(t *testing.T) {
	e, h, _ := setup()
	if r := e.FireHook(engine.HookEvent{Name: "CONNECT", Args: []string{"w"}}); r == nil || r.Count != 0 {
		t.Fatalf("%+v", r)
	}
	want(t, h.out, "% Connected to w.")
}

func TestSEAM_EXEC_10_Commands(t *testing.T) {
	e, h, _ := setup()
	e.RegisterCommand("app", func(e *engine.Engine, a string) engine.Value {
		e.SetVar("got", a)
		return engine.Int(7)
	})
	if v := e.Type("/app  a b"); v.Int() != 7 || e.Var("got") != "a b" {
		t.Errorf("%v %q", v, e.Var("got"))
	}
	// SEAM-EXEC-12: a wrapped built-in keeps working.
	old, ok := e.Command("echo")
	if !ok {
		t.Fatal("no echo")
	}
	e.RegisterCommand("echo", func(e *engine.Engine, a string) engine.Value { return old(e, "["+a+"]") })
	e.Type("/echo x")
	want(t, h.out, "[x]")
	// SEAM-EXEC-13: the macro wins.
	e.Type("/def app = /echo macro") // warns of the conflict
	h.out = nil
	e.Type("/app")
	want(t, h.out, "[macro]")
}

func TestSEAM_EXEC_20_Functions(t *testing.T) {
	e, h, _ := setup()
	e.RegisterFunction("twice", func(_ *engine.Engine, a []engine.Value) (engine.Value, error) {
		if len(a) != 1 {
			return engine.Value{}, errors.New("one argument")
		}
		return engine.Int(2 * a[0].Int()), nil
	})
	if v, err := e.Eval("twice(21)", engine.Source{}); err != nil || v.Int() != 42 {
		t.Errorf("%v %v", v, err)
	}
	e.Eval("twice()", engine.Source{})
	if len(h.out) != 1 || !strings.Contains(h.out[0], "one argument") {
		t.Errorf("%q", h.out)
	}
}

func TestSEAM_LIFE_13_Reentrancy(t *testing.T) {
	e, h, _ := setup()
	h.echo = func(s string) {
		if s == "outer" {
			e.SetVar("x", "1")
			e.Type("/echo inner " + e.Var("x"))
			if e.Pump(engine.Slice{}) != engine.PumpMore { // no nested run
				t.Error("queued work was run inside a run")
			}
		}
	}
	e.Submit(input("/echo later", nil))
	e.Run("/echo outer%;/echo after", engine.Source{})
	want(t, h.out, "outer", "inner 1", "after")
}

func TestSEAM_RUN_01_Order(t *testing.T) {
	e, h, _ := setup()
	var ids []engine.RunID
	done := func(o engine.Outcome) {
		ids = append(ids, o.Run)
		if len(ids) == 1 {
			e.Submit(input("/echo c", nil))
		}
	}
	e.Submit(input("/echo a", done))
	e.Submit(input("/echo b", done))
	if len(h.out) != 0 {
		t.Fatal("Submit ran script")
	}
	if e.Pump(engine.Slice{}) != engine.PumpIdle {
		t.Error("not idle")
	}
	want(t, h.out, "a", "b", "c")
	if len(ids) != 2 || ids[0] >= ids[1] {
		t.Errorf("%v", ids)
	}
}

func TestSEAM_RUN_05_Slice(t *testing.T) {
	e, h, c := setup()
	h.echo = func(string) { c.t = c.t.Add(5 * time.Millisecond) }
	for i := range 3 {
		e.Submit(input(fmt.Sprintf("/echo %d", i), nil))
	}
	slice := engine.Slice{MaxTime: 8 * time.Millisecond}
	if e.Pump(slice) != engine.PumpMore || len(h.out) != 2 {
		t.Fatalf("%q", h.out)
	}
	if e.Pump(slice) != engine.PumpIdle || len(h.out) != 3 {
		t.Fatalf("%q", h.out)
	}
}

func TestSEAM_RUN_11_TimersDoNotPileUp(t *testing.T) {
	e, h, c := setup()
	e.Type("/repeat -1 3 /echo tick")
	c.t = c.t.Add(time.Second)
	n := 0
	done := func(engine.Outcome) { n++ }
	a, _ := e.Submit(engine.Work{Due: true, Done: done})
	b, _ := e.Submit(engine.Work{Due: true, Done: done})
	if _, ok := e.NextDue(); ok || a != b {
		t.Error("queued timer work reported or queued twice")
	}
	e.Pump(engine.Slice{})
	if _, ok := e.NextDue(); !ok || n != 2 {
		t.Errorf("done %d", n)
	}
	want(t, h.out, "tick")
}

func TestSEAM_RUN_30_Interrupt(t *testing.T) {
	e, h, _ := setup()
	e.Interrupt() // idle: nothing
	var o engine.Outcome
	e.Submit(input("/echo a", func(r engine.Outcome) { o = r }))
	e.Pump(engine.Slice{})
	if o.Aborted != engine.NotStopped || len(h.out) != 1 {
		t.Fatalf("%+v %q", o, h.out)
	}
	// From another goroutine, during a loop that would not end by itself.
	e.SetVar("max_instr", "0")
	e.SetVar("max_iter", "0")
	started := make(chan struct{})
	h.echo = func(s string) {
		if s == "go" {
			close(started)
		}
	}
	go func() {
		<-started
		e.Interrupt()
	}()
	e.Type("/def spin = /echo go%;/while (1) /test 1%;/done")
	e.Submit(input("/spin", func(r engine.Outcome) { o = r }))
	e.Submit(input("/echo next", nil))
	e.Pump(engine.Slice{})
	if o.Aborted != engine.Interrupted || h.out[len(h.out)-1] != "next" {
		t.Errorf("%+v %q", o, h.out)
	}
}

func TestSEAM_RUN_40_TasksAndStop(t *testing.T) {
	e, h, _ := setup()
	e.Type("/repeat -60 5 /echo r")
	var aborted engine.StopReason
	id, _ := e.Submit(input("/echo q", func(o engine.Outcome) { aborted = o.Aborted }))
	got := e.Tasks()
	if len(got) != 2 || got[0].State != engine.StateQueued || got[0].What != "/echo q" ||
		got[1].ID.Kind != engine.TaskProcess || got[1].At.File != "<typed>" {
		t.Fatalf("%+v", got)
	}
	if !e.Stop(got[0].ID) || aborted != engine.Dropped || int(id) != got[0].ID.N {
		t.Error("queued run not dropped")
	}
	// A macro named kill does not get in the way.
	e.Type("/def kill = /echo no")
	if !e.Stop(got[1].ID) || e.Stop(got[1].ID) || len(e.Tasks()) != 0 {
		t.Error("process not stopped once")
	}
	if len(h.out) != 1 { // only the conflict warning
		t.Errorf("%q", h.out)
	}
}

func TestSEAM_RUN_31_StopAll(t *testing.T) {
	e, h, _ := setup()
	e.RegisterCommand("halt", func(e *engine.Engine, _ string) engine.Value {
		return engine.Int(int64(e.StopAll()))
	})
	e.Type("/repeat -60 5 /echo r")
	e.Submit(input("/echo never", nil))
	e.Run("/echo a%;/halt", engine.Source{})
	want(t, h.out, "a")
	if len(e.Tasks()) != 0 || e.Pump(engine.Slice{}) != engine.PumpIdle {
		t.Errorf("%+v", e.Tasks())
	}
}

func TestSEAM_RUN_31_AbortAtNextStatement(t *testing.T) {
	e, h, _ := setup()
	e.RegisterCommand("halt", func(e *engine.Engine, _ string) engine.Value {
		e.Interrupt()
		return engine.Int(1)
	})
	e.Run("/halt%;/echo b", engine.Source{})
	want(t, h.out)
}

func TestSEAM_SRC_01_Registry(t *testing.T) {
	e, _, _ := setup(engine.WithFS(files{"a.tf": "/set v=1\n\n/def m = /echo m\n"}))
	var o engine.Outcome
	e.Submit(engine.Work{Load: "a.tf", Done: func(r engine.Outcome) { o = r }})
	e.Pump(engine.Slice{})
	if o.Err != nil {
		t.Fatal(o.Err)
	}
	d, ok := e.Definition("m")
	if !ok || d.At.File != "a.tf" || d.At.Line != 3 || d.Body != "/echo m" {
		t.Errorf("%+v", d)
	}
	if def, _, ok := e.VarSources("v"); !ok || def.Line != 1 {
		t.Errorf("%+v", def)
	}
	if n := len(e.Items("a.tf")); n != 2 {
		t.Errorf("%d items: %+v", n, e.Items("a.tf"))
	}
	if !slices.ContainsFunc(e.Sources(), func(s engine.SourceInfo) bool { return s.Name == "a.tf" && s.Loads == 1 }) {
		t.Errorf("%+v", e.Sources())
	}
	if err := e.LoadFile("none.tf", engine.Source{}); err == nil {
		t.Error("no error")
	}
}

func TestSEAM_RUN_SubmitOneThing(t *testing.T) {
	e, _, _ := setup()
	for _, w := range []engine.Work{{}, {Due: true, Load: "x"}} {
		if _, err := e.Submit(w); err == nil {
			t.Errorf("%+v accepted", w)
		}
	}
}
