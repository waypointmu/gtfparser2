package lang

import (
	"slices"
	"testing"
)

// bind_unbound() binds only free keys, and says nothing where they are not.
func TestBindUnbound(t *testing.T) {
	in, h := newTest(memFS{})
	in.Run("/def -b'^Xa' = /echo mine")
	in.Run("/def -b'q' = /echo q")
	in.Run(`/echo - $[bind_unbound("^Xa", "/echo no")] $[bind_unbound("^X", "/echo no")] ` +
		`$[bind_unbound("qq", "/echo no")] $[bind_unbound("^xa", "/echo no")] $[bind_unbound("", "/echo no")] ` +
		`$[bind_unbound("^Xb", "/echo yes")]`)
	if !slices.Equal(h.out, []string{"0 0 0 0 0 1"}) {
		t.Fatalf("shown %q", h.out)
	}
	var got []string
	for _, b := range in.KeyBindings() {
		got = append(got, b.Key+" "+b.Body)
	}
	slices.Sort(got)
	if want := []string{"^Xa /echo mine", "^Xb /echo yes", "q /echo q"}; !slices.Equal(got, want) {
		t.Errorf("bound %q, want %q", got, want)
	}
	h.out = nil
	in.Run(`/list -i -msimple -b"^Xb"`)
	if len(h.out) != 1 {
		t.Errorf("/list: %q", h.out)
	}
}
