package engine_test

import (
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// DBG-22: a disabled macro's trigger, hook and key do not run it.
func TestSetEnabled(t *testing.T) {
	e, h, _ := scaled(t, "/def -t\"ping\" -h\"SEND zz\" -b\"zq\" m = /echo -- ran\n")
	e.Run("/load -q /a.tf", engine.Source{})
	def, ok := e.Definition("m")
	if !ok {
		t.Fatal("no macro")
	}
	for _, on := range []bool{false, true} {
		h.said = nil
		if !e.SetEnabled(def.Number, on) {
			t.Fatal("not found")
		}
		e.ProcessLine(engine.Line{Text: "ping"})
		e.PressKey("zq")
		want := 0
		if on {
			want = 2 // the line itself is returned, not echoed
		}
		ran := 0
		for _, l := range h.said {
			if l == "ran" {
				ran++
			}
		}
		if ran != want {
			t.Errorf("enabled %v: said %q", on, h.said)
		}
	}
}
