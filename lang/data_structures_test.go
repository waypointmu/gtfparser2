package lang

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Tests of docs/specification/core/20-data-structures.md by rule ID. None of these
// features exists in tf.

type dataCase struct{ id, script, want string }

// The script lines run as a loaded file; show prints the value of an
// expression.
const showDef = "/def show = /test echo(%*)\n"

func runData(t *testing.T, cases []dataCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			if got := runFile(t, showDef+c.script, true); got != c.want {
				t.Errorf("script:\n%s\ngot:\n%s\nwant:\n%s", c.script, got, c.want)
			}
		})
	}
}

// eval evaluates expressions one after another in one engine and compares
// their text; a diagnostic is reported as the value.
type evalCase struct{ expr, want string }

func runEvals(t *testing.T, id string, cases []evalCase) {
	t.Helper()
	t.Run(id, func(t *testing.T) {
		in, h := newTest(nil)
		for _, c := range cases {
			h.out = nil
			v, err := in.EvalExpr(c.expr)
			got := v.String()
			if err != nil {
				got = "error: " + err.Error()
			}
			if len(h.out) > 0 {
				got = strings.Join(h.out, "\n")
			}
			if got != c.want {
				t.Errorf("%s\ngot:  %s\nwant: %s", c.expr, got, c.want)
			}
		}
	})
}

func TestDataModel(t *testing.T) {
	runEvals(t, "DATA-01", []evalCase{
		{`list_len(list_new(1,2))`, "2"},
		{`whatis(map_new())`, "map"},
		{`whatis(set_new())`, "set"},
		{`whatis(queue_new())`, "queue"},
		{`whatis(ring_new(2))`, "queue"},
		{`whatis(table_new("id"))`, "table"},
		{`whatis(patset_new())`, "patset"},
	})
	runData(t, []dataCase{
		{"DATA-01-list-command", "/def aaa = x\n/test list(\"aaa\")", "% 2: /def aaa = x"},
		{"PROP-00", "/def list_len = /return \"mine\"\n/show list_len(list_new(1))\n/def map_set = /result \"%#\"\n/show map_set(n)", "mine\n1"},
		{"PROP-00-arity", "/def list_new = /return {#}\n/show list_new(1,2,3)", "3"},
		{"PROP-00-undef", "/def set_len = /return 7\n/def f = /show set_len(set_new(1,2))\n/f\n/undef set_len\n/f", "7\n2"},
		{"PROP-00-variable", "/set list_len=4\n/show list_len\n/show list_len(list_new())", "4\n0"},
	})
	runEvals(t, "DATA-02", []evalCase{
		{`a:=list_new(1), b:=a, list_push(b,2), list_len(a)`, "1"},
		{`list_len(b)`, "2"},
		{`list_push(a,9), strcat(a, b)`, "[1,9][1,2]"},
		{`m:=map_new("in", a), list_push(a,8), strcat(m, a)`, `{"in":[1,9]}[1,9,8]`},
		{`x:=list_new(1), list_push(x, x), list_push(x, x), x`, "[1,[1],[1,[1]]]"},
		{`y:=map_new(), map_set(y, "self", y), y`, `{"self":{}}`},
	})
	runData(t, []dataCase{
		{"DATA-02-return", "/test a:=list_new(1)\n/def f = /return a\n/test b:=f()\n/test list_push(b,2)\n/show strcat(a,b)", "[1][1,2]"},
		{"DATA-03", "/def f = /test x:=0%; /let l=0%; /test l:=list_new(1), list_push(l,2), x:=list_len(l)\n/f\n/show strcat(x, \"/\", l)", "2/"},
		{"DATA-03-local", "/def f = /let l=0%; /test l:=list_new(1), list_push(l,2)%; /show l\n/f", "[1,2]"},
		{"DATA-04", "/def g = /set s=$[list_new(1)]\n/g\n/show s\n/show list_len(json_decode(s))\n/def f = /test echo(list_len(s))\n/f", "[1]\n1\n! f: list_len: not a list"},
		{"DATA-04-param", "/def f = /echo %1\n/test f(list_new(1,2))", "[1,2]"},
		{"DATA-04-set", "/test l:=list_new(1)\n/set s=%l\n/show whatis(s)", "id:string"},
		{"DATA-05-missing", "/def f = /test list_pop(nope)%; /echo no\n/f", "! f: list_pop: no such variable: nope"},
		{"DATA-05-create", "/test list_push(a,1), map_set(b,\"k\",1), set_add(c,1), queue_push(d,1)\n/show strcat(a,b,c,d)", `[1]{"k":1}["1"][1]`},
		{"DATA-05-string", "/set a=x\n/def f = /test list_push(a,1)\n/f\n/show a", "! f: list_push: not a list\nx"},
		{"DATA-05-special", "/def f = /test list_push(borg,1)\n/f\n/show borg", "! f: list_push: not a list\non"},
	})
	runEvals(t, "DATA-06", []evalCase{
		{`!list_new()`, "1"},
		{`!list_new(0)`, "0"},
		{`list_new(5) ? "t" : "f"`, "t"},
		{`map_new() ?: "empty"`, "empty"},
		{`list_new(5) + 1`, "1"},
		{`-list_new(5)`, "0"},
		{`+list_new(5)`, "0"},
		{`abs(list_new(5))`, "0"},
		{`list_new(1) =~ "[1]"`, "1"},
		{`data_eq(map_new("a",1,"b",2), map_new("b",2,"a",1))`, "1"},
		{`data_eq(list_new(1,2), list_new(2,1))`, "0"},
		{`data_eq(list_new("1"), list_new(1))`, "1"},
		{`data_eq(list_new(), set_new())`, "0"},
	})
	runEvals(t, "DATA-07", []evalCase{
		{`list_get(list_new("a","b"),-1)`, "b"},
		{`list_get(list_new("a","b"),2)`, ""},
		{`list_get(list_new("a","b"),-3,"d")`, "d"},
		{`l:=list_new(1), list_set(l,-1,2), l`, "[2]"},
		{`list_set(l,1,3)`, "! list_set: index out of range"},
		{`l`, "[2]"},
	})
	runData(t, []dataCase{
		{"DATA-08", "/def f = /test l:=list_new(1)%; /test list_insert(l,9,2)%; /echo no\n/f\n/show l", "! f: list_insert: index out of range\n[1]"},
		{"DATA-08-arity", "/def f = /test list_len()%; /echo no\n/f", "! f: list_len: found 0 arguments, expected 1"},
	})
}

func TestDataLists(t *testing.T) {
	runEvals(t, "DATA-10", []evalCase{
		{`l:=list_new(1,2,3), list_push(l,4,5)`, "5"},
		{`list_pop(l)`, "5"},
		{`list_insert(l,0,0), list_insert(l,-1,"x"), l`, `[0,1,2,3,"x",4]`},
		{`list_del(l,-2), list_del(l,0), list_del(l,0,9), l`, "[]"},
		{`list_pop(l)`, ""},
		{`list_push(l,1,2,3,4), list_del(l,1,2), l`, "[1,4]"},
		{`list_find(list_new("a","b","a"),"a",1)`, "2"},
		{`list_find(list_new("a"),"z")`, "-1"},
		{`list_find(list_new(list_new(1)),list_new(1))`, "0"},
		{`list_concat(list_new(1),list_new(2))`, "[1,2]"},
		{`list_reverse(list_new(1,2,3))`, "[3,2,1]"},
		{`list_join(list_split("a,b",","),"+")`, "a+b"},
		{`list_len(list_split("",","))`, "0"},
	})
	runEvals(t, "DATA-11", []evalCase{
		{`list_slice(list_new(0,1,2,3,4),1,-1)`, "[1,2,3]"},
		{`list_slice(list_new(0,1,2,3,4),4,-6,-2)`, "[4,2,0]"},
		{`list_slice(list_new(0,1,2,3,4),0,99,2)`, "[0,2,4]"},
		{`list_slice(list_new(0,1,2),-99)`, "[0,1,2]"},
		{`list_slice(list_new(0,1,2),2,2)`, "[]"},
		{`list_slice(list_new(),0,1,-1)`, "[]"},
		{`list_slice(list_new(1),0,1,0)`, "! list_slice: step must not be 0"},
	})
	runEvals(t, "DATA-12", []evalCase{
		{`list_sort(list_new("b","a","C"),"icase")`, `["a","b","C"]`},
		{`list_sort(list_new("b","a","C"))`, `["C","a","b"]`},
		{`list_sort(list_new(10,9,"x",1.5,"a"),"num")`, `[1.5,9,10,"x","a"]`},
		{`list_sort(list_new(1,"x",3),"num desc")`, `[3,1,"x"]`},
		{`list_sort(list_new("a","B","b","A"),"icase desc")`, `["B","b","a","A"]`},
		{`list_sort(list_new(map_new("n",2),map_new("n",1)),"num key=n")`, `[{"n":1},{"n":2}]`},
		{`list_sort(list_new(list_new("x",2),list_new("y",1)),"key=1 num")`, `[["y",1],["x",2]]`},
		{`list_sort(list_new(),"bogus")`, `! list_sort: unknown order "bogus"`},
	})
	runData(t, []dataCase{
		{"DATA-13", "/def down = /return {2}-{1}\n/show list_sort(list_new(1,3,2),\"by=down\")", "[3,2,1]"},
		{"DATA-13-json", "/def byn = /return list_get(json_decode({1}),0) - list_get(json_decode({2}),0)\n/show list_sort(list_new(list_new(2),list_new(1)),\"by=byn\")", "[[1],[2]]"},
		{"DATA-13-error", "/def bad = /return 1/0\n/def f = /test r:=list_sort(list_new(1,2),\"by=bad\")%; /echo no\n/f\n/show whatis(r)",
			"! bad: division by zero\n! f: list_sort: comparator failed\nid:"},
		{"DATA-13-mutates", "/test l:=list_new(3,1,2)\n/def c = /test list_push(l,0)%; /return {1}-{2}\n/show list_sort(l,\"by=c\")\n/def d = /test list_pop(l)%; /return {1}-{2}\n/show list_bsearch(list_new(1,2,3),2,\"by=d\")", "[1,2,3]\n1"},
		{"DATA-13-none", "/def f = /test list_sort(list_new(1,2),\"by=nomacro\")\n/f", "! f: list_sort: no such macro: nomacro"},
	})
	t.Run("DATA-13-inconsistent", func(t *testing.T) {
		in, _ := newTest(nil)
		in.RegisterCommand("die", func(in *Interp, _ string) Value { return Int(int64(rand.IntN(3) - 1)) })
		in.Run("/def c = /return $[1]-1+$(/die)")
		var args []string
		for i := range 60 {
			args = append(args, strconv.Itoa(i))
		}
		v, err := in.EvalExpr(`list_sort(list_new(` + strings.Join(args, ",") + `),"by=c")`)
		if err != nil || v.Kind() != KList {
			t.Fatal(v, err)
		}
		got := strings.Split(strings.Trim(v.String(), "[]"), ",")
		slices.Sort(got)
		slices.Sort(args)
		if !slices.Equal(got, args) {
			t.Error("not a permutation:", got)
		}
	})
	t.Run("DATA-13-budget", func(t *testing.T) {
		got := runFile(t, "/set max_iter=0\n/set max_instr=1000\n/def c = /while (1) /done\n/test r:=list_sort(list_new(1,2),\"by=c\")\n/test echo(whatis(r))", true)
		if !strings.Contains(got, "max_instr") || strings.Contains(got, "id:list") {
			t.Error(got)
		}
	})
	runEvals(t, "DATA-14", []evalCase{
		{`list_bsearch(list_new(1,3,5),3,"num")`, "1"},
		{`list_bsearch(list_new(1,3,5),4,"num")`, "-3"},
		{`list_bsearch(list_new(1,3,3,3),3,"num")`, "1"},
		{`list_bsearch(list_new(),3)`, "-1"},
		{`list_bsearch(list_new(5,3,1),1,"num desc")`, "2"},
		{`list_bsearch(list_new(map_new("n",1),map_new("n",4)),4,"num key=n")`, "1"},
		{`list_bsearch(list_new(5,1,3),3,"num") < 3`, "1"},
	})
	runEvals(t, "DATA-15", []evalCase{
		{`list_range(list_new(1,3,5,7),2,5,"num")`, "[3,5]"},
		{`list_range(list_new(1,3,5,7),1,7,"num")`, "[1,3,5,7]"},
		{`list_range(list_new(1,3,5,7),8,9,"num")`, "[]"},
		{`list_range(list_new(7,5,3,1),2,5,"num desc")`, "[5,3]"},
		{`list_range(list_new(1,3),3,1,"num")`, "[]"},
	})
	runEvals(t, "DATA-16", []evalCase{
		{`b:=list_new(list_new(1,9,"a"),list_new(20,29,"b")), list_block(b,25)`, "1"},
		{`list_block(b,15)`, "-1"},
		{`list_block(b,0)`, "-1"},
		{`list_block(b,9)`, "0"},
		{`list_block(list_new(list_new("a","c"),list_new("m","p")),"N","icase")`, "1"},
		{`list_block(list_new(1),1)`, "! list_block: an element is not a block"},
	})
}

func TestDataMapsSetsQueues(t *testing.T) {
	runEvals(t, "DATA-20", []evalCase{
		{`map_set(m,"b",1)`, "1"},
		{`map_set(m,"a",2)`, "1"},
		{`map_keys(m)`, `["b","a"]`},
		{`map_set(m,"b",3)`, "0"},
		{`m`, `{"b":3,"a":2}`},
		{`map_get(m,"B","no")`, "no"},
		{`map_has(m,"a")`, "1"},
		{`map_del(m,"b")`, "1"},
		{`map_del(m,"b")`, "0"},
		{`map_set(m,"b",4), map_keys(m)`, `["a","b"]`},
		{`map_values(m)`, "[2,4]"},
		{`map_len(m)`, "2"},
		{`map_new("a")`, "! map_new: a key has no value"},
	})
	runEvals(t, "DATA-25", []evalCase{
		{`set_len(set_new("a","a","b"))`, "2"},
		{`set_len(set_new(1,"1"))`, "1"},
		{`set_add(s,"a","b","a")`, "2"},
		{`set_add(s,"a","c")`, "1"},
		{`set_items(s)`, `["a","b","c"]`},
		{`set_has(s,"c")`, "1"},
		{`set_del(s,"b")`, "1"},
		{`set_del(s,"b")`, "0"},
		{`set_union(s,set_new("z","a"))`, `["a","c","z"]`},
		{`set_inter(s,set_new("z","c"))`, `["c"]`},
		{`set_diff(s,set_new("c"))`, `["a"]`},
		{`set_from(list_new("q","q"))`, `["q"]`},
	})
	runEvals(t, "DATA-30", []evalCase{
		{`queue_push(q,1,2)`, "2"},
		{`queue_pop(q)`, "1"},
		{`queue_push_front(q,0), queue_push(q,3), q`, "[0,2,3]"},
		{`queue_peek(q)`, "0"},
		{`queue_peek(q,-1)`, "3"},
		{`queue_peek(q,5)`, ""},
		{`queue_pop_back(q)`, "3"},
		{`queue_len(q)`, "2"},
		{`queue_items(q)`, "[0,2]"},
		{`queue_pop(q), queue_pop(q), queue_pop(q)`, ""},
		{`queue_from(list_new(4,5))`, "[4,5]"},
	})
	runEvals(t, "DATA-31", []evalCase{
		{`r:=ring_new(2), queue_push(r,1,2,3), r`, "[2,3]"},
		{`c:=r, queue_push(r,4), strcat(c,r)`, "[2,3][3,4]"},
		{`queue_push_front(r,0), r`, "[0,3]"},
		{`queue_push(r,5,6,7,8), r`, "[7,8]"},
		{`ring_new(0)`, "! ring_new: size out of range"},
	})
}

func TestDataTables(t *testing.T) {
	runEvals(t, "DATA-40", []evalCase{
		{`t:=table_new("id"), table_put(t,map_new("id","a","hp",1))`, "1"},
		{`table_put(t,map_new("id","a","hp",1))`, "0"},
		{`table_len(t)`, "1"},
		{`table_put(t,map_new("hp",1))`, "! table_put: a record has no id"},
		{`table_put(t,5)`, "! table_put: a record is not a map"},
		{`table_get(t,"a")`, `{"id":"a","hp":1}`},
		{`table_get(t,"z")`, ""},
		{`table_put(t,map_new("id","b")), table_keys(t)`, `["a","b"]`},
		{`table_rows(t)`, `[{"id":"a","hp":1},{"id":"b"}]`},
		{`table_del(t,"a")`, "1"},
		{`table_del(t,"a")`, "0"},
		{`table_from("k",list_new(map_new("k",1),map_new("k",1,"v",2)))`, `[{"k":1,"v":2}]`},
		{`r:=table_get(t,"b"), map_set(r,"hp",9), strcat(table_get(t,"b"), r)`, `{"id":"b"}{"id":"b","hp":9}`},
	})
	for _, indexed := range []string{"", `,list_new("hp","n")`} {
		runEvals(t, "DATA-41-42 "+indexed, []evalCase{
			{`t:=table_new("id"` + indexed + `), table_put(t,map_new("id","a","hp",1,"n","B")), table_put(t,map_new("id","b","hp",10)), table_put(t,map_new("id","c","hp",1,"n","a")), table_put(t,map_new("id","d","n","b"))`, "1"},
			{`table_find(t,"hp",1)`, `[{"id":"a","hp":1,"n":"B"},{"id":"c","hp":1,"n":"a"}]`},
			{`table_find(t,"n","b")`, `[{"id":"d","n":"b"}]`},
			{`table_keys(table_from("id",table_range(t,"hp",1,9,"num")))`, `["a","c"]`},
			{`table_keys(table_from("id",table_range(t,"hp",1,10)))`, `["a","c","b"]`},
			{`table_keys(table_from("id",table_range(t,"n","a","b")))`, `["c","d"]`},
			// The index follows changes.
			{`table_put(t,map_new("id","a","hp",10.0)), table_put(t,map_new("id","e","hp",2)), table_del(t,"c")`, "1"},
			{`table_find(t,"hp",1)`, "[]"},
			{`table_keys(table_from("id",table_range(t,"hp",2,10,"num")))`, `["e","a","b"]`},
			{`table_range(t,"hp","x",2,"num")`, "! table_range: a bound is not a number"},
			// A copy keeps what it had.
			{`u:=t, table_del(t,"b"), table_keys(table_from("id",table_find(u,"hp",10)))`, `["b"]`},
			{`table_keys(table_from("id",table_find(t,"hp",10)))`, `[]`},
			{`table_keys(table_from("id",table_find(u,"hp",10)))`, `["b"]`},
		})
	}
	runEvals(t, "DATA-42", []evalCase{
		{`t:=table_new("id"), table_put(t,map_new("id",1,"f","x")), a:=strcat(table_find(t,"f","x")), table_index(t,"f"), a =~ strcat(table_find(t,"f","x"))`, "1"},
	})
}

func TestDataPatternSets(t *testing.T) {
	runEvals(t, "DATA-50", []evalCase{
		{`p:=patset_new(), patset_add(p,"x","a*")`, "1"},
		{`patset_add(p,"x","b*"), patset_len(p)`, "1"},
	})
	t.Run("DATA-50-warns", func(t *testing.T) {
		in, h := newTest(nil)
		in.EvalExpr(`p:=patset_new()`)
		in.EvalExpr(`"a" =/ "[ab"`)
		same := slices.Clone(h.out)
		h.out = nil
		v, _ := in.EvalExpr(`patset_add(p,"bad","[ab")`)
		if len(same) == 0 || !slices.Equal(h.out, same) || v.String() != "0" {
			t.Error(v, h.out, "want", same)
		}
	})
	runEvals(t, "DATA-51", []evalCase{
		{`p:=patset_new(), patset_add(p,"x","a*"), patset_add(p,"y","*z"), patset_match(p,"abz")`, `["x","y"]`},
		{`patset_add(p,"s","abz","simple"), patset_add(p,"u","bz","substr"), patset_add(p,"r","^a.z$","regexp"), patset_match(p,"abz")`, `["x","y","s","u","r"]`},
		{`patset_match(p,"ABZ")`, `["x","y","r"]`},
		{`patset_add(p,"x","q*"), patset_del(p,"y"), patset_match(p,"abz")`, `["s","u","r"]`},
		{`patset_del(p,"y")`, "0"},
		{`patset_len(p)`, "4"},
		{`c:=p, patset_del(p,"s"), strcat(patset_match(c,"abz"), patset_match(p,"abz"))`, `["s","u","r"]["u","r"]`},
		{`patset_add(p,"m","x","nope")`, `! patset_add: Invalid -m value "nope".  Valid values are: simple (0), glob (1), regexp (2), substr (3)`},
		{`patset_new("regexp")`, `[]`},
		{`q:=patset_new("substr"), patset_add(q,"1","B"), q`, `[["1","substr","B"]]`},
	})
	runData(t, []dataCase{
		{"DATA-52", "/test p:=patset_new(\"regexp\"), patset_add(p,\"g\",\"^(\\\\w+) says (.*)\")\n/def f = /test patset_first(p,\"Bo says hi\")%; /echo %P1/%P2\n/f\n/show patset_first(p,\"none\")", "Bo/hi\n"},
	})
	// DATA-51 against testing each pattern alone, over random sets that change.
	t.Run("DATA-51-random", func(t *testing.T) {
		in, h := newTest(nil)
		r := rand.New(rand.NewPCG(1, 2))
		word := func() string {
			const letters = "abAB1 "
			b := make([]byte, 1+r.IntN(6))
			for i := range b {
				b[i] = letters[r.IntN(len(letters))]
			}
			return string(b)
		}
		in.EvalExpr(`p:=patset_new()`)
		type pat struct {
			style MatchStyle
			src   string
		}
		pats := map[string]pat{}
		var order []string
		for range 1500 {
			id := strconv.Itoa(r.IntN(80))
			if r.IntN(4) == 0 {
				in.EvalExpr(fmt.Sprintf(`patset_del(p,%q)`, id))
				delete(pats, id)
				order = slices.DeleteFunc(order, func(s string) bool { return s == id })
				continue
			}
			p := pat{MatchStyle(r.IntN(4)), word()}
			switch {
			case p.style == MatchGlob && r.IntN(2) == 0:
				p.src = "*" + p.src + "*"
			case p.style == MatchGlob && r.IntN(3) == 0:
				p.src += "?" + word()
			}
			in.EvalExpr(fmt.Sprintf(`patset_add(p,%q,%q,%q)`, id, p.src, styleName(p.style)))
			if _, had := pats[id]; !had {
				order = append(order, id)
			}
			pats[id] = p
			text := word() + word() + word()
			var want []string
			for _, id := range order {
				m, err := in.matcher(pats[id].style, pats[id].src)
				if err != nil {
					t.Fatal(err)
				}
				if _, ok := m.Match(text); ok {
					want = append(want, id)
				}
			}
			v, _ := in.EvalExpr(fmt.Sprintf(`list_join(patset_match(p,%q),",")`, text))
			if v.String() != strings.Join(want, ",") {
				t.Fatalf("text %q: got %s, want %v (%v)", text, v.String(), want, h.out)
			}
		}
	})
}

func TestDataJSON(t *testing.T) {
	runEvals(t, "DATA-60", []evalCase{
		{`strcat(map_new("a",1))`, `{"a":1}`},
		{`json_encode(list_new(1,2.5,"3",-0.5,1.0/4))`, `[1,2.5,"3",-0.5,0.25]`},
		{`json_encode(list_new(1e3))`, `[1000.0]`},
		{`json_encode("q\"\\<" )`, `"q\"\\<"`},
		{`json_encode(char(10))`, `"\n"`},
		{`json_encode(char(1))`, `"\u0001"`},
		{`json_encode(char(255))`, `"ÿ"`}, // char() is Unicode (ENH-02)
		{`json_encode(set_new(1))`, `["1"]`},
		{`json_encode(table_new("k"))`, `[]`},
	})
	runEvals(t, "DATA-61", []evalCase{
		{`json_decode("[true,null]")`, `[1,""]`},
		{`l:=json_decode("{\"z\":1,\"a\":[2.5,-1.25,1e2,\"s\"],\"\":{}}"), l`, `{"z":1,"a":[2.5,-1.25,100.0,"s"],"":{}}`},
		{`map_keys(l)`, `["z","a",""]`},
		{`map_get(l,"z") + 1`, "2"},
		{`json_decode(" 7 ")`, "7"},
		{`json_decode("[1,]")`, "! json_decode: invalid JSON"},
		{`json_decode("[1] x")`, "! json_decode: invalid JSON"},
		{`json_decode("")`, "! json_decode: invalid JSON"},
	})
}

func TestDataLimits(t *testing.T) {
	t.Run("DATA-82", func(t *testing.T) {
		in, h := newTest(nil)
		eval := func(e string) string {
			h.out = nil
			v, _ := in.EvalExpr(e)
			return strings.Join(append(h.out, v.String()), "|")
		}
		eval(`d:=list_new()`)
		for i := 2; i <= 64; i++ {
			eval(`d:=list_new(d)`)
		}
		if len(h.out) != 0 {
			t.Fatal(h.out)
		}
		before := eval(`d`)
		if got := eval(`d:=list_new(d)`); !strings.HasPrefix(got, "! list_new: nested too deeply") {
			t.Error(got)
		}
		if got := eval(`list_push(d,d)`); !strings.HasPrefix(got, "! list_push: nested too deeply") || eval(`d`) != before {
			t.Error(got)
		}
		if got := eval(`json_decode(strcat(strrep("[",65),strrep("]",65)))`); !strings.HasPrefix(got, "! json_decode: nested too deeply") {
			t.Error(got)
		}
		in.DataLimits = DataLimits{Elements: 3, Bytes: 100}
		eval(`l:=list_new(1,2,3)`)
		for _, e := range []string{`list_push(l,4)`, `list_insert(l,0,4)`, `list_concat(l,l)`, `list_split("a,b,c,d",",")`} {
			if got := eval(e); !strings.Contains(got, "too many elements") {
				t.Error(e, got)
			}
		}
		if got := eval(`list_set(l,0,strrep("x",200))`); !strings.Contains(got, "too large") {
			t.Error(got)
		}
		if got := eval(`l`); got != "[1,2,3]" {
			t.Error("changed:", got)
		}
		if got := eval(`r:=ring_new(3), queue_push(r,1,2,3,4,5), r`); got != "[3,4,5]" {
			t.Error(got)
		}
	})
}

func TestDataLanes(t *testing.T) {
	untrusted := perm.Source{Channel: perm.Server}
	t.Run("DATA-80-protected", func(t *testing.T) {
		in, h := newTest(nil)
		in.Run("/test g:=list_new(1)")
		in.Do(untrusted, func() { in.Run("/test list_push(g,2), list_push(mine,1)") })
		v, _ := in.EvalExpr("strcat(g, mine)")
		// Another's global needs var.write; an untrusted script's own does not.
		if v.String() != "[1][1]" {
			t.Error(v, h.out)
		}
	})
	t.Run("DATA-80-lockset", func(t *testing.T) {
		in, h := newTest(nil)
		in.Run("/test g:=map_new(\"a\",1)")
		admin := in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
		if err := in.Policy.Lockset(admin, "g", false); err != nil {
			t.Fatal(err)
		}
		h.out = nil
		v := in.Run("/test map_set(g,\"b\",2)")
		got, _ := in.EvalExpr("g")
		if got.String() != `{"a":1}` || len(h.out) == 0 || v.Bool() {
			t.Error(got, h.out, v)
		}
	})
	t.Run("DATA-80-varchange", func(t *testing.T) {
		in, h := newTest(nil)
		if err := in.EnableHookEvents("VARCHANGE"); err != nil {
			t.Fatal(err)
		}
		in.Run("/test g:=list_new(1), old:=g")
		in.Run("/def -hVARCHANGE h = /echo %%*")
		h.out = nil
		in.Run("/test list_push(g,2)")
		v, _ := in.EvalExpr("strcat(old, g)")
		if strings.Join(h.out, "\n") != "g [1,2]" || v.String() != "[1][1,2]" {
			t.Error(h.out, v)
		}
	})
	t.Run("DATA-81", func(t *testing.T) {
		in, h := newTest(nil)
		in.Run("/test shown:=list_new(1), hidden:=list_new(1)")
		user := in.Policy.Enter(perm.Source{Channel: perm.UserFile})
		jailed, _, err := in.Policy.NewJail(user, user, perm.JailSpec{World: "w", Expose: []string{"shown"}})
		if err != nil {
			t.Fatal(err)
		}
		run := func(script string) {
			in.entry(jailed, func() { in.pushText(fLine, script, in.typed(), false, rCmd, true) })
		}
		run("/test copy:=shown, list_push(copy,2), echo(strcat(shown, copy))")
		run("/test list_push(shown,9)")
		run("/test list_push(hidden,9)")
		v, _ := in.EvalExpr("strcat(shown, hidden)")
		if v.String() != "[1][1]" || h.out[0] != "[1][1,2]" {
			t.Error(v, h.out)
		}
	})
	t.Run("LANE-47", func(t *testing.T) {
		in, h := newTest(nil)
		admin := in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
		if err := in.Policy.DenyCommand(admin, "user", "list_new"); err != nil {
			t.Fatal(err)
		}
		// A host call naming no source is untrusted once a rule exists
		// (LANE-03), so say who is asking.
		var v Value
		in.Do(perm.Source{Channel: perm.UserFile}, func() { v, _ = in.EvalExpr("list_new(1)") })
		if v.String() != "" || len(h.out) != 1 {
			t.Error(v, h.out)
		}
	})
}

// Random changes to several copies of each kind, against plain Go models: the
// copies are independent whatever order they are read and changed in.
func TestDataCopies(t *testing.T) {
	in, h := newTest(nil)
	r := rand.New(rand.NewPCG(7, 7))
	eval := func(e string) string {
		v, err := in.EvalExpr(e)
		if err != nil || len(h.out) > 0 {
			t.Fatal(e, err, h.out)
		}
		return v.String()
	}
	const vars = 4
	var lists, queues [vars][]int
	var maps [vars][][2]int
	for i := range vars {
		eval(fmt.Sprintf(`l%d:=list_new(), q%d:=queue_new(), m%d:=map_new()`, i, i, i))
	}
	for step := range 30000 {
		i, j, n := r.IntN(vars), r.IntN(vars), r.IntN(40)
		if step%3000 > 1500 { // long runs on one, past the chain bound
			i = 0
		}
		switch r.IntN(14) {
		case 0:
			eval(fmt.Sprintf(`l%d:=l%d`, i, j))
			lists[i] = slices.Clone(lists[j])
		case 1, 2:
			eval(fmt.Sprintf(`list_push(l%d,%d)`, i, n))
			lists[i] = append(lists[i], n)
		case 3:
			eval(fmt.Sprintf(`list_pop(l%d)`, i))
			lists[i] = lists[i][:max(len(lists[i])-1, 0)]
		case 4:
			if k := len(lists[i]); k > 0 {
				at := r.IntN(k)
				switch r.IntN(3) {
				case 0:
					eval(fmt.Sprintf(`list_set(l%d,%d,%d)`, i, at, n))
					lists[i][at] = n
				case 1:
					eval(fmt.Sprintf(`list_del(l%d,%d)`, i, at))
					lists[i] = slices.Delete(lists[i], at, at+1)
				default:
					eval(fmt.Sprintf(`list_insert(l%d,%d,%d)`, i, at, n))
					lists[i] = slices.Insert(lists[i], at, n)
				}
			}
		case 5:
			eval(fmt.Sprintf(`q%d:=q%d`, i, j))
			queues[i] = slices.Clone(queues[j])
		case 6:
			eval(fmt.Sprintf(`queue_push(q%d,%d)`, i, n))
			queues[i] = append(queues[i], n)
		case 7:
			eval(fmt.Sprintf(`queue_push_front(q%d,%d)`, i, n))
			queues[i] = slices.Insert(queues[i], 0, n)
		case 8:
			eval(fmt.Sprintf(`queue_pop(q%d)`, i))
			queues[i] = queues[i][min(1, len(queues[i])):]
		case 9:
			eval(fmt.Sprintf(`queue_pop_back(q%d)`, i))
			queues[i] = queues[i][:max(len(queues[i])-1, 0)]
		case 10:
			eval(fmt.Sprintf(`m%d:=m%d`, i, j))
			maps[i] = slices.Clone(maps[j])
		case 11, 12:
			v := r.IntN(100)
			eval(fmt.Sprintf(`map_set(m%d,"k%d",%d)`, i, n, v))
			if at := slices.IndexFunc(maps[i], func(p [2]int) bool { return p[0] == n }); at >= 0 {
				maps[i][at][1] = v
			} else {
				maps[i] = append(maps[i], [2]int{n, v})
			}
		case 13:
			if k := len(maps[i]); k > 0 {
				if r.IntN(2) == 0 {
					n = maps[i][r.IntN(k)][0]
				}
				eval(fmt.Sprintf(`map_del(m%d,"k%d")`, i, n))
				maps[i] = slices.DeleteFunc(maps[i], func(p [2]int) bool { return p[0] == n })
			}
		}
		if step%37 != 0 {
			continue
		}
		k := r.IntN(vars)
		join := func(v []int) string {
			s := make([]string, len(v))
			for i, x := range v {
				s[i] = strconv.Itoa(x)
			}
			return "[" + strings.Join(s, ",") + "]"
		}
		if got := eval(fmt.Sprintf(`l%d`, k)); got != join(lists[k]) {
			t.Fatal(step, "list", k, got, lists[k])
		}
		if got := eval(fmt.Sprintf(`q%d`, k)); got != join(queues[k]) {
			t.Fatal(step, "queue", k, got, queues[k])
		}
		var pairs []string
		for _, p := range maps[k] {
			pairs = append(pairs, fmt.Sprintf(`"k%d":%d`, p[0], p[1]))
		}
		if got, want := eval(fmt.Sprintf(`m%d`, k)), "{"+strings.Join(pairs, ",")+"}"; got != want {
			t.Fatal(step, "map", k, got, want)
		}
	}
}
