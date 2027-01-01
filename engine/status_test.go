package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestStatusRow(t *testing.T) {
	h := nullhost.New()
	e, err := engine.Open(h.Seams())
	if err != nil {
		t.Fatal(err)
	}
	e.Type(`/status_clear -r0`)
	e.Type(`/status_add -s0 "ab" hp:-4:B @world:5 @more:3 bad:2`)
	e.Type(`/set hp=7`)
	e.Type(`/set status_var_bad=nosuch()`)
	text, spans := e.StatusRow(0, 20, func(n string) (string, bool) { return "MORE!", n == "@more" })
	if text != "ab___7_____MOR______" {
		t.Errorf("%q %v", text, h.Out)
	}
	if len(spans) != 1 || spans[0] != (engine.HistorySpan{Start: 2, End: 6, Attrs: "B"}) {
		t.Errorf("%v", spans)
	}
	e.StatusRow(0, 20, nil)
	warnings := 0
	for _, o := range h.Out {
		if strings.Contains(o.Text, "nosuch") {
			warnings++
		}
	}
	if warnings != 1 {
		t.Error("warnings:", warnings, h.Out)
	}
}
