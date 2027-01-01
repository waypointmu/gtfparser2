package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// ASYNC-41, -42: a capability is checked when the operation starts, and a
// refusal is a finished handle.
func TestASYNC42(t *testing.T) {
	in, h := newTest(nil)
	sys := in.Policy.Enter(perm.Source{Channel: perm.Builtin})
	if err := in.Policy.Deny(sys, "user", "timer"); err != nil {
		t.Fatal(err)
	}
	// A host call naming no source is untrusted once a rule exists (LANE-03).
	in.Do(perm.Source{Channel: perm.UserFile}, func() {
		in.Exec("/def m = /await r := op_sleep(1)%; /test echo(strcat(map_get(r,'reason'), ' ', map_get(r,'ok')))")
		in.StartExec("/m", "", func(Value) {})
	})
	if got := strings.Join(h.out, "\n"); !strings.Contains(got, "refused 0") {
		t.Errorf("got %q", got)
	}
}

// ASYNC-16: unclaimed operations are kept within bounds.
func TestASYNC16(t *testing.T) {
	in, h := newTest(nil)
	in.Exec("/def m = /while (i < 400) /test op_sleep(0), ++i%; /done")
	in.Exec("/m")
	in.Due()
	if n := len(in.async.ops); n > maxFinished {
		t.Errorf("%d kept: %q", n, h.out)
	}
}
