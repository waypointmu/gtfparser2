package nullhost_test

import (
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestEverySeam(t *testing.T) {
	h := nullhost.New()
	e, err := engine.Open(h.Seams())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range e.Wiring() {
		switch s.Name {
		case "input", "front", "bundles": // calls, not seams
		default:
			if s.State != "connected" {
				t.Errorf("%s is %s", s.Name, s.State)
			}
		}
	}
	if err := e.DefineWorld(engine.WorldDef{Name: "A", Host: "h", Port: "1"}); err != nil {
		t.Fatal(err)
	}
	h.Up("A", true)
	e.SetFront("A")
	e.Connected("A")
	for _, l := range []string{"/fg A", "/connect A", "/test fwrite('f', 'x')", "/sh true", "/limit x", "/quit", "/log x",
		"/beep 1", "/test keycode('f1')", "/test columns()", "hello", "/send -n raw", "/test capture('look', '{}')",
		"/test store_set('k', 1)"} {
		e.TypeIn(engine.World("A"), l)
	}
	for _, seam := range []string{"Display", "Network", "Worlds", "Connections", "Files", "Shell", "Terminal", "History", "Logs", "Client", "Platform", "Storage", "Identity"} {
		if !h.Called(seam) {
			t.Errorf("%s was never called", seam)
		}
	}
	if len(h.Sent["A"]) != 1 || h.Files["/f"] != "x\n" || len(h.Raw) != 1 {
		t.Errorf("sent %q files %q raw %q", h.Sent, h.Files, h.Raw)
	}
}
