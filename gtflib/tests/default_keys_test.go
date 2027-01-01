// Every key binding, as a whole: the list a host and /list see, for the
// defaults and for kb-tf.tf.
package gtflibtest

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

var updateKeys = flag.Bool("update-keys", false, "rewrite testdata/bindings.txt")

func TestDefaultBindings(t *testing.T) {
	testBindings(t, "bindings.txt", "^[[1;5A", "^[^[[A")
}

// SKY-70: kb-tf.tf gives exactly tf's bindings.
func TestTfBindings(t *testing.T) {
	testBindings(t, "bindings-tf.txt", "^[[1;5A", "^[^[[1;5A", "kb-tf.tf")
}

func testBindings(t *testing.T, file, one, other string, files ...string) {
	// The golden path, before on() changes directory.
	golden, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	golden += "/testdata/" + file
	t.Chdir(t.TempDir())
	e, _ := on(t, engine.Platform{}, "stdlib.tf", files...)
	got := bindings(e)
	if *updateKeys {
		if err := os.WriteFile(golden, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimRight(string(text), "\n"), "\n")
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("missing %s", w)
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("extra %s", g)
		}
	}

	// A person's binding of one form of a key stands, the others are bound.
	for _, mine := range []string{one, other} {
		t.Chdir(t.TempDir())
		h := &host{}
		e := engine.New(h, engine.WithLibDirs(libDir))
		e.Run("/def -i -b'"+mine+"' = /echo mine", typed)
		e.Run("/load -q "+libDir+"/stdlib.tf", engine.Source{})
		for _, f := range files {
			e.Run("/require -q "+f, admin)
		}
		complaints(t, mine, h.shown)
		bound := bindings(e)
		if len(bound) != len(want) {
			t.Errorf("%s: %d bindings, want %d", mine, len(bound), len(want))
		}
		var changed []string
		for _, g := range bound {
			if !slices.Contains(want, g) {
				changed = append(changed, g)
			}
		}
		if len(changed) != 1 || !strings.Contains(changed[0], "/echo mine") {
			t.Errorf("%s: changed %q", mine, changed)
		}
		h.shown = nil
		e.Run(`/list -i -msimple -b"`+mine+`"`, typed)
		if len(h.shown) != 1 || !strings.HasSuffix(h.shown[0], "= /echo mine") {
			t.Errorf("%s: /list: %q", mine, h.shown)
		}
	}
}
