// Spec 21-completion, rule by rule.
package gtflibtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

type socketed struct{ pad }

func (s *socketed) Sockets() ([]engine.Socket, bool) {
	return []engine.Socket{{World: "alphaworld", Connected: true}}, true
}

// completes presses keys on a line and compares the line and the beeps.
func completes(t *testing.T, e *engine.Engine, p *pad, rule, before, want string, beeps int, keys ...string) {
	t.Helper()
	p.set(before)
	p.asked, p.shown = nil, nil
	for _, k := range keys {
		if !e.PressKey(k) {
			t.Errorf("%s: %q is not bound", rule, k)
		}
		e.RunDue()
	}
	if got := p.line(); got != want {
		t.Errorf("%s: %q: got %q, want %q (%q)", rule, before, got, want, p.shown)
	}
	if len(p.asked) != beeps {
		t.Errorf("%s: %q: beeps %q, want %d", rule, before, p.asked, beeps)
	}
}

func TestCompletionRules(t *testing.T) {
	p := &pad{}
	e := padded(t, p, "/set gtf_completions=on")
	run := func(command string) { e.Run(command, engine.Source{}) }
	// CMP-02: every key and the completer it asks for.
	bound := map[string]string{}
	for _, b := range e.KeyBindings() {
		bound[b.Key] = b.Body
	}
	for key, body := range map[string]string{"^[^I": "/key_esc_tab", "^[;": "/complete user_defined",
		"^[i": "/complete input_history", "^[/": "/complete filename", "^[@": "/complete hostname",
		"^[%": "/complete variable", "^[$": "/complete macroname", "^[^W": "/complete worldname"} {
		same(t, "CMP-02 "+key, []string{bound[key]}, []string{body})
	}
	e.Type("/def complete_x = /_complete_from_list %1 zed")
	run("/def key_f2 = /complete x")
	completes(t, e, p, "CMP-01 own kind", "say z|", "say zed |", 0, "^[[12~")
	run("/set completion_list=zebra zeta Hawkeye under_ paren) wordé")
	completes(t, e, p, "CMP-03 none", "q|", "q|", 1, "^[;")
	completes(t, e, p, "CMP-03 case", "haw|", "haw|", 1, "^[;")
	completes(t, e, p, "CMP-01 after a blank", "say |", "say |", 1, "^[;")
	completes(t, e, p, "CMP-04 several", "say z|", "say ze|", 1, "^[;")
	same(t, "CMP-04 quiet the first time", p.shown, nil)
	completes(t, e, p, "CMP-04 again", "say ze|", "say ze|", 1, "^[;")
	completes(t, e, p, "CMP-04 same set", "say ze|", "say ze|", 1, "^[;")
	same(t, "CMP-04 lists", p.shown, []string{"zebra zeta"})
	completes(t, e, p, "CMP-05 one", "zeb|", "zebra |", 0, "^[;")
	completes(t, e, p, "CMP-05 punctuation", "par|", "paren)|", 0, "^[;")
	completes(t, e, p, "CMP-05 underscore", "und|", "under_ |", 0, "^[;")
	completes(t, e, p, "CMP-05 letter", "wor|", "wordé |", 0, "^[;")
	completes(t, e, p, "CMP-05 middle of a line", "a Haw| b", "a Hawkeye | b", 0, "^[;")
	run("/set _completion_suffix=!")
	completes(t, e, p, "CMP-05 suffix", "zeb|", "zebra!|", 0, "^[;")
	same(t, "CMP-05 cleared", []string{e.Var("_completion_suffix"), e.Var("_need_unique")}, []string{"", "0"})
	e.Type("/def complete_y = /set _need_unique=1%; /_complete_from_list %1 dup dup")
	e.Type("/def key_f3 = /complete y")
	completes(t, e, p, "CMP-03 unique", "d|", "dup |", 0, "^[[13~")
	for in, want := range map[string]string{"0 abcde abcxx abq": "ab", "3 foo": "foo", "0 x y": "", "2 abz abc": "ab"} {
		p.shown = nil
		run("/echo $(/common_prefix " + in + ")")
		same(t, "CMP-06 "+in, p.shown, []string{want})
	}

	run("/recordline -i say banana")
	completes(t, e, p, "CMP-11", "ban|", "banana |", 0, "^[i")
	completes(t, e, p, "CMP-12 history", "eat ban|", "eat banana |", 0, "^[^I")
	completes(t, e, p, "CMP-12 list", "eat Haw|", "eat Hawkeye |", 0, "^[^I")

	run("/set wordvar=1")
	completes(t, e, p, "CMP-15", "say %{wordv|", "say %{wordvar}|", 0, "^[%")
	completes(t, e, p, "CMP-15 bare", "say %wordv|", "say %wordvar |", 0, "^[%")
	run("/def wordmacro = /:")
	run("/def wordmacro2 = /:")
	completes(t, e, p, "CMP-16", "/wordm|", "/wordmacro|", 1, "^[$")
	completes(t, e, p, "CMP-16 dollar", "$wordmacro2|", "$wordmacro2 |", 0, "^[$")
	completes(t, e, p, "CMP-16 braces", "${wordmacro2|", "${wordmacro2}|", 0, "^[$")

	completes(t, e, p, "CMP-20 $", "say ${wordmacro2|", "say ${wordmacro2}|", 0, "^[^I")
	completes(t, e, p, "CMP-20 %", "say %{wordv|", "say %{wordvar}|", 0, "^[^I")
	completes(t, e, p, "CMP-21", "/wordmacro2|", "/wordmacro2 |", 0, "^[^I")
	for _, verb := range []string{"set", "let", "setenv", "unset", "listvar", "edvar"} {
		completes(t, e, p, "CMP-23 "+verb, "/"+verb+" wordv|", "/"+verb+" wordvar |", 0, "^[^I")
	}
	for _, verb := range []string{"def", "edit", "edmac", "reedit", "undef", "list"} {
		completes(t, e, p, "CMP-25 "+verb, "/"+verb+" -q wordmacro2|", "/"+verb+" -q wordmacro2 |", 0, "^[^I")
	}
	completes(t, e, p, "CMP-28", "/@test wordv|", "/@test wordvar |", 0, "^[^I")
	completes(t, e, p, "CMP-28", "/expr 1 + wordv|", "/expr 1 + wordvar |", 0, "^[^I")
}

// CMP-13, CMP-14, CMP-24, CMP-26, CMP-29: files and hosts.
func TestCompletionFiles(t *testing.T) {
	p := &pad{}
	e := padded(t, p, "/set gtf_completions=on")
	run := func(command string) { e.Run(command, engine.Source{}) }
	for _, d := range []string{"abc_dir", "etc"} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"abc_file": "", "tiny.world": "", ".hidden": "",
		"etc/hosts": "# c\n10.0.0.1\tmushhost.example  mushalias # note\n"} {
		if err := writeFile(name, text); err != nil {
			t.Fatal(err)
		}
	}
	run("/setenv HOME=.")
	completes(t, e, p, "CMP-13 directory", "x ./abc_d|", "x ./abc_dir/|", 0, "^[/")
	completes(t, e, p, "CMP-13 several", "x ./ab|", "x ./abc_|", 1, "^[/")
	completes(t, e, p, "CMP-13 home", "x ~/abc_f|", "x ~/abc_file |", 0, "^[/")
	completes(t, e, p, "CMP-14", "x mushh|", "x mushhost.example |", 0, "^[@")
	completes(t, e, p, "CMP-14 at", "x bob@musha|", "x bob@mushalias |", 0, "^[@")
	completes(t, e, p, "CMP-20 @", "x bob@musha|", "x bob@mushalias |", 0, "^[^I")
	for _, verb := range []string{"load", "loaddef", "save", "savedef", "lcd", "cd", "log"} {
		completes(t, e, p, "CMP-24 "+verb, "/"+verb+" abc_fi|", "/"+verb+" abc_file |", 0, "^[^I")
	}
	completes(t, e, p, "CMP-26 quote", "/quote '\"abc_fi|", "/quote '\"abc_file\"|", 0, "^[^I")
	completes(t, e, p, "CMP-26 file", "/quote 'abc_fi|", "/quote 'abc_file |", 0, "^[^I")
	completes(t, e, p, "CMP-26 shell", "/quote !cat abc_fi|", "/quote !cat abc_file |", 0, "^[^I")
	completes(t, e, p, "CMP-26 macro", "/quote `complete_hostn|", "/quote `complete_hostname |", 0, "^[^I")
	completes(t, e, p, "CMP-29 slash", "./abc_d|", "./abc_dir/|", 0, "^[^I")
	completes(t, e, p, "CMP-29 tiny.", "tiny.|", "tiny.world |", 0, "^[^I")
	completes(t, e, p, "CMP-29 dot", ".hid|", ".hidden |", 0, "^[^I")
	if strings.Contains(strings.Join(p.shown, " "), "%") {
		t.Errorf("messages: %q", p.shown)
	}
}

// CMP-10, CMP-17, CMP-22, CMP-27: worlds and connections.
func TestCompletionWorlds(t *testing.T) {
	s := &socketed{}
	s.worlds = []engine.WorldDef{{Name: "alphaworld"}, {Name: "alpine"}}
	p := &s.pad
	e := paddedHost(t, s, p, "/set gtf_completions=on")
	completes(t, e, p, "CMP-17 world", "x alphaw|", "x alphaworld |", 0, "^[^W")
	for _, verb := range []string{"world", "connect", "edworld"} {
		completes(t, e, p, "CMP-27 "+verb, "/"+verb+" alpi|", "/"+verb+" alpine |", 0, "^[^I")
	}
	completes(t, e, p, "CMP-27 fg", "/fg alp|", "/fg alphaworld |", 0, "^[^I")
	completes(t, e, p, "CMP-22", "/foo -walphaw|", "/foo -walphaworld |", 0, "^[^I")
	e.Run("/set completion_list=Hawkeye", engine.Source{})
	completes(t, e, p, "CMP-10", "Haw|", "Hawkeye |", 0, "^[;")
}

// Completion is off until /completions on, and nothing of it is loaded before
// it is used. Tab pages at "More", and completes otherwise where it is on.
func TestCompletionSwitch(t *testing.T) {
	const off = "% Completion is off; /completions on to enable."
	p := &pad{}
	e := padded(t, p)
	p.set("/completi|")
	for keys, want := range map[string]string{"^I": "scroll 20", "^[^I": off, "^[;": off} {
		same(t, "off "+keys, []string{p.did(t, e, keys)}, []string{want})
	}
	same(t, "state", said(e, &p.host, "/completions", engine.Source{}), []string{"% Completion is off."})
	same(t, "/complete", said(e, &p.host, "/complete filename", engine.Source{}), []string{off})
	if loaded(e, "complete.tf") {
		t.Fatal("complete.tf was loaded while off")
	}
	e.Type("/completions on")
	same(t, "state", said(e, &p.host, "/completions", engine.Source{}), []string{"% Completion is on."})
	if loaded(e, "complete.tf") {
		t.Fatal("complete.tf was loaded before use")
	}
	p.paused = true
	same(t, "paused", []string{p.did(t, e, "^I")}, []string{"scroll 20"})
	if loaded(e, "complete.tf") {
		t.Fatal("paging loaded complete.tf")
	}
	p.paused = false
	completes(t, e, p, "Tab", "/completi|", "/completions |", 0, "^I")
	if !loaded(e, "complete.tf") {
		t.Error("complete.tf was not loaded")
	}
	completes(t, e, p, "Esc Tab", "/completi|", "/completions |", 0, "^[^I")
	e.Type("/completions off")
	p.set("x|")
	same(t, "off again", []string{p.did(t, e, "^I")}, []string{"scroll 20"})
}

// The person's file may turn it on, and what they defined before stays.
func TestCompletionOwnDefinitions(t *testing.T) {
	p := &pad{}
	e := padded(t, p, "/def complete_dynamic = /_complete_from_list %%1 zebra",
		"/def key_tab = /echo my tab", `/def -b"^Xq" = /complete`)
	if err := writeFile("rc.tf", "/completions on\n"); err != nil {
		t.Fatal(err)
	}
	e.Run("/load -q rc.tf", engine.Source{})
	completes(t, e, p, "own completer", "say z|", "say zebra |", 0, "^[^I")
	same(t, "own tab", []string{p.did(t, e, "^I")}, []string{"my tab"})
}

// Web and mobile have no completion, keyboard or not.
func TestCompletionHandheld(t *testing.T) {
	const none = "% Completion is not available on web or mobile."
	for _, kind := range []string{"web", "mobile"} {
		t.Run(kind, func(t *testing.T) {
			p := &pad{}
			lib, err := filepath.Abs("..")
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(t.TempDir())
			e := engine.New(p, engine.WithLibDirs(lib))
			e.SetPlatform(lang.Platform{Kind: kind})
			e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
			e.SetWorld("w")
			same(t, "on", said(e, &p.host, "/completions on", engine.Source{}), []string{none})
			e.Run("/set gtf_completions=on", engine.Source{})
			p.set("/completi|")
			same(t, "Tab", []string{p.did(t, e, "^I")}, []string{"scroll 20"})
			same(t, "Esc Tab", []string{p.did(t, e, "^[^I")}, []string{none})
			if table := autoloaded(e, &p.host); len(table["complete.tf"]) != 0 || loaded(e, "complete.tf") {
				t.Error("complete.tf:", table["complete.tf"])
			}
		})
	}
}
