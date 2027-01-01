package engine_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// seamApp has the two required seams and two worlds.
type seamApp struct {
	out, sent []string
	up        []string
}

func (a *seamApp) Output(o engine.Output) {
	a.out = append(a.out, "["+o.Context.Name+" "+o.Kind.String()+"] "+o.Text)
}

func (a *seamApp) Send(c engine.Context, line string) error {
	if c.Kind != engine.KindWorld || !slices.Contains(a.up, c.Name) {
		return engine.ErrNotConnected
	}
	a.sent = append(a.sent, c.Name+"> "+line)
	return nil
}

func seamEngine(t *testing.T) (*engine.Engine, *seamApp) {
	t.Helper()
	a := &seamApp{up: []string{"A", "B"}}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range a.up {
		if err := e.DefineWorld(engine.WorldDef{Name: w, Host: "h", Port: "1"}); err != nil {
			t.Fatal(err)
		}
	}
	e.SetFront("A")
	e.Connected("A")
	e.Connected("B")
	a.out = nil
	return e, a
}

func seamGot(a *seamApp, fn func()) (out, sent string) {
	a.out, a.sent = nil, nil
	fn()
	return strings.Join(a.out, "|"), strings.Join(a.sent, "|")
}

func seamWant(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestOpenRequires(t *testing.T) {
	a := &seamApp{}
	if _, err := engine.Open(engine.Seams{Network: a}); err == nil {
		t.Error("opened with no display")
	}
	if _, err := engine.Open(engine.Seams{Display: a}); err == nil {
		t.Error("opened with no network")
	}
}

func TestSeamContexts(t *testing.T) { // SEAM-APP-40 to -45
	e, a := seamEngine(t)
	e.TypeIn(engine.System, `/def -t"You wave." = wave back%; /echo saw it`)

	out, sent := seamGot(a, func() { e.ProcessLine(engine.Line{World: "B", Text: "You wave."}) })
	seamWant(t, "reply", sent, "B> wave back")
	seamWant(t, "output", out, "[B out] saw it|[B world] You wave.")

	_, sent = seamGot(a, func() { e.TypeIn(engine.World("B"), "look") })
	seamWant(t, "typed in B", sent, "B> look")
	out, sent = seamGot(a, func() { e.TypeIn(engine.System, "look") })
	seamWant(t, "typed in the system view", sent, "")
	if !strings.Contains(out, "[ error]") {
		t.Errorf("not reported: %q", out)
	}
	out, _ = seamGot(a, func() { e.TypeIn(engine.System, "/echo home") })
	seamWant(t, "system output", out, "[ out] home")

	// Script of the application's own has no world unless it names one.
	_, sent = seamGot(a, func() { e.Exec("stray", engine.Source{}) })
	seamWant(t, "unnamed", sent, "")

	_, sent = seamGot(a, func() {
		e.TypeIn(engine.World("A"), "/fg B")
		seamWant(t, "front", e.Front(), "B")
		e.Type("next")
	})
	seamWant(t, "after /fg", sent, "B> next")

	e.TypeIn(engine.System, `/def -h"DISCONNECT" = /echo bye`)
	out, _ = seamGot(a, func() { e.Disconnected("B", "") })
	if !strings.Contains(out, "[B out] bye") {
		t.Errorf("disconnect hook: %q", out)
	}
}

func TestSeamRenameAndRemove(t *testing.T) { // SEAM-APP-46
	e, a := seamEngine(t)
	e.TypeIn(engine.System, `/def -wB -t"x" = y`)
	a.up = []string{"A", "C"}
	e.WorldRenamed("B", "C")
	_, sent := seamGot(a, func() { e.ProcessLine(engine.Line{World: "C", Text: "x"}) })
	seamWant(t, "renamed", sent, "C> y")
	e.WorldRemoved("C")
	_, sent = seamGot(a, func() { e.ProcessLine(engine.Line{World: "C", Text: "x"}) })
	seamWant(t, "removed", sent, "")
}

func TestSeamAbsentAndProtection(t *testing.T) { // SEAM-APP-20, -47
	e, a := seamEngine(t)
	for _, l := range []string{"/sh ls", "/connect B", "/limit x", "/quit", "/test kbgoto(1)"} {
		out, sent := seamGot(a, func() { e.TypeIn(engine.World("A"), l) })
		if sent != "" || !strings.Contains(out, "error]") && l != "/test kbgoto(1)" {
			t.Errorf("%s: out %q sent %q", l, out, sent)
		}
	}
	// Lanes hold as they do with New.
	e.TypeIn(engine.System, "/set secret=1")
	peer := engine.Source{Channel: perm.Peer, Origin: "p"}
	_, sent := seamGot(a, func() {
		e.ProcessLine(engine.Line{World: "A", Text: "nothing"})
		e.Run("/test send('from a peer', 'A')\n/set secret=2", peer)
	})
	seamWant(t, "peer", sent, "")
	out, _ := seamGot(a, func() { e.TypeIn(engine.System, "/test echo(secret)") })
	seamWant(t, "variable", out, "[ out] 1")

	w := e.Wiring().String()
	for _, s := range []string{"display", "network", "shell", "terminal.limit", "absent"} {
		if !strings.Contains(w, s) {
			t.Errorf("wiring lacks %s:\n%s", s, w)
		}
	}
}
