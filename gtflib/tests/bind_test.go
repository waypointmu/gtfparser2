// The library's key bindings and keys a host's program bound before it loaded.
package gtflibtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

func TestKeysBoundFirst(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	k := &keyboard{}
	e := engine.New(k, engine.WithLibDirs(lib))
	// The same keys, in other notations too; a sequence the library's begin
	// with (^[[1;5, ^X^) and one that begins with the library's (^Y is free,
	// ^Uq extends ^U).
	mine := []string{"^A", "\x1b[A", "^[;", "^[w", "^x@", "^Uq", "^[[1;5", "^Xo", "^X^", "^Y"}
	run := func(command string) { e.Run(command, engine.Source{}) }
	for i, seq := range mine {
		run("/def -i -b'" + seq + "' = /echo mine" + string(rune('0'+i)))
	}
	k.shown = nil
	for _, file := range []string{"stdlib.tf", "kbregion.tf"} {
		run("/load -q " + filepath.Join(lib, file))
	}
	for _, l := range k.shown {
		t.Errorf("shown: %s", l)
	}
	press := func(seq, want string) {
		t.Helper()
		k.shown = nil
		if !e.PressKey(seq) {
			t.Errorf("%q is not bound", seq)
			return
		}
		e.RunDue()
		if got := strings.Join(k.shown, "|"); got != want {
			t.Errorf("%q: got %q, want %q", seq, got, want)
		}
	}
	press("^A", "mine0")
	press("\x1b[A", "mine1")
	// The same keys written another way are still theirs.
	press("^[[A", "mine1")
	press("^X@", "mine4")
	press("^[;", "mine2")
	press("^[w", "mine3")
	press("^x@", "mine4")
	press("^Uq", "mine5")
	press("^[[1;5", "mine6")
	press("^Y", "mine9")
	press("^Xo", "mine7")
	press("^X^", "mine8")
	// What does not clash is bound as usual.
	k.set("ab|")
	if !e.PressKey("^E") || !e.PressKey("^D") || k.line() != "ab|" {
		t.Errorf("^E ^D: %q", k.line())
	}
}
