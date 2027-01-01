package lang

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func out(h *testHost) string {
	s := strings.Join(h.out, "\n")
	h.out = nil
	return s
}

func expect(t *testing.T, id, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got:\n%s\nwant:\n%s", id, got, want)
	}
}

// load runs script and returns the engine with its output cleared.
func load(t *testing.T, script string) (*Interp, *testHost) {
	t.Helper()
	in, h := newTest(memFS{"t.tf": script})
	if err := in.LoadFile("t.tf"); err != nil {
		t.Fatal(err)
	}
	h.out = nil
	return in, h
}

func TestTriggerRules(t *testing.T) {
	runCases(t, []ruleCase{
		{"LTRG-01", `/def -t"* tells you *" a = /echo [%1][%2][%3][%*][%#][%0][%-2]
/trigger Bob tells you hi  there`, "[Bob][tells][you][Bob tells you hi  there][5][a][you hi  there]"},
		{"LTRG-02", `/def -p1 -F -t"x" a = /echo a
/def -p1 -F -t"x" b = /echo b
/def -p1 -t"x" c = /echo c
/trigger x`, "b\na\nc"},
		{"LTRG-02a", `/def -p3 -t"x" c = /echo c
/def -p3 -F -t"x" a = /echo a
/trigger x`, "a\nc"},
		{"LTRG-05", `/def -E(on) -t"x" a = /echo a
/trigger x
/set on=1
/trigger x`, "a"},
		{"LTRG-06", `/def -t"x" a = /echo a
/set borg=off
/trigger x`, ""},
		{"LTRG-07", `/def -p3 -F -q -t"go" a = /echo q
/def -p2 -F -t"go" b =
/def -p1 -t"go" c = /echo c
/trigger go
/test echo({?})`, "q\nc\n1"},
		{"LTRG-08", `/def -p2 -F -t"go" a = /undef b
/def -p1 -F -t"go" b = /echo B-ran
/trigger go`, ""},
		{"LTRG-11", `/def -wfoo -t"x" a = /echo a
/def -t"x" b = /echo b
/trigger x
/trigger -wfoo x`, "b\na"},
		{"LTRG-14", `/test substitute("y")`, "! not called from trigger"},
		{"LTRG-15", `/def -p5 -F -t"*" a = /test substitute("has new text")
/def -p4 -F -t"*old*" b = /echo b
/def -p3 -F -t"*new*" c = /echo c %*
/def -p2 -F -t"*" d = /echo d %*
/trigger an old line`, "c has new text\nd has new text"},
		{"LTRG-16", `/def -t"*" a = /test substitute("new")%; /echo %* / %2
/trigger an old line`, "an old line / old"},
		{"LTRG-n", `/def -n2 -t"x" a = /echo a
/trigger x
/trigger x
/trigger x`, "a\na"},
		{"LTRG-1-shot", `/def -1 -t"x" a = /echo a
/trigger x
/trigger x`, "a"},
		{"TRG-added-in-pass", `/def -p2 -F -t"x" a = /def -F -t"x" b = /echo b
/trigger x`, ""},
		{"TRG-11", `/def -p9 -F -t"x" a = /echo a
/def -p5 -t"x" hi = /echo h
/trigger -n x`, "% All of the following macros would be applied:\n% F          9 a\n% One of the following macros would also be applied:\n%            5 hi\n% Text would have triggered 2 macros."},
		{"MAC-22", `/def -t"(" -mregexp a = /echo a
/trigger (`, "! DEF -t: regexp error: character 1: missing closing parenthesis"},
		{"REDEF", `/def a = 1
/def a = 2`, "! DEF: Redefined macro a"},
		{"UNDEFN", `/def -t"x" = /echo x
/undefn 1
/trigger x`, ""},
	})
}

func TestTriggerRandomPick(t *testing.T) {
	in, h := load(t, `/def -p2 -F -t"go" A = /echo A
/def -p1 -t"go" B = /echo B
/def -p1 -t"go" C = /echo C
/def -p1 -F -t"go" D = /echo D
/def -p0 -F -t"go" E = /echo E`)
	seen := map[string]bool{}
	for range 100 {
		in.Exec("/trigger go")
		seen[out(h)] = true
	}
	for s := range seen {
		if s != "A\nD\nB" && s != "A\nD\nC" {
			t.Errorf("LTRG-03: %q", s)
		}
	}
	if len(seen) != 2 {
		t.Errorf("LTRG-03: both of B and C should be picked, saw %d", len(seen))
	}
}

func TestProcessLine(t *testing.T) {
	in, h := load(t, `/gag *secret*
/def -F -t"*secret*" also = /echo seen
/def -wfoo -t"*hello*" foo = /echo foo
/def -p3 -F -ab -t"bell*" b =
/hilite shiny = /echo hi
/def -t"sub *" s = /test substitute(strcat("got ", {2}), "u")`)
	r := in.ProcessLine(Line{Text: "a secret thing"})
	if !r.Gag || r.Text != "a secret thing" {
		t.Errorf("LTRG-12: %+v", r)
	}
	expect(t, "LTRG-12", out(h), "seen")
	in.ProcessLine(Line{World: "bar", Text: "hello"})
	expect(t, "LTRG-10", out(h), "")
	in.ProcessLine(Line{World: "FOO", Text: "hello"})
	expect(t, "LTRG-10", out(h), "foo")
	if r = in.ProcessLine(Line{Text: "bells"}); !r.Bell || r.Count != 0 {
		t.Errorf("LTRG-17: %+v", r)
	}
	if r = in.ProcessLine(Line{Text: "sub x"}); r.Text != "got x" || !r.Changed || r.Attrs != "u" || r.Count != 1 {
		t.Errorf("LTRG-14: %+v", r)
	}
	in.Exec("/set gag=off")
	if r = in.ProcessLine(Line{Text: "secret"}); r.Gag {
		t.Errorf("LTRG-17: %%gag off: %+v", r)
	}
}

// The index must never change which triggers match.
func TestIndexAgainstAllPatterns(t *testing.T) {
	in, _ := newTest(nil)
	pieces := []string{"a", "B", "ab", "Ba", "aab", " ", "x y", "tells you", "q", "Q"}
	word := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(pieces[rand.IntN(len(pieces))])
		}
		return b.String()
	}
	styles := []string{"glob", "substr", "simple", "regexp"}
	for range 300 {
		style := styles[rand.IntN(len(styles))]
		pat := word(1 + rand.IntN(3))
		if style == "glob" {
			pat = "*" + pat + "*"
		}
		in.Define("", "x", DefOption{'m', style}, DefOption{'t', pat})
	}
	remove := 100
	for _, m := range in.numbered {
		if remove--; remove < 0 {
			break
		}
		in.remove(m)
	}
	for range 2000 {
		line := word(rand.IntN(8))
		if rand.IntN(4) == 0 {
			line = strings.ToUpper(line)
		}
		got := in.trig.candidates(line, nil)
		if !slices.IsSortedFunc(got, compareMacros) {
			t.Fatal("candidates out of order")
		}
		for _, m := range in.numbered {
			if _, ok := m.spec.pattern.Match(line); ok && !slices.Contains(got, m) {
				t.Fatalf("index missed %s %q on %q", m.option('m'), m.option('t'), line)
			}
		}
		seen := map[*Macro]bool{}
		for _, m := range got {
			if seen[m] {
				t.Fatalf("candidate twice on %q", line)
			}
			seen[m] = true
		}
	}
}

func TestUnmatchedLineAllocates(t *testing.T) {
	in, _ := load(t, `/def -t"*tells you*" a = /echo a
/def -t"You are hungry." b = /echo b`)
	n := testing.AllocsPerRun(100, func() { in.ProcessLine(Line{Text: "nothing of interest here"}) })
	if n != 0 {
		t.Errorf("unmatched line: %v allocations", n)
	}
}

func TestMaxTrig(t *testing.T) {
	in, h := load(t, `/set max_trig=3
/def -t"x" a = /echo a`)
	for range 8 {
		in.ProcessLine(Line{Text: "x"})
	}
	expect(t, "LTRG-19", out(h), "a\na\na\n! TRIGGER: Trigger rate exceeded %max_trig (3) in less than 10s.  Setting %borg off.")
}

func TestHookRules(t *testing.T) {
	runCases(t, []ruleCase{
		{"HK-1", `/def -h'BGTEXT w*' h = /echo %* %1
/trigger -hBGTEXT w1
/trigger -hBGTEXT x1`, "w1\nw1 w1\nx1"},
		{"HK-2", `/def -h'MYEVENT' h = x`, `! DEF -h: invalid hook event "MYEVENT"`},
		{"HK-2a", `/def -h'connect|disconnect' h = /echo got %*
/trigger -hCONNECT w`, "got w"},
		{"HK-3", `/def -p2 -F -hBGTEXT a = /echo a
/def -p1 -hBGTEXT b = /echo b
/def -p0 -F -hBGTEXT c = /echo c
/trigger -hBGTEXT z`, "z\na\nb"},
		{"HK-5", `/hook
/hook off
/hook
/def -hBGTEXT a = /echo a
/trigger -hBGTEXT z
/hook on
/trigger -hBGTEXT z`, "% Hooks enabled\n% Hooks disabled\nz\nz\na"},
		{"HK-7", `/def -hNOMACRO h = /echo no [%*]
/nothing here`, "! nothing: no such command or macro\nno [nothing]"},
		{"HK-8a", `/def -hREDEF h = /echo re [%*]
/def a = 1
/def a = 2`, "! DEF: Redefined macro a\nre [macro a]"},
		{"HK-8b", `/def -hSHADOW h = /echo sh %*
/set q=1
/def t = /let q=2
/t`, "! t: Warning:  Local variable \"q\" overshadows global variable of same name.\nsh q"},
		{"HK-8c", `/def -ag -hSHADOW h = /echo sh %*
/set q=1
/def t = /let q=2
/t`, "sh q"},
		{"HK-8d", `/def -ag -hLOADFAIL h = /echo failed %1
/load nope.tf`, "failed nope.tf"},
		{"HK-9", `/def -hSEND h = /echo hooked [%*]
/def t = hello
/t`, "hooked [hello]"},
		{"HK-9a", `/def -q -hSEND h = /echo hooked [%*]
/def t = hello
/t`, "hooked [hello]\n> hello"},
		{"HK-10", `/def -hSEND h = /echo hooked
/test send("one")
/send two`, "> one\n> two"},
	})
}

func TestFireHook(t *testing.T) {
	in, h := load(t, `/def -hCONNECT c = /echo up %1`)
	r := in.FireHookArgs("connect", "w")
	expect(t, "HK-11", out(h), "% Connected to w.\nup w")
	if r.Count != 1 || len(r.Ran) != 1 {
		t.Errorf("HOOK-05: %+v", r)
	}
	in.FireHookArgs("DISCONNECT", "w")
	expect(t, "HK-11", out(h), "% Connection to w closed by foreign host.")
	if !in.Define("v", "/echo changed %*", DefOption{'h', "VARCHANGE"}) {
		out(h)
	} else {
		t.Error("HOOK-08: optional event defined before it was enabled")
	}
	if err := in.EnableHookEvents("VARCHANGE"); err != nil {
		t.Fatal(err)
	}
	in.Define("v", "/echo changed %*", DefOption{'h', "VARCHANGE"})
	in.Exec("/set k=1")
	in.Exec("/set k=1")
	expect(t, "HOOK-VARCHANGE", out(h), "changed k 1")
}

// clock is a time the test controls.
type clock struct{ t time.Time }

func timed(t *testing.T, script string) (*Interp, *testHost, *clock) {
	t.Helper()
	in, h := newTest(memFS{"t.tf": script, "lines": "one\ntwo\n"})
	c := &clock{time.Unix(1000, 0)}
	in.Now = func() time.Time { return c.t }
	if err := in.LoadFile("t.tf"); err != nil {
		t.Fatal(err)
	}
	return in, h, c
}

func (c *clock) run(in *Interp, d time.Duration) {
	c.t = c.t.Add(d)
	in.RunDue()
}

func TestProcessRules(t *testing.T) {
	in, h, c := timed(t, `/def t = /echo t
/repeat -0.2 3 /t
/test echo({?})`)
	expect(t, "PRC-6", out(h), "1")
	in.RunDue()
	expect(t, "PRC-1", out(h), "")
	due, ok := in.NextDue()
	if !ok || due.Sub(c.t) != 200*time.Millisecond {
		t.Errorf("PRC-1: due %v %v", due.Sub(c.t), ok)
	}
	for range 5 {
		c.run(in, 200*time.Millisecond)
	}
	expect(t, "PRC-1", out(h), "t\nt\nt")

	in.Exec("/repeat -n -1 2 /echo now")
	in.RunDue()
	expect(t, "PRC-2", out(h), "now")
	in.Exec("/ps")
	expect(t, "PRC-6", out(h), "  PID     NEXT T D WORLD       PTIME COUNT COMMAND\n    2    1.000 r               1.000     1 /echo now")
	in.Exec("/kill 2 99")
	expect(t, "PRC-6", out(h), "! KILL: no process 99")

	in.Exec("/repeat -S 2 /echo sync")
	expect(t, "PRC-3", out(h), "sync\nsync")
	in.Exec("/repeat -S 1 /echo r %%?")
	expect(t, "PRC-4", out(h), "r %?")
	in.Exec("/repeat 0 /echo")
	in.Exec("/repeat x /echo")
	expect(t, "PRC-5", out(h), "! REPEAT: invalid repeat count (0)\n! REPEAT: invalid repeat count (x /ec)")

	in.Exec("/quote -S /echo A: `/echo one%; /echo two")
	expect(t, "PRC-8", out(h), "A: one\nA: two")
	in.Exec("/quote -S /echo q: '\"lines\"")
	expect(t, "PRC-8", out(h), "q: one\nq: two")
	in.Exec("/quote -S 'lines")
	expect(t, "PRC-8", out(h), "> one\n> two")
	in.Exec("/quote -S /echo `/echo \"q\"")
	expect(t, "PRC-9", out(h), "\"q\"")

	in.Exec("/quote -2 /echo p: 'lines")
	c.run(in, 2*time.Second)
	expect(t, "PRC-11", out(h), "p: one")
	c.run(in, 2*time.Second)
	expect(t, "PRC-11", out(h), "p: two")
	if _, ok := in.NextDue(); ok {
		t.Error("PRC-11: process left")
	}

	in.Define("outer", "/let v=1%; /repeat -n -1 1 /echo [%%{v}][%%1]")
	in.Exec("/outer a")
	in.RunDue()
	expect(t, "PRC-12", out(h), "[][]")

	in.Exec("/repeat -P 1 /echo prompted")
	in.RunDue()
	in.ProcessPrompt("", "> ")
	expect(t, "PRC-7", out(h), "prompted")
}

func TestSyncRepeatStops(t *testing.T) {
	in, h := newTest(nil)
	in.Exec("/set max_instr=100")
	in.Exec("/repeat -S 100000000 /test 1")
	if !strings.Contains(out(h), "instruction") {
		t.Error("PRC: -S is not bounded by %max_instr")
	}
}

// A script's trigger run never gives the trigger's owner's authority to the
// script's caller, and the host's lines run as the owner.
func TestTriggerAuthority(t *testing.T) {
	in, h := newTest(nil)
	low := perm.Source{Channel: perm.Server}
	in.Define("a", "/test 1", DefOption{'t', "x"})
	in.Do(low, func() { in.Exec("/def -t\"y\" b = /echo b") })
	out(h)
	in.ProcessLine(Line{Text: "y"})
	expect(t, "CAP-R2", out(h), "")
}
