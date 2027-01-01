package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func TestSourceRegistry(t *testing.T) {
	in, h := load(t, `/set a=1
/def t = /set a=2
/def -t"x" trig = /def made = y
/def -hBGTEXT hk = x
/repeat -100 1 /set b=1`)
	def := func(name string) string {
		d, s, ok := in.VarLocation(name)
		if !ok {
			return "unset"
		}
		return d.String() + " " + s.String()
	}
	expect(t, "REG-var", def("a"), "t.tf:1 t.tf:1")
	in.Exec("/t")
	expect(t, "REG-var-last", def("a"), "t.tf:1 t.tf:2")
	in.Exec("/set c=1")
	expect(t, "REG-typed", def("c"), "<host>:1 <host>:1")
	in.Type("/set d=1")
	expect(t, "REG-typed", def("d"), "<typed>:1 <typed>:1")
	in.Do(perm.Source{Channel: perm.Typed, Typed: true}, func() { in.Define("k", "x") })
	if err := in.SetVar("e", Str("1")); err != nil {
		t.Fatal(err)
	}
	in.ProcessLine(Line{Text: "x"})
	out(h)
	in.Exec("/whence made")
	expect(t, "REG-runtime", out(h), "% macro made: t.tf:3")
	in.Exec("/whence -v a")
	expect(t, "REG-query", out(h), "% variable a defined: t.tf:1\n% variable a set: t.tf:2")
	kinds := map[string]string{}
	for _, i := range in.Items() {
		kinds[i.Kind+" "+i.Name] = i.Defined.String()
	}
	for k, want := range map[string]string{
		"macro t": "t.tf:2", "trigger trig": "t.tf:3", "hook hk": "t.tf:4", "process 1": "t.tf:5",
		"macro k": "<typed>:1", "variable pi": "<builtin>",
	} {
		expect(t, "REG-items "+k, kinds[k], want)
	}
	var names []string
	for _, f := range in.Files() {
		names = append(names, f.Name+"="+f.Kind.String())
	}
	expect(t, "REG-files", strings.Join(names, " "), "<builtin>=builtin t.tf=memory <host>=host <typed>=typed")
}

// The same generated text run from two places keeps both places.
func TestSourceSharedText(t *testing.T) {
	in, _ := load(t, `/def one = /eval /set v%%{1}=1
/def two = /eval /set v%%{1}=1
/one a
/two b`)
	a, _, _ := in.VarLocation("va")
	b, _, _ := in.VarLocation("vb")
	if a.Line != 1 || b.Line != 2 {
		t.Errorf("got %v and %v", a, b)
	}
}

// A host can stop a run, see why it ended, and manage macros and processes.
func TestHostAPI(t *testing.T) {
	in, _ := newTest(nil)
	n := 0
	in.command0("stop", func(*Call) Value {
		n++
		in.Interrupt()
		return Int(1)
	})
	in.FS = memFS{"t.tf": "/def t = /while (1) /stop%; /done\n"}
	if err := in.LoadFile("t.tf"); err != nil {
		t.Fatal(err)
	}
	in.Exec("/t")
	if n != 1 || in.LastEnding() != EndInterrupted {
		t.Errorf("Interrupt: ran %d times, ending %d", n, in.LastEnding())
	}
	in.Exec("/test nofunc()")
	in.Exec("/test 1")
	if in.LastEnding() != EndNormal {
		t.Errorf("ending %d after a good run", in.LastEnding())
	}
	in.Exec("/repeat -60 1 /test 1")
	ps := in.Processes()
	if len(ps) != 1 || !in.Kill(ps[0].PID) || in.Kill(ps[0].PID) || len(in.Processes()) != 0 {
		t.Errorf("processes: %+v", ps)
	}
	ms := in.Macros()
	if len(ms) != 1 || in.MacroByNumber(ms[0].Num) != ms[0] || !in.UndefID(ms[0].Num) || len(in.Macros()) != 0 {
		t.Errorf("macros: %d", len(ms))
	}
}
