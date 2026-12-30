package lang

import "testing"

// Echo off for one world's server leaves the others alone (W20).
func TestWorldLocalEcho(t *testing.T) {
	in, _ := newTest(nil)
	in.SetWorldLocalEcho("a", false)
	for world, secret := range map[string]bool{"a": true, "b": false, "": false} {
		in.In(world, func() {
			if in.SecretInput() != secret {
				t.Errorf("%q: secret %v", world, !secret)
			}
		})
	}
}

// A string built by substitution stops at the ceiling (RES-05).
func TestSubstitutionCeiling(t *testing.T) {
	in, h := newTest(nil)
	in.SetCeilings(Ceilings{StringSize: 100})
	in.Exec("/set s=xxxxxxxxxx")
	for range 8 {
		in.Exec("/eval /set s=%{s}%{s}")
	}
	if v, _ := in.Var("s"); len(v.String()) != 80 {
		t.Errorf("length %d, said %q", len(v.String()), h.out)
	}
}
