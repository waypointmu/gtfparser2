package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type files map[string]string

func (f files) ReadFile(p string) ([]byte, error) {
	if s, ok := f[p]; ok {
		return []byte(s), nil
	}
	return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
}

// secFS says who can write each file: /adm only the system.
type secFS struct{ files files }

type secFile struct {
	io.Reader
	n perm.Node
}

func (secFile) Close() error               { return nil }
func (f secFile) Stat() (perm.Node, error) { return f.n, nil }

func (s secFS) Lstat(p string) (perm.Node, error) {
	n := perm.Node{Writers: perm.RankUser}
	if p == "/" || strings.HasPrefix(p, "/adm") {
		n.Writers = perm.RankSystem
	}
	if _, ok := s.files[p]; ok {
		return n, nil
	}
	n.Dir = true
	for name := range s.files {
		if strings.HasPrefix(name, strings.TrimSuffix(p, "/")+"/") {
			return n, nil
		}
	}
	return n, &fs.PathError{Op: "stat", Path: p, Err: fs.ErrNotExist}
}

func (s secFS) Open(p string) (perm.File, error) {
	n, err := s.Lstat(p)
	if err != nil {
		return nil, err
	}
	return secFile{strings.NewReader(s.files[p]), n}, nil
}

type sess struct {
	*testing.T
	a   *App
	out *strings.Builder
	f   files
}

func start(t *testing.T) *sess {
	t.Helper()
	out, f := &strings.Builder{}, files{}
	a, err := New(out, Options{Files: f, Worlds: []string{"alpha", "beta"}, Fake: true})
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	return &sess{t, a, out, f}
}

// run takes console lines and returns what they printed.
func (t *sess) run(lines ...string) string {
	t.out.Reset()
	for _, l := range lines {
		t.a.Command(l)
	}
	return t.out.String()
}

func (t *sess) load(path, text string) {
	t.Helper()
	t.f[path] = text
	if out := t.run(".load " + path); strings.Contains(out, "% ") && !strings.Contains(out, "Loading") {
		t.Log(out)
	}
}

// has checks that the parts appear in out in this order.
func (t *sess) has(out string, parts ...string) {
	t.Helper()
	rest := out
	for _, p := range parts {
		i := strings.Index(rest, p)
		if i < 0 {
			t.Errorf("missing %q (in order) in:\n%s", p, out)
			return
		}
		rest = rest[i+len(p):]
	}
}

func (t *sess) lacks(out string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(out, p) {
			t.Errorf("unexpected %q in:\n%s", p, out)
		}
	}
}

func (t *sess) paused() bool { return t.a.D.Paused() }

const fight = `/def -t"* attacks you" guard = \
    /let who=%1%; \
    /set hits=$[hits + 1]%; \
    /strike %{who}%; \
    /echo done %{who}
/def strike = \
    /let target=%1%; \
    /send kill %{target}%; \
    /set last=%{target}
`

func TestBreakpointsAndStepping(tt *testing.T) {
	t := start(tt)
	t.has(t.run(".break fight.tf:8"), "breakpoint 1 pending")
	t.f["fight.tf"] = fight
	t.has(t.run(".load fight.tf"), "breakpoint 1 now at line 8")
	out := t.run(".line alpha orc attacks you")
	t.has(out, "paused (breakpoint) at macro strike fight.tf:8 row 1", "/send kill %{target}")
	t.lacks(out, "send] kill", "done orc")
	t.has(t.run(".stack"), "#0 macro strike fight.tf:8", "#1 macro guard fight.tf:4", "[trigger in alpha]")
	t.has(t.run(".scopes"), "%1=orc", "tf-locals: target=orc")
	t.has(t.run(".scopes #1"), "%2=attacks", "tf-locals: who=orc")

	t.has(t.run(".step"), "resumed", "send] kill orc", "paused (step) at macro strike fight.tf:9")
	t.has(t.run(".finish"), "resumed", "paused (step) at macro guard fight.tf:5")
	t.has(t.run(".continue"), "resumed", "done orc")
	if t.paused() {
		t.Error("still paused")
	}

	// next does not enter the call.
	t.run(".delete 1", ".break fight.tf:4")
	t.has(t.run(".line alpha elf attacks you"), "paused (breakpoint) at macro guard fight.tf:4")
	out = t.run(".next")
	t.has(out, "send] kill elf", "paused (step) at macro guard fight.tf:5")
	t.lacks(out, "macro strike")
	t.run(".continue")
	// step enters it.
	t.run(".line alpha elf attacks you")
	t.has(t.run(".step"), "paused (step) at macro strike fight.tf:7")
	t.has(t.run(".abort"), "resumed")
}

func TestBreakpointKindsConditionsLogs(tt *testing.T) {
	t := start(tt)
	t.load("k.tf", "/def f = /echo a %1%; /echo b %1%; /echo c\n/def g = /f %1\n")
	// A line with several statements stops once, at the first; each is a step.
	t.has(t.run(".break k.tf:1", "/g 1"), "at macro f k.tf:1 row 0: /echo a %1")
	t.has(t.run(".step"), "a 1", "row 1: /echo b %1")
	t.has(t.run(".continue"), "b 1", "c")
	t.run(".delete 1")

	t.has(t.run(".break macro f", "/g 2"), "breakpoint 2 set", "paused (breakpoint) at macro f")
	t.run(".continue", ".delete 2")
	t.has(t.run(".break command echo", "/g 3"), "paused", "/echo a %1")
	t.run(".delete 3", ".continue")
	t.has(t.run(".break row f 2", "/g 4"), "row 2: /echo c")
	t.run(".delete 4", ".continue")

	t.run(".break macro f if {1} > 5")
	t.lacks(t.run("/g 1"), "paused")
	t.has(t.run("/g 9"), "paused")
	t.run(".continue", ".delete 5")

	t.run(".break macro f hit 3")
	t.lacks(t.run("/g 1", "/g 2"), "paused")
	t.has(t.run("/g 3"), "paused")
	t.run(".continue", ".delete 6")

	out := t.run(".break macro f log in f with %1", "/g 7")
	t.has(out, "log 7: in f with 7", "a 7")
	t.lacks(out, "paused")

	t.has(t.run(".delete 7", ".break macro f if nosuch(", "/g 1"), "condition:", "a 1")
}

// Macros a body defines are reached by name and row; a line of a file is for
// what the file's own text defines.
func TestPendingAcrossNestedDefAndReload(tt *testing.T) {
	t := start(tt)
	src := "/def outer = \\\n    /def inner = /echo one %%; /echo two\n\n; comment\n/def later = /echo l\n"
	t.run(".break n.tf:4", ".break row inner 1")
	t.f["n.tf"] = src
	// Line 5 is itself a statement of the file: it stops while loading.
	t.has(t.run(".load n.tf"), "breakpoint 1 now at line 5", "paused (breakpoint) at load n.tf:5")
	t.run(".continue")
	t.lacks(t.run("/outer"), "paused")
	t.has(t.run("/inner"), "one", "paused (breakpoint) at macro inner", "/echo two")
	t.run(".continue", ".delete 2")
	// Breakpoints by file and line survive an unload and a new load.
	t.has(t.run(".unload n.tf"), "unloaded n.tf")
	t.has(t.run(".load n.tf"), "paused (breakpoint) at load n.tf:5")
}

func TestEvalLeavesStateAndRunsNoEvents(tt *testing.T) {
	t := start(tt)
	t.load("e.tf", "/def side = /echo side%; /return 1\n"+
		"/def f = /let x=1%; /test 0%; /echo st %?%; /echo x is %x %; /echo done\n")
	t.run(".break row f 1", ".break macro side", "/f")
	t.has(t.run(".eval x + 1"), "= 2")
	// Neither a breakpoint nor a changed %?.
	out := t.run(".eval side()")
	t.has(out, "side", "= 1")
	t.lacks(out, "paused")
	t.has(t.run(".eval x := 41"), "= 41")
	t.has(t.run(".scopes"), "x=41")
	t.has(t.run(".eval nosuchfn()"), "no such function")
	t.has(t.run(".eval )("), "dbg:")
	t.has(t.run(".exec /while (1) %; /done", ".stack"), "max_instr", "macro f")
	t.has(t.run(".continue"), "st 0", "x is 41", "done")
	// Top level, when nothing is paused.
	t.has(t.run(".eval 2 * 21"), "= 42")
}

func TestLinesAndTimersDuringPause(tt *testing.T) {
	t := start(tt)
	t.load("p.tf", "/def -t\"hit *\" h = /set n=$[n+1]%; /echo n=%n %P0%; /send ok %2\n"+
		"/def -t\"gagme\" -ag gg = /echo gg ran\n"+
		"/repeat -1 i /echo tick\n")
	t.run(".break macro h")
	out := t.run(".line alpha hit 1")
	t.has(out, "paused (breakpoint)", "[alpha world] hit 1", "held line \"hit 1\"")
	out = t.run(".line alpha gagme", ".line beta hit 2", "look", ".tick 10s", ".tick 10s")
	t.has(out, "[alpha world] gagme", "held line \"gagme\"", "[beta world] hit 2", "held input \"look\"")
	t.lacks(out, "tick\n", "gg ran", "send]")
	if _, due := t.a.E.NextDue(); due {
		t.Error("a timer is due during a pause")
	}
	t.has(t.run(".tasks"), "run paused", "run held", "repeat waiting")
	t.run(".delete 1")
	out = t.run(".continue")
	// In order; the shown lines are not shown again, gag not applied to screen.
	t.has(out, "n=1", "send] ok 1", "gg ran", "n=2", "send] ok 2", "send] look")
	t.lacks(out, "world] hit", "world] gagme")
	// The repeating timer ran once for the whole pause, then goes on.
	if n := strings.Count(out+t.run(".tick 0s"), "out] tick"); n != 1 {
		t.Errorf("ticks after resume: %d\n%s", n, out)
	}
}

func TestBoundedHeldLines(tt *testing.T) {
	t := start(tt)
	t.load("p.tf", "/def -t\"*\" h = /set n=$[n+1]\n")
	t.run(".break macro h", ".line alpha 0")
	t.run(".delete 1")
	dropped := 0
	for i := 0; i < 10050; i++ {
		t.a.E.Submit(engine.Work{Line: &engine.Line{World: "alpha", Text: "x"}, Done: func(o engine.Outcome) {
			if o.Aborted == engine.Dropped {
				dropped++
			}
		}})
	}
	if dropped != 50 || t.a.D.Dropped() != 50 {
		t.Errorf("dropped %d, %d", dropped, t.a.D.Dropped())
	}
}

func TestEveryPauseResumesOnce(tt *testing.T) {
	ends := map[string]func(t *sess){
		"continue":  func(t *sess) { t.run(".continue") },
		"step":      func(t *sess) { t.run(".step", ".continue") },
		"abort":     func(t *sess) { t.run(".abort") },
		"stopall":   func(t *sess) { t.run(".stopall") },
		"interrupt": func(t *sess) { t.run(".interrupt") },
		"stoprun":   func(t *sess) { t.run(".stoprun " + itoa(t.a.D.Tasks()[0].ID)) },
		"detach":    func(t *sess) { t.run(".detach") },
	}
	for name, end := range ends {
		t := start(tt)
		t.load("s.tf", "/def f = /let l=in%; /echo one%; /echo two\n/set l=out\n")
		resumed := 0
		t.run(".break row f 1")
		t.out.Reset()
		t.a.Command("/f")
		if !t.paused() {
			t.Fatalf("%s: not paused:\n%s", name, t.out)
		}
		t.out.Reset()
		d := t.a.D
		end(t)
		resumed = strings.Count(t.out.String(), "dbg: resumed")
		want := 1
		if name == "step" {
			want = 2
		}
		if resumed != want {
			t.Errorf("%s: resumed %d times", name, resumed)
		}
		if name == "detach" {
			t.a.Pump()
		}
		if d.Paused() {
			t.Errorf("%s: still paused", name)
		}
		if v := t.a.E.Var("l"); v != "out" {
			t.Errorf("%s: l = %q", name, v)
		}
		if s := t.a.E.Pump(engine.Slice{}); s != engine.PumpIdle {
			t.Errorf("%s: state %d", name, s)
		}
		wantOut := name == "continue" || name == "step" || name == "detach"
		if got := strings.Contains(t.out.String(), "two"); got != wantOut {
			t.Errorf("%s: statement after ran = %v\n%s", name, got, t.out)
		}
	}
}

func TestPauseRequest(tt *testing.T) {
	t := start(tt)
	t.load("l.tf", "/def spin = /set i=0%; /while (i < 3) /set i=$[i+1]%; /done\n")
	// Asked with nothing running: the next run stops at its first statement.
	t.has(t.run(".pause", "/spin"), "paused (pause)")
	t.has(t.run(".step"), "paused (step)", "/set i=0")
	t.has(t.run(".continue"), "resumed")
	// Asked from another goroutine while running.
	t.run("/set max_instr=0", "/def endless = /while (1) /set k=$[k+1]%; /done")
	go func() { time.Sleep(20 * time.Millisecond); t.a.D.Pause() }()
	t.has(t.run("/endless"), "paused (pause)")
	t.has(t.run(".abort"), "resumed")
}

func TestWouldPause(tt *testing.T) {
	t := start(tt)
	t.load("w.tf", `/def target = /echo in target
/def -h"SEND nothing" onsend = /target
/def via_hook = /trigger -hSEND nothing
/def via_quote = /quote -S /echo `+"`/target"+`
/def -E"target() | 1" -t"cond" cond_trig = /echo c
/def normal = /target
`)
	t.a.E.RegisterFunction("callback", func(e *engine.Engine, _ []lang.Value) (lang.Value, error) {
		return e.Run("/target", engine.Typed), nil
	})
	t.run(".break macro target")
	for _, c := range []string{"/via_hook", "/via_quote", "/test callback()", ".line alpha cond"} {
		out := t.run(c)
		t.has(out, "would pause at macro target")
		if t.paused() {
			t.Fatalf("%s paused:\n%s", c, out)
		}
	}
	// A direct, synchronous call.
	t.out.Reset()
	t.a.E.Type("/target")
	t.has(t.out.String(), "would pause", "synchronous call", "in target")
	// The same code through the queue does stop.
	t.has(t.run("/normal"), "paused (breakpoint) at macro target")
	// While paused, a direct call runs apart from the paused run.
	t.out.Reset()
	t.a.E.Type("/target")
	t.has(t.out.String(), "would pause", "another run is paused", "in target")
	t.has(t.run(".stack"), "#0 macro target", "#1 macro normal")
	t.run(".continue")
}

func TestAsyncContinuationAndNestedCalls(tt *testing.T) {
	t := start(tt)
	t.load("a.tf", "/def w = /let v=kept%; /await op_sleep(1)%; /echo after %v%; /echo end\n"+
		"/def rec = /if ({1} > 0) /rec $[{1}-1]%; /endif%; /echo lvl %1\n")
	t.run(".break macro w", "/w")
	// next over /await lands after it, once the wait has ended.
	t.has(t.run(".next"), "paused (step)", "/await op_sleep(1)")
	out := t.run(".next")
	t.lacks(out, "after kept")
	t.has(t.run(".tasks"), "wait waiting")
	t.has(t.run(".tick 2s"), "paused (step) at macro w a.tf:1", "/echo after %v")
	t.has(t.run(".scopes"), "v=kept")
	t.has(t.run(".continue"), "after kept", "end")

	// Stop a task that waits.
	t.run(".delete 1", "/w")
	if len(t.a.D.Tasks()) != 1 {
		t_fatal(tt, t)
	}
	id := t.a.D.Tasks()[0].ID
	if err := t.a.D.Kill(id); err != nil {
		t.Fatal(err)
	}
	t.lacks(t.run(".tick 5s"), "after kept")

	t.run(".break a.tf:2 if {1} == 0", "/rec 3")
	stack := t.run(".stack")
	t.has(stack, "#0 macro rec", "args=0", "args=1", "args=2", "#3 macro rec", "args=3")
	t.has(t.run(".finish"), "lvl 0", "paused (step)", "/echo lvl %1")
	t.has(t.run(".scopes"), "%1=1")
	t.run(".continue")
}

func TestKillAndUnload(tt *testing.T) {
	t := start(tt)
	src := "/def f = /echo first%; /echo second\n/repeat -10 i /echo tick\n/def -t\"x\" tx = /f\n"
	t.load("u.tf", src)
	t.has(t.run(".scripts"), "u.tf lane=user macros=2 triggers=1", "timers=1")
	t.has(t.run(".tasks"), "repeat waiting")
	id := t.a.D.Tasks()[0].ID
	t.run(".kill "+itoa(id), ".kill 999")
	if len(t.a.D.Tasks()) != 0 {
		t.Error("not killed")
	}
	// Unload while paused: the run finishes, what it owned is gone.
	t.run(".break row f 1", "/f")
	t.has(t.run(".unload u.tf"), "unloaded u.tf")
	if !t.paused() {
		t.Fatal("unload ended the pause")
	}
	t.has(t.run(".continue"), "second")
	t.has(t.run("/f"), "no such command")
	// With stop, the run ends.
	t.run(".load u.tf", "/f")
	out := t.run(".unload u.tf stop")
	t.has(out, "resumed")
	t.lacks(out, "second")
	if t.paused() {
		t.Error("paused")
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestVariablesPerWorldAndContainers(tt *testing.T) {
	t := start(tt)
	t.load("v.tf", "/set -walpha hp=10\n/set -wbeta hp=20\n/set plain=x\n"+
		"/test m := map_new(\"a\", 1, \"b\", list_new(5, 6, 7))\n"+
		"/def f = /echo hp %hp%; /echo end\n")
	t.has(t.run(".vars"), "(map)", "plain=x")
	t.has(t.run(".vars alpha"), "hp=10")
	t.has(t.run(".vars beta"), "hp=20")
	t.has(t.run(".show global m"), "map[2]", "a=1", "b=list[3]")
	t.has(t.run(".show global m b"), "list[3] 0=5 1=6 2=7")
	t.has(t.run(".set world beta hp 25", ".vars beta"), "hp=25")
	t.run(".break row f 1", ".world beta", "/f")
	t.has(t.run(".scopes"), "tf-world: hp=25")
	t.has(t.run(".eval hp"), "= 25")
	t.has(t.run(".set global plain changed", ".eval plain"), "= changed")
	t.has(t.run(".continue"), "end")
	if p, err := t.a.D.Children(lang.Global("m"), []string{"b"}, 1, 1); err != nil || !p.Cut || p.Items[0].Value != "6" {
		t.Errorf("page %+v %v", p, err)
	}
}

func TestTraceAndProfile(tt *testing.T) {
	t := start(tt)
	t.load("t.tf", "/def leaf = /result 2 * {1}\n/def top = /test leaf(4)%; /leaf 5\n/def -t\"go\" tg = /top\n")
	out := t.run(".trace macro,command,match", ".profile on", ".line alpha go", ".line alpha no")
	t.has(out, `trace match tg on "go"`, "trace call tg(go)", "trace command top", "trace call leaf(4)", `trace return leaf = "8"`,
		"trace call leaf(5)", `trace return top`, "trace return tg")
	t.has(t.run(".trace off", ".profile show"), "macro leaf calls=2", "macro tg calls=1", "macro top calls=1", "pattern tg tries=1 matches=1")
	t.lacks(t.run("/top"), "trace")
	t.run(".profile off")

	// Time, with a clock that moves inside the run; a pause is not counted.
	t.a.E.RegisterFunction("spend", func(*engine.Engine, []lang.Value) (lang.Value, error) {
		t.a.fake = t.a.fake.Add(time.Second)
		return engine.Int(1), nil
	})
	t.run("/def in = /test spend()", "/def out = /test spend()%; /in%; /echo x", ".profile on", ".break row out 2", "/out")
	t.a.fake = t.a.fake.Add(time.Hour)
	t.run(".continue")
	p := t.a.D.Profile()
	got := map[string][2]time.Duration{}
	for _, r := range p.Macros {
		got[r.Name] = [2]time.Duration{r.Total, r.Own}
	}
	if got["out"] != [2]time.Duration{2 * time.Second, time.Second} || got["in"] != [2]time.Duration{time.Second, time.Second} {
		t.Errorf("profile %v", got)
	}
}

const adminFile = `/def secret_admin = /let pw=hush%%; /echo admin %1%%; /trigger userpart now
/def -t"adm" admtrig = /let a=adminlocal%%; /userpart
/set admvalue=topsecret
/def hidden = /echo hidden
/protect -l private hidden
/protect -l lock secret_admin
`

func lanesSetup(tt *testing.T) *sess {
	t := start(tt)
	// Lanes come from who can write a file, so the policy needs to see that.
	t.a.E.Policy().FS = secFS{t.f}
	t.f["/adm/adm.tf"] = strings.ReplaceAll(adminFile, "%%", "%")
	if err := t.a.LoadAs("admin", "/adm/adm.tf"); err != nil {
		t.Fatal(err)
	}
	t.load("/usr.tf", "/def -t\"userpart now\" userpart = /let u=mine%; /echo user part%; /echo more\n/def mine = /secret_admin zz\n")
	return t
}

func TestLanes(tt *testing.T) {
	t := lanesSetup(tt)
	t.has(t.run(".break /adm/adm.tf:1", ".break macro secret_admin", ".break macro userpart"), "breakpoint 1 pending")
	out := t.run("/mine")
	t.has(out, "admin zz", "paused (breakpoint) at macro userpart")
	stack := t.run(".stack")
	t.has(stack, "macro userpart /usr.tf:1", "macro secret_admin (admin, not shown)", "macro mine /usr.tf:2")
	t.lacks(stack, "hush", "zz |", "adm.tf")
	t.has(t.run(".scopes #1"), "above the viewer's lane")
	t.has(t.run(".eval #1 pw"), "above the viewer's lane")
	// The admin frame's local does not reach an evaluation below it.
	t.lacks(t.run(".eval pw"), "hush")
	t.lacks(t.run(".eval admvalue"), "topsecret")
	t.lacks(t.run(".set global admvalue mine", ".eval admvalue"), "= mine")
	if v := t.a.E.Var("admvalue"); v != "topsecret" {
		t.Errorf("admvalue = %q", v)
	}
	vars := t.run(".vars")
	t.has(vars, "admvalue (admin, not shown)")
	t.lacks(vars, "topsecret")
	defs := t.run(".defs")
	t.has(defs, "secret_admin (admin, not shown)", "userpart")
	t.lacks(defs, "hidden", "hush")
	t.has(t.run(".source /adm/adm.tf"), "above the viewer's lane")
	t.has(t.run(".unload /adm/adm.tf"), "higher lane")
	t.run(".continue")

	// Trace and profile say nothing of what is inside the admin's code.
	t.run(".delete 1", ".delete 2", ".delete 3", ".trace macro,command,statement,match", ".profile on")
	out = t.run("/mine", ".line alpha adm", ".profile show", ".trace off", ".profile off")
	t.has(out, "trace call mine", "admin zz")
	t.lacks(out, "trace call secret_admin", "trace call admtrig", "trace match admtrig", "macro secret_admin",
		"pattern admtrig", "/let pw", "topsecret", "trace command lane", "trace command trigger")

	// Stepping runs through admin code as one step.
	t.run(".break /usr.tf:2")
	t.has(t.run("/mine"), "at macro mine /usr.tf:2")
	out = t.run(".step")
	t.has(out, "admin zz", "paused (step) at macro userpart")
	t.run(".continue")
}

func TestAdminViewerSeesAll(tt *testing.T) {
	t := lanesSetup(tt)
	t.has(t.run(".detach", ".attach admin", ".break /adm/adm.tf:1", "/mine"), "attached as admin", "at macro secret_admin /adm/adm.tf:1")
	t.has(t.run(".source /adm/adm.tf"), "secret_admin")
	t.has(t.run(".continue"), "admin zz")
}

func TestWithoutRulesAUserSeesSystemCode(tt *testing.T) {
	t := start(tt)
	t.f["sys.tf"] = "/def lib = /echo from lib\n"
	if err := t.a.LoadAs("system", "sys.tf"); err != nil {
		t.Fatal(err)
	}
	t.has(t.run(".break sys.tf:1", "/lib"), "at macro lib sys.tf:1")
	t.has(t.run(".source sys.tf"), "from lib")
	t.run(".continue")
}

func TestScriptCannotEnableAccess(tt *testing.T) {
	t := start(tt)
	t.run(".detach")
	out := t.run("/set devtools_remote=1", "/def evil = /devtools attach%; /debug on%; /devtools eval 1", "/evil")
	t.lacks(out, "attached")
	t.has(out, "no such command or macro")
	for _, name := range []string{"devtools", "debug", "debugger", "break_at", "attach", "pause", "stack", "scopes"} {
		if _, ok := t.a.E.Command(name); ok {
			t.Errorf("there is a script command %q", name)
		}
	}
	if t.a.D != nil {
		t.Fatal("attached")
	}
	// The harness's own verbs are console input: a script's text never gets there.
	t.run(".attach")
	out = t.run("/def evil2 = /send .detach%; /echo .detach", "/evil2")
	t.lacks(out, "dbg: detached")
	if _, err := t.a.E.AttachDebugger(engine.Viewer{}, engine.DebugHooks{}); err == nil {
		t.Error("a second debugger attached")
	}
}

func TestRedactionAndJSON(tt *testing.T) {
	t := start(tt)
	t.a.E.DefineWorld(lang.WorldDef{Name: "gamma", Character: "me", Password: "sw0rdfish"})
	t.load("r.tf", "/def login_as = /let p=%1%; /send connect me %p\n")
	t.run(".break macro login_as", "/login_as sw0rdfish")
	out := t.run(".stack", ".scopes", ".eval p", ".json stack", ".json defs", ".json vars", ".json tasks", ".json scripts")
	t.lacks(out, "sw0rdfish")
	t.has(out, "<redacted>")
	for _, l := range strings.Split(out, "\n") {
		if s, ok := strings.CutPrefix(l, "dbg: ["); ok && !json.Valid([]byte("["+s)) {
			t.Errorf("not JSON: %s", l)
		}
	}
	t.a.D.Abort()
}

// What a callback must not do.
func TestCallbackRestrictions(tt *testing.T) {
	t := start(tt)
	t.load("c.tf", "/def f = /echo a%; /echo b\n")
	t.a.D.Detach()
	var states []engine.PumpState
	var d *engine.Debugger
	d, _ = t.a.E.AttachDebugger(engine.Viewer{}, engine.DebugHooks{DebugHooks: lang.DebugHooks{
		Stop: func(engine.StopEvent) engine.DebugAction {
			states = append(states, t.a.E.Pump(engine.Slice{}))
			if err := d.Resume(engine.StepInto); err == nil {
				t.Error("resume inside a callback")
			}
			return engine.DebugAbort
		},
	}})
	d.SetBreakpoint(engine.Breakpoint{Kind: engine.BreakMacro, Name: "f"})
	t.a.D = d
	var outcome engine.Outcome
	t.a.E.Submit(engine.Work{Input: &engine.Input{Text: "/f"}, Source: engine.Typed, Done: func(o engine.Outcome) { outcome = o }})
	t.out.Reset()
	t.a.Pump()
	if len(states) != 1 || strings.Contains(t.out.String(), "a\n") {
		t.Errorf("states %v out %s", states, t.out)
	}
	if !slices.Contains([]engine.StopReason{engine.Interrupted}, outcome.Aborted) {
		t.Errorf("aborted = %v", outcome.Aborted)
	}
}

func t_fatal(tt *testing.T, t *sess) {
	tt.Helper()
	tt.Fatalf("no task:\n%s", t.out)
}
