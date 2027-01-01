package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

// DBG-40: variable changes, hooks by event and errors.
func TestBreakKinds(t *testing.T) {
	h := &host{}
	e := engine.New(h)
	run(t, e, "/def -h\"SEND zz\" m = /test 1")
	run(t, e, "/def w = /set n=2%; /test 1%; /test nosuch()")
	var got []string
	d, err := e.AttachDebugger(lang.Viewer{}, engine.DebugHooks{DebugHooks: lang.DebugHooks{
		Stop: func(ev lang.StopEvent) lang.DebugAction {
			got = append(got, ev.Reason+" "+ev.Frame.Name)
			return lang.DebugContinue
		}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []lang.Breakpoint{{Kind: lang.BreakVariable, Name: "n"}, {Kind: lang.BreakEvent, Name: "send"},
		{Kind: lang.BreakError}} {
		if _, err := d.SetBreakpoint(b); err != nil {
			t.Fatal(err)
		}
	}
	run(t, e, "/trigger -hSEND zz")
	run(t, e, "/w")
	s := strings.Join(got, ",")
	if len(got) != 3 || !strings.Contains(s, "error") {
		t.Errorf("stops: %q", s)
	}
}
