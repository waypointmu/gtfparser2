// Tests of what an application embedding the library relies on.
package gtflibtest

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// A quoted world name, as charset.tf sends its answer, names that world.
func TestQuotedWorldName(t *testing.T) {
	e, h, _ := start(t)
	var to []string
	h.sentTo = func(world string) { to = append(to, world) }
	h.worlds = []engine.WorldDef{{Name: "w"}}
	e.Run(`/send -w"w" - 3`, typed)
	same(t, "sent", h.sent, []string{"3"})
	same(t, "to", to, []string{"w"})
}

// The library's prompt hooks leave the prompt to the application.
func TestPromptUntouched(t *testing.T) {
	for _, c := range []struct{ name, kind, module, prompt string }{
		{"detecting the type", "", "", "HP> "},
		{"detected", "", "", "login: "},
		{"telnet password", "telnet", "", "Password: "},
		{"charset menu", "tiny", "charset.tf", "HP> "},
	} {
		t.Run(c.name, func(t *testing.T) {
			var modules []string
			if c.module != "" {
				modules = []string{c.module}
			}
			e, h, _ := start(t, modules...)
			h.worlds = []engine.WorldDef{{Name: "w", Type: c.kind}}
			menuClient(e, ".*")
			e.FireHook(engine.HookEvent{Name: "CONNECT", World: "w", Args: []string{"w"}})
			if e.ProcessPrompt("w", c.prompt) {
				t.Error("a library hook took the prompt")
			}
			if slices.ContainsFunc(h.prompts, func(p string) bool { return p != c.prompt }) {
				t.Errorf("prompts set: %q", h.prompts)
			}
		})
	}
}

// limitHost is a host whose screen can limit what it shows.
type limitHost struct {
	host
	limited bool
}

func (h *limitHost) Limit(op, _ string) (bool, error) {
	if op != "active" {
		h.limited = op != "unlimit"
		return true, nil
	}
	return h.limited, nil
}

// The @more field is empty unless output is limited or paused.
func TestMoreField(t *testing.T) {
	h := &limitHost{}
	e := engine.New(h, engine.WithLibDirs(libDir))
	e.Run("/load -q "+filepath.Join(libDir, "stdlib.tf"), engine.Source{})
	for _, c := range []struct{ first, want string }{{"", "[]"}, {"/limit x", "[LIMIT ON]"}, {"/unlimit", "[]"}} {
		e.Run(c.first, typed)
		h.shown = nil
		e.Run(`/eval /test echo(strcat("[", %status_int_more, "]"))`, typed)
		same(t, "after "+c.first, h.shown, []string{c.want})
	}
}

// The application's own /lua and /js win, whenever they are registered.
func TestApplicationLua(t *testing.T) {
	e, h, _ := start(t)
	for _, name := range []string{"lua", "js"} {
		var got string
		e.RegisterCommand(name, func(_ *engine.Engine, args string) engine.Value {
			got = args
			return engine.Int(1)
		})
		h.shown = nil
		e.Run("/"+name+" return 1", typed)
		if got != "return 1" || len(h.shown) != 0 {
			t.Errorf("/%s: the application got %q; shown %q", name, got, h.shown)
		}
	}
}

// The same when the application registers before the library loads.
func TestApplicationLuaFirst(t *testing.T) {
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(libDir))
	var got string
	e.RegisterCommand("lua", func(_ *engine.Engine, args string) engine.Value {
		got = args
		return engine.Int(1)
	})
	e.Run("/load -q "+filepath.Join(libDir, "stdlib.tf"), engine.Source{})
	e.Run("/lua return 2", typed)
	if got != "return 2" || len(h.shown) != 0 {
		t.Errorf("the application got %q; shown %q", got, h.shown)
	}
}
