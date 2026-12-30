package lang

import (
	"strings"
	"testing"
)

// Stand-ins: /@loadcall.
func TestLoadCall(t *testing.T) {
	in, h := newTest(memFS{
		"/lib/od.tf": "/def -i od_say = /echo say <%1> <%2> %#\n" +
			"/def -i od_val = /result strcat({1}, \"+\", {2})\n" +
			"/def -i od_st = /return 7\n" +
			"/def -i od_mine = /echo theirs\n" +
			"/def -i od_dyn = /echo dyn %x\n" +
			"/test ++od_loads\n",
	})
	shown := func(src string) string {
		h.out = nil
		in.Exec(src)
		return strings.Join(h.out, "|")
	}
	declare := func(names ...string) {
		for _, n := range names {
			in.Exec("/def -i " + n + " = /@loadcall /lib/od.tf")
		}
	}
	check := func(src, want string) {
		t.Helper()
		if got := shown(src); got != want {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
	declare("od_say", "od_val", "od_st", "od_mine", "od_dyn", "od_none")
	check("/def od_mine = /echo mine", "! DEF: Redefined macro od_mine")
	check("/eval /echo $[od_val('a b', 'c')]", "a b+c")
	check("/eval /echo %od_loads", "1")
	check("/od_say a b", "say <a> <b> 2")
	check("/od_mine", "mine")
	check("/od_val x y", "x+y")
	in.Exec("/od_st")
	check("/eval /echo %?", "7")
	in.Exec("/def t = /let x=local%; /od_dyn")
	check("/t", "dyn local")
	if got := shown("/od_none"); !strings.Contains(got, "did not define od_none") {
		t.Errorf("a name the file lacks: %q", got)
	}

	// The first use may itself be the call that loads, in each form.
	for _, c := range []struct{ name, src, want string }{
		{"od_say", "/od_say a b", "say <a> <b> 2"},
		{"od_val", "/eval /echo $[od_val('a b', 'c')]", "a b+c"},
		{"od_val", "/od_val x y", "x+y"},
		{"od_st", "/eval /echo $[od_st()]", "7"},
		{"od_dyn", "/t", "dyn local"},
	} {
		in.Exec("/purge -i od_*")
		declare(c.name)
		check(c.src, c.want)
	}

	// A failed load is said once.
	in.Exec("/def -i od_gone = /@loadcall /lib/no.tf")
	if got := shown("/od_gone"); !strings.Contains(got, "no.tf") {
		t.Errorf("failed load: %q", got)
	}
	if got := shown("/od_gone"); !strings.Contains(got, "no such command") {
		t.Errorf("second use: %q", got)
	}
}
