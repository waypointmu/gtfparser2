package engine_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// Without a Keyboard seam, and with no platform saying there is no keyboard,
// the library loads without a word; a script's own keycode() still reports.
func TestLibraryWithoutKeyboardSeam(t *testing.T) {
	lib, err := filepath.Abs("../gtflib")
	if err != nil {
		t.Fatal(err)
	}
	a := &seamApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a}, engine.WithLibDirs(lib))
	if err != nil {
		t.Fatal(err)
	}
	load, _ := seamGot(a, func() {
		e.TypeIn(engine.System, "/load -q "+filepath.Join(lib, "stdlib.tf"))
	})
	seamWant(t, "loading", load, "")
	call, _ := seamGot(a, func() { e.TypeIn(engine.System, `/test keycode("f1")`) })
	if !strings.Contains(call, "keycode: not supported by this client") {
		t.Errorf("keycode(): %q", call)
	}
}
