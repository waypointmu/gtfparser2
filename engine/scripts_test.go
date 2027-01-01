package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

func scriptEngine(t *testing.T, script string) (*engine.Engine, *host, *vfs.Mem) {
	t.Helper()
	mem := vfs.NewMem(map[string]string{"/a.tf": script})
	h := &host{}
	e := engine.New(h, engine.WithFS(mem))
	run(t, e, "/load -q /a.tf")
	return e, h, mem
}

func said(h *host) string {
	s := strings.Join(append(append([]string{}, h.out...), h.warn...), "\n")
	h.out, h.warn = nil, nil
	return s
}

// DBG-50 to DBG-53.
func TestScriptControl(t *testing.T) {
	e, h, mem := scriptEngine(t, "/def -h\"SEND zz\" m = /echo ran\n/repeat -3600 1 /echo tick\n")
	said(h)
	run(t, e, "/script list")
	if s := said(h); !strings.Contains(s, "/a.tf: lane user, running, 1 macros, 0 triggers, 1 hooks, 0 keys, 1 timers") {
		t.Errorf("list: %s", s)
	}
	run(t, e, "/script stop /a.tf")
	run(t, e, "/trigger -hSEND zz")
	if s := said(h); strings.Contains(s, "ran") {
		t.Errorf("stopped hook ran: %s", s)
	}
	if _, ok := e.NextDue(); ok {
		t.Error("stopped timer is due")
	}
	run(t, e, "/script resume /a.tf")
	run(t, e, "/trigger -hSEND zz")
	if s := said(h); !strings.Contains(s, "ran") {
		t.Errorf("resumed hook: %s", s)
	}
	if _, ok := e.NextDue(); !ok {
		t.Error("resumed timer is not due")
	}
	mem.Put("/a.tf", "/def -h\"SEND zz\" m = /echo new body\n")
	run(t, e, "/script reload /a.tf")
	said(h)
	run(t, e, "/trigger -hSEND zz")
	if s := said(h); !strings.Contains(s, "new body") {
		t.Errorf("reloaded: %s", s)
	}
	if _, ok := e.NextDue(); ok {
		t.Error("reload kept the old timer")
	}
	run(t, e, "/script unload /a.tf")
	said(h)
	run(t, e, "/script list")
	if s := said(h); strings.Contains(s, "a.tf") {
		t.Errorf("unloaded: %s", s)
	}
}

// DBG-60, DBG-61.
func TestScriptBudget(t *testing.T) {
	e, h, _ := scriptEngine(t, "/def spin = /while (1) /test 1%; /done\n/def t = /repeat -100 1 /echo x\n")
	run(t, e, "/script budget /a.tf statements=100 timers=1")
	said(h)
	run(t, e, "/t")
	run(t, e, "/t")
	if s := said(h); !strings.Contains(s, "at its timers budget (1)") {
		t.Errorf("timers: %s", s)
	}
	for i := range 3 {
		run(t, e, "/spin")
		s := said(h)
		if !strings.Contains(s, "script /a.tf exceeded its statements budget (100)") {
			t.Fatalf("run %d: %s", i, s)
		}
		if disabled := strings.Contains(s, "disabled after 3"); disabled != (i == 2) {
			t.Errorf("run %d disabled %v: %s", i, disabled, s)
		}
	}
	run(t, e, "/script list")
	if s := said(h); !strings.Contains(s, "stopped") {
		t.Errorf("not stopped: %s", s)
	}
}

// DBG-70 to DBG-72.
func TestProfileCommand(t *testing.T) {
	e, h, _ := scriptEngine(t, "/def b = /test 1\n/def a = /b\n")
	run(t, e, "/profile on")
	run(t, e, "/a")
	run(t, e, "/profile off")
	run(t, e, "/a")
	said(h)
	run(t, e, "/test echo(strcat(map_get(list_get(profile_data(), 0), \"name\")))")
	run(t, e, "/profile report -s calls")
	s := said(h)
	for _, want := range []string{"macro", "script", "/a.tf"} {
		if !strings.Contains(s, want) {
			t.Errorf("report lacks %q: %s", want, s)
		}
	}
	if !strings.Contains(s, "       1 ") || strings.Contains(s, "       2 ") && !strings.Contains(s, "script") {
		t.Errorf("off still counts: %s", s)
	}
}

// DBG-54.
func TestSafeStart(t *testing.T) {
	mem := vfs.NewMem(map[string]string{"/sys.tf": "/echo system\n", "/u.tf": "/echo user\n"})
	h := &host{}
	e := engine.New(h, engine.WithFS(mem), engine.WithLocations(engine.Locations{
		UserFiles: []string{"/u.tf"}, SafeStart: true}))
	if err := e.LoadStartFiles("/sys.tf"); err != nil {
		t.Fatal(err)
	}
	said(h)
	run(t, e, "/script safe")
	if s := said(h); !strings.Contains(s, "not loaded: /u.tf") {
		t.Errorf("safe: %s", s)
	}
}

// Text written to a file system in memory is there for a /load later in the
// same macro, though the permission layer does the reading.
func TestSaveThenLoadInOneMacro(t *testing.T) {
	for _, wrap := range []struct {
		name string
		fs   func(*vfs.Mem) vfs.FS
	}{
		{"mem", func(m *vfs.Mem) vfs.FS { return m }},
		{"cache", func(m *vfs.Mem) vfs.FS { return vfs.NewCache(m) }},
		{"overlay", func(m *vfs.Mem) vfs.FS { return vfs.Overlay(m, vfs.NewMem(nil)) }},
	} {
		mem := vfs.NewMem(map[string]string{"/a.tf": `/def x = /echo X
/def y = /echo Y
/def go = /save /s.tf x%; /save -a /s.tf y%; /undef x y%; /load -q /s.tf%; /x%; /y
`})
		h := &host{}
		e := engine.New(h, engine.WithFS(wrap.fs(mem)))
		run(t, e, "/load -q /a.tf")
		said(h)
		run(t, e, "/go")
		if s := said(h); !strings.HasSuffix(s, "\nX\nY") {
			t.Errorf("%s: %q", wrap.name, s)
		}
	}
}
