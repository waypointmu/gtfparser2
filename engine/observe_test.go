package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

// SEAM-DT-61, DT-62.
func TestEventsAndProducer(t *testing.T) {
	var seen []string
	var from []string
	var d *engine.Debugger
	h := &host{}
	h.echo = func(string) {
		if f, ok := d.Producer(); ok {
			from = append(from, f.Name)
		}
	}
	e := engine.New(h)
	d, err := e.AttachDebugger(lang.Viewer{}, engine.DebugHooks{DebugHooks: lang.DebugHooks{
		Event: func(ev lang.SeenEvent) { seen = append(seen, ev.Name) }}})
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, "/def m = /echo hi%; /emit thing%; say x")
	run(t, e, "/m")
	s := strings.Join(seen, " ")
	if !strings.Contains(s, "thing") || !strings.Contains(s, "SEND") {
		t.Errorf("events: %q", s)
	}
	if strings.Join(from, " ") != "m" {
		t.Errorf("producer: %q", from)
	}
}
