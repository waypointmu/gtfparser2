package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func TestVerify(t *testing.T) {
	in, _ := newTest(nil)
	bad := map[string]*Code{
		"opcode":    {code: []instr{word(opCount, 0)}},
		"underflow": {code: []instr{word(opPop, 0)}},
		"index":     {code: []instr{word(opConst, 3)}},
		"jump":      {code: []instr{word(opJump, 9)}},
		"block":     {code: []instr{word(opCaptureEnd, 0)}},
		"reference": {consts: []Value{{kind: kRef}}},
	}
	for name, c := range bad {
		if c.verify() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// What the compiler makes is valid, has positions and links by name.
	src := "/let i=0%;/while (i < 3) /if (i) /break%; /endif%; /echo $(/echo a %| /echo b) $[strlen({*})+f(i ? 1 : 2)]%; /test i := i ?: 4%; /done"
	p, err := in.compileBody(src, in.typed(), mode{backslash: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Code.verify(); err != nil {
		t.Fatal(err)
	}
	other, _ := newTest(nil)
	if _, err := other.link(p.Code, &compileBuf{}); err != nil {
		t.Fatal(err)
	}
}

func TestInterrupt(t *testing.T) {
	in, h := newTest(nil)
	in.RegisterCommand("stop", func(in *Interp, _ string) Value { in.Interrupt(); return Int(1) })
	in.Run("/while (1) /stop%; /done%; /echo no")
	in.Run("/echo yes")
	if got := strings.Join(h.out, "\n"); got != "yes" {
		t.Errorf("got %q", got)
	}
}

// A macro defined with a user's authority cannot be replaced or removed by
// untrusted code.
func TestOwnerRank(t *testing.T) {
	in, h := newTest(nil)
	in.Define("mine", "/echo mine")
	in.Do(perm.Source{}, func() {
		in.Run("/def mine = /echo theirs%;/undef mine")
	})
	h.out = nil
	in.Exec("/mine")
	if got := strings.Join(h.out, "\n"); got != "mine" {
		t.Errorf("got %q", got)
	}
}

// No input may panic the engine, and compiled code always verifies.
func FuzzRun(f *testing.F) {
	for _, s := range []string{
		"/def t = /echo %1 %{2-x} $[{1}+1] $(/echo y) ${t}%;/t a b", "/while (1) /break 2%; /done",
		"/if (1) /echo a%; /elseif /test 0%; /then %| /echo b%; /endif", "/eval /result 1%;/echo %?",
		"/def f = /return {#}%;/test f(1,f(2),regmatch(\"(a)\",\"a\"))%;/echo %P1 %PL", "/test x := x ?: (++x, -x, 1:00 =/ \"*\")",
		"/def r = /r%;/return\n/r", "/shift -1%;/let a b%;/set a%;/unset a%;/@echo %-L %R %%% %\\ $$$",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, script string) {
		in, _ := newTest(nil)
		in.FS = memFS{"t": script}
		in.Run("/set max_instr=2000")
		in.Run(script)
		in.Exec(script)
		in.EvalExpr(script)
		in.LoadFile("t")
		in.EvalExpr("1")
		if len(in.ex.frames) != 0 || len(in.ex.vals) != 0 {
			t.Fatalf("stack left: %d frames, %d values", len(in.ex.frames), len(in.ex.vals))
		}
	})
}

func TestLoadAndHost(t *testing.T) {
	in, h := newTest(memFS{
		"a.tf":   "/echo a1\n/load lib.tf\n/echo a2 %?\n/eval /exit\n/echo no",
		"lib.tf": "/def lib = /echo from lib %*\n/exit\n/echo no",
	})
	if err := in.LoadFile("a.tf"); err != nil {
		t.Fatal(err)
	}
	in.Define("hi", "/lib %1 $[strlen({*})]")
	in.Exec("/hi there")
	wrapped, _ := in.Command("echo")
	in.RegisterCommand("echo", func(in *Interp, args string) Value { return wrapped(in, "<"+args+">") })
	in.Exec("/lib x")
	if v, err := in.EvalExpr(`2 + 3`); err != nil || v.String() != "5" {
		t.Errorf("EvalExpr = %v, %v", v, err)
	}
	if err := in.LoadFile("none.tf"); err == nil {
		t.Error("missing file loaded")
	}
	want := "a1\n! Loading commands from lib.tf.\na2 %?\nfrom lib there 5\n<from lib x>"
	if got := strings.Join(h.out, "\n"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSelfEval(t *testing.T) {
	in, h := newTest(nil)
	in.Exec(`/set x=eval({x})`)
	in.Run("/test eval(x)")
	if len(h.out) == 0 || len(in.ex.frames) != 0 {
		t.Errorf("out %q", h.out)
	}
}

func TestUntrustedLoad(t *testing.T) {
	in, h := newTest(memFS{"a.tf": "/echo secret"})
	in.Do(perm.Source{}, func() { in.Run("/load a.tf") })
	if got := strings.Join(h.out, "\n"); strings.Contains(got, "\nsecret") || got == "secret" {
		t.Errorf("got %q", got)
	}
}
