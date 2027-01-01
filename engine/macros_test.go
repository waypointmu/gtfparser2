package engine_test

import (
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestMacroData(t *testing.T) {
	h := nullhost.New()
	e, err := engine.Open(h.Seams())
	if err != nil {
		t.Fatal(err)
	}
	e.DefineWorld(engine.WorldDef{Name: "foo", Host: "h", Port: "1"})
	e.Type(`/def -p3 -F -n2 -wfoo -mregexp -t"^a(b)" -aB t = /echo x`)
	d, ok := e.Definition("t")
	if !ok || d.Priority != 3 || !d.FallThrough || d.Shots != 2 || d.World != "foo" || d.Trigger != "^a(b)" ||
		d.Match != "regexp" || d.Attrs != "B" || d.Body != "/echo x" || d.Lane == "" {
		t.Fatalf("%+v %v", d, h.Out)
	}
	e.Type(`/bind ^Xa = /echo one`)
	e.Type(`/def -b'^Xa' two = /echo two`)
	keys := e.KeyBindings()
	if len(keys) != 1 || keys[0].Key != "^Xa" || keys[0].Body != "/echo two" {
		t.Fatalf("%+v", keys)
	}
	if !e.Undefine(d.Number) || e.Undefine(d.Number) {
		t.Error("remove by number")
	}
	if _, ok := e.Definition("t"); ok || len(e.Definitions()) == 0 {
		t.Error("still there")
	}
}
