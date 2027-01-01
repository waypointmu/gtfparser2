package engine_test

import (
	"os"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// The process's directory is remembered only for one run.
func TestHostMovesDirectory(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for dir, text := range map[string]string{a: "/set where=a\n", b: "/set where=b\n"} {
		if err := os.WriteFile(dir+"/x.tf", []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := engine.New(nil)
	for dir, want := range map[string]string{a: "a", b: "b"} {
		t.Chdir(dir)
		e.Run("/load -q x.tf", engine.Source{})
		if got := e.Var("where"); got != want {
			t.Errorf("in %s: %q", want, got)
		}
	}
}
