package engine_test

import (
	"errors"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestExecInWorld(t *testing.T) {
	h := nullhost.New()
	e, err := engine.Open(h.Seams())
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"a", "b"} {
		if err := e.DefineWorld(engine.WorldDef{Name: w, Host: "h", Port: "1"}); err != nil {
			t.Fatal(err)
		}
		e.Type("/connect " + w)
		e.Connected(w)
	}
	e.SetFront("a")
	app := engine.Source{}
	typed, front := len(e.EditHistory()), e.Front()
	if _, err := e.ExecIn("b", "look", app); err != nil {
		t.Fatal(err)
	}
	if len(h.Sent["b"]) != 1 || len(h.Sent["a"]) != 0 {
		t.Fatal(h.Sent, h.Out)
	}
	v, err := e.EvalIn("b", "world_info()", app)
	if err != nil || v.String() != "b" {
		t.Fatalf("%q %v", v.String(), err)
	}
	if len(e.EditHistory()) != typed || e.Front() != front || e.World() != front {
		t.Error("it counted as typed, or moved the front")
	}
	if _, err := e.ExecIn("nope", "look", app); !errors.Is(err, engine.ErrNoWorld) {
		t.Error(err)
	}
}

func TestSetFeatureAndEcho(t *testing.T) {
	e, err := engine.Open(nullhost.New().Seams())
	if err != nil {
		t.Fatal(err)
	}
	if !e.SetFeature("float", false) || e.SetFeature("nope", true) {
		t.Error("SetFeature")
	}
	e.SetLocalEcho(false)
	for expr, want := range map[string]string{`features("float")`: "0", `/localecho`: "0"} {
		v, err := e.EvalIn("", expr, engine.Source{})
		if expr[0] == '/' {
			v, err = e.ExecIn("", expr, engine.Source{})
		}
		if err != nil || v.String() != want {
			t.Error(expr, v.String(), err)
		}
	}
}
