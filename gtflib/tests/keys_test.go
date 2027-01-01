// Editing keys, key names and completion (spec 20-keys, 21-completion), which
// need an input line the conformance cases do not have. Text is non-ASCII in
// places: offsets are bytes, words are letters of any alphabet.
package gtflibtest

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type keyboard struct {
	host
	text  string
	point int
}

func (k *keyboard) InputLine() (string, int)     { return k.text, k.point }
func (k *keyboard) SetInputLine(s string, p int) { k.text, k.point = s, p }

// typing starts an engine with the library and an input line.
func typing(t *testing.T, modules ...string) (*engine.Engine, *keyboard) {
	t.Helper()
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	k := &keyboard{}
	e := engine.New(k, engine.WithLibDirs(lib), engine.WithClock(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) }))
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	e.Run("/completions on", engine.Source{})
	for _, m := range modules {
		e.Run("/require -q "+m, engine.Source{})
	}
	for _, l := range k.shown {
		if strings.HasPrefix(l, "%") {
			t.Errorf("loading: %s", l)
		}
	}
	k.shown = nil
	return e, k
}

// line writes the input with "|" for the cursor.
func (k *keyboard) line() string { return k.text[:k.point] + "|" + k.text[k.point:] }

func (k *keyboard) set(line string) {
	k.point = strings.Index(line, "|")
	k.text = line[:k.point] + line[k.point+1:]
}

func press(t *testing.T, e *engine.Engine, k *keyboard, rule, before, want string, keys ...string) {
	t.Helper()
	k.set(before)
	for _, seq := range keys {
		if !e.PressKey(seq) {
			t.Errorf("%s: %q is not bound", rule, seq)
		}
	}
	if got := k.line(); got != want {
		t.Errorf("%s: %q with %q: got %q, want %q", rule, keys, before, got, want)
	}
}

func TestEditingKeys(t *testing.T) {
	e, k := typing(t, "kb-tf.tf")
	press(t, e, k, "home", "héllo wörld|", "|héllo wörld", "^A")
	press(t, e, k, "end", "|héllo", "héllo|", "^E")
	press(t, e, k, "left", "hé|x", "h|éx", "^B")
	press(t, e, k, "right arrow", "h|éx", "hé|x", "^[[C")
	press(t, e, k, "delete", "h|éx", "h|x", "^D")
	press(t, e, k, "deol", "ab |cd ef", "ab |", "^K")
	press(t, e, k, "kill back", "ab cd| ef", "| ef", "^U")
	press(t, e, k, "capitalize", "|élan vITAL", "Élan| vITAL", "^[c")
	press(t, e, k, "upcase", "|élan vital", "ÉLAN| vital", "^[u")
	press(t, e, k, "downcase", "|ÉLAN", "élan|", "^[l")
	press(t, e, k, "transpose", "aé|b", "abé|", "^T")
	press(t, e, k, "transpose at end", "abé|", "aéb|", "^T")
	press(t, e, k, "kill word", "|one two", "| two", "^[d")
	press(t, e, k, "backward kill word", "one twö|", "one |", "^[^?")
	press(t, e, k, "blank word", "one two.x  |", "one |", "^W")
	press(t, e, k, "word left", "one twö|", "one |twö", "^[b")
	press(t, e, k, "word right", "|one two", "one| two", "^[f")
	press(t, e, k, "collapse space", "a |   b", "a| b", "^[ ")
	press(t, e, k, "match", "|f(a[1])", "f(a[1]|)", "^[=")
	press(t, e, k, "count", "|abcdef", "abc|def", "^[3", "^F")
}

func TestCompletion(t *testing.T) {
	e, k := typing(t, "kb-tf.tf")
	e.Run("/set completion_list=alpha alpine beta", engine.Source{})
	press(t, e, k, "CMP common prefix", "be|", "beta |", "^[;")
	press(t, e, k, "CMP several", "al|", "alp|", "^[;")
	press(t, e, k, "CMP variable", "/echo %{completion_l|", "/echo %{completion_list}|", "^[%")
	e.Run("/def zzmacro = /echo", engine.Source{})
	press(t, e, k, "CMP macro", "/zzm|", "/zzmacro |", "^[$")
	press(t, e, k, "CMP context", "/zzm|", "/zzmacro |", "^[^I")
}

func TestRegionKeys(t *testing.T) {
	e, k := typing(t, "kbregion.tf")
	k.set("|one two")
	for _, seq := range []string{"^X@", "^[f", "^Xx"} {
		e.PressKey(seq)
	}
	same(t, "cut", []string{k.line()}, []string{"| two"})
	e.PressKey("^E")
	e.PressKey("^X>")
	same(t, "paste", []string{k.line()}, []string{" twoone|"})
}
