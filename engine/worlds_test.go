package engine_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type worldApp struct {
	out, sent []string
	asked     []engine.ConnectRequest
}

func (a *worldApp) Output(o engine.Output) { a.out = append(a.out, o.Context.Name+"|"+o.Text) }
func (a *worldApp) Send(c engine.Context, line string) error {
	a.sent = append(a.sent, c.Name+"|"+line)
	return nil
}
func (a *worldApp) Connect(r engine.ConnectRequest) error {
	a.asked = append(a.asked, r)
	return nil
}
func (a *worldApp) Disconnect(string) (bool, error) { return true, nil }

func openWorldApp(t *testing.T) (*worldApp, *engine.Engine) {
	t.Helper()
	a := &worldApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a, Connections: a})
	if err != nil {
		t.Fatal(err)
	}
	return a, e
}

func TestWorldDatabase(t *testing.T) {
	a, e := openWorldApp(t)
	e.EnableWorldIDs(true)
	w, err := e.PutWorld(engine.WorldDef{Name: "Aard", Host: "h", Port: "23", Character: "me"})
	if err != nil || !strings.HasPrefix(w.ID, "w_") || len(w.ID) != 14 {
		t.Fatalf("put: %+v %v", w, err)
	}
	again, err := e.PutWorld(engine.WorldDef{Name: "aard", Password: "pw"})
	if err != nil || again.ID != w.ID || again.Host != "h" || again.Character != "me" || again.Password != "pw" {
		t.Fatalf("redefine: %+v %v", again, err)
	}
	if _, err := e.PutWorld(engine.WorldDef{Name: "aard", ID: "w_other"}); !errors.Is(err, engine.ErrWorldID) {
		t.Errorf("changed id: %v", err)
	}
	if _, err := e.PutWorld(engine.WorldDef{Name: "a b"}); !errors.Is(err, engine.ErrWorldName) {
		t.Errorf("bad name: %v", err)
	}
	e.PutWorld(engine.WorldDef{Name: "b", Host: "h", Port: "1"})
	if err := e.RenameWorld("aard", "b"); !errors.Is(err, engine.ErrWorldExists) {
		t.Errorf("rename onto another: %v", err)
	}
	if err := e.RenameWorld("aard", "mud"); err != nil {
		t.Fatal(err)
	}
	if got, ok := e.WorldByName("MUD#2"); !ok || got.ID != w.ID {
		t.Errorf("by session key: %+v %v", got, ok)
	}
	if defs := strings.Join(e.WorldDefinitions(), "\n"); !strings.Contains(defs, ";;; -i"+w.ID) || !strings.Contains(defs, `addworld("mud"`) {
		t.Errorf("definitions: %s", defs)
	}
	if err := e.DeleteWorld("nosuch"); !errors.Is(err, engine.ErrWorldNotFound) {
		t.Errorf("delete: %v", err)
	}
	e.Connected("mud")
	if err := e.DeleteWorld("mud"); !errors.Is(err, engine.ErrWorldInUse) {
		t.Errorf("delete an open world: %v", err)
	}
	_ = a
}

func TestSecondSocketAndTemporaryWorld(t *testing.T) {
	a, e := openWorldApp(t)
	e.PutWorld(engine.WorldDef{Name: "w", Host: "h", Port: "23"})
	e.Exec(`/def -ww -t"ping" t = pong %{*}`, engine.Source{})
	e.Exec("/connect w", engine.Source{})
	e.Connected("w")
	e.Exec("/connect -a w", engine.Source{})
	if len(a.asked) != 2 || a.asked[1].Session != "w#2" {
		t.Fatalf("asked: %+v", a.asked)
	}
	e.Connected("w#2")
	e.ProcessLine(engine.Line{World: "w#2", Text: "ping"})
	if !slices.Contains(a.sent, "w#2|pong ping") {
		t.Errorf("-ww did not match on the second socket: %q", a.sent)
	}
	if len(e.Worlds()) != 1 {
		t.Errorf("a socket made a world: %+v", e.Worlds())
	}

	e.Exec("/connect other.example 4000", engine.Source{})
	got := a.asked[len(a.asked)-1]
	if got.World.Name != "(unnamed1)" || !got.World.Temporary {
		t.Fatalf("temporary world: %+v", got)
	}
	e.Connected("(unnamed1)")
	a.out = nil
	e.SetSocket("w", engine.SocketStatus{State: engine.SocketConnecting, Cipher: "AES"})
	e.Connected("w")
	e.Disconnected("w", "reset by peer")
	e.Disconnected("(unnamed1)", "")
	for _, want := range []string{"w|% Connected to w using cipher AES.", "w|% Connection to w closed: reset by peer.",
		"(unnamed1)|% Connection to (unnamed1) closed by foreign host."} {
		if !slices.Contains(a.out, want) {
			t.Errorf("missing %q in %q", want, a.out)
		}
	}
	if _, ok := e.WorldByName("(unnamed1)"); ok {
		t.Error("temporary world kept after disconnect")
	}
	a.out = nil
	e.Exec("/connect other.example 4000", engine.Source{})
	e.ConnectFailed("(unnamed1)", "refused")
	if _, ok := e.WorldByName("(unnamed1)"); ok || !slices.Contains(a.out, "(unnamed1)|% Connection to (unnamed1) failed: refused") {
		t.Errorf("after a failure: %q", a.out)
	}
}

func TestSaveAndLoadState(t *testing.T) {
	a, e := openWorldApp(t)
	e.PutWorld(engine.WorldDef{Name: "w", Host: "h", Port: "23", Password: "pw"})
	e.Connected("w")
	src := `/set name=old man
/test n := 5
/test l := list_new(1, 2)
/test s := set_new("a")
/test r := ring_new(1), queue_push(r, 1)
/test t := table_new("id"), table_put(t, map_new("id", 1))
/test ps := list_new(patset_new()), ignored := 0
/def greet = /echo hello %{name} %{*}
/def -t"ping" -p3 p = pong
/def -t"gag" -ag
/repeat -60 2 greet again`
	for _, line := range strings.Split(src, "\n") {
		e.Exec(line, engine.Typed)
	}
	e.Exec("kept in history", engine.Typed)
	var saved bytes.Buffer
	if err := e.SaveState(&saved); err != nil {
		t.Fatal(err)
	}

	b, f := openWorldApp(t)
	if err := f.LoadState(bytes.NewReader(saved.Bytes())); err != nil {
		t.Fatal(err)
	}
	if w, ok := f.WorldByName("w"); !ok || w.Password != "pw" {
		t.Errorf("world: %+v %v", w, ok)
	}
	b.out = nil
	f.Exec("/greet x", engine.Source{})
	f.Exec(`/test echo(strcat(n + 1, " ", list_len(l), " ", set_has(s, "a")))`, engine.Source{})
	f.Exec(`/test echo(strcat(queue_push(r, 2), " ", table_len(t), " ", whatis(list_get(ps, 0))))`, engine.Source{})
	if got := strings.Join(b.out, "\n"); !strings.Contains(got, "|hello old man x") || !strings.Contains(got, "|6 2 1") || !strings.Contains(got, "|1 1 patset") {
		t.Errorf("restored: %q\nstate: %s", got, saved.String())
	}
	f.Connected("w")
	b.sent = nil
	f.ProcessLine(engine.Line{World: "w", Text: "ping"})
	if !slices.Contains(b.sent, "w|pong") {
		t.Errorf("trigger: %q", b.sent)
	}
	b.out = nil
	f.Exec("/list -s", engine.Source{})
	f.Exec("/ps", engine.Source{})
	f.Exec("/recall -i 1-", engine.Source{})
	got := strings.Join(b.out, "\n")
	for _, want := range []string{"greet again", "kept in history"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if err := f.LoadState(strings.NewReader(`{"magic":"other-state"}`)); !errors.Is(err, engine.ErrStateIncompatible) {
		t.Errorf("old format: %v", err)
	}
	if err := f.LoadState(strings.NewReader("junk")); !errors.Is(err, engine.ErrStateCorrupt) {
		t.Errorf("junk: %v", err)
	}
	_ = a
}

func TestSetPromptRunsNoHooks(t *testing.T) {
	a, e := openWorldApp(t)
	e.Connected("w")
	e.Exec("/def -hPROMPT h = /test echo('hooked')", engine.Source{})
	e.Exec("/quote -S -0 -wm x", engine.Source{})
	e.Exec("/repeat -P -ww 1 go", engine.Source{})
	a.out, a.sent = nil, nil
	e.SetPrompt("w", "HP> ")
	if e.Prompt("W") != "HP> " || !slices.Contains(a.out, "w|HP> ") || slices.Contains(a.out, "w|hooked") || !slices.Contains(a.sent, "w|go") {
		t.Errorf("prompt %q, out %q, sent %q", e.Prompt("w"), a.out, a.sent)
	}
}

func TestRunCounts(t *testing.T) {
	a, e := openWorldApp(t)
	e.Exec("/def a = /test 1", engine.Source{})
	e.Exec("/a", engine.Source{})
	e.Exec("/test a()", engine.Source{})
	a.out = nil
	e.Exec("/list -s -u a", engine.Source{})
	if !slices.Contains(a.out, "|% 1: a (2) ") {
		t.Errorf("counts: %q", a.out)
	}
}

type noMatch struct{ worldApp }

func (*noMatch) Limit(op, _ string) (bool, error) { return false, nil }

func TestLimitMatchingNothing(t *testing.T) {
	a := &noMatch{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a, Terminal: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Exec("/limit zzz", engine.Source{})
	if !slices.Contains(a.out, "|% No lines matched criteria.") {
		t.Errorf("out: %q", a.out)
	}
}

type inputApp struct {
	worldApp
	line  string
	kinds []engine.Kind
}

func (a *inputApp) Output(o engine.Output) {
	a.kinds = append(a.kinds, o.Kind)
	a.worldApp.Output(o)
}
func (a *inputApp) InputLine() (string, int)     { return a.line, len(a.line) }
func (a *inputApp) SetInputLine(s string, _ int) { a.line = s }

func TestEchoesAndNewline(t *testing.T) {
	a := &inputApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a, Terminal: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Connected("w")
	e.SetFront("w")
	for _, l := range []string{"/set kecho=on", "/set kprefix=> ", "/set secho=on", "/set sprefix=sent: "} {
		e.Exec(l, engine.Source{})
	}
	a.out, a.sent = nil, nil
	e.Type("north")
	want := []string{"w|> north", "w|sent: north"}
	if !slices.Equal(a.out, want) || !slices.Contains(a.kinds, engine.TypedLine) || !slices.Contains(a.kinds, engine.Sent) {
		t.Errorf("out %q", a.out)
	}

	// The engine submits the input line itself, and a binding may ask for it.
	e.Exec("/set kecho=off", engine.Source{})
	e.Exec("/set secho=off", engine.Source{})
	e.Exec(`/def -b"^X" go = /dokey newline`, engine.Source{})
	a.line, a.out, a.sent = "south", nil, nil
	e.PressKey("^X")
	if a.line != "" || !slices.Equal(a.sent, []string{"w|south"}) {
		t.Errorf("newline: line %q sent %q", a.line, a.sent)
	}
}

func TestWatchThroughProcessLine(t *testing.T) {
	a := &worldApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Connected("w")
	for _, cmd := range []string{"/watchdog on", "/watchname on"} {
		e.Type(cmd)
		gagged := 0
		for range 8 {
			if e.ProcessLine(engine.Line{World: "w", Text: "Bob says hi"}).Gag {
				gagged++
			}
		}
		if gagged == 0 {
			t.Errorf("%s hid nothing: %q", cmd, a.out)
		}
		e.Type(strings.Replace(cmd, " on", " off", 1))
		e.Type("/purge -t*")
	}
}

type whereApp struct {
	worldApp
	e     *engine.Engine
	where []string
}

func (a *whereApp) Output(o engine.Output) {
	if l, ok := a.e.Running(); ok {
		a.where = append(a.where, l.Kind.String())
	}
	a.worldApp.Output(o)
}

func TestRunningAndAwaitFromBinding(t *testing.T) {
	a := &whereApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	a.e = e
	e.Type("/test echo('x')")
	if !slices.Equal(a.where, []string{"typed"}) {
		t.Errorf("where %q", a.where)
	}
	if _, ok := e.Running(); ok {
		t.Error("running when idle")
	}
}

func TestAwaitAfterNewline(t *testing.T) {
	a := &inputApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a, Terminal: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Exec(`/def -b"^X" go = /dokey newline`, engine.Source{})
	e.Exec("/def later = /await op_sleep(0.01)%; /test echo('woke')", engine.Source{})
	a.line, a.out = "/later", nil
	if _, err := e.Submit(engine.Work{Key: "^X"}); err != nil {
		t.Fatal(err)
	}
	for e.Pump(engine.Slice{}) != engine.PumpIdle || len(a.out) == 0 {
		if d, ok := e.NextDue(); ok && !d.After(time.Now()) {
			e.RunDue()
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !slices.Contains(a.out, "|woke") && !slices.ContainsFunc(a.out, func(s string) bool { return strings.HasSuffix(s, "woke") }) {
		t.Errorf("out %q", a.out)
	}
}

func TestCopiedWorldIDKeepsBothWorlds(t *testing.T) {
	a := &worldApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	e.EnableWorldIDs(true)
	file := filepath.Join(t.TempDir(), "worlds.tf")
	text := ";;; -iw_same\n/test addworld('one', '', 'h', '1')\n;;; -iw_same\n/test addworld('two', '', 'h', '1')\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Exec("/load "+file, engine.Source{})
	one, ok1 := e.WorldByName("one")
	two, ok2 := e.WorldByName("two")
	if !ok1 || !ok2 || two.ID == "" || one.ID == two.ID {
		t.Errorf("one %v %q, two %v %q, out %q", ok1, one.ID, ok2, two.ID, a.out)
	}
}

// SEAM-WORLD-22: a charset taken from %default_charset is not saved and does
// not replace a named one.
func TestDefaultedCharset(t *testing.T) {
	_, e := openWorldApp(t)
	e.Exec("/addworld w h 23", engine.Typed)
	saved := func() string { return strings.Join(e.WorldDefinitions(), "\n") }
	if got := saved(); strings.Contains(got, "charset") {
		t.Errorf("defaulted: %s", got)
	}
	w, _ := e.WorldByName("w")
	w.Charset = "latin1"
	if _, err := e.PutWorld(w); err != nil {
		t.Fatal(err)
	}
	e.Exec("/addworld w h 24", engine.Typed)
	if got := saved(); !strings.Contains(got, `;;; -x{"charset":"latin1"}`) {
		t.Errorf("named: %s", got)
	}
}
