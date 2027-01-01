package lang

// A container that only its variable holds is changed in place (DATA-02 must
// not show it). These tests try to see a change through a copy.

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// peek is the text of a global, taken without sharing it, so that looking does
// not change what is tested.
func peek(in *Interp, name string) string {
	c := in.vars[name]
	if c == nil || !c.exists() {
		return ""
	}
	v := *c.slot()
	return v.String()
}

func isOwned(in *Interp, name string) bool { return in.vars[name].slot().frac == own }

func shareEval(t *testing.T, in *Interp, h *testHost, expr string) Value {
	t.Helper()
	h.out = nil
	v, err := in.EvalExpr(expr)
	if err != nil || len(h.out) > 0 {
		t.Fatalf("%s: %v %v", expr, err, h.out)
	}
	return v
}

type shareKind struct {
	name, make string
	// prime leaves the value as it was and the variable its only holder.
	prime   []string
	changes []string // %s is the variable
}

var shareKinds = []shareKind{
	{"list", `list_new(3,1,2)`, []string{`list_push(%s,0)`, `list_pop(%s)`}, []string{
		`list_push(%s,9)`, `list_pop(%s)`, `list_set(%s,0,9)`, `list_insert(%s,1,9)`, `list_insert(%s,0,9)`,
		`list_insert(%s,3,9)`, `list_del(%s,0)`, `list_del(%s,-1)`, `list_del(%s,0,2)`, `list_push(%s,%s)`,
	}},
	{"map", `map_new("k0",0,"k1",1,"k2",2)`, []string{`map_set(%s,"p",0)`, `map_del(%s,"p")`}, []string{
		`map_set(%s,"z",9)`, `map_set(%s,"k1",9)`, `map_del(%s,"k0")`, `map_del(%s,"k2")`, `map_set(%s,"self",%s)`,
	}},
	{"set", `set_new("a","b")`, []string{`set_add(%s,"p")`, `set_del(%s,"p")`}, []string{
		`set_add(%s,"z")`, `set_del(%s,"a")`, `set_del(%s,"b")`,
	}},
	{"queue", `queue_new(1,2,3)`, []string{`queue_push(%s,0)`, `queue_pop_back(%s)`}, []string{
		`queue_push(%s,9)`, `queue_push_front(%s,9)`, `queue_pop(%s)`, `queue_pop_back(%s)`,
	}},
	{"ring", `list_get(list_new(ring_new(3)),0)`, []string{`queue_push(%s,1,2,3)`}, []string{
		`queue_push(%s,9)`, `queue_push_front(%s,9)`, `queue_pop(%s)`, `queue_pop_back(%s)`,
	}},
	{"table", `table_from("id",list_new(map_new("id",1,"r",2),map_new("id",2,"r",3)))`,
		[]string{`table_put(%s,map_new("id",7))`, `table_del(%s,7)`}, []string{
			`table_put(%s,map_new("id",9))`, `table_put(%s,map_new("id",1,"r",9))`, `table_del(%s,1)`, `table_del(%s,2)`,
		}},
	{"patset", `patset_new()`, []string{`patset_add(%s,"a","x*")`, `patset_add(%s,"b","y*")`}, []string{
		`patset_add(%s,"z","z*")`, `patset_add(%s,"a","q*")`, `patset_del(%s,"a")`, `patset_del(%s,"b")`,
	}},
}

const shareDefs = `/def idr = /return {1}
/def vret = /let t=%; /test t:=src%; /return t
/def vres = /let t=%; /test t:=src%; /result t
/def vlet = /let t=%; /test t:=src%; /test c:=t
/def vchain = /let t=%; /test t:=src%; /let u=%; /test u:=t%; /test c:=u
/def vshadow = /let src:=src%; /test c:=src
/def voverwrite = /test c:=src%; /test d:=c
`

// routes make c hold the value of src, or hold it inside (wrapped).
var shareRoutes = []struct {
	name, how string
	wrapped   bool
}{
	{"assign", `c:=src`, false},
	{"twice", `x:=src, c:=x`, false},
	{"parens", `c:=(src)`, false},
	{"comma", `c:=(0, src)`, false},
	{"conditional", `c:=(1 ? src : 0)`, false},
	{"elvis", `c:=(src ?: 0)`, false},
	{"assignment-value", `d:=(c:=src)`, false},
	{"self-assign", `src:=src, c:=src`, false},
	{"eval", `c:=eval("/test c:=src") ? c : 0`, false},
	{"test", `c:=test("src")`, false},
	{"json_decode", `c:=json_decode(src)`, false},
	{"return", `c:=vret()`, false},
	{"result", `c:=vres()`, false},
	{"list_new", `c:=list_new(src)`, true},
	{"map_new", `c:=map_new("k",src)`, true},
	{"list_push", `c:=list_new(), list_push(c,src)`, true},
	{"list_push-new", `list_push(c,src)`, true},
	{"list_set", `c:=list_new(0), list_set(c,0,src)`, true},
	{"list_insert", `c:=list_new(0), list_insert(c,0,src)`, true},
	{"map_set", `map_set(c,"k",src)`, true},
	{"queue_push", `queue_push(c,src)`, true},
	{"queue_push_front", `c:=queue_new(), queue_push_front(c,src)`, true},
	{"get-default", `c:=map_get(map_new(),"no",src)`, false},
	{"list-default", `c:=list_get(list_new(),0,src)`, false},
	{"list_get", `c:=list_get(list_new(src),0)`, false},
	{"list_pop", `t:=list_new(src), c:=list_pop(t)`, false},
	{"queue_peek", `c:=queue_peek(queue_new(src))`, false},
	{"map_values", `c:=map_values(map_new("k",src))`, true},
	{"list_slice", `c:=list_slice(list_new(src),0)`, true},
	{"list_concat", `c:=list_concat(list_new(src),list_new())`, true},
	{"list_reverse", `c:=list_reverse(list_new(src))`, true},
	{"list_sort", `c:=list_sort(list_new(src))`, true},
	{"queue_from", `c:=queue_from(list_new(src))`, true},
}

func shareEngine(t *testing.T) (*Interp, *testHost) {
	t.Helper()
	in, h := newTest(memFS{"t.tf": shareDefs})
	if err := in.LoadFile("t.tf"); err != nil {
		t.Fatal(err)
	}
	return in, h
}

func expand(change, name string) string { return strings.ReplaceAll(change, "%s", name) }

// prepared has src holding a value of kind k, with src its only holder.
func prepared(t *testing.T, k shareKind) (*Interp, *testHost) {
	t.Helper()
	in, h := shareEngine(t)
	shareEval(t, in, h, "src:="+k.make)
	for _, p := range k.prime {
		shareEval(t, in, h, expand(p, "src"))
	}
	if !isOwned(in, "src") {
		t.Fatal("src is not owned: the test would show nothing")
	}
	return in, h
}

func TestDataShareRoutes(t *testing.T) {
	for _, k := range shareKinds {
		for _, r := range shareRoutes {
			for i, change := range k.changes {
				t.Run(fmt.Sprintf("%s/%s/%d", k.name, r.name, i), func(t *testing.T) {
					// Change the source, look at the copy.
					in, h := prepared(t, k)
					shareEval(t, in, h, r.how)
					kept := peek(in, "c")
					shareEval(t, in, h, expand(change, "src"))
					shareEval(t, in, h, expand(change, "src"))
					if got := peek(in, "c"); got != kept {
						t.Fatalf("%s, then %s: copy was %s, is %s", r.how, change, kept, got)
					}
					if r.wrapped {
						return
					}
					// Change the copy, look at the source.
					in, h = prepared(t, k)
					shareEval(t, in, h, r.how)
					kept = peek(in, "src")
					shareEval(t, in, h, expand(change, "c"))
					shareEval(t, in, h, expand(change, "c"))
					if got := peek(in, "src"); got != kept {
						t.Fatalf("%s, then %s on the copy: source was %s, is %s", r.how, change, kept, got)
					}
				})
			}
		}
	}
}

// Locals, parameters and results inside macros, with the source a local too.
func TestDataShareLocals(t *testing.T) {
	runData(t, []dataCase{
		{"local-copy", "/def f = /let a=%; /test a:=list_new()%; /test list_push(a,1)%; /let b=%; /test b:=a%; /test list_push(a,2), list_push(b,3)%; /show strcat(a,b)\n/f", "[1,2][1,3]"},
		{"global-from-local", "/def f = /let t=%; /test t:=list_new()%; /test list_push(t,1), list_push(t,2), c:=t, list_push(t,3)%; /show strcat(c,t)\n/f", "[1,2][1,2,3]"},
		{"local-from-global", "/test list_push(g,1), list_push(g,2)\n/def f = /let t=%; /test t:=g%; /test list_push(g,3)%; /show t%; /test list_push(t,4)%; /show strcat(g,t)\n/f", "[1,2]\n[1,2,3][1,2,4]"},
		{"dynamic-scope", "/def g = /test list_push(a,2), kept:=a, list_push(a,3)\n/def f = /let a=%; /test a:=list_new()%; /test list_push(a,1)%; /g%; /test list_push(a,4)%; /show strcat(a, kept)\n/f", "[1,2,3,4][1,2]"},
		{"recursion", "/def r = /let p=%; /test p:=a%; /let a=%; /test a:=p, list_push(a,{1})%; /if ({1} < 3) /test r({1}+1)%; /endif%; /show a\n/test list_push(a,0)\n/r 1\n/show a", `! r: Warning:  Local variable "a" overshadows global variable of same name.` + "\n" + `[0,"1","2","3"]` + "\n" + `[0,"1","2"]` + "\n" + `[0,"1"]` + "\n[0]"},
		{"returned-then-changed", "/test list_push(g,1), list_push(g,2)\n/def f = /return g\n/def h = /let t=%; /test t:=f()%; /test list_push(t,9)%; /show strcat(g,t)\n/h", "[1,2][1,2,9]"},
		{"arguments-as-text", "/test list_push(g,1), list_push(g,2)\n/def f = /let t=%{1}%; /test list_push(g,3)%; /test echo(strcat(t, {1}))\n/test f(g)", "[1,2][1,2]"},
		{"argument-order", "/test list_push(g,1)\n/show strcat(list_new(g), list_push(g,2), list_new(g))", "[[1]]2[[1,2]]"},
		{"captured-text", "/test list_push(g,1), list_push(g,2)\n/test s:=strcat(g)\n/test list_push(g,3)\n/show s", "[1,2]"},
		{"failed-change", "/test list_push(g,1), list_push(g,2)\n/test c:=g\n/test list_set(g,7,0)\n/test list_push(g,3)\n/show strcat(c,g)", "! list_set: index out of range\n[1,2][1,2,3]"},
		{"whatis", "/test list_push(g,1)\n/show strcat(whatis(g), list_len(g))\n/test c:=g, list_push(g,2)\n/show strcat(c,g)", "id:list1\n[1][1,2]"},
	})
}

// A by= comparator changes the list being searched.
func TestDataShareComparator(t *testing.T) {
	for _, call := range []string{`list_sort(l,"by=spoil")`, `list_bsearch(l,3,"by=spoil")`, `list_range(l,2,4,"by=spoil")`} {
		t.Run(call, func(t *testing.T) {
			in, h := shareEngine(t)
			in.Define("spoil", "/test list_pop(l), list_set(l,0,100)%; /return {1}-{2}")
			shareEval(t, in, h, `list_push(l,1), list_push(l,2), list_push(l,3), list_push(l,4), list_push(l,5), list_push(l,6), list_push(l,7), list_push(l,8)`)
			shareEval(t, in, h, `c:=list_new(1,2,3,4,5,6,7,8)`)
			shareEval(t, in, h, `list_pop(l), list_push(l,8)`)
			got := shareEval(t, in, h, call).String()
			want := map[string]string{`list_sort(l,"by=spoil")`: "[1,2,3,4,5,6,7,8]", `list_bsearch(l,3,"by=spoil")`: "2", `list_range(l,2,4,"by=spoil")`: "[2,3,4]"}[call]
			if got != want || peek(in, "c") != "[1,2,3,4,5,6,7,8]" {
				t.Errorf("got %s want %s", got, want)
			}
		})
	}
}

// Values the host was given, or gave.
func TestDataShareHost(t *testing.T) {
	in, h := shareEngine(t)
	shareEval(t, in, h, `list_push(a,1), list_push(a,2)`)
	held, _ := in.Var("a")
	shareEval(t, in, h, `list_push(a,3)`)
	result := shareEval(t, in, h, `a`)
	shareEval(t, in, h, `list_push(a,4)`)
	if held.String() != "[1,2]" || result.String() != "[1,2,3]" {
		t.Error("host copies", held, result)
	}
	if err := in.SetVar("b", held); err != nil {
		t.Fatal(err)
	}
	shareEval(t, in, h, `list_push(b,5)`)
	shareEval(t, in, h, `list_push(b,6)`)
	if held.String() != "[1,2]" || peek(in, "a") != "[1,2,3,4]" || peek(in, "b") != "[1,2,5,6]" {
		t.Error(held, peek(in, "a"), peek(in, "b"))
	}
	var seen []Value
	in.RegisterFunction(&Function{Name: "keep", Min: 1, Max: 1, Fn: func(_ *Call, v []Value) (Value, error) {
		seen = append(seen, v[0])
		return Int(0), nil
	}})
	shareEval(t, in, h, `list_push(a,5), keep(a), list_push(a,6), keep(a), list_push(a,7)`)
	if seen[0].String() != "[1,2,3,4,5]" || seen[1].String() != "[1,2,3,4,5,6]" {
		t.Error("host function arguments", seen)
	}
}

func TestDataShareHooksAndGuards(t *testing.T) {
	t.Run("VARCHANGE", func(t *testing.T) {
		in, h := newTest(nil)
		if err := in.EnableHookEvents("VARCHANGE"); err != nil {
			t.Fatal(err)
		}
		shareEval(t, in, h, `list_push(g,1), list_push(g,2)`)
		in.Define("seen", "/if ({1} =~ 'g') /test list_push(log,g), last:=g%; /endif")
		in.Run("/def -hVARCHANGE h = /seen %%*")
		shareEval(t, in, h, `list_push(g,3)`)
		shareEval(t, in, h, `list_push(g,4)`)
		if got := peek(in, "log") + peek(in, "last"); got != "[[1,2,3],[1,2,3,4]][1,2,3,4]" {
			t.Error(got)
		}
		in.Run("/undef h")
		shareEval(t, in, h, `list_push(g,5)`)
		shareEval(t, in, h, `list_push(g,6)`)
		if got := peek(in, "log") + peek(in, "last"); got != "[[1,2,3],[1,2,3,4]][1,2,3,4]" {
			t.Error("after the hook went:", got)
		}
	})
	t.Run("lock", func(t *testing.T) {
		in, h := newTest(nil)
		shareEval(t, in, h, `list_push(g,1), list_push(g,2)`)
		if !isOwned(in, "g") {
			t.Fatal("not owned")
		}
		if err := in.Policy.Lockset(in.Policy.Enter(perm.Source{Channel: perm.AdminFile}), "g", false); err != nil {
			t.Fatal(err)
		}
		h.out = nil
		in.Run("/test list_push(g,3)")
		in.Run("/test c:=g, list_push(c,4)")
		if peek(in, "g") != "[1,2]" || peek(in, "c") != "[1,2,4]" || len(h.out) == 0 {
			t.Error(peek(in, "g"), peek(in, "c"), h.out)
		}
	})
	t.Run("jail-refusal", func(t *testing.T) {
		in, h := newTest(nil)
		shareEval(t, in, h, `list_push(g,1), list_push(g,2)`)
		in.Do(perm.Source{Channel: perm.Server}, func() { in.Run("/test list_push(g,3)") })
		if peek(in, "g") != "[1,2]" || !isOwned(in, "g") {
			t.Error(peek(in, "g"), h.out)
		}
	})
}

// A suspended run keeps its locals and stack while the host and other calls go
// on.
func TestDataShareSuspend(t *testing.T) {
	in, h := suspending(t, "/def f = /let l=%; /test l:=list_new()%; /let i=0%; /while (i < 3000) /test list_push(l,i), list_push(g,i), ++i%; /done%; /echo $[list_len(l)] $[list_len(g)]\n")
	if in.StartExec("/f", "", func(Value) {}) {
		t.Fatal("not suspended")
	}
	var held []Value
	var texts []string
	for n := 0; in.Suspended(); n++ {
		if v, ok := in.Var("g"); ok && n%2 == 0 {
			held, texts = append(held, v), append(texts, v.String())
		}
		if n%3 == 1 {
			// Change the global from outside, and copy it from inside a call.
			in.Run("/test list_push(g,-1), copy:=g, list_push(g,-2), list_pop(g), list_pop(g)")
		}
		in.Resume()
	}
	for i, v := range held {
		if v.String() != texts[i] {
			t.Fatalf("copy %d changed from %s to %s", i, texts[i], v)
		}
	}
	if len(held) < 3 || strings.Join(h.out, "|") != "3000 3000" {
		t.Error(len(held), h.out)
	}
}

// Random changes and copies among variables, against a model that always
// copies.
func TestDataShareRandom(t *testing.T) {
	names := []string{"a", "b", "c", "d"}
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 7))
		in, h := newTest(nil)
		model := map[string][]string{}
		text := func(l []string) string { return "[" + strings.Join(l, ",") + "]" }
		var held []Value
		var want []string
		for _, n := range names {
			shareEval(t, in, h, n+`:=list_new()`)
			model[n] = nil
		}
		// Long runs without a copy, to pass the limit on what is recorded.
		copies := []int{2, 10, 200, 1000}[seed%4]
		for step := range 1500 {
			n, m := names[r.IntN(len(names))], names[r.IntN(len(names))]
			l := model[n]
			var expr string
			switch {
			case r.IntN(copies) == 0:
				switch r.IntN(3) {
				case 0:
					expr = m + ":=" + n
					model[m] = append([]string(nil), l...)
				case 1:
					v, _ := in.Var(n)
					held, want = append(held, v), append(want, text(l))
					continue
				default:
					v := shareEval(t, in, h, `list_new(`+n+`)`)
					held, want = append(held, v), append(want, "["+text(l)+"]")
					continue
				}
			default:
				x := fmt.Sprint(step)
				switch k := r.IntN(6); {
				case k == 0 && len(l) > 0:
					expr = "list_pop(" + n + ")"
					model[n] = l[: len(l)-1 : len(l)-1]
				case k == 1 && len(l) > 0:
					i := r.IntN(len(l))
					expr = fmt.Sprintf("list_set(%s,%d,%s)", n, i, x)
					model[n] = append(append(append([]string(nil), l[:i]...), x), l[i+1:]...)
				case k == 2 && len(l) > 0:
					i := r.IntN(len(l))
					expr = fmt.Sprintf("list_del(%s,%d)", n, i)
					model[n] = append(append([]string(nil), l[:i]...), l[i+1:]...)
				case k == 3:
					i := r.IntN(len(l) + 1)
					expr = fmt.Sprintf("list_insert(%s,%d,%s)", n, i, x)
					model[n] = append(append(append([]string(nil), l[:i]...), x), l[i:]...)
				default:
					expr = fmt.Sprintf("list_push(%s,%s)", n, x)
					model[n] = append(append([]string(nil), l...), x)
				}
			}
			shareEval(t, in, h, expr)
			if step%97 == 0 || step == 1499 {
				for _, n := range names {
					if got := peek(in, n); got != text(model[n]) {
						t.Fatalf("seed %d step %d (%s): %s is %s, want %s", seed, step, expr, n, got, text(model[n]))
					}
				}
			}
		}
		for i, v := range held {
			if v.String() != want[i] {
				t.Fatalf("seed %d: held copy %d is %s, want %s", seed, i, v, want[i])
			}
		}
	}
}

// Sets with many deletes compact their storage while copies are held.
func TestDataShareCompact(t *testing.T) {
	in, h := newTest(nil)
	for i := range 60 {
		shareEval(t, in, h, fmt.Sprintf(`set_add(s,"%d")`, i))
	}
	var held []Value
	var want []string
	for i := range 55 {
		if i%7 == 0 {
			v, _ := in.Var("s")
			held, want = append(held, v), append(want, v.String())
		}
		shareEval(t, in, h, fmt.Sprintf(`set_del(s,"%d")`, i))
		shareEval(t, in, h, fmt.Sprintf(`set_add(s,"n%d")`, i))
		shareEval(t, in, h, fmt.Sprintf(`set_del(s,"n%d")`, i))
	}
	for i, v := range held {
		if v.String() != want[i] {
			t.Errorf("copy %d is %s, want %s", i, v, want[i])
		}
	}
	if got := peek(in, "s"); got != `["55","56","57","58","59"]` {
		t.Error(got)
	}
}

// The point of it: a variable's own container is changed without allocating.
func TestDataShareNoAllocWhenOwned(t *testing.T) {
	in, h := newTest(nil)
	shareEval(t, in, h, `m:=map_new()`)
	in.Define("go", `/test map_set(m,"k",1), map_has(m,"k"), map_get(m,"k"), map_len(m), whatis(m)`)
	in.Exec("/go")
	before := in.vars["m"].global.ref
	in.Exec("/go")
	if !isOwned(in, "m") || in.vars["m"].global.ref != before {
		t.Error("m was not changed in place", h.out)
	}
}

// A copy before every change: what old versions record is bounded.
func TestDataShareEveryStep(t *testing.T) {
	in, h := newTest(nil)
	shareEval(t, in, h, `list_push(a,0)`)
	var held []Value
	var want []string
	for i := range 400 {
		v, _ := in.Var("a")
		if i%9 == 0 {
			held, want = append(held, v), append(want, peek(in, "a"))
		}
		shareEval(t, in, h, fmt.Sprintf(`list_set(a,0,%d)`, i))
	}
	for i := len(held) - 1; i >= 0; i-- {
		if held[i].String() != want[i] {
			t.Errorf("copy %d is %s, want %s", i, held[i], want[i])
		}
	}
}
