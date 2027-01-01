// Tests of the rules the conformance cases cannot observe: captures, incoming
// lines written to a file, and an outside language runtime.
package gtflibtest

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// The library under test; taken before a test changes directory.
var libDir, _ = filepath.Abs("..")

type host struct {
	shown, sent []string
	ops         []engine.OpRequest
	worlds      []engine.WorldDef
	prompts     []string
	sentTo      func(world string)
}

func (h *host) Echo(line string) { h.shown = append(h.shown, line) }
func (h *host) Send(world, line string) bool {
	h.sent = append(h.sent, line)
	if h.sentTo != nil {
		h.sentTo(world)
	}
	return true
}
func (h *host) StartOp(r engine.OpRequest) error {
	h.ops = append(h.ops, r)
	return nil
}
func (h *host) CancelOp(int) {}
func (h *host) HasWorld(name string) bool {
	return slices.ContainsFunc(h.worlds, func(w engine.WorldDef) bool { return w.Name == name })
}
func (h *host) WorldType(name string) string {
	for _, w := range h.worlds {
		if w.Name == name {
			return w.Type
		}
	}
	return ""
}
func (h *host) WorldList() []engine.WorldDef { return h.worlds }
func (h *host) AddWorld(w engine.WorldDef) (bool, error) {
	i := slices.IndexFunc(h.worlds, func(old engine.WorldDef) bool { return old.Name == w.Name })
	if i < 0 {
		h.worlds = append(h.worlds, w)
		return false, nil
	}
	h.worlds[i] = w
	return true, nil
}

func start(t *testing.T, modules ...string) (*engine.Engine, *host, *time.Time) {
	t.Helper()
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(lib), engine.WithClock(func() time.Time { return now }))
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	for _, m := range modules {
		e.Run("/require -q "+m, engine.Source{})
	}
	e.SetWorld("w")
	for _, l := range h.shown {
		if strings.HasPrefix(l, "%") {
			t.Errorf("loading: %s", l)
		}
	}
	h.shown, h.sent = nil, nil
	return e, h, &now
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

// TOL-30, TOL-33, TOL-34.
func TestWatch(t *testing.T) {
	e, h, now := start(t, "watch.tf")
	e.Run("/watch al%; /watch Bob", engine.Source{})
	*now = now.Add(61 * time.Second)
	e.RunDue()
	if len(h.ops) != 1 {
		t.Fatalf("captures started: %v", h.ops)
	}
	same(t, "commands", h.ops[0].Commands, []string{"WHO"})
	e.CompleteOp(h.ops[0].ID, "", `["alice is here","Bob is here","nobody"]`)
	e.RunDue()
	same(t, "shown", h.shown, []string{"# bob has connected."})
	h.shown = nil
	e.Run("/watch", engine.Source{})
	same(t, "still watched", h.shown, []string{"% You are watching for: al|"})
}

// TOL-25.
func TestQmud(t *testing.T) {
	e, h, _ := start(t, "quoter.tf")
	if _, err := e.Submit(engine.Work{Input: &engine.Input{Text: "/qmud look here", World: "w"}}); err != nil {
		t.Fatal(err)
	}
	e.Pump(engine.Slice{})
	if len(h.ops) != 1 {
		t.Fatalf("captures started: %v (%v)", h.ops, h.shown)
	}
	e.CompleteOp(h.ops[0].ID, "", `["a room","an exit"]`)
	e.RunDue()
	// The host has no foreground world, so the name before ">" is empty.
	same(t, "sent", h.sent, []string{":| > look here", ":| a room", ":| an exit"})
}

func TestGetfile(t *testing.T) {
	for _, c := range []struct {
		name, command string
		lines         []string
		file          string
	}{
		{"muck", "/getfile o prog", []string{"Entering editor.", "  alpha", "beta", "Editor exited.", "after"}, "  alpha\nbeta\n"},
		{"unix", "/getfile_UNIX o r", []string{"alpha", "GETFILE DONE", "after"}, "alpha\n"},
		{"lp", "/getfile_LP o /x.c", []string{"alpha", "Exit from ed.", "after"}, "alpha\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, h, _ := start(t, "filexfer.tf")
			e.Run(c.command, engine.Source{})
			for _, l := range c.lines {
				r := e.ProcessLine(engine.Line{World: "w", Text: l})
				kept := strings.Contains(c.file, l+"\n")
				if r.Gag != kept {
					t.Errorf("line %q: gag %v", l, r.Gag)
				}
			}
			data, err := os.ReadFile("o")
			if err != nil {
				t.Fatal(err, h.shown)
			}
			if string(data) != c.file {
				t.Errorf("file: %q, want %q", data, c.file)
			}
		})
	}
}

type runtime struct{}

func (runtime) Eval(_ *engine.InteropContext, code string) (any, error) { return "ran " + code, nil }
func (runtime) Export(_, _ string) (engine.Export, bool)                { return engine.Export{}, false }
func (runtime) Call(_ *engine.InteropContext, _, _ string, _ []any) (any, error) {
	return nil, nil
}

func TestLuaAndJS(t *testing.T) {
	e, h, _ := start(t)
	e.RegisterRuntime("lua", runtime{})
	e.RegisterRuntime("js", runtime{})
	e.Run("/lua return 1", engine.Source{})
	e.Run("/echo $[js('x')]", engine.Source{})
	e.Type("/def t = /lua -vr 2+2%; /echo %r")
	e.Run("/t", engine.Source{})
	same(t, "shown", h.shown, []string{"ran return 1", "ran x", "ran 2+2"})
}

// COL-06.
func TestColorOffOn(t *testing.T) {
	e, h, _ := start(t)
	e.Type("/def t = /color_off%; /echo [%start_color_red][%end_color][%start_color_gray3]%; " +
		"/color_on%; /test echo(start_color_red =~ strcat(char(27), '[31m'))")
	e.Run("/t", engine.Source{})
	same(t, "shown", h.shown, []string{"[][][]", "1"})
}

// DEF-72.
func TestWrap(t *testing.T) {
	e, h, _ := start(t)
	e.Type("/def t = /set wrapsize=70%; /wrap 40%; /echo %wrap %wrapsize%; /wrap off%; /echo %wrap %wrapsize")
	e.Run("/t", engine.Source{})
	same(t, "shown", h.shown, []string{"on 40", "off 40"})
}

// WLD-20 to WLD-26: what each world type is sent at login.
func TestLogin(t *testing.T) {
	for _, c := range []struct {
		rule, kind, password string
		sent                 []string
		lp                   string
	}{
		{"WLD-20", "", "sec", []string{"connect bob sec"}, ""},
		{"WLD-21", "tiny.mush", "sec", []string{"connect bob sec"}, "off"},
		{"WLD-22", "prompt", "sec", nil, "on"},
		{"WLD-23", "lp", "sec", []string{"bob", "sec"}, "on"},
		{"WLD-24", "lpp", "sec", []string{"bob", "sec"}, "off"},
		{"WLD-26", "", "a b", []string{`connect bob "a b"`}, ""},
	} {
		t.Run(c.rule, func(t *testing.T) {
			e, h, _ := start(t)
			h.worlds = []engine.WorldDef{{Name: "w", Type: c.kind, Character: "bob", Password: c.password}}
			// lp follows the world becoming current (spec 12, "On becoming current").
			e.FireHook(engine.HookEvent{Name: "WORLD", World: "w", Args: []string{"w"}})
			e.FireHook(engine.HookEvent{Name: "CONNECT", World: "w", Args: []string{"w"}})
			if c.lp != "" && e.Var("lp") != c.lp {
				t.Errorf("lp: %q, want %q", e.Var("lp"), c.lp)
			}
			e.FireHook(engine.HookEvent{Name: "LOGIN", World: "w", Args: []string{"w"}})
			same(t, "sent", h.sent, c.sent)
		})
	}
}

// WLD-25, WLD-27, WLD-28.
func TestTelnet(t *testing.T) {
	e, h, _ := start(t)
	h.worlds = []engine.WorldDef{{Name: "w", Type: "telnet", Character: "bob", Password: "sec"}}
	e.FireHook(engine.HookEvent{Name: "CONNECT", World: "w", Args: []string{"w"}})
	e.FireHook(engine.HookEvent{Name: "LOGIN", World: "w", Args: []string{"w"}})
	e.ProcessPrompt("w", "login: ")
	same(t, "after login:", h.sent, []string{"bob"})
	e.ProcessPrompt("w", "Password: ")
	same(t, "after password:", h.sent, []string{"bob", "sec"})
	if e.Var("localecho") != "off" {
		t.Errorf("localecho: %q", e.Var("localecho"))
	}
}

// WLD-29.
func TestUntyped(t *testing.T) {
	e, h, _ := start(t)
	h.worlds = []engine.WorldDef{{Name: "w"}}
	e.FireHook(engine.HookEvent{Name: "CONNECT", World: "w", Args: []string{"w"}})
	e.ProcessPrompt("w", "Name? ")
	if got := h.WorldType("w"); got != "prompt" {
		t.Errorf("type: %q (%q)", got, h.shown)
	}
}

// WLD-30.
func TestProxy(t *testing.T) {
	e, h, _ := start(t)
	h.worlds = []engine.WorldDef{{Name: "w", Host: "gamehost", Port: "4000", Character: "bob", Password: "sec"}}
	e.FireHook(engine.HookEvent{Name: "PROXY", World: "w", Args: []string{"w"}})
	if len(h.sent) == 0 {
		t.Log(h.shown)
	}
	same(t, "sent", h.sent, []string{"telnet gamehost 4000", "connect bob sec"})
}

// WLD-31, WLD-32.
func TestRetry(t *testing.T) {
	e, h, _ := start(t)
	h.worlds = []engine.WorldDef{{Name: "w"}}
	e.Type("/retry w 1")
	hooks := func() (n int) {
		for _, name := range []string{"~retry_fail_w", "~retry_succ_w"} {
			if _, ok := e.Definition(name); ok {
				n++
			}
		}
		return n
	}
	if hooks() != 2 {
		t.Fatalf("hooks: %d (%q)", hooks(), h.shown)
	}
	e.Type("/retry_off w")
	if hooks() != 0 {
		t.Errorf("hooks left: %d", hooks())
	}
}
