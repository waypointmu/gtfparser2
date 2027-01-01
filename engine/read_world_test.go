package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

// Removing the world a script reads in ends the read.
func TestSeamReadEndsWithWorld(t *testing.T) {
	e, a := seamEngine(t)
	e.TypeIn(engine.System, "/def r = /let l=%; /test tfread(l)%; /echo got %l")
	e.TypeIn(engine.World("B"), "/r")
	if e.Reading() != 1 || !strings.Contains(e.Wiring().String(), "wait for a typed line") {
		t.Fatal("nothing reads", a.out)
	}
	e.WorldRemoved("B")
	if e.Reading() != 0 {
		t.Error("the read outlived its world")
	}
	out, sent := seamGot(a, func() { e.TypeIn(engine.World("A"), "look") })
	seamWant(t, "sent", sent, "A> look")
	seamWant(t, "output", out, "")
}

func TestSeamsOfExtras(t *testing.T) {
	h := nullhost.New()
	s := h.Seams()
	if s.Platform == nil || s.Storage == nil {
		t.Fatal("SeamsOf left Platform or Storage empty")
	}
}
