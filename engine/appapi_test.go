package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestAppSettings(t *testing.T) {
	e, a := seamEngine(t)
	var heard []string
	e.ObserveMacros(func(c engine.MacroChange) { heard = append(heard, c.Name) })
	e.RegisterCommand("typed", func(e *engine.Engine, _ string) engine.Value { return engine.Bool(e.TypedByPlayer()) })
	out, _ := seamGot(a, func() {
		e.TypeIn(engine.System, "/def w = /typed%; /test echo(strcat(\"t=\", %?))")
		e.TypeIn(engine.System, "/w")
		e.TypeIn(engine.System, `/def -t"go" = /w`)
		e.ProcessLine(engine.Line{World: "A", Text: "go"})
	})
	if !strings.Contains(out, "t=1") || !strings.Contains(out, "t=0") {
		t.Errorf("typed by player: %s", out)
	}
	if len(heard) != 2 {
		t.Errorf("observed %q", heard)
	}

	_, sent := seamGot(a, func() {
		e.PauseAutomation("A", true)
		e.TypeIn(engine.System, `/def -t"poke" = reply`)
		e.ProcessLine(engine.Line{World: "A", Text: "poke"})
		e.TypeIn(engine.World("A"), "look")
	})
	seamWant(t, "paused", sent, "A> look")
	if n, on := e.AutomationPaused("A"); n != 1 || !on {
		t.Errorf("paused %d %v", n, on)
	}

	e.TypeIn(engine.System, "/set wrapsize=60")
	if w := e.ReportWidth(100); w != 60 {
		t.Errorf("width %d", w)
	}
	e.TypeIn(engine.System, "/set wrap=off")
	if w := e.ReportWidth(100); w != 100 {
		t.Errorf("width %d", w)
	}

	e.SetLineFilters(func(l *engine.Line) bool {
		l.Text = strings.ReplaceAll(l.Text, "poked", "poke")
		return l.Text != "secret"
	}, func(_ engine.Line, r *engine.LineResult) { r.Bell = true })
	e.PauseAutomation("A", false)
	if r := e.ProcessLine(engine.Line{World: "B", Text: "secret"}); !r.Gag {
		t.Error("veto")
	}
	_, sent = seamGot(a, func() {
		if r := e.ProcessLine(engine.Line{World: "B", Text: "poked"}); !r.Bell {
			t.Error("after filter")
		}
	})
	seamWant(t, "adjusted", sent, "B> reply")
	// The queue goes through the filters too.
	_, sent = seamGot(a, func() {
		e.Submit(engine.Work{Line: &engine.Line{World: "B", Text: "poked"}})
		e.Pump(engine.Slice{})
	})
	seamWant(t, "queued", sent, "B> reply")
}

func TestSeamsCommand(t *testing.T) {
	e, a := seamEngine(t)
	out, _ := seamGot(a, func() {
		e.TypeIn(engine.System, "/seams")
		e.TypeIn(engine.System, `/test echo(strcat(seam("network"), " ", seam("shell"), " [", seam("nosuch"), "]"))`)
		e.TypeIn(engine.System, "/def seam = /result 'mine'%; /test echo(seam('shell'))")
		e.TypeIn(engine.System, "/seam")
	})
	for _, want := range []string{"display", "terminal.dokey", "connected absent []", "mine"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %s", want, out)
		}
	}
	// Each action with an absent seam says so.
	for _, c := range []string{"/dokey page", `/test keycode("f1")`, "/beep 1", "/send -n x"} {
		out, _ := seamGot(a, func() { e.TypeIn(engine.World("A"), c) })
		if !strings.Contains(out, "not supported by this client") {
			t.Errorf("%s: %q", c, out)
		}
	}
}

func TestWiringObserved(t *testing.T) {
	now := time.Unix(1000, 0)
	h := nullhost.New()
	e, err := engine.Open(h.Seams(), engine.WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	note := func(name string) string {
		for _, s := range e.Wiring() {
			if s.Name == name {
				return s.Note
			}
		}
		return ""
	}
	if n := note("front"); !strings.Contains(n, "SetFront") {
		t.Errorf("front: %q", n)
	}
	e.ProcessLine(engine.Line{World: "stranger", Text: "hi"})
	e.ProcessLine(engine.Line{World: "stranger", Text: "hi"})
	said := 0
	for _, o := range h.Out {
		if strings.Contains(o.Text, "unknown world stranger") && o.Context == engine.System {
			said++
		}
	}
	if said != 1 {
		t.Errorf("unknown world said %d times", said)
	}
	if n := note("input"); !strings.Contains(n, "stranger") {
		t.Errorf("input: %q", n)
	}
	e.TypeIn(engine.System, "/repeat -1 1 /echo x")
	e.TypeIn(engine.System, `/test capture("look", '{"timeout": 1}')`)
	now = now.Add(time.Minute)
	if n := note("timers"); !strings.Contains(n, "overdue") {
		t.Errorf("timers: %q", n)
	}
	e.RunDue()
	if n := note("timers"); n != "" {
		t.Errorf("timers after RunDue: %q", n)
	}
	if n := note("operations"); !strings.Contains(n, "never completed") {
		t.Errorf("operations: %q", n)
	}
}

func TestWorldExtras(t *testing.T) {
	h := nullhost.New()
	e, err := engine.Open(h.Seams())
	if err != nil {
		t.Fatal(err)
	}
	def := func() engine.WorldDef {
		for _, w := range h.WorldList() {
			if w.Name == "w" {
				return w
			}
		}
		return engine.WorldDef{}
	}
	e.TypeIn(engine.System, `/addworld -i7 -n"My Game" -gmud -ok="a b" -oz=1 -Q w telnets://h`)
	w := def()
	if w.ID != "7" || w.DisplayName != "My Game" || w.Game != "mud" || w.Options["k"] != "a b" ||
		w.Options["z"] != "1" || w.Host != "h" || w.Port != "992" || !w.TLS {
		t.Fatalf("defined %+v", w)
	}
	warned := false
	for _, o := range h.Out {
		warned = warned || strings.Contains(o.Text, "ignoring unknown switch -Q")
	}
	if !warned {
		t.Error("no warning for -Q")
	}
	e.TypeIn(engine.System, "/saveworld f")
	saved := h.Files["/f"]
	if !strings.Contains(saved, ";;; -i7\n;;; -x{") {
		t.Fatalf("saved:\n%s", saved)
	}
	e.TypeIn(engine.System, "/unworld w")
	e.TypeIn(engine.System, "/load -q f")
	if got := def(); got.ID != "7" || got.DisplayName != "My Game" || got.Options["k"] != "a b" || got.Port != "992" {
		t.Errorf("restored %+v from\n%s", got, saved)
	}
	e.TypeIn(engine.System, "/addworld c me secret wss://h/x")
	for _, w := range h.WorldList() {
		if w.Name == "c" && (w.ID != "" || w.DisplayName != "") {
			t.Errorf("a typed /addworld took a loaded file's extras: %+v", w)
		}
	}
	for _, w := range h.WorldList() {
		if w.Name == "c" && (w.Character != "me" || w.Host != "wss://h/x" || w.Port != "443" || !w.TLS) {
			t.Errorf("with character: %+v", w)
		}
	}
	e.TypeIn(engine.System, "/connect telnet://elsewhere:5")
	var dialled string
	for _, c := range h.Calls {
		if c.Method == "Connect" {
			dialled = c.Args
		}
	}
	if dialled != "elsewhere 5" {
		t.Errorf("connect url: %q", dialled)
	}
}
