// Hooks are fired here, since the engine compiles a body only when it runs, and
// each file is loaded alone on an engine that has nothing else.
package gtflibtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// bare is an engine with the library on its path and nothing loaded.
func bare(t *testing.T) (*engine.Engine, *host) {
	t.Helper()
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(lib), engine.WithClock(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) }))
	return e, h
}

func complaints(t *testing.T, when string, lines []string) {
	t.Helper()
	for _, l := range lines {
		if strings.HasPrefix(l, "% ") {
			t.Errorf("%s: %s", when, l)
		}
	}
}

func TestEachFileAlone(t *testing.T) {
	files, err := filepath.Glob("../*.tf")
	if err != nil || len(files) == 0 {
		t.Fatal("no library files", err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		if name == "savehist.tf" {
			continue // it only says it was removed
		}
		path, _ := filepath.Abs(f)
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			e, h := bare(t)
			e.Run("/load -q "+path, engine.Source{})
			complaints(t, "loading", h.shown)
		})
	}
}

// ACT-10 to ACT-13: the queue of worlds with unseen lines.
func TestActivityHooks(t *testing.T) {
	e, h, _ := start(t)
	fire := func(name, world string) {
		e.FireHook(engine.HookEvent{Name: name, World: world, Args: []string{world}})
	}
	for _, w := range []string{"a", "b", "a", "rwho"} {
		fire("BGTEXT", w)
	}
	same(t, "queue", strings.Fields(e.Var("active_worlds")), []string{"a", "b"})
	fire("WORLD", "a")
	same(t, "after going to a", strings.Fields(e.Var("active_worlds")), []string{"b"})
	fire("WORLD", "b")
	same(t, "previous", strings.Fields(e.Var("prev_worlds")), []string{"a"})
	complaints(t, "activity hooks", h.shown)
}

// Every hook the library installs runs without a warning (LIB-07).
func TestEveryHookIsQuiet(t *testing.T) {
	e, h, _ := start(t)
	h.worlds = []engine.WorldDef{{Name: "w", Type: "telnet", Character: "bob", Password: "sec"}, {Name: "u"}}
	e.Type("/retry w 1")
	h.shown = nil
	for _, c := range []struct {
		name, world string
		args        []string
	}{
		{"WORLD", "w", []string{"w"}}, {"CONNECT", "w", []string{"w"}}, {"LOGIN", "w", []string{"w"}},
		{"PROMPT", "w", []string{"login: "}}, {"PROMPT", "w", []string{"Password: "}},
		{"BGTEXT", "u", []string{"u"}}, {"CONNECT", "u", []string{"u"}}, {"PROMPT", "u", []string{"Name? "}},
		{"CONFAIL", "w", []string{"w", "refused"}}, {"PROXY", "w", []string{"w"}},
	} {
		e.FireHook(engine.HookEvent{Name: c.name, World: c.world, Args: c.args})
	}
	e.Type("help")
	for _, l := range h.shown {
		if strings.Contains(l, "Warning") || strings.Contains(l, "error") || strings.Contains(l, "no such") {
			t.Errorf("hook: %s", l)
		}
	}
}

// Stacks and queues work on a variable of any name, the library's own included.
func TestPopAnyName(t *testing.T) {
	e, h, _ := start(t)
	for _, name := range []string{"_name", "_value", "_word", "stack"} {
		h.shown = nil
		e.Run("/set "+name+"=%; /push b "+name+"%; /push a "+name+"%; /echo $(/pop "+name+") $(/pop "+name+") [$(/pop "+name+")]", engine.Source{})
		same(t, name, h.shown, []string{"a b []"})
	}
}

// WLD-31, WLD-32 with a name a glob would misread.
func TestRetryOddName(t *testing.T) {
	e, h, _ := start(t)
	h.worlds = []engine.WorldDef{{Name: "x[1]"}}
	e.Type("/retry x[1] 1")
	e.Type("/retry_off x[1]")
	for _, name := range []string{"~retry_fail_x[1]", "~retry_succ_x[1]"} {
		if _, ok := e.Definition(name); ok {
			t.Errorf("%s is left", name)
		}
	}
}

// Loading relog.tf leaves grep.tf's commands alone.
func TestDependenciesKeepCommands(t *testing.T) {
	e, h, _ := start(t, "grep.tf")
	before, _ := e.Definition("grep")
	e.Run("/require -q relog.tf", engine.Source{})
	after, _ := e.Definition("grep")
	if before.Body != after.Body {
		t.Errorf("grep was replaced: %q", after.Body)
	}
	complaints(t, "loading", h.shown)
}

// Loaded as a library, the helpers are hidden from a lower lane, and the
// library's commands still work for it. gtf_private=0 leaves the helpers
// visible, and gtf_private=1 hides them without -lib.
func TestHelpersArePrivate(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	const hidden, seen = "% gtf__quoted: no such function", "a"
	admin, lower := engine.Source{Channel: perm.AdminFile}, engine.Source{Channel: perm.Server}
	user := engine.Source{Channel: perm.Typed, Typed: true}
	for _, c := range []struct{ name, set, load, want string }{
		{"library", "", "/load -q -lib gtflib ", hidden},
		{"library, off", "/set gtf_private=0", "/load -q -lib gtflib ", seen},
		{"plain", "", "/load -q ", seen},
		{"plain, on", "/set gtf_private=1", "/load -q ", hidden},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, h := bare(t)
			e.Run("/allow untrusted define hook eval var.write", admin)
			if c.set != "" {
				e.Run(c.set, user)
			}
			e.Run(c.load+filepath.Join(lib, "stdlib.tf"), user)
			complaints(t, "loading", h.shown)
			h.shown = nil
			e.Run("/test echo(gtf__quoted(\"a\"))", lower)
			same(t, "helper from a lower lane", h.shown, []string{c.want})
			if c.load != "/load -q -lib gtflib " {
				return // a lower lane reaches only a library's macros
			}
			h.shown = nil
			for _, cmd := range []string{"/enqueue a", "/dequeue", "/push b", "/pop", "/color_on red",
				"/textencode a b", "/split a=b", "/for i 1 2 /echo i=%i", "/purgedef zz*"} {
				e.Run(cmd, lower)
			}
			for _, l := range h.shown {
				if strings.Contains(l, "no such") || strings.Contains(l, "(private)") {
					t.Error(l)
				}
			}
		})
	}
}

// TOL-04: input history line n.
func TestGetline(t *testing.T) {
	e, k := typing(t, "tools.tf")
	e.Run("/recordline -i aaa%; /recordline -i bbb%; /recordline -i ccc%; /getline 2", engine.Source{})
	same(t, "input", []string{k.line()}, []string{"bbb|"})
}
