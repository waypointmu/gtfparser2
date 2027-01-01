// A host with no keyboard: nothing is bound until one is attached.
package gtflibtest

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

var (
	withKeys    = engine.Platform{Kind: "mobile", OS: "ios"}
	withoutKeys = engine.Platform{Kind: "mobile", OS: "ios", NoKeyboard: true}
)

// bindings lists what each bound key runs.
func bindings(e *engine.Engine) []string {
	var out []string
	for _, b := range e.KeyBindings() {
		out = append(out, fmt.Sprintf("%q %q %q", b.Key, b.KeyName, b.Body))
	}
	slices.Sort(out)
	return out
}

// on loads a front end, then files by name, in a host of platform p.
func on(t testing.TB, p engine.Platform, entry string, files ...string) (*engine.Engine, *host) {
	t.Helper()
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(libDir), engine.WithPlatform(p))
	e.Run("/load -q -lib gtflib "+filepath.Join(libDir, entry), admin)
	for _, f := range files {
		e.Run("/require -q "+f, admin)
	}
	e.RunDue()
	return e, h
}

func TestNoKeyboard(t *testing.T) {
	for _, c := range []struct {
		entry string
		files []string
	}{
		{"stdlib.tf", nil},
		{"stdlib.tf", []string{"kbregion.tf"}},
	} {
		t.Run(c.entry, func(t *testing.T) {
			t.Chdir(t.TempDir())
			// What a host that says nothing gets.
			usual, _ := on(t, engine.Platform{}, c.entry, c.files...)
			want := bindings(usual)
			if len(want) < 60 {
				t.Fatalf("bindings: %d", len(want))
			}

			e, h := on(t, withoutKeys, c.entry, c.files...)
			same(t, "bound without a keyboard", bindings(e), nil)
			// What scripts call by name is there.
			e.Run("/key_up", typed)
			e.Run("/key_meta_left", typed)
			e.Run("/dokey_home", typed)
			if c.files != nil {
				e.Run("/kb_set_mark", typed)
			}
			complaints(t, "without", h.shown)

			h.shown = nil
			e.SetPlatform(withKeys)
			e.RunDue()
			same(t, "said on attach", h.shown, nil)
			same(t, "attached", bindings(e), want)

			defined := len(e.Definitions())
			for _, p := range []engine.Platform{withoutKeys, withKeys, withKeys, withoutKeys, withKeys} {
				e.SetPlatform(p)
			}
			e.Run("/gtf_bind_keys", typed)
			e.RunDue()
			same(t, "said on reattach", h.shown, nil)
			same(t, "reattached", bindings(e), want)
			if got := len(e.Definitions()); got != defined {
				t.Errorf("definitions: %d, then %d", defined, got)
			}
		})
	}
}

// The person's bindings and hooks stand.
func TestKeyboardAttachedLater(t *testing.T) {
	t.Chdir(t.TempDir())
	e, h := on(t, withoutKeys, "stdlib.tf")
	e.Type("/def -b'^E' = /echo mine")
	e.Type("/def -h'KEYBOARD *' -pmaxpri watch = /echo - keyboard %*")
	h.shown = nil
	e.SetPlatform(withKeys)
	e.RunDue()
	same(t, "hooks", h.shown, []string{"keyboard attached"})
	h.shown = nil
	if !e.PressKey("^E") || !e.PressKey("^D") {
		t.Error("keys after attach")
	}
	e.RunDue()
	same(t, "the person's key", h.shown[:1], []string{"mine"})
	h.shown = nil
	e.SetPlatform(withoutKeys)
	same(t, "detach", h.shown, []string{"keyboard detached"})
}

// A file loaded by name after the keyboard came binds at once.
func TestKeyFileAfterAttach(t *testing.T) {
	t.Chdir(t.TempDir())
	e, _ := on(t, withoutKeys, "stdlib.tf")
	e.SetPlatform(withKeys)
	e.Run("/require -q kbregion.tf", admin)
	if !e.PressKey("^X@") {
		t.Error("^X@ not bound")
	}
}

func BenchmarkLoad(b *testing.B) {
	for _, c := range []struct {
		name string
		p    engine.Platform
	}{{"keyboard", engine.Platform{}}, {"no-keyboard", withoutKeys}} {
		for _, entry := range []string{"stdlib.tf"} {
			b.Run(entry+"/"+c.name, func(b *testing.B) {
				b.Chdir(b.TempDir())
				for range b.N {
					on(b, c.p, entry)
				}
			})
		}
	}
}

// bound reports which of the keys have a binding.
func bound(e *engine.Engine, keys ...string) []string {
	var out []string
	for _, b := range e.KeyBindings() {
		if slices.Contains(keys, b.Key) {
			out = append(out, b.Key)
		}
	}
	slices.Sort(out)
	return out
}

// The editing commands are loaded at the first one called, keyboard or not.
func TestEditingLoadsOnFirstUse(t *testing.T) {
	for _, p := range []engine.Platform{{}, withoutKeys} {
		t.Chdir(t.TempDir())
		e, h := on(t, p, "stdlib.tf")
		if loaded(e, "kbfunc.tf") {
			t.Fatal("kbfunc.tf loaded at start")
		}
		h.shown = nil
		e.Run("/dokey page", typed)
		e.Run("/kb_collapse_space", typed)
		complaints(t, "first use", h.shown)
		if !loaded(e, "kbfunc.tf") {
			t.Error("kbfunc.tf not loaded")
		}
		h.shown = nil
		e.Run("/def dokey_page = /echo mine", typed)
		e.RunDue()
		if len(h.shown) == 0 {
			t.Error("redefining dokey_page is not warned of")
		}
	}
}

// A host that edits its own input line gets no key that edits it.
func TestOwnEditor(t *testing.T) {
	t.Chdir(t.TempDir())
	own := engine.Platform{Kind: "web", OwnEditor: true}
	e, h := on(t, own, "stdlib.tf", "kbregion.tf")
	ours := []string{"^[OP", "^[[5~", "^[[6~", "^[[5;5~", "^[[6;5~", "^[[1;3A", "^[[1;3B", "^[1", "^[9"}
	theirs := []string{"^A", "^D", "^E", "^I", "^K", "^U", "^W", "^X@", "^[[A", "^[[D", "^[[C", "^[b", "^[[1;5D", "^[^?", "^[[3~"}
	want := slices.Clone(ours)
	slices.Sort(want)
	same(t, "ours", bound(e, ours...), want)
	same(t, "editing keys", bound(e, theirs...), nil)

	// The person's own bindings apply, and stay whatever the default keys do.
	e.Type("/def -b'^E' = /echo mine")
	h.shown = nil
	e.Type("/defaultkeys")
	same(t, "state", h.shown, []string{"% Default keys: auto (client)."})
	e.Type("/defaultkeys on")
	e.RunDue()
	for _, key := range append(slices.Clone(theirs), ours...) {
		if len(bound(e, key)) != 1 {
			t.Errorf("on: %s: %q", key, bound(e, key))
		}
	}
	e.Type("/defaultkeys off")
	e.RunDue()
	same(t, "off", bound(e, append(slices.Clone(theirs), ours...)...), []string{"^E"})
	e.Type("/defaultkeys auto")
	e.RunDue()
	same(t, "auto again", bound(e, ours...), want)
	same(t, "auto again, editing", bound(e, theirs...), []string{"^E"})
	h.shown = nil
	e.PressKey("^E")
	e.RunDue()
	same(t, "the person's key", h.shown, []string{"mine"})
}

// The person's file may turn the default keys off on a terminal.
func TestDefaultKeysOff(t *testing.T) {
	t.Chdir(t.TempDir())
	e, h := on(t, engine.Platform{}, "stdlib.tf")
	want := bindings(e)
	e.Type("/def -b'^Xq' = /echo q")
	h.shown = nil
	e.Run("/defaultkeys off", typed)
	complaints(t, "off", h.shown)
	same(t, "off", bound(e, "^A", "^I", "^Xq", "^[[A"), []string{"^Xq"})
	if n := len(bindings(e)); n != 1 {
		t.Errorf("off: %d bindings", n)
	}
	e.Run("/defaultkeys on", typed)
	complaints(t, "on", h.shown)
	if n := len(bindings(e)); n != len(want)+1 {
		t.Errorf("on again: %d bindings, want %d", n, len(want)+1)
	}
}

// BenchmarkFirstKey is the first editing key after loading, and a later one.
func BenchmarkFirstKey(b *testing.B) {
	for _, name := range []string{"first", "later"} {
		b.Run(name, func(b *testing.B) {
			b.Chdir(b.TempDir())
			e, _ := on(b, engine.Platform{}, "stdlib.tf")
			b.ResetTimer()
			for range b.N {
				if name == "first" {
					b.StopTimer()
					e, _ = on(b, engine.Platform{}, "stdlib.tf")
					b.StartTimer()
				}
				e.PressKey("^[[C")
			}
		})
	}
}
