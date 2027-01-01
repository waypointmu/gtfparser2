package gtflibtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// BAS-23: a syntax error of /expr is the engine's, naming the command.
func TestExprErrors(t *testing.T) {
	e, h, _ := start(t)
	for _, c := range []struct{ command, want string }{
		{"/expr 1 +", "expr: expression syntax error"},
		{"/expr", "expected operand, found end of body."},
		{"/expr 1+2*3", "7"},
	} {
		h.shown = nil
		e.Run(c.command, engine.Source{})
		got := strings.Join(h.shown, "|")
		t.Logf("%s: %q", c.command, got)
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.command, got, c.want)
		}
	}
}

// A user's macro named like a function does not change the library's commands.
func TestLibraryKeepsFunctions(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(lib))
	e.Run("/load -q -lib gtflib "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	e.Run("/require -q lisp.tf", engine.Source{})
	e.Run("/def words = /result 'mine'", engine.Source{})
	h.shown = nil
	e.Run("/test echo(reverse('a', 'b'))", engine.Source{})
	e.Run("/test echo(words('a'))", engine.Source{})
	same(t, "shown", h.shown, []string{"b a", "mine"})
}
