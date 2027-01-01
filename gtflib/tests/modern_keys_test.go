// The default keys (spec 20-keys, SKY-02 to SKY-09), and going over to tf's.
package gtflibtest

import (
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

func TestModernKeys(t *testing.T) {
	p := &pad{}
	e := plain(t, p)
	k := &p.keyboard
	for _, seq := range []string{"^[[1;5D", "^[[1;3D", "^[^[[D", "^[^[OD", "^[b"} {
		press(t, e, k, "word left", "one twö|", "one |twö", seq)
	}
	for _, seq := range []string{"^[[1;5C", "^[[1;3C", "^[^[[C", "^[^[OC", "^[f"} {
		press(t, e, k, "word right", "|one two", "one| two", seq)
	}
	press(t, e, k, "home", "abc|", "|abc", "^A")
	press(t, e, k, "end", "|abc", "abc|", "^[OF")
	press(t, e, k, "^W", "one two.x|", "one |", "^W")
	press(t, e, k, "^U", "ab |cd", "|cd", "^U")
	press(t, e, k, "^K", "ab |cd", "ab |", "^K")
	press(t, e, k, "alt backspace", "one two|", "one |", "^[^?")
	press(t, e, k, "ctrl delete", "|one two", "| two", "^[[3;5~")
	press(t, e, k, "alt delete", "|one two", "| two", "^[[3;3~")
	for _, c := range []struct{ key, want string }{
		{"^[[A", "RECALLB"}, {"^[[B", "RECALLF"}, {"^R", "SEARCHB"}, {"^L", "REDRAW"},
		{"^[[5~", "scroll -20"}, {"^[[6~", "scroll 20"}, {"^I", "scroll 20"},
	} {
		same(t, c.key, []string{p.did(t, e, c.key)}, []string{c.want})
	}
	for _, key := range []string{"^B", "^F", "^N", "^P", "^T", "^G", "^S", "^V", "^Q", "^]", "^X^R", "^[r", "^[0", "^[-", "^[[E", "^[OQ"} {
		if e.PressKey(key) {
			t.Errorf("%q is bound", key)
		}
	}

	// A named key nothing was bound to runs the person's macro, whenever it
	// was defined; a binding stands before it.
	for _, name := range []string{"f5", "nkp8", "shift_up", "esc_f2"} {
		e.Run("/def key_"+name+" = /echo "+name, engine.Source{})
	}
	for key, want := range map[string]string{
		"^[[15~": "f5", "^[Ox": "nkp8", "^[[1;2A": "shift_up", "^[^[OQ": "esc_f2", "^[[12;3~": "esc_f2",
	} {
		same(t, key, []string{p.did(t, e, key)}, []string{want})
	}
	listed := map[string]string{}
	for _, b := range e.KeyBindings() {
		listed[b.Key] = b.Body
	}
	same(t, "listed", []string{listed["^[[15~"], listed["^[Ox"], listed["^[OQ"]}, []string{"/key_f5", "/key_nkp8", ""})
	e.Run("/def -b'^[[15~' = /echo mine", engine.Source{})
	same(t, "binding first", []string{p.did(t, e, "^[[15~")}, []string{"mine"})
	// A key of the defaults that was unbound stays so.
	e.Run("/unbind ^[[A", engine.Source{})
	if e.PressKey("^[[A") {
		t.Error("unbound Up still runs")
	}
}

// SKY-70: kb-tf.tf restores tf's keys over the defaults, and Alt with a digit
// is a count again. The person's own bindings and key_ macros stay.
func TestTfbind(t *testing.T) {
	p := &pad{}
	e := plain(t, p)
	k := &p.keyboard
	e.Run("/def -b'^B' = /echo mine", engine.Source{})
	e.Run("/def key_esc_right = /echo right", engine.Source{})
	p.shown = nil
	e.Run("/require -q kb-tf.tf", engine.Source{})
	same(t, "loading", p.shown, nil)
	press(t, e, k, "count", "|abcdef", "ab|cdef", "^[2", "^F")
	same(t, "^B", []string{p.did(t, e, "^B")}, []string{"mine"})
	same(t, "esc right", []string{p.did(t, e, "^[^[[C")}, []string{"right"})
	same(t, "ctrl pgdn", []string{p.did(t, e, "^[[6;5~")}, []string{"FLUSH"})
	press(t, e, k, "word left", "one two|", "one |two", "^[b")
}

// Loaded from the person's files or typed, beside a protected library.
func TestTfbindFromUser(t *testing.T) {
	t.Chdir(t.TempDir())
	usual, _ := on(t, engine.Platform{}, "stdlib.tf", "kb-tf.tf")
	want := bindings(usual)
	for name, src := range map[string]engine.Source{"typed": typed, "file": {Channel: perm.UserFile}} {
		t.Chdir(t.TempDir())
		e, h := on(t, engine.Platform{}, "stdlib.tf")
		e.Run("/require -q kb-tf.tf", src)
		e.RunDue()
		complaints(t, name, h.shown)
		same(t, name, bindings(e), want)
	}
}

type worlds struct {
	host
	open []string
	at   int
}

func (w *worlds) Sockets() ([]engine.Socket, bool) {
	var out []engine.Socket
	for i, n := range w.open {
		out = append(out, engine.Socket{World: n, Connected: true, Current: i == w.at})
	}
	return out, true
}

func (w *worlds) Foreground(name string) error {
	w.at = slices.Index(w.open, name)
	return nil
}

// Alt with a digit goes to that connected world, Ctrl with PgUp and PgDn, and
// Alt with Up and Down, to the one before or after.
func TestWorldKeys(t *testing.T) {
	t.Chdir(t.TempDir())
	h := &worlds{open: []string{"one", "Dragon Realms", "three"}}
	e := engine.New(h, engine.WithLibDirs(libDir))
	e.Run("/load -q "+libDir+"/stdlib.tf", engine.Source{})
	for _, c := range []struct {
		key string
		at  int
	}{{"^[3", 2}, {"^[2", 1}, {"^[9", 1}, {"^[[5;5~", 0}, {"^[[6;5~", 1}, {"^[[1;3B", 2}, {"^[[1;3A", 1}, {"^[^[[B", 2}, {"^[1", 0}} {
		if !e.PressKey(c.key) {
			t.Errorf("%q is not bound", c.key)
		}
		e.RunDue()
		if h.at != c.at {
			t.Errorf("%q: world %d, want %d", c.key, h.at, c.at)
		}
	}
}

// SKY-35, SKY-36: tf's ESC keys are bound too, all but the count keys; an
// application with its own editor gets those that do not edit.
func TestEscKeys(t *testing.T) {
	p := &pad{}
	e := plain(t, p)
	k := &p.keyboard
	press(t, e, k, "lower", "|ABC", "abc|", "^[l")
	press(t, e, k, "upper", "|abc", "ABC|", "^[u")
	press(t, e, k, "capitalize", "|abc", "Abc|", "^[c")
	press(t, e, k, "kill word", "|one two", "| two", "^[d")
	press(t, e, k, "collapse", "a|   b", "a| b", "^[ ")
	for _, key := range []string{"^[^E", "^[^L", "^[^N", "^[^P", "^[=", "^[.", "^[_", "^[<", "^[>",
		"^[J", "^[L", "^[h", "^[j", "^[n", "^[p", "^[v", "^[w", "^[{", "^[}",
		"^[;", "^[i", "^[/", "^[@", "^[%", "^[$", "^[^W"} {
		if !e.PressKey(key) {
			t.Errorf("%q is not bound", key)
		}
	}
	for _, key := range []string{"^[0", "^[-", "^[r"} {
		if e.PressKey(key) {
			t.Errorf("%q is bound", key)
		}
	}

	t.Chdir(t.TempDir())
	own, h := on(t, engine.Platform{OwnEditor: true}, "stdlib.tf")
	complaints(t, "own editor", h.shown)
	bound := map[string]bool{}
	for _, b := range own.KeyBindings() {
		bound[b.Key] = true
	}
	for _, key := range []string{"^[w", "^[{", "^[}", "^[J", "^[L", "^[h", "^[j", "^[^L", "^[^N", "^[^P"} {
		if !bound[key] {
			t.Errorf("own editor: %q is not bound", key)
		}
	}
	for _, key := range []string{"^[l", "^[u", "^[c", "^[d", "^[ ", "^[=", "^[.", "^[p", "^[v", "^[<", "^[;", "^[^E"} {
		if bound[key] {
			t.Errorf("own editor: %q is bound", key)
		}
	}
}
