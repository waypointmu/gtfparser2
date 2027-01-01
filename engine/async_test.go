package engine_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type opHost struct {
	*host
	ops       []engine.OpRequest
	cancelled []int
}

func (h *opHost) StartOp(r engine.OpRequest) error { h.ops = append(h.ops, r); return nil }
func (h *opHost) CancelOp(id int)                  { h.cancelled = append(h.cancelled, id) }
func (h *opHost) Warn(s string)                    { h.warn = append(h.warn, s) }

func asyncSetup() (*engine.Engine, *opHost, *clock) {
	h, c := &opHost{host: &host{}}, &clock{time.Unix(1000, 0)}
	return engine.New(h, engine.WithClock(c.now)), h, c
}

func run(t *testing.T, e *engine.Engine, s string) {
	t.Helper()
	if _, err := e.Submit(input(s, nil)); err != nil {
		t.Fatal(err)
	}
	e.Pump(engine.Slice{})
}

func due(e *engine.Engine) {
	e.Submit(engine.Work{Due: true, Source: engine.Typed})
	e.Pump(engine.Slice{})
}

func define(t *testing.T, e *engine.Engine, lines ...string) {
	t.Helper()
	for _, l := range lines {
		run(t, e, "/def "+l)
	}
}

func output(h *opHost) string {
	s := strings.Join(append(h.out, h.warn...), "\n")
	h.out, h.warn = nil, nil
	return s
}

func expect(t *testing.T, h *opHost, want string) {
	t.Helper()
	if got := output(h); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// ASYNC-01, -10, -20: sleep waits without blocking and keeps its state.
func TestASYNC10(t *testing.T) {
	e, h, c := asyncSetup()
	define(t, e,
		`m = /let n=0%; /foreach x in list_new('a','b') %; /try %; /await r := op_sleep(1)%; /let n=$[n+1]%; /echo %x %n %1 %? $[map_get(r,'ok')]%; /catch err %; /echo no%; /endtry%; /done%; /echo end`)
	run(t, e, "/m arg")
	run(t, e, "/echo other")
	expect(t, h, "other")
	if at, ok := e.NextDue(); !ok || at.Sub(c.now()) != time.Second {
		t.Fatalf("next due %v %v: %s", at, ok, output(h))
	}
	if len(e.Tasks()) != 1 {
		t.Fatalf("tasks %+v", e.Tasks())
	}
	c.t = c.t.Add(time.Second)
	due(e)
	expect(t, h, "a 1 arg 1 1")
	c.t = c.t.Add(time.Second)
	due(e)
	expect(t, h, "b 2 arg 1 1\nend")
	if len(e.Tasks()) != 0 {
		t.Errorf("tasks left %+v", e.Tasks())
	}
}

// ASYNC-02 to -05: host operations, their results and time limits.
func TestASYNC04(t *testing.T) {
	e, h, c := asyncSetup()
	define(t, e, `m = /await r := op_capture("look")%; /echo $[map_get(r,'ok')] $[map_get(r,'reason')] $[json_encode(map_get(r,'result'))]`)
	run(t, e, "/m")
	if len(h.ops) != 1 || h.ops[0].Kind != "capture" || h.ops[0].Commands[0] != "look" {
		t.Fatalf("ops %+v %s", h.ops, output(h))
	}
	if !e.CompleteOp(h.ops[0].ID, "", `["a","b"]`) || e.CompleteOp(h.ops[0].ID, "", `[]`) {
		t.Fatal("completion")
	}
	due(e)
	expect(t, h, `1  ["a","b"]`)
	run(t, e, "/m")
	c.t = c.t.Add(31 * time.Second)
	due(e)
	expect(t, h, `0 timeout ""`)
	if len(h.cancelled) != 1 {
		t.Errorf("host not told: %v", h.cancelled)
	}
}

// A host passes native data: nothing is read as JSON.
func TestNativeData(t *testing.T) {
	e, h, _ := asyncSetup()
	define(t, e,
		`m = /await r := op_capture("look")%; /echo $[whatis(map_get(r,'result'))] $[map_get(r,'result')]`,
		`w = /echo $[whatis(event_data())] $[list_len(map_get(event_data(),'a'))]`)
	run(t, e, "/m")
	if !e.CompleteOpData(h.ops[0].ID, "", "[1]") || e.CompleteOpData(h.ops[0].ID, "", nil) {
		t.Fatal("completion")
	}
	due(e)
	expect(t, h, "string [1]")
	run(t, e, "/on got = /w")
	n, err := e.EmitData("got", "", map[string]any{"a": []any{1, 2}}, engine.Typed)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	expect(t, h, "map 2")
}

// ASYNC-12, -13: callbacks never run at once.
func TestASYNC12(t *testing.T) {
	e, h, c := asyncSetup()
	define(t, e, `cb = /echo cb %1 $[map_get(event_data(),'reason')]`)
	run(t, e, "/async cb op_sleep(0)")
	run(t, e, "/echo first")
	expect(t, h, "first")
	due(e)
	expect(t, h, "cb 1")
	run(t, e, `/test capture("who", "cb")`)
	e.CompleteOp(h.ops[0].ID, "disconnected", "")
	due(e)
	expect(t, h, "cb 0 disconnected")
	_ = c
}

// ASYNC-25, -50: waiting scripts are listed and can be stopped.
func TestASYNC25(t *testing.T) {
	e, h, c := asyncSetup()
	define(t, e, `m = /await op_sleep(5)%; /echo no`)
	run(t, e, "/m")
	tasks := e.Tasks()
	if len(tasks) != 1 || tasks[0].State != engine.StateWaiting || tasks[0].ID.Kind != engine.TaskWait {
		t.Fatalf("tasks %+v", tasks)
	}
	if !e.Stop(tasks[0].ID) {
		t.Fatal("stop")
	}
	c.t = c.t.Add(time.Minute)
	due(e)
	expect(t, h, "")
	run(t, e, "/m")
	run(t, e, "/kill "+itoa(e.Tasks()[0].ID.N))
	if len(e.Tasks()) != 0 {
		t.Errorf("not killed: %s", output(h))
	}
}

// ASYNC-30, -31: places that cannot wait.
func TestASYNC30(t *testing.T) {
	e, h, _ := asyncSetup()
	define(t, e,
		`w = /await op_sleep(1)%; /return 1`,
		`m = /try %; /test w()%; /catch x %; /echo $[map_get(x,'message')]%; /endtry`,
		`n = /try %; /echo $(/w)%; /catch x %; /echo sub%; /endtry`)
	run(t, e, "/m")
	expect(t, h, "await: cannot wait here")
	run(t, e, "/n")
	expect(t, h, "sub")
	if len(e.Tasks()) != 0 {
		t.Errorf("tasks %+v", e.Tasks())
	}
}

// ASYNC-24: a repeating process does not start while its run waits.
func TestASYNC24(t *testing.T) {
	e, h, c := asyncSetup()
	define(t, e, `m = /echo start%; /await op_sleep(10)%; /echo stop`)
	run(t, e, "/repeat -1 3 /m")
	for range 25 {
		c.t = c.t.Add(time.Second)
		due(e)
	}
	got := output(h)
	if !strings.HasPrefix(got, "start\nstop\nstart\nstop") {
		t.Errorf("got %q", got)
	}
}

// SEAM-EXEC-32 and read-only variables.
func TestSEAMEXEC32(t *testing.T) {
	e, h, _ := asyncSetup()
	var got []string
	for range 4 {
		e.OnVarChange(func(name, old, new string) { got = append(got, name+":"+old+">"+new) })
	}
	e.SetVar("a", "1")
	e.WatchVar("a")
	run(t, e, "/set a=2")
	run(t, e, "/set b=1")
	run(t, e, "/set a=3")
	e.PollVars()
	want(t, got, "a:1>3", "a:1>3", "a:1>3", "a:1>3")
	got = nil
	e.WatchAllVars(true)
	run(t, e, "/set b=2")
	run(t, e, "/unset a")
	e.PollVars()
	if len(got) != 8 || got[0] != "a:3>" || got[4] != "b:1>2" {
		t.Errorf("got %q", got)
	}
	if err := e.SetReadOnly("front"); err != nil {
		t.Fatal(err)
	}
	if err := e.SetVar("front", "x"); err != nil {
		t.Fatal(err)
	}
	output(h)
	run(t, e, "/set front=y")
	if e.Var("front") != "x" || len(h.warn) == 0 {
		t.Errorf("front=%q %s", e.Var("front"), output(h))
	}
}

// PROP-34 through the engine.
func TestPROP34Engine(t *testing.T) {
	e, h, _ := asyncSetup()
	var heard []string
	e.Listen("", func(ev engine.Event) { heard = append(heard, ev.Name+" "+ev.JSON()) })
	define(t, e, `-h'user:go' g = /echo go %*%; /await op_sleep(0)%; /echo went`)
	var n int
	e.Submit(engine.Work{Emit: &engine.Emission{Name: "go", Data: `[1]`}, Source: engine.Typed,
		Done: func(o engine.Outcome) { n = o.Handlers }})
	e.Pump(engine.Slice{})
	due(e)
	expect(t, h, "go [1]\nwent")
	if n != 1 {
		t.Errorf("handlers %d", n)
	}
	if got, err := e.Emit("go", "", `2`, engine.Typed); got != 1 || err != nil {
		t.Errorf("emit %d %v", got, err)
	}
	want(t, heard, "go [1]", "go 2")
}

func itoa(n int) string { return strconv.Itoa(n) }
