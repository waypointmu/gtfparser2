package lang

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

const incr = "/def incr = /ref n=%{1}%; /test ++n\n"

func TestRef(t *testing.T) {
	runCases(t, []ruleCase{
		{"global", incr + "/set hits=0\n/incr hits\n/incr hits\n/test echo(strcat(hits))", "2"},
		{"callers local", incr + "/def m = /let c=5%; /incr c%; /echo %c\n/m\n/test echo(strcat('[', c, '][', n, ']'))", "6\n[][]"},
		{"made on assignment", "/def m = /ref r=fresh%; /echo [%r]%; /set r=own%; /test r := 'new'\n/m\n/test echo(strcat(fresh, ' ', r))", "[]\nnew own"},
		{"every write", "/def m = /ref r=v%; /test ++r%; /test r += 10%; /test r := r * 2%; /echo %r %{r}%; /test --r%; /let r=%{r}!\n/set v=1\n/m\n/test echo(strcat(v))", "24 24\n23!"},
		{"same name, global", "/def m = /ref n=n%; /test ++n%; /echo %n\n/set n=1\n/m\n/test echo(strcat(n))", "2\n2"},
		{"same name, local", "/def inner = /ref n=n%; /test ++n\n/def m = /let n=7%; /inner%; /echo %n\n/set n=1\n/m\n/test echo(strcat(n))", "! m: Warning:  Local variable \"n\" overshadows global variable of same name.\n8\n1"},
		{"same name over own local", "/def inner = /let n=0%; /ref n=n%; /test ++n\n/def m = /let n=7%; /inner%; /echo %n\n/m", "8"},
		{"ref to ref", "/def c = /ref z=%{1}%; /test ++z\n/def b = /ref y=%{1}%; /c y\n/def a = /let x=1%; /b x%; /echo %x\n/a", "2"},
		{"never circular", "/def m = /let a=1%; /ref b=a%; /ref a=b%; /test ++a, ++b%; /echo %a %b\n/set a=10\n/set b=20\n/m\n/test echo(strcat(a, \" \", b))", "! m: Warning:  Local variable \"a\" overshadows global variable of same name.\n! m: Warning:  Local variable \"b\" overshadows global variable of same name.\n12 12\n12 20"},
		{"never circular, outer", "/def in = /ref b=a%; /ref a=b%; /test ++a%; /echo %a %b\n/def m = /let a=1%; /in%; /echo %a\n/m", "2 2\n2"},
		{"declared again", "/def m = /ref r=a%; /test ++r%; /ref r=b%; /test ++r%; /ref r=r%; /echo %r\n/set a=1\n/set b=5\n/set r=9\n/m\n/test echo(strcat(a, b, r))", "! m: Warning:  Local variable \"r\" overshadows global variable of same name.\n9\n269"},
		{"let becomes a ref", "/def m = /let r=0%; /ref r=a%; /test ++r\n/set a=1\n/m\n/test echo(a)", "2"},
		{"ends with its scope", "/def m = /ref r=a\n/set a=1\n/set r=global\n/m\n/test echo(r)", "! m: Warning:  Local variable \"r\" overshadows global variable of same name.\nglobal"},
		{"set and unset are global", "/def m = /ref r=a%; /set r=g%; /unset r%; /echo %r [$[var_exists('r')]]\n/set a=1\n/m\n/test echo(strcat('[', r, '][', a, ']'))", "1 [1]\n[][1]"},
		{"unset target", "/def m = /ref r=a%; /unset a%; /echo [%r] $[var_exists('r')]%; /set a=2%; /echo %r\n/set a=1\n/m", "[] 0\n2"},
		{"exists", "/def m = /ref r=a%; /echo $[var_exists('r')]%; /let r\n/set a=1\n/m", "1\n% r=1"},
		{"setting", "/def m = /ref r=max_recur%; /test r := 7\n/m\n/test echo(max_recur)", "7"},
		{"containers", "/def add = /ref l=%{1}%; /test list_push(l, 'x')\n/def m = /let q=%; /test q := list_new()%; /add q%; /add q%; /test echo(list_len(q))\n/m\n/test g := list_new()\n/add g\n/test echo(list_len(g))", "2\n1"},
		{"container made", "/def m = /ref l=nothing%; /test list_push(l, 'x')\n/m\n/test echo(list_len(nothing))", "1"},
		{"loop variable", "/def m = /ref i=v%; /for_range i 1 3 /echo %%i%; /echo %v\n/set v=9\n/m", "1\n2\n3\n9"},
		{"missing", "/def m = /ref\n/def o = /ref a\n/def p = /ref a=\n/def q = /ref 1=a\n/m\n/o\n/p\n/q",
			"! REF: syntax error: expected local=name\n! REF: syntax error: expected local=name\n! REF: illegal variable name: \n! REF: illegal variable name: 1"},
	})
}

func TestRefVarChange(t *testing.T) {
	in, h := newTest(nil)
	if err := in.EnableHookEvents("VARCHANGE"); err != nil {
		t.Fatal(err)
	}
	in.Run("/def -hVARCHANGE h = /echo changed %%*")
	in.Run("/def m = /ref r=v%%; /test r := 3")
	in.Run("/set v=1")
	in.Run("/m")
	if got := strings.Join(h.out, "\n"); got != "changed v 1\nchanged v 3" {
		t.Errorf("%q", got)
	}
}

// Every access through a reference is one to the variable it reaches, by the
// code that makes it.
func TestRefKeepsProtection(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/set secret=s3cret", "/set fixed=v", "/set pin=v", "/set later=l8r")
	s.admin("/protect -l private secret", "/protect -l lock fixed", "/lockset pin=v")
	s.admin("/def amacro = /test tmp := 'pwned'%; /echo [%tmp]")
	s.admin("/def reader = /echo [%r]")

	for _, c := range []struct{ name, script string }{
		{"secret", "/ref r=secret%; /echo [%r][%{r}]%; /test echo(r)%; /test echo(strcat('<', r, '>'))%; /test r += 1%; /test ++r%; /let r%; /echo $[var_exists('r')] $[whatis(r)]"},
		{"repointed in an expression", "/set pub=p%; /ref r=pub%; /test echo(strcat(r, eval('/ref r=secret'), ''))%; /test x := strcat('', (eval('/ref r=pub'), r))"},
		{"loop", "/for_range i 1 2 /ref i=secret%; /echo [%i]"},
		{"container", "/ref r=secret%; /test echo(list_pop(r))"},
	} {
		s.user("/def m = " + c.script)
		if out := s.user("/m"); strings.Contains(out, "s3cret") {
			t.Errorf("%s: %q", c.name, out)
		}
	}
	for _, name := range []string{"fixed", "pin"} {
		s.user("/def m = /ref r=" + name + "%; /test r := 'mine'%; /let r=mine%; /test ++r")
		s.user("/m")
		if out := s.admin("/test echo(" + name + ")"); out != "v" {
			t.Errorf("%s: %q", name, out)
		}
	}
	// A rule made after the reference was holds for it. A lane cannot make
	// one against itself, so the administrator's is added from the host.
	s.in.dataFn("ruled", 0, 0, func(*Call, []Value) (Value, error) {
		admin := s.in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
		if err := s.in.Policy.Protect(admin, perm.Private, "", perm.Target{Name: "later"}); err != nil {
			t.Error(err)
		}
		s.in.ApplyProtections()
		return Int(1), nil
	})
	s.user("/def late = /ref r=later%; /echo <%r>%; /test ruled()%; /echo <%r>%; /test r := 'mine'")
	if out := s.user("/late"); strings.Count(out, "l8r") != 1 || !strings.Contains(out, "<>") {
		t.Errorf("later rule: %q", out)
	}
	if out := s.admin("/test echo(later)"); out != "l8r" {
		t.Errorf("later rule, written: %q", out)
	}
	// Code of a higher lane does not see a lower one's reference, so it
	// cannot be made to write with its own authority.
	s.user("/def m = /ref tmp=fixed%; /amacro")
	s.user("/m")
	if out := s.admin("/test echo(fixed)"); out != "v" {
		t.Errorf("higher code wrote through: %q", out)
	}
	s.user("/def m = /ref r=fixed%; /reader%; /echo (%r)")
	if out := s.user("/m"); out != "[]\n(v)" {
		t.Errorf("higher code read through: %q", out)
	}
}

// A reference behaves the same from a compiled bundle, vouched or not.
func TestRefCompiled(t *testing.T) {
	const src = incr + `/def twice = /let c=1%; /incr c%; /incr c%; /echo %c
/def list = /ref l=%{1}%; /test list_push(l, 'x')%; /echo $[list_len(l)]
/def peek = /ref r=secret%; /echo [%r]%; /test r := 'mine'
/set hits=0
/set items=$[list_new()]
`
	plain, err := bundle.Build(bundle.Manifest{Name: "lib", Entry: "main.tf"}, map[string][]byte{"main.tf": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	cmds := []string{"/incr hits", "/incr hits", "/echo %hits", "/twice", "/list items",
		"/set secret=s3cret", "/peek", "/protect -l private secret", "/peek", "/list incr", "/whence incr"}
	data, syms, stats := compile(t, false, src)
	stripped, ssyms, _ := compile(t, true, src)
	want := runSample(t, plain, syms, cmds...)
	if !slices.Contains(want, "3") || stats.AsText != 0 {
		t.Fatalf("%q %+v", want, stats)
	}
	for name, got := range map[string][]string{
		"compiled": runSample(t, data, syms, cmds...),
		"vouched":  runVouched(t, data, syms, cmds...),
	} {
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n%q\nsource:\n%q", name, got, want)
		}
	}
	got := runVouched(t, stripped, ssyms, cmds[:9]...)
	if !slices.Equal(got, want[:len(got)]) {
		t.Errorf("stripped:\n%q\nsource:\n%q", got, want)
	}
}

// A jail reads and writes through a reference only what it could by name.
func TestRefInJail(t *testing.T) {
	const jail = "/def j = /ref r=secret%; /echo <%r>%; /test r := 'jailed'\n/export j\n"
	s := newSec(t, memFS{"/home/j.tf": jail})
	s.user("/set secret=s3cret")
	s.in.SetFront("mud")
	s.user("/load -jail -grant define,send,lines,timer /home/j.tf")
	out := s.user("/j")
	s.has(out, "<>")
	s.lacks(out, "s3cret")
	if out := s.user("/test echo(secret)"); out != "s3cret" {
		t.Errorf("written: %q", out)
	}
}

// The debugger shows a reference as what it reaches, under the local's name,
// and writes there; from source and from stored code alike.
func TestRefInDebugger(t *testing.T) {
	const src = "/def in = /ref a=%{1}%; /ref g=top%; /test look()%; /echo %a %g\n" +
		"/def out = /let x=1%; /in x%; /echo %x %top\n/set top=2\n"
	plain, err := bundle.Build(bundle.Manifest{Name: "lib", Entry: "main.tf"}, map[string][]byte{"main.tf": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	data, syms, _ := compile(t, false, src)
	run := func(data []byte, mount func(*testing.T, *Interp)) []string {
		h := &sampleHost{}
		in := New(h)
		mount(t, in)
		d, err := in.AttachDebugger(Viewer{}, DebugHooks{})
		if err != nil {
			t.Fatal(err)
		}
		in.dataFn("look", 0, 0, func(*Call, []Value) (Value, error) {
			scopes, err := d.Scopes(0)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range scopes[1].Vars {
				h.Echo(v.Name + "=" + v.Value)
			}
			for _, n := range []string{"a", "g"} {
				if err := d.SetVariable(VarRef{Frame: 0, Name: n}, "9"+n); err != nil {
					t.Error(err)
				}
			}
			if v, err := d.Eval(0, "strcat(a, g)"); err != nil || v.Value != "9a9g" {
				t.Errorf("eval: %q %v", v.Value, err)
			}
			return Int(1), nil
		})
		in.Exec("/out")
		return h.out
	}
	want := []string{"a=1", "g=2", "9a 9g", "9a 9g"}
	for name, got := range map[string][]string{
		"source":   run(plain, func(t *testing.T, in *Interp) { mountAndLoad(t, in, plain, nil) }),
		"compiled": run(data, func(t *testing.T, in *Interp) { mountAndLoad(t, in, data, syms) }),
		"vouched":  run(data, func(t *testing.T, in *Interp) { mountAs(t, in, data, syms, (*Interp).MountVouchedBundle) }),
	} {
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
