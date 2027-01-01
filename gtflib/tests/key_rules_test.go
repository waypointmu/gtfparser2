// Spec 20-keys, rule by rule, on a host that records what it is asked to do.
package gtflibtest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type pad struct {
	keyboard
	asked    []string // /dokey functions and scrolls, in order
	keycodes map[string]string
	paused   bool // output is waiting at "More"
}

func (p *pad) Dokey(name string, n int) (int, bool) {
	p.asked = append(p.asked, name)
	return 1, true
}
func (p *pad) MoreScroll(n int) int {
	p.asked = append(p.asked, fmt.Sprint("scroll ", n))
	return n
}
func (p *pad) MorePaused(string) bool      { return p.paused }
func (p *pad) ScreenSize() (int, int, int) { return 80, 25, 20 }
func (p *pad) IsTerminal() bool            { return true }
func (p *pad) Bell() bool                  { p.asked = append(p.asked, "bell"); return true }
func (p *pad) Keycode(name string) string  { return p.keycodes[name] }

func padded(t *testing.T, p *pad, before ...string) *engine.Engine {
	t.Helper()
	return paddedHost(t, p, p, before...)
}

// paddedHost is padded for a host built around a pad.
func paddedHost(t *testing.T, h engine.Host, p *pad, before ...string) *engine.Engine {
	t.Helper()
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	e := engine.New(h, engine.WithLibDirs(lib), engine.WithClock(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) }))
	for _, c := range append(before, "/load -q "+filepath.Join(lib, "stdlib.tf")) {
		e.Run(c, engine.Source{})
	}
	e.Run("/require -q kb-tf.tf", engine.Source{})
	e.SetWorld("w")
	same(t, "loading", p.shown, nil)
	return e
}

// plain is padded with the default keys only.
func plain(t *testing.T, p *pad) *engine.Engine {
	t.Helper()
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	e := engine.New(p, engine.WithLibDirs(lib))
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	e.SetWorld("w")
	same(t, "loading", p.shown, nil)
	return e
}

// did presses keys and gives what the host was asked and shown.
func (p *pad) did(t *testing.T, e *engine.Engine, keys ...string) string {
	t.Helper()
	p.asked, p.shown = nil, nil
	for _, k := range keys {
		if !e.PressKey(k) {
			t.Errorf("%q is not bound", k)
		}
		e.RunDue()
	}
	return strings.Join(slices.Concat(p.asked, p.shown), "|")
}

// SKY-02: every sequence of the table, and ESC before it.
func TestKeyNames(t *testing.T) {
	p := &pad{}
	e := padded(t, p)
	bound := map[string]string{}
	for _, b := range e.KeyBindings() {
		bound[b.Key] = b.Body
	}
	table := map[string]string{
		"up": "^[[A ^[OA", "down": "^[[B ^[OB", "right": "^[[C ^[OC", "left": "^[[D ^[OD", "center": "^[[E ^[OE",
		"insert": "^[[2~ ^[[L", "delete": "^[[3~", "home": "^[[1~ ^[OH ^[[H", "end": "^[[4~ ^[OF ^[[F",
		"pgup": "^[[5~", "pgdn": "^[[6~", "ctrl_insert": "^[[2;5~", "ctrl_delete": "^[[3;5~",
		"ctrl_home": "^[[1;5~ ^[[1;5H", "ctrl_end": "^[[4;5~ ^[[1;5F", "ctrl_pgup": "^[[5;5~", "ctrl_pgdn": "^[[6;5~",
		"shift_home": "^[[1;2~ ^[[1;2H", "meta_pgdn": "^[[6;3~",
		"nkpTab": "^[OI", "nkpEnt": "^[OM", "nkp*": "^[Oj", "nkp/": "^[Oo", "nkp0": "^[Op", "nkp9": "^[Oy", "nkp=": "^[OX",
		"tab": "^I", "shift_tab": "^[[Z",
	}
	for i, c := range strings.Fields("A B C D") {
		dir := []string{"up", "down", "right", "left"}[i]
		table["ctrl_"+dir], table["meta_"+dir], table["shift_"+dir] = "^[[1;5"+c, "^[[1;3"+c, "^[[1;2"+c
	}
	old := []string{"^[[224z", "^[[225z", "^[[226z", "^[[227z"}
	for i, code := range strings.Fields("11 12 13 14 15 17 18 19 20 21 23 24 25 26 28 29 31 32 33 34") {
		f := fmt.Sprint("f", i+1)
		table[f] = "^[[" + code + "~"
		table["ctrl_"+f], table["meta_"+f], table["shift_"+f] = "^[["+code+";5~", "^[["+code+";3~", "^[["+code+";2~"
		if i < 4 {
			table[f] += " ^[O" + "PQRS"[i:i+1] + " " + old[i]
			for mod, n := range map[string]string{"ctrl_": "5", "meta_": "3", "shift_": "2"} {
				table[mod+f] += " ^[O" + n + "PQRS"[i:i+1]
			}
		} else if i < 10 {
			table[f] += fmt.Sprintf(" ^[[%dz", 224+i)
		} else if i < 12 {
			table[f] += fmt.Sprintf(" ^[[%dz", 182+i)
		}
	}
	for name, seqs := range table {
		for _, seq := range strings.Fields(seqs) {
			if bound[seq] != "/key_"+name {
				t.Errorf("SKY-02 %s %s: %q", name, seq, bound[seq])
			}
			if bound["^["+seq] != "/key_esc_"+name {
				t.Errorf("SKY-02 esc %s %s: %q", name, seq, bound["^["+seq])
			}
		}
	}
}

// SKY-01, SKY-03, SKY-04, SKY-17 to SKY-19.
func TestKeyLayer(t *testing.T) {
	p := &pad{keycodes: map[string]string{"F5": "^[[99~", "Home": "^[[H"}}
	e := padded(t, p)
	same(t, "SKY-03 the terminal's sequence", []string{p.did(t, e, "^[[99~")}, []string{p.did(t, e, "^[[15~")})
	e.Run("/def key_up = /echo U", engine.Source{})
	e.Run("/def key_esc_up = /echo EU", engine.Source{})
	e.Run("/def key_esc_f1 = /echo m", engine.Source{})
	same(t, "SKY-01", []string{p.did(t, e, "^[[A", "^[^[[A")}, []string{"U|EU"})
	same(t, "SKY-17", []string{p.did(t, e, "^[[11;3~")}, []string{"m"})
	for name, seq := range map[string]string{"center": "^[[E", "ctrl_pgup": "^[[5;5~", "shift_up": "^[[1;2A",
		"nkp5": "^[Ou", "f2": "^[[12~", "esc_home": "^[^[[H"} {
		got := p.did(t, e, seq)
		want := `The key "` + name + `" is undefined; you may use "/def key_` + name + ` = <commands>" to define it.  See "/help keys".`
		if !strings.Contains(got, want) || !strings.Contains(got, "no such") && !strings.Contains(got, "Unknown") {
			t.Errorf("SKY-04 %s: %q", name, got)
		}
	}
}

// SKY-10 to SKY-16.
func TestDefaultKeys(t *testing.T) {
	p := &pad{}
	e := padded(t, p)
	for _, c := range []struct{ rule, key, want string }{
		{"SKY-10 up", "^[[A", "RECALLB"}, {"SKY-10 down", "^[[B", "RECALLF"},
		{"SKY-12", "^[[1;5A", "RECALLB"}, {"SKY-12", "^[[1;5B", "RECALLF"},
		{"SKY-12", "^[[1;5~", "RECALLBEG"}, {"SKY-12", "^[[4;5~", "RECALLEND"},
		{"SKY-14 pgup", "^[[5~", "scroll -20"}, {"SKY-14 pgdn", "^[[6~", "scroll 20"},
		{"SKY-15", "^[[6;5~", "FLUSH"}, {"SKY-15 tab", "^I", "scroll 20"},
	} {
		same(t, c.rule+" "+c.key, []string{p.did(t, e, c.key)}, []string{c.want})
	}
	press(t, e, &p.keyboard, "SKY-11 left", "ab|c", "a|bc", "^[[D")
	press(t, e, &p.keyboard, "SKY-11 right", "a|bc", "ab|c", "^[[C")
	press(t, e, &p.keyboard, "SKY-11 word left", "one twö|", "one |twö", "^[[1;5D")
	press(t, e, &p.keyboard, "SKY-11 word right", "|one two", "one| two", "^[[1;5C")
	press(t, e, &p.keyboard, "SKY-13 delete", "a|éc", "a|c", "^[[3~")
	press(t, e, &p.keyboard, "SKY-14 home", "abc|", "|abc", "^[[H")
	press(t, e, &p.keyboard, "SKY-14 end", "|abc", "abc|", "^[[F")
	press(t, e, &p.keyboard, "SKY-16 delete word", "one two|", "one |", "^[^[[3~")
	for _, want := range []string{"off", "on"} {
		p.did(t, e, "^[[2~")
		same(t, "SKY-13 insert", []string{e.Var("insert")}, []string{want})
	}
}

// SKY-30 to SKY-37.
func TestOtherKeys(t *testing.T) {
	p := &pad{}
	e := padded(t, p)
	k := &p.keyboard
	press(t, e, k, "SKY-30 count", "|abcdef", "ab|cdef", "^[2", "^F")
	// A plain digit after these is the host's to add to %kbnum.
	for key, want := range map[string]string{"^[-": "-", "^[0": "+", "^[1": "+1", "^[9": "+9"} {
		p.did(t, e, key)
		same(t, "SKY-30 "+key, []string{e.Var("kbnum")}, []string{want})
		e.Run("/set kbnum=", engine.Source{})
	}
	press(t, e, k, "SKY-31 ^U", "hello |world", "|world", "^U")
	press(t, e, k, "SKY-32 ^G cancels", "|abcdef", "a|bcdef", "^[3", "^G", "^F")
	press(t, e, k, "SKY-35 delete word", "one two|", "one |", "^[^H")
	press(t, e, k, "SKY-36 delete word", "|one two", "| two", "^[d")
	e.Run("/recordline -i say a b", engine.Source{})
	e.Run("/recordline -i pose g d", engine.Source{})
	press(t, e, k, "SKY-35 last argument", "x |", "x d|", "^[.")
	press(t, e, k, "SKY-35 second last", "x |", "x b|", "^[2", "^[_")
	e.Run("/set zz=42", engine.Source{})
	press(t, e, k, "SKY-57 expand", "echo %{zz} $[1+2]|", "echo 42 3|", "^[^E")
	for _, c := range []struct{ rule, key, want string }{
		{"SKY-32", "^L", "REDRAW"}, {"SKY-32", "^N", "RECALLF"}, {"SKY-32", "^P", "RECALLB"},
		{"SKY-32", "^Q", "LNEXT"}, {"SKY-32", "^S", "PAUSE"}, {"SKY-32", "^G", "bell"},
		{"SKY-33", "^R", "REFRESH"}, {"SKY-33", "^V", "LNEXT"},
		{"SKY-34", "^X[", "scroll -10"}, {"SKY-34", "^X]", "scroll 10"},
		{"SKY-34", "^X{", "scroll -20"}, {"SKY-34", "^X}", "scroll 20"},
		{"SKY-35", "^[^L", "CLEAR"}, {"SKY-35", "^[^N", "scroll 1"}, {"SKY-35", "^[^P", "scroll -1"},
		{"SKY-35", "^[<", "RECALLBEG"}, {"SKY-35", "^[>", "RECALLEND"},
		{"SKY-36", "^[J", "SELFLUSH"}, {"SKY-36", "^[h", "scroll 10"}, {"SKY-36", "^[j", "FLUSH"},
		{"SKY-36", "^[n", "SEARCHF"}, {"SKY-36", "^[p", "SEARCHB"},
	} {
		same(t, c.rule+" "+c.key, []string{p.did(t, e, c.key)}, []string{c.want})
	}
	press(t, e, k, "SKY-34 ^X^?", "ab cd| ef", "| ef", "^X^?")
	press(t, e, k, "SKY-33 ^W", "one two.x|", "one |", "^W")
	if got := p.did(t, e, "^X^V"); got == "" {
		t.Error("SKY-34 ^X^V: nothing")
	}
	if err := writeFile(".tfrc", "/echo from tfrc\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", ".")
	e.Run("/setenv HOME=.", engine.Source{})
	if got := p.did(t, e, "^X^R"); !strings.Contains(got, "from tfrc") {
		t.Errorf("SKY-34 ^X^R: %q", got)
	}
	k.set("ab|")
	same(t, "SKY-37", []string{p.did(t, e, "^B")}, []string{""})
}

// SKY-40 to SKY-47.
func TestDokeyCommands(t *testing.T) {
	p := &pad{}
	e := padded(t, p)
	k := &p.keyboard
	for _, c := range []struct{ rule, name, before, want string }{
		{"SKY-40", "bspc", "ab|c", "a|c"}, {"SKY-40", "dch", "a|bc", "a|c"},
		{"SKY-41", "bword", "foo bar.baz  |", "foo |"},
		{"SKY-42", "dword", "|one two", "| two"}, {"SKY-42", "deol", "ab|cd", "ab|"}, {"SKY-42", "dline", "ab|cd", "|"},
		{"SKY-43", "home", "ab|cd", "|abcd"}, {"SKY-43", "end", "ab|cd", "abcd|"},
		{"SKY-43", "left", "ab|cd", "a|bcd"}, {"SKY-43", "right", "ab|cd", "abc|d"},
		{"SKY-43", "wleft", "ab cd|", "ab |cd"}, {"SKY-43", "wright", "|ab cd", "ab| cd"},
		{"SKY-43", "up", "0123456789|", "012|3456789"}, {"SKY-43", "down", "012|3456789", "0123456789|"},
	} {
		if c.name == "up" {
			e.Run("/set wrapsize=7", engine.Source{})
		}
		k.set(c.before)
		e.Run("/dokey_"+c.name, engine.Source{})
		same(t, c.rule+" "+c.name, []string{k.line()}, []string{c.want})
	}
	e.Run("/set wrapsize=80", engine.Source{})
	for name, want := range map[string]string{
		"page": "scroll 20", "pageback": "scroll -20", "pgdn": "scroll 20", "pgup": "scroll -20",
		"hpage": "scroll 10", "hpageback": "scroll -10", "line": "scroll 1", "lineback": "scroll -1",
		"lnext": "LNEXT", "pause": "PAUSE", "recallb": "RECALLB", "recallbeg": "RECALLBEG",
		"recallend": "RECALLEND", "recallf": "RECALLF", "redraw": "REDRAW", "searchb": "SEARCHB",
		"searchf": "SEARCHF", "flush": "FLUSH", "selflush": "SELFLUSH",
	} {
		p.asked = nil
		e.Run("/dokey_"+name, engine.Source{})
		same(t, "SKY-45/46 "+name, p.asked, []string{want})
	}
	for _, name := range []string{"kb_kill_word", "dokey_bspc"} {
		p.shown = nil
		e.Run("/def "+name+" = /:", engine.Source{})
		want := "% Warning: redefining the " + name + " macro is not recommended;"
		if !strings.Contains(strings.Join(p.shown, "\n"), want) {
			t.Errorf("SKY-47 %s: %q", name, p.shown)
		}
	}
}

// SKY-50 to SKY-62.
func TestKbCommands(t *testing.T) {
	p := &pad{}
	e := padded(t, p)
	k := &p.keyboard
	run := func(rule, command, before, want string) {
		t.Helper()
		k.set(before)
		e.Run(command, engine.Source{})
		same(t, rule+" "+command+" "+before, []string{k.line()}, []string{want})
	}
	run("SKY-50", "/kb_backward_kill_line", "hello |world", "|world")
	k.set("|aa bb")
	for command, want := range map[string]string{"/kb_nth_word": "2", "/kb_nth_word 2": "5"} {
		p.shown = nil
		e.Run("/echo $("+command+")", engine.Source{})
		same(t, "SKY-51 "+command, p.shown, []string{want})
		same(t, "SKY-51 no move", []string{k.line()}, []string{"|aa bb"})
	}
	run("SKY-52", "/kb_kill_word", "|one two-three four", "| two-three four")
	run("SKY-52", "/kb_kill_word", "| two-three four", "|-three four")
	run("SKY-52", "/kb_backward_kill_word", "one two-three four|", "one two-three |")
	run("SKY-53", "/kb_capitalize_word", "|hELLO wORLD", "Hello| wORLD")
	run("SKY-54", "/kb_upcase_word", "he|llo world", "heLLO| world")
	run("SKY-54", "/kb_downcase_word", "HE|LLO", "HEllo|")
	e.Run("/set insert=off", engine.Source{})
	run("SKY-54 overwrite", "/kb_upcase_word", "|ab cd", "AB| cd")
	same(t, "SKY-54 insert", []string{e.Var("insert")}, []string{"off"})
	e.Run("/set insert=on", engine.Source{})
	run("SKY-55 end", "/kb_transpose_chars", "abcd|", "abdc|")
	run("SKY-55", "/kb_transpose_chars", "ab|cd", "acb|d")
	p.asked = nil
	run("SKY-55 start", "/kb_transpose_chars", "|ab", "|ab")
	same(t, "SKY-55 beep", p.asked, []string{"bell"})
	run("SKY-58", "/kb_goto_match", "|(a[b]c)", "(a[b]c|)")
	p.asked = nil
	run("SKY-58 none", "/kb_goto_match", "|abc", "|abc")
	same(t, "SKY-58 beep", p.asked, []string{"bell"})
	run("SKY-59", "/kb_collapse_space", "a|     b", "a| b")
	run("SKY-59 before", "/kb_collapse_space", "a  |   b", "a| b")
	e.Run("/set wrapsize=10", engine.Source{})
	p.asked = nil
	run("SKY-61 second row", "/kb_up_or_recallb", "0123456789ab|cd", "01|23456789abcd")
	same(t, "SKY-61 no recall", p.asked, nil)
	run("SKY-61 first row", "/kb_up_or_recallb", "01|23", "01|23")
	same(t, "SKY-61 recall", p.asked, []string{"RECALLB"})
	p.asked = nil
	run("SKY-62 upper row", "/kb_down_or_recallf", "01|23456789abcd", "0123456789ab|cd")
	same(t, "SKY-62 no recall", p.asked, nil)
	run("SKY-62 last row", "/kb_down_or_recallf", "0123456789ab|cd", "0123456789ab|cd")
	same(t, "SKY-62 recall", p.asked, []string{"RECALLF"})
}

func writeFile(name, text string) error { return os.WriteFile(name, []byte(text), 0o600) }
