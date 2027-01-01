package lang

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// twoHost has two worlds connected, one of them in front, and says which world
// each line went to.
type twoHost struct{ *fullHost }

func (h twoHost) Send(world, line string) bool {
	if world == "" {
		world = h.current
	}
	if !slices.Contains(h.open, world) {
		return false
	}
	h.out = append(h.out, world+"> "+line)
	return true
}

func twoWorlds(t *testing.T) (*Interp, twoHost) {
	t.Helper()
	h := twoHost{&fullHost{worlds: []WorldDef{{Name: "A"}, {Name: "B"}}, open: []string{"A", "B"}, current: "A"}}
	return New(h), h
}

// front is the person moving to another world.
func (h twoHost) front(in *Interp, world string) {
	h.current = world
	in.SetFront(world)
}

func got(h twoHost, fn func()) string {
	h.out = nil
	fn()
	return strings.Join(h.out, "|")
}

func ctxWant(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestWorkspaceVariables(t *testing.T) { // CTX-30
	in, h := twoWorlds(t)
	for _, l := range []string{
		"/set hp=0",
		"/set -wB hp=7",
		`/def -t"show" = /echo ${world_name} %{hp} $[hp + 1]`,
		`/def -t"bump" = /test ++hp`,
		`/def -t"plain" = /set hp=100`,
	} {
		in.Type(l)
	}
	h.front(in, "B")
	in.Type("/def seen = /echo %{hp}")
	line := func(w, s string) string { return got(h, func() { in.ProcessLine(Line{World: w, Text: s}) }) }
	h.front(in, "A")
	line("B", "bump")
	ctxWant(t, "typed in A", got(h, func() { in.Type("/seen") }), "0")
	h.front(in, "B")
	ctxWant(t, "typed in B", got(h, func() { in.Type("/seen") }), "8")
	ctxWant(t, "handler of B", line("B", "show"), "B 8 9")
	// A plain /set writes the global, and says once that B does not see it.
	out := line("B", "plain")
	if !strings.Contains(out, `"hp" has a value for this world`) {
		t.Errorf("no warning: %q", out)
	}
	ctxWant(t, "warned once", line("B", "plain"), "")
	ctxWant(t, "still its own", got(h, func() { in.Type("/seen") }), "8")
	h.front(in, "A")
	ctxWant(t, "global", got(h, func() { in.Type("/seen") }), "100")

	ctxWant(t, "show one", got(h, func() { in.Type("/set -wB hp") }), "% hp=8")
	ctxWant(t, "list", got(h, func() { in.Type("/set -wB") }), "/set -wB hp=8")
	in.Type("/set -wB only=b")
	ctxWant(t, "unset elsewhere", got(h, func() { in.Type("/test echo(only)") }), "")

	// The session ends: the values go, and are not restored.
	in.FireHook(HookEvent{Name: "DISCONNECT", Args: []string{"B"}, World: "B"})
	h.front(in, "B")
	ctxWant(t, "after disconnect", got(h, func() { in.Type("/seen") }), "100")

	in.Type("/set -wB hp=3")
	in.Type("/unset -wB hp")
	ctxWant(t, "unset", got(h, func() { in.Type("/seen") }), "100")
}

func TestWorkspaceVariablesKeepLanes(t *testing.T) {
	in, h := twoWorlds(t)
	in.Type("/set hp=1")
	peer := perm.Source{Channel: perm.Peer, Origin: "p"}
	for _, l := range []string{"/set -wA hp=9", "/test hp := 9"} {
		out := got(h, func() { in.Do(peer, func() { in.Exec(l) }) })
		in.Do(perm.Source{Channel: perm.Typed, Typed: true}, func() {})
		ctxWant(t, l+" left the value", got(h, func() { in.Type("/test echo(hp)") }), "1")
		_ = out
	}
}

func TestContextFollowsRenameAndRemoval(t *testing.T) { // CTX-05, CTX-36
	in, h := twoWorlds(t)
	in.Type("/set -wB hp=5")
	in.ProcessLine(Line{World: "B", Text: "old line"})
	in.Type(`/def -wB -t"x" = /echo x`)
	h.open = []string{"A", "C"}
	in.Type("/renameworld B C")
	h.current = "C"
	ctxWant(t, "variable", got(h, func() { in.Type("/test echo(hp)") }), "5")
	ctxWant(t, "history", got(h, func() { in.Type("/recall -q -wC /1 old*") }), "old line")

	// A world removed while its code is held: nothing is sent for it.
	in.In("C", func() {
		ran := got(h, func() {
			in.WorldRemoved("C")
			in.Exec("late")
			in.Exec("/test send('later')")
		})
		if strings.Contains(ran, "> ") {
			t.Errorf("sent from a dead context: %q", ran)
		}
	})
	if in.spaces["c"] != nil || len(in.numbered) != 0 || in.vars["hp"].scoped != nil {
		t.Error("state of a removed world is left")
	}
}

func TestContextOfHistory(t *testing.T) {
	in, h := twoWorlds(t)
	in.ProcessLine(Line{World: "B", Text: "from B"})
	in.Type(`/def -t"say" = /echo echoed %; /nosuchcommand`)
	in.ProcessLine(Line{World: "B", Text: "say"})
	h.front(in, "B")
	out := got(h, func() { in.Type("/recall -q -w 9") })
	if !strings.Contains(out, "from B") || !strings.Contains(out, "echoed") || strings.Contains(out, "nosuchcommand") {
		t.Errorf("world history: %q", out)
	}
	if out := got(h, func() { in.Type("/recall -q -e -w 9") }); !strings.Contains(out, "nosuchcommand") {
		t.Errorf("-e: %q", out)
	}
}

func TestContextSwitches(t *testing.T) { // CTX-02, CTX-04
	in, h := twoWorlds(t)
	in.Type(`/def where = /echo ${world_name}`)
	in.Type(`/def -t"go" = /where %; /repeat -S -wA 1 /where %%; /echo -- - %; /where`)
	ctxWant(t, "switch and back", got(h, func() { in.ProcessLine(Line{World: "B", Text: "go"}) }), "B|A|-|B")
	// A switch left by an error or a limit is restored too.
	in.Type(`/set max_instr=50`)
	in.Type(`/def spin = /while (1) /test 1%; /done`)
	in.Type(`/def -t"loop" = /repeat -S -wA 1 /spin`)
	in.ProcessLine(Line{World: "B", Text: "loop"})
	ctxWant(t, "after a limit", got(h, func() { in.Type("/where") }), "A")
	ctxWant(t, "typed after", got(h, func() { in.Type("plain") }), "A> plain")
	// The front moving does not move a run.
	in.In("B", func() {
		h.front(in, "A")
		ctxWant(t, "pinned", in.Here(), "B")
	})
}

func TestProtectionCache(t *testing.T) {
	in, h := newTest(memFS{"l.tf": "/test echo(current_lib())\n/def who = /test echo(current_lib())\n"})
	in.Type("/set x=1")
	in.Type("/def seen = /echo here")
	peer := perm.Source{Channel: perm.Peer, Origin: "p"}
	run := func(l string) string {
		h.out = nil
		in.Do(peer, func() { in.Exec(l) })
		return strings.Join(h.out, "|")
	}
	ctxWant(t, "before", run("/seen"), "here")
	in.Do(perm.Source{Channel: perm.Typed, Typed: true}, func() { in.Exec("/protect -l private seen x") })
	if out := run("/seen"); strings.Contains(out, "here") {
		t.Errorf("a new rule was not seen: %q", out)
	}
	h.out = nil
	in.Type("/load -q -lib mine l.tf")
	in.Type("/who")
	in.Type("/test echo(current_lib())")
	ctxWant(t, "current_lib", strings.Join(h.out, "|"), "mine|mine|")
}

// -lib covers the files a library loads (LANE-65).
func TestNestedLoadKeepsLibrary(t *testing.T) {
	in, h := newTest(memFS{"l.tf": "/load -q inner.tf\n", "inner.tf": "/def who = /test echo(current_lib())\n"})
	in.Type("/load -q -lib mine l.tf")
	h.out = nil
	in.Type("/who")
	ctxWant(t, "nested", strings.Join(h.out, "|"), "mine")
}

// A host call that names no source is user until system or admin code protects
// something, and untrusted after (LANE-03).
func TestAdminProtectionRanksUnknownCalls(t *testing.T) {
	in, h := newTest(nil)
	in.Type("/def helper = /echo ran")
	// Code below user cannot undefine what user owns (LANE-50a), which shows
	// the rank of the call.
	run := func() string {
		in.Exec("/undef helper")
		h.out = nil
		in.Type("/helper")
		kept := strings.Join(h.out, "|")
		in.Type("/def helper = /echo ran")
		return kept
	}
	if out := run(); out == "ran" {
		t.Errorf("no rules: a sourceless call should act as user: %q", out)
	}
	in.Do(perm.Source{Channel: perm.AdminFile}, func() { in.Exec("/def adm = /echo a"); in.Exec("/protect -l private adm") })
	ctxWant(t, "after an admin rule", run(), "ran")
}
