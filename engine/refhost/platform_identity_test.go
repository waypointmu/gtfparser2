package refhost_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/refhost"
)

func TestPlatformAndStorage(t *testing.T) {
	store := engine.MemoryStorage{}
	h, err := refhost.New(refhost.Options{Storage: store})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.Engine.TypeIn(engine.System, `/test store_set("k", 1, "global")`)
	h.Engine.TypeIn(engine.System, "/test echo(gtf_platform)")
	if len(store) != 1 || h.View(engine.System) != "terminal" {
		t.Errorf("store %v, view %q", store, h.View(engine.System))
	}
}

func TestIdentity(t *testing.T) {
	h, err := refhost.New(refhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.Engine.TypeIn(engine.System, "/version")
	got := h.View(engine.System)
	if !strings.HasPrefix(got, "% refhost (terminal).\n% Engine: gtfparser2-2.0") {
		t.Errorf("got %q", got)
	}
}
