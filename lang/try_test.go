package lang

import (
	"strings"
	"testing"
)

func lines(t *testing.T, script, want string) {
	t.Helper()
	if got := runFile(t, script, true); got != want {
		t.Errorf("script:\n%s\ngot  %q\nwant %q", script, got, want)
	}
}

// PROP-20: a block only with a matching /endtry; a user's macro wins.
func TestPROP20(t *testing.T) {
	lines(t, `/def m = /try %; /echo a %; /catch e %; /echo no %; /endtry %; /echo b
/m`, "a\nb")
	// No /endtry: ordinary commands, as before.
	lines(t, `/def m = /try %; /echo a
/m`, "! m: try: no such command or macro\na")
	lines(t, `/def try = /echo my try [%*]
/def catch = /echo my catch [%*]
/def endtry = /echo my endtry
/def m = /try %; /echo x %; /catch e %; /echo y %; /endtry
/m`, "my try []\nx\nmy catch [e]\ny\nmy endtry")
	// Defined after the body was compiled.
	lines(t, `/def m = /try %; /echo x %; /endtry
/def try = /echo mine
/m`, "mine\nx\n! m: endtry: no such command or macro")
	lines(t, `/def try = /echo mine
/def m = /@try %; /throw z %; /catch e %; /echo caught %; /@endtry
/m`, "caught")
}

// PROP-21
func TestPROP21(t *testing.T) {
	lines(t, `/def m = /try %; /throw boom %; /echo no %; /catch e %; /echo %{e} %; /endtry %; /echo after
/m`, `{"message":"boom","kind":"throw","file":"t.tf","line":1}
after`)
	for _, c := range [][2]string{
		{"/test nosuchfn(1)", "unknown"},
		{"/nosuchcommand", "unknown"},
		{"/test 1 +", "expression"},
		{"/test 1 / 0", "expression"},
	} {
		out := runFile(t, "/def m = /try %; "+c[0]+" %; /echo no %; /catch e %; /echo $[map_get(e, 'kind')] %; /endtry\n/m", true)
		if out != c[1] {
			t.Errorf("%s: got %q, want %q", c[0], out, c[1])
		}
	}
	// Through calls, loops, functions and $(); locals and capture are put back.
	lines(t, `/def deep = /let v=inner%; /while (1) /throw at-%v%; /done
/def m = /let v=outer%; /try %; /if (1) /echo $(/deep)%; /endif %; /catch e %; /echo $[map_get(e,'message')] %v %; /endtry
/m`, "at-inner outer")
	lines(t, `/def f = /throw in-function %; /result 1
/def m = /try %; /test f() %; /echo no %; /catch e %; /echo got %; /endtry
/m`, "got")
	// A failing status is not an error.
	lines(t, `/def m = /try %; /test 0 %; /echo on %; /catch e %; /echo no %; /endtry
/m`, "on")
	// Nested, and thrown from a catch.
	lines(t, `/def m = /try %; /try %; /throw a %; /catch e %; /throw b %; /endtry %; /catch f %; /echo $[map_get(f,'message')] %; /endtry
/m`, "b")
	// A literal file line.
	lines(t, `/try %; /throw boom %; /catch e %; /test echo(map_get(e,'message')) %; /endtry`, "boom")
	// Without a block /throw is reported.
	if out := runFile(t, "/def m = /throw oh%; /echo no\n/m", true); !strings.HasSuffix(out, "oh") || strings.Contains(out, "no") {
		t.Errorf("got %q", out)
	}
}

// PROP-22: budget aborts are not caught.
func TestPROP22(t *testing.T) {
	in, h := newTest(nil)
	in.Define("m", "/try %; /while (1) /test 1%; /done %; /catch e %; /echo caught %; /endtry")
	in.Exec("/set max_instr=50")
	in.Exec("/m")
	if out := strings.Join(h.out, "\n"); strings.Contains(out, "caught") {
		t.Errorf("caught a budget abort: %q", out)
	}
}

// PROP-23: without /catch the error is not shown.
func TestPROP23(t *testing.T) {
	lines(t, `/def m = /try %; /throw quiet %; /echo no %; /endtry %; /echo after
/m`, "after")
}

// DATA-55
func TestDATA55(t *testing.T) {
	lines(t, `/def m = /test l := list_new(1,2,3)%; /foreach x in l %; /echo %x%; /test list_push(l, 9)%; /done%; /echo $[list_len(l)]
/m`, "1\n2\n3\n6")
	lines(t, `/def m = /foreach k,v in map_new('a',1,'b',2) %; /echo %k=%v%; /done
/m`, "a=1\nb=2")
	lines(t, `/def m = /foreach x in list_new(1,2) %; /foreach y in list_new('a','b') %; /if (y =~ 'b') /break%; /endif%; /echo %x%y%; /done%; /done%; /echo end
/m`, "1a\n2a\nend")
	lines(t, `/foreach x in list_new(1,2) %; /test echo(strcat('file ', x)) %; /done`, "file 1\nfile 2")
	// A user's foreach keeps its meaning, also defined after the body.
	lines(t, `/def foreach = /echo mine %*
/def m = /foreach x in y%; /echo next
/m`, "mine x in y\nnext")
	lines(t, `/def m = /foreach x in list_new(1) %; /echo body %; /done
/def foreach = /echo mine %1
/m`, "mine x\nbody")
	// Its /done is not taken from a /while.
	lines(t, `/def foreach = /echo mine
/def m = /while (i < 1) /foreach x in y%; /test ++i%; /done
/m`, "mine")
	// No /done: an ordinary command.
	lines(t, `/def m = /foreach x in y
/m`, "! m: foreach: no such command or macro")
}

// An error in the last statement before /catch is caught too.
func TestPROP21Last(t *testing.T) {
	lines(t, `/def m = /try %; /nosuch %; /catch e %; /echo c %; /endtry %; /try %; /nosuch %; /endtry %; /echo end
/m`, "c\nend")
}
