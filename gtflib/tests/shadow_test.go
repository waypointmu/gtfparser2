package gtflibtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// LOAD-01: a file in the current directory does not replace a module of the
// library.
func TestStrayFileDoesNotReplaceModule(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"defs.tf", "base.tf", "worlds.tf", "stdlib.tf", "lisp.tf", "local.tf"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("/echo stray "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := filepath.Abs(libDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(lib))
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	e.Type("/test car(\"a b\")")
	e.RunDue()
	same(t, "stray", h.shown, nil)
}
