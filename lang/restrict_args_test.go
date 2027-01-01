package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// RES-03: /restrict from code of a named origin raises only that origin's
// level, and what that code creates keeps it.
func TestRestrictPerOrigin(t *testing.T) {
	in, h := newTest(memFS{"x.tf": ""})
	run := func(origin, script string) string {
		h.out = nil
		src := perm.Source{Channel: perm.Paste, Origin: origin}
		if origin == "" {
			src = perm.Source{Channel: perm.Typed, Typed: true}
		}
		in.Do(src, func() { in.Run(script) })
		return strings.Join(h.out, "\n")
	}
	check := func(origin, script, want string) {
		t.Helper()
		if got := run(origin, script); got != want {
			t.Errorf("%s %q: got %q, want %q", origin, script, got, want)
		}
	}
	check("", "/def lockdown = /restrict 3", "")
	check("", "/def level = /restrict", "")
	check("alice", "/def alicelevel = /restrict", "")
	check("alice", "/restrict file", "")
	check("alice", "/restrict", "% restriction level: file")
	check("", "/restrict", "% restriction level: none")
	check("bob", "/restrict", "% restriction level: none")
	// Made by alice before or after: it stays restricted whoever runs it.
	check("", "/alicelevel", "% restriction level: file")
	// The user's own macro, run by a peer, restricts the peer only.
	check("bob", "/lockdown", "")
	check("", "/restrict", "% restriction level: none")
	check("bob", "/level", "% restriction level: world")
	check("", "/level", "% restriction level: none")
	check("bob", "/restrict none", "! Restriction level can not be lowered.")
	// The strictest of the engine's and the origin's level.
	check("", "/restrict shell", "")
	check("alice", "/restrict", "% restriction level: file")
	check("carol", "/restrict", "% restriction level: shell")
	// An untrusted peer needs no permission to restrict itself.
	h.out = nil
	in.Do(perm.Source{Channel: perm.Peer, Origin: "dave"}, func() { in.Run("/restrict shell") })
	if got := strings.Join(h.out, "\n"); got != "" {
		t.Error(got)
	}
	// The app sets a level too.
	in.Policy.RestrictOrigin("carol", 3)
	check("carol", "/restrict", "% restriction level: world")
	check("", "/restrict", "% restriction level: shell")
}

// A container given to a macro as a function call stays that container.
func TestContainerArguments(t *testing.T) {
	runCases(t, []ruleCase{
		{"one", "/def f = /test echo(strcat(whatis({1}), list_len({1}), {#}))\n/test f(list_new(\"a b\",\"c\"))", "list21"},
		{"two", "/def f = /test echo(strcat(whatis({1}), whatis({2}), whatis({3}), {3}))\n/test f(map_new(\"k\",1), set_new(1), \"s t\")", "mapsetstrings t"},
		{"from a variable", "/def f = /let x=0%; /test x:={1}, echo(whatis(x))\n/test l:=list_new(1)\n/test f(l)", "id:list"},
		{"forwarded", "/def g = /test echo(whatis({1}))\n/def f = /test g({1})\n/test f(list_new(1))", "list"},
		{"a copy", "/def f = /test a:={1}, list_push(a,2), echo(strcat(a, {1}))\n/test l:=list_new(1)\n/test f(l)\n/test echo(l)", "[1,2][1]\n[1]"},
		{"substituted as text", "/def f = /echo %1 / %{#}\n/test f(list_new(1,2))", "[1,2] / 1"},
		{"shifted", "/def f = /shift%; /test echo(whatis({1}))\n/test f(1, list_new(1))", "list"},
	})
}
