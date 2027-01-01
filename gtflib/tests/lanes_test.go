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

var (
	typed     = engine.Source{Channel: perm.Typed, Typed: true}
	admin     = engine.Source{Channel: perm.AdminFile}
	untrusted = engine.Source{Channel: perm.Server}
)

// library is an engine with every file of the library loaded by the given
// command line. It does not change directory.
func library(t *testing.T, lib, load string, as engine.Source) (*engine.Engine, *host) {
	t.Helper()
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(lib))
	files, err := filepath.Glob(filepath.Join(lib, "*.tf"))
	if err != nil || len(files) == 0 {
		t.Fatal("no library files", err)
	}
	e.Run(load+" "+filepath.Join(lib, "stdlib.tf"), as)
	for _, f := range files {
		e.Run("/require -q "+filepath.Base(f), as)
	}
	e.SetWorld("w")
	return e, h
}

// said runs a script and returns what it showed.
func said(e *engine.Engine, h *host, script string, as engine.Source) []string {
	h.shown = nil
	e.Run(script, as)
	e.RunDue()
	return h.shown
}

// LIB-06: what a trigger hands a library command is data. The commands listed
// as evaluators are the ones documented to run or evaluate their arguments.
func TestArgumentsAreData(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	evaluates := map[string]bool{"expr": true, "math": true, "not": true, "for": true, "mapcar": true, "maplist": true, "qtf": true}
	payloads := []string{
		`x%;/set pwned=1`, `$(/set pwned=1)`, `$[pwned:=1]`, `");pwned:=1;strcat("`, `"),(pwned:=1),("`, `1) | (pwned:=1`,
		`a\%;/set pwned=1`, `'%;/set pwned=1%;'`, `1+(pwned:=1)`, `pwned:=1`, `-w$[pwned:=1] a`, `-l $[pwned:=1]`,
		`a $[pwned:=1] $(/set pwned=1)`, `w $[pwned:=1]`, `1 $[pwned:=1]`, `x y $(/set pwned=1)`, `1 2 $[pwned:=1]`,
		`} %;/set pwned=1%; {`, `$[pwned:=1]=1`, `a=$(/set pwned=1)`, `"$(/set pwned=1)"`,
	}
	const trigger = `/def -i -p999 -mregexp -t"^PAY (.*)$$" zzpay = `
	ran := func(e *engine.Engine, h *host, line string) bool {
		e.ProcessLine(engine.Line{World: "w", Text: "PAY " + line})
		e.RunDue()
		// A payload given to /mecho leaves tracing on, which would add lines.
		e.Run("/set mecho=off", typed)
		got := said(e, h, `/test echo(var_exists("pwned"))`, typed)
		if len(got) == 1 && got[0] == "0" {
			return false
		}
		e.Run("/unset pwned", typed)
		return true
	}

	e, h := library(t, lib, "/load -q", typed)
	e.Run(trigger+"/eval %%{P1}", typed)
	if !ran(e, h, "/set pwned=1") {
		t.Fatal("the harness does not notice a payload that runs")
	}
	names := said(e, h, `/test echo(list_join(names("macro"), " "))`, typed)
	for _, name := range strings.Fields(strings.Join(names, " ")) {
		if evaluates[name] || strings.HasPrefix(name, "gtf__") || strings.HasPrefix(name, "~") && name != "~listalias" {
			continue
		}
		e, h := library(t, lib, "/load -q", typed)
		e.Run(trigger+"/"+name+" %%{P1}", typed)
		for _, p := range payloads {
			if ran(e, h, p) {
				t.Errorf("/%s ran %s", name, p)
			}
		}
	}
}

// LIB-06: names that reach a definition's body stay text when it runs.
func TestStoredNamesAreData(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	e, h := library(t, lib, "/load -q", typed)
	e.Run("/set h=x$$[pwned:=1]", typed)
	e.Run(`/addworld %{h} host 1%; /retry %{h} 1%; /alias %{h} /echo body`, typed)
	e.Run(`/trigger -hCONFAIL %{h} failed%; /trigger -hSEND %{h} word`, typed)
	e.Run("/retry %{h} $$[pwned:=1]", typed)
	got := said(e, h, `/test echo(var_exists("pwned"))`, typed)
	if len(got) != 1 || got[0] != "0" {
		t.Errorf("a name ran as script: %q", got)
	}
}

// LIB-06: a lower lane and a jail get no more through a library command than
// they have.
func TestLowerLaneGainsNothing(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	e, h := library(t, lib, "/load -q -lib gtflib", admin)
	for _, cmd := range []string{
		"/psh echo hi", "/getfile_raw f", "/writefile f", "/readfile /etc/hosts",
		"/qsh echo hi", "/qfile /etc/hosts", "/savedef f",
		"/showme hi", "/at 0 /sys echo hi", "/runtime /sys echo hi", "/mapcar /sys a",
	} {
		h.sent, h.ops = nil, nil
		got := said(e, h, cmd, untrusted)
		if len(h.sent) != 0 || len(h.ops) != 0 {
			t.Errorf("%s from a lower lane: sent %q, ops %v", cmd, h.sent, h.ops)
		}
		t.Log(cmd, got)
	}
	// A jail without the send permission cannot send through the library.
	// Only a -lib library's macros are visible to a jail at all.
	h = &host{}
	e = engine.New(h, engine.WithLibDirs(lib))
	for _, f := range []string{"stdlib.tf", "quoter.tf", "map.tf"} {
		e.Run("/load -q -lib gtflib "+filepath.Join(lib, f), typed)
	}
	e.SetWorld("w")
	if err := os.WriteFile("j.tf", []byte("/qworld\n/_map_send x\n/dopath n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.sent = nil
	got := said(e, h, "/load -q -jail j.tf", typed)
	if len(h.sent) != 0 {
		t.Errorf("jail sent %q", h.sent)
	}
	if !strings.Contains(strings.Join(got, "\n"), `needs the "send" permission`) {
		t.Errorf("the jail was not refused: %q", got)
	}
}

// adminLib is the file system as a deployment sees it: the library's folder is
// the administrator's, everything else the user's.
type adminLib struct{ lib string }

type opened struct {
	*os.File
	n perm.Node
}

func (o opened) Stat() (perm.Node, error) { return o.n, nil }

func (a adminLib) Lstat(p string) (perm.Node, error) {
	i, err := os.Lstat(p)
	if err != nil {
		return perm.Node{}, err
	}
	n := perm.Node{Dir: i.IsDir(), Writers: perm.RankUser}
	if i.Mode()&os.ModeSymlink != 0 {
		n.Link, err = os.Readlink(p)
	}
	if p == "/" || strings.HasPrefix(a.lib, p) || strings.HasPrefix(p, a.lib) {
		n.Writers = perm.RankSystem
	}
	return n, err
}

func (a adminLib) Open(p string) (perm.File, error) {
	n, err := a.Lstat(p)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	return opened{f, n}, nil
}

// Under hook protection (LANE-51, LANE-69) every command still works for the
// user, a user may replace one for their own use, and the library's own calls
// keep reaching the library's.
func TestProtectedLibrary(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for _, level := range []string{"hook", "lock"} {
		now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
		h := &host{}
		pol := perm.New()
		pol.FS = adminLib{lib}
		e := engine.New(h, engine.WithPolicy(pol), engine.WithLibDirs(lib), engine.WithClock(func() time.Time { return now }))
		load := "/load -o -q -lib gtflib -protect " + level + ":user "
		e.Run(load+filepath.Join(lib, "stdlib.tf"), admin)
		files, _ := filepath.Glob(filepath.Join(lib, "*.tf"))
		for _, f := range files {
			e.Run(load+filepath.Base(f), admin)
		}
		e.SetWorld("w")
		if level == "lock" {
			h.shown = nil
			e.Run("/def world = /echo mine", typed)
			if len(h.shown) != 1 || !strings.Contains(h.shown[0], "protected") {
				t.Errorf("lock: /def world: %q", h.shown)
			}
			// What a command remembers for itself is the caller's, not the
			// library's. Variables with a value from loading (ticksize, ...)
			// are locked with it, which is why hook is preferred (LANE-69).
			for _, cmd := range []string{
				"/status_save s", "/status_restore s", "/retry w1 5", "/retry_off",
				"/addworld w1 h 1", "/alias q /echo x", "/push a", "/watch al",
			} {
				h.shown = nil
				e.Run(cmd, typed)
				if got := strings.Join(h.shown, " ~ "); strings.Contains(got, "denied") {
					t.Error("lock: ", cmd, ": ", got)
				}
			}
			continue
		}
		for _, cmd := range []string{
			"/push a", "/pop", "/enqueue a", "/dequeue", "/color_off", "/color_on", "/speedwalk", "/speedwalk", "/mark", "/map n", "/savepath zz", "/unpath", "/unmark",
			"/alias q /echo x", "/alias", "/unalias q", "/alias q /echo y", "/purgealias", "/tick", "/tickoff", "/tickset 30", "/status_save s", "/status_restore s", "/clock off", "/status_defaults",
			"/trig a = b", "/hilite zz", "/nohilite zz", "/listhilite", "/addworld w1 h 1", "/retry w1 5", "/retry_off", "/watch al", "/watch off al", "/hilite_page", "/nohilite_page",
			"/snoop w1", "/complete_variable %%TINY", "/complete_input_history x", "/set borg=1", "/gag x", "/ungag x", "/def mine = 1", "/savedef f", "/purgedef mine",
			"/textencode a b", "/bind ^Xy = /echo b", "/def key_f1 = /echo f1", "/def world = /echo mine", "/world w1", "/purgeworld w1",
			"/keyboard_style emacs", "/limit zz", "/unlimit", "/relog f", "/reload_kbstyle", "/toggle zz", "/for i 1 2 /echo %%i", "/def -t'p' -ag prompt", "/getfile_raw gf", "/repeat -5 1 /echo x",
			"/addworld u h 1", "/trigger -hCONNECT u", "/addworld -Ttelnet tn h 1", "/trigger -hCONNECT tn", "/trigger -hLOGIN tn",
		} {
			h.shown = nil
			e.Run(cmd, typed)
			e.RunDue()
			s := strings.Join(h.shown, " ~ ")
			if strings.Contains(s, "permission") || strings.Contains(s, "protected") || strings.Contains(s, "denied") || strings.Contains(s, "locked") {
				t.Error(cmd, ": ", s)
			}
		}

		// What the commands left behind runs: an alias, the ticker, speedwalk.
		h.shown, h.sent = nil, nil
		e.Run("/alias hi /send yo", typed)
		e.Run("/mark", typed)
		e.Run("/speedwalk", typed)
		e.Run("/tickset 30", typed)
		e.Run("/tickon", typed)
		e.Type("hi")
		e.Type("2n")
		now = now.Add(31 * time.Second)
		e.RunDue()
		e.Run("/path", typed)
		same(t, "sent", h.sent, []string{"yo", "n", "n"})
		for _, l := range h.shown {
			if strings.Contains(l, "no such") || strings.Contains(l, "denied") {
				t.Error(l)
			}
		}
		t.Log(h.shown)

		// The user's own /echo serves the user's lines only.
		h.shown = nil
		e.Run("/def echo = /test echo(\"mine\")", typed)
		e.Run("/echo x", typed)
		e.Run("/path", typed)
		same(t, "replaced /echo", h.shown, []string{"mine", "% Path:  n n"})
	}
}
