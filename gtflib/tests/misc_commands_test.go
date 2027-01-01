// The rules that neither the cases nor the other tests here reach.
package gtflibtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// TOL-01 to TOL-03: a command put into the input line to be edited.
func TestEditHelpers(t *testing.T) {
	e, k := typing(t, "tools.tf")
	k.worlds = []engine.WorldDef{{Name: "w", Type: "tiny", Host: "h", Port: "1", Character: "c", Password: `p "q"`}}
	run := func(command string) string {
		k.set("old|")
		e.Run(command, engine.Source{})
		return k.line()
	}
	e.Type("/def mm = b")
	e.Type("/set x=a  b")
	same(t, "TOL-01", []string{run("/edmac mm"), run("/reedit mm"), run("/edmac nosuch")},
		[]string{"/def mm = b|", "/def mm = b|", "|"})
	same(t, "TOL-02", []string{run("/edvar x")}, []string{"/set x=a  b|"})
	line := run("/edworld w")
	if !strings.HasPrefix(line, `/test addworld("w"`) {
		t.Fatalf("TOL-03: %q", line)
	}
	want := slices.Clone(k.worlds)
	k.worlds = nil
	e.Type(strings.TrimSuffix(line, "|"))
	same(t, "TOL-03 shown", k.shown, nil)
	if len(k.worlds) != 1 || k.worlds[0].Password != want[0].Password || k.worlds[0].Host != "h" {
		t.Errorf("TOL-03: %+v", k.worlds)
	}
}

// STA-04, STA-05.
func TestStatusTexts(t *testing.T) {
	e, h, _ := start(t)
	// This host watches no mail: asking outside a status field says so, once.
	for name, want := range map[string]string{"read": "[]", "active": "[]", "log": "[]", "mail": "[]"} {
		e.Type("/def t = /eval /echo [$$[%status_int_" + name + "]]")
		h.shown = nil
		e.Run("/t", engine.Source{})
		if name == "mail" {
			h.shown = slices.DeleteFunc(h.shown, func(l string) bool { return l == "% Mail checking is not supported on this platform." })
		}
		same(t, "STA-04 "+name, h.shown, []string{want})
	}
	e.Run("/set insert=off", engine.Source{})
	e.Type("/def t = /eval /echo [$$[%status_var_insert]]")
	h.shown = nil
	e.Run("/t", engine.Source{})
	same(t, "STA-04 insert", h.shown, []string{"[(Over)]"})
	h.shown = nil
	e.Run("/echo $[status_int_more()]", engine.Source{})
	same(t, "STA-05", h.shown, []string{"LIM    0"})
}

// WLD-14, ACT-11, TXT-12, COL-03.
func TestSmallRules(t *testing.T) {
	e, h, _ := start(t)
	ran(e, h, "/telnet muck.example")
	if len(h.worlds) != 1 || h.worlds[0].Name != "muck.example,23" || h.worlds[0].Type != "telnet" || h.worlds[0].Port != "23" {
		t.Errorf("WLD-14: %+v", h.worlds)
	}
	e.Type("/def t = /echo $(/textencode é_€) $(/textdecode $(/textencode é_€))")
	same(t, "TXT-12", ran(e, h, "/t"), []string{"_233__95__8364_ é_€"})
	for _, w := range []string{"a", "b", "rwho", "a"} {
		e.FireHook(engine.HookEvent{Name: "WORLD", World: w, Args: []string{w}})
	}
	same(t, "ACT-11", []string{strings.TrimSpace(e.Var("prev_worlds")), e.Var("fg_world")}, []string{"b a", "a"})
	e.Type("/def t = /set TERM=xterm-aixterm%; /color_on%; /test echo(start_color_white =~ strcat(char(27), '[97m'))%; /test echo(end_color =~ strcat(char(27), '[97;40;0m'))")
	same(t, "COL-03", ran(e, h, "/t"), []string{"1", "1"})
}

// TXT-30.
func TestFilterClash(t *testing.T) {
	e, h, _ := start(t, "grep.tf")
	same(t, "TXT-30", ran(e, h, "/require -q textutil.tf"),
		[]string{"% Warning: textutil.tf and grep.tf have conflicting defintions."})
}
