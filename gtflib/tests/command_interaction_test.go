// Faults found by using the library's commands together.
package gtflibtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// ran types each line and returns what the last one showed.
func ran(e *engine.Engine, h *host, lines ...string) []string {
	for _, l := range lines {
		h.shown, h.sent = nil, nil
		e.Type(l)
		e.RunDue()
	}
	return h.shown
}

// LIB-07: a count typed before one key does not make later editing warn.
func TestEditingAfterACount(t *testing.T) {
	e, k := typing(t, "kb-tf.tf")
	press(t, e, k, "SKY-30", "abc|", "a|bc", "^[2", "^B")
	press(t, e, k, "SKY-53 after a count", "|one two", "One| two", "^[c")
	press(t, e, k, "SKY-59 after a count", "a|   b", "a| b", "^[ ")
	same(t, "shown", k.shown, nil)
}

// SKY-56: with a count, the n-th previous line.
func TestLastArgumentCounted(t *testing.T) {
	e, k := typing(t, "kb-tf.tf")
	e.Run("/recordline -i say a b%; /recordline -i pose g d", engine.Source{})
	press(t, e, k, "SKY-56", "x |", "x d|", "^[.")
	press(t, e, k, "SKY-56 count 2", "x |", "x b|", "^[2", "^[.")
	same(t, "shown", k.shown, nil)
}

// CMP-23 and CMP-28: a variable's name is completed without a "%".
func TestCompleteBareVariable(t *testing.T) {
	e, k := typing(t)
	e.Run("/set zzvariable=1", engine.Source{})
	press(t, e, k, "CMP-23", "/set zzva|", "/set zzvariable |", "^[^I")
	press(t, e, k, "CMP-28", "/expr 1+ zzva|", "/expr 1+ zzvariable |", "^[^I")
}

// CMP-14, CMP-13: a file or directory that is not there is not reported.
func TestCompletionOfMissingFiles(t *testing.T) {
	e, k := typing(t)
	t.Setenv("HOME", t.TempDir())
	k.set("x@zzzz|")
	e.PressKey("^[@")
	k.set("/load nowhere/x|")
	e.PressKey("^[^I")
	for _, l := range k.shown {
		if strings.Contains(l, "nowhere") || strings.Contains(l, "hosts") || strings.Contains(l, "FOREACH") {
			t.Errorf("shown: %s", l)
		}
	}
}

// WLD-32: with no world named and none being retried, nothing is said.
func TestRetryOffAll(t *testing.T) {
	e, h, _ := start(t)
	same(t, "none", ran(e, h, "/retry_off"), nil)
	h.worlds = []engine.WorldDef{{Name: "a"}, {Name: "b"}}
	same(t, "two", ran(e, h, "/retry a 1", "/retry b 1", "/retry_off"), nil)
	for _, name := range []string{"~retry_fail_a", "~retry_succ_b"} {
		if _, ok := e.Definition(name); ok {
			t.Errorf("%s is left", name)
		}
	}
}

// TOL-41: the alias name is matched as written, not as a pattern.
func TestAliasOddNames(t *testing.T) {
	for _, name := range []string{"$x", "[q]", "a'b", "{q", "a,b", "s*r", "a?"} {
		t.Run(name, func(t *testing.T) {
			e, h, _ := start(t, "alias.tf")
			same(t, "defined", ran(e, h, "/alias "+name+" /echo ran"), nil)
			same(t, "run", ran(e, h, name+" 1"), []string{"ran"})
			ran(e, h, "/unalias "+name, name+" 1")
			same(t, "removed", h.sent, []string{name + " 1"})
		})
	}
}

// A saved path walks what was recorded, whatever characters it holds.
func TestSavedPathIsExact(t *testing.T) {
	e, h, _ := start(t, "map.tf")
	ran(e, h, `/def t = /set path=a\\b c\\\\d %%x $${y} $$(i) %%%%%%j $$$$$$k%; /dopath %{path}`, "/t")
	walked := slices.Clone(h.sent)
	ran(e, h, "/savepath go", "/go")
	same(t, "walked again", h.sent, walked)
}

// An old startup file that loads savehist.tf is told so and goes on loading.
func TestSavehistRemoved(t *testing.T) {
	e, h, _ := start(t)
	same(t, "load", ran(e, h, "/require -q savehist.tf"),
		[]string{"% savehist.tf was removed: history is no longer saved by a script."})
}
