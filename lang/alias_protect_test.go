package lang

import (
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// var_alias gives no way past /protect or /lockset (LANE-52, 53, 55, 57).
func TestAliasKeepsProtection(t *testing.T) {
	in, h := newTest(nil)
	admin := func(line string) {
		in.Do(perm.Source{Channel: perm.AdminFile}, func() { in.Exec(line) })
	}
	admin("/set key=s3cret")
	admin("/set kept=v")
	admin("/protect -l private key later")
	admin("/protect -l lock kept")
	admin("/lockset pin=v")
	for _, n := range []string{"key", "later", "kept", "pin"} {
		in.Type("/test var_alias('" + n + "', 'x_" + n + "')")
		in.Type("/test var_alias('y_" + n + "', '" + n + "')")
	}
	h.take()
	admin("/set later=s3cret")
	for _, n := range []string{"x_key", "y_key", "x_later", "y_later"} {
		in.Run("/echo [%" + n + "]")
		wantOut(t, h, "[]")
	}
	in.Type("/set x_kept=mine")
	in.Type("/set x_pin=mine")
	in.Run("/echo %kept %pin")
	wantOut(t, h, "v v")

	// A rule made after the alias holds for both names.
	in.Type("/test var_alias('token', 'mine'), var_alias('fixed', 'mine2')")
	admin("/protect -l private token")
	admin("/set token=s3cret")
	admin("/lockset fixed=v")
	h.take()
	in.Run("/echo [%mine][%token]")
	wantOut(t, h, "[][]")
	in.Type("/set mine2=other")
	h.take()
	in.Run("/echo %fixed %mine2")
	wantOut(t, h, "v v")
}
