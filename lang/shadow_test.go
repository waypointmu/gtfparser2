package lang

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// A local or a reference of the same name does not open a global to code that
// may not see it, and one's own variable stays usable.
func TestShadowedGlobalStaysKept(t *testing.T) {
	s := newSec(t, nil)
	if err := s.in.EnableHookEvents("VARCHANGE"); err != nil {
		t.Fatal(err)
	}
	// The host's, so that no lane owns it and only the protection keeps it.
	s.in.SetVar("secret", Str("s3cret"))
	s.admin("/protect -l private secret", "/def change = /set secret=s3cret2")
	s.user("/def -hVARCHANGE watch = /echo saw %*")

	for _, c := range []struct{ name, script string }{
		{"listvar, local", "/let secret=1%; /listvar secret%; /listvar -v secret%; /listvar -g * s3cret*"},
		{"listvar, ref", "/set own=1%; /ref secret=own%; /listvar secret"},
		{"export, local", "/let secret=1%; /export secret%; /echo $[export('secret')]"},
		{"export, ref", "/set own=1%; /ref secret=own%; /export secret"},
		{"lane, local", "/let secret=1%; /lane -w secret"},
		{"lane, ref", "/set own=1%; /ref secret=own%; /lane -w secret"},
		{"hook", "/let secret=1%; /change"},
	} {
		s.user("/def m = " + c.script)
		out := s.user("/m")
		if strings.Contains(out, "s3cret") || strings.Contains(out, "variable secret") {
			t.Errorf("%s: %q", c.name, out)
		}
	}
	if got := s.in.Exported(); slices.ContainsFunc(got, func(v string) bool { return strings.HasPrefix(v, "secret=") }) {
		t.Errorf("exported: %q", got)
	}
	// A hook is told of a change made while the running code has such a local.
	s.in.dataFn("chg", 0, 0, func(*Call, []Value) (Value, error) {
		admin := s.in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
		return Int(1), s.in.setGlobal(admin, s.in.varCell("secret"), Str("s3cret3"), 0)
	})
	s.user("/def m = /let secret=1%; /test chg()")
	s.lacks(s.user("/m"), "s3cret")
	s.is("secret", "s3cret3")

	// /set does not tell a kept variable that is set from one that is not.
	for _, script := range []string{"/set secret", "/let secret=1%; /set secret", "/set own=1%; /ref secret=own%; /set secret"} {
		s.user("/def m = " + script)
		s.has(s.user("/m"), "% secret not set globally")
	}

	// One's own locals, and references to one's own, work as before.
	s.user("/def m = /let secret=mine%; /echo [%secret]%; /set secret%; /let secret%; /echo $[var_exists('secret')]")
	s.has(s.user("/m"), "[mine]\n% secret not set globally\n% secret=mine\n1")
	s.user("/set own=yes")
	s.user("/def m = /ref secret=own%; /echo [%secret]%; /set secret=no%; /let secret%; /listvar own")
	s.has(s.user("/m"), "[yes]")
	// The administrator still sees it, local or not.
	s.admin("/def m = /let secret=1%; /listvar -v secret%; /set secret%; /lane -w secret")
	out := s.admin("/m")
	s.has(out, "s3cret3")
	s.has(out, "variable secret")
}

func TestShadowedGlobalStaysKeptInJail(t *testing.T) {
	jail := "/def peek = /let outer=1%; /listvar outer%; /listvar -v outer%; /set outer\n" +
		"/def peekref = /let own=1%; /ref outer=own%; /listvar outer%; /set outer\n" +
		"/peek\n/peekref\n"
	s := newSec(t, memFS{"/home/j.tf": jail})
	s.in.SetFront("mud")
	s.user("/set outer=out5ide")
	out := s.user("/load -jail -grant define,lines /home/j.tf")
	s.lacks(out, "out5ide")
	s.has(out, "% outer not set globally")
}
