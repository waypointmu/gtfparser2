package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

// DBG-20, DBG-21.
func TestTestFeed(t *testing.T) {
	h := &host{}
	e := engine.New(h)
	for _, s := range []string{
		"/def -p2 -t\"hi *\" a = from-a %{-1}%; /test echo(test_mode())",
		"/def -p2 -t\"hi *\" b = from-b",
		"/def -p1 -t\"hi *\" low = from-low",
		"/def -1 -t\"bye\" once = from-once",
		"/def -t\"zz\" other = from-other",
	} {
		run(t, e, s)
	}
	d, err := e.AttachDebugger(lang.Viewer{}, engine.DebugHooks{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := d.TestLine(lang.Line{World: "", Text: "hi there"}, true)
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, c := range r.Candidates {
		reasons[c.Name] = c.Reason
		if c.Ran {
			reasons[c.Name] = "ran"
		}
	}
	lost := reasons["a"] + "," + reasons["b"]
	if lost != "ran,lost random pick" && lost != "lost random pick,ran" {
		t.Errorf("equal priority: %v", reasons)
	}
	if reasons["low"] != "priority floor" || reasons["other"] != "pattern" {
		t.Errorf("reasons: %v", reasons)
	}
	var kinds []string
	for _, x := range r.Effects {
		kinds = append(kinds, x.Kind)
	}
	if s := strings.Join(kinds, " "); !strings.Contains(s, "send") || !strings.Contains(s, "expand") {
		t.Errorf("effects: %+v", r.Effects)
	}
	if len(h.sent) != 0 || len(h.out) != 0 {
		t.Errorf("something left the engine: %v %v", h.sent, h.out)
	}
	// A dry run runs nothing; a test uses no shot.
	if c, err := d.DryRun(lang.Line{Text: "bye"}); err != nil || len(c) != 5 {
		t.Errorf("dry run: %v %v", c, err)
	}
	for range 2 {
		if r, _ := d.TestLine(lang.Line{Text: "bye"}, false); len(r.Effects) != 1 {
			t.Errorf("once: %+v", r.Effects)
		}
	}
	run(t, e, "/test echo(test_mode())")
	if strings.Join(h.out, "|") != "0" {
		t.Errorf("after: %q", h.out)
	}
}
