package lang

// Containers against what a script does without them. Both sides of a pair run
// the same way, through a macro.

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// dataBench loads setup and measures command. reset, if given, runs untimed
// before each op.
func dataBench(b *testing.B, setup func(in *Interp), command string, reset ...func(in *Interp)) {
	in, h := newTest(nil)
	in.Run("/set max_instr=0")
	in.Run("/set max_iter=0")
	setup(in)
	if len(h.out) > 0 {
		b.Fatal(h.out[:1])
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(reset) > 0 {
			b.StopTimer()
			reset[0](in)
			b.StartTimer()
		}
		in.Exec(command)
		h.out = h.out[:0]
	}
}

// fill fills the map m, the variables v_kN and the word list words with n keys.
func fill(in *Interp, n int) {
	var words strings.Builder
	for i := range n {
		k := fmt.Sprintf("k%d", i)
		in.EvalExpr(fmt.Sprintf(`map_set(m,"%s",%d), list_push(l,"%s")`, k, i, k))
		in.SetVar("v_"+k, Int(int64(i)))
		if i > 0 {
			words.WriteByte(' ')
		}
		words.WriteString(k)
	}
	in.SetVar("words", Str(words.String()))
}

func BenchmarkDataLookup(b *testing.B) {
	for _, n := range []int{10, 1000, 100000} {
		key := fmt.Sprintf("k%d", n/2)
		for _, way := range []struct{ name, def string }{
			{"map", "/def look = /test r:=map_get(m, {1})"},
			// A variable per key, named at run time.
			{"script-vars", "/def look = /eval /test r:=v_%1"},
		} {
			b.Run(fmt.Sprintf("%s/%d", way.name, n), func(b *testing.B) {
				dataBench(b, func(in *Interp) { fill(in, n); in.Run(strings.ReplaceAll(way.def, "%", "%%")) }, "/look "+key)
			})
		}
	}
}

// One op inserts 1000 entries into an empty container.
func BenchmarkDataInsert1000(b *testing.B) {
	for _, way := range []struct{ name, body string }{
		{"map_set", "/test map_set(m, i, i)"},
		{"list_push", "/test list_push(l, i)"},
		{"set_add", "/test set_add(st, i)"},
		{"script-vars", "/set v_%i=%i"},
		{"script-string", "/test s:=strcat(s, \" \", i)"},
	} {
		var reset []func(in *Interp)
		if way.name == "script-vars" {
			// Unset variables are removed from the table, so that each op
			// inserts them anew.
			reset = append(reset, func(in *Interp) {
				for i := range 1000 {
					delete(in.vars, fmt.Sprintf("v_%d", i))
				}
			})
		}
		b.Run(way.name, func(b *testing.B) {
			dataBench(b, func(in *Interp) {
				in.Define("go", `/unset m%; /unset l%; /unset st%; /let i=0%; /let s=%; /while (i < 1000) `+way.body+`%; /test ++i%; /done`)
			}, "/go", reset...)
		})
	}
}

// One op changes one entry of a container that has its 1000.
func BenchmarkDataUpdate(b *testing.B) {
	for _, way := range []struct{ name, body string }{
		{"map_set", "/test map_set(m, i, i)"},
		{"map_get+map_set", "/test map_set(m, i, map_get(m, i) + 1)"},
		{"script-vars", "/set v_%i=%i"},
		{"plain-variable", "/set x=%i"},
	} {
		b.Run(way.name, func(b *testing.B) {
			dataBench(b, func(in *Interp) {
				in.Define("go", `/let i=0%; /while (i < 1000) `+way.body+`%; /test ++i%; /done`)
				in.Exec("/test m:=map_new()")
				in.Exec("/go")
			}, "/go")
		})
	}
}

// A copy that is kept forces the next change to copy (DATA-02).
func BenchmarkDataCopyThenChange(b *testing.B) {
	for _, n := range []int{10, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			dataBench(b, func(in *Interp) { fill(in, n); in.Define("go", `/test c:=m, map_set(m, "k1", 1), map_len(c)`) }, "/go")
		})
	}
}

// The member sought is in the middle of a sorted list.
func BenchmarkDataSearch(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		for _, way := range []struct{ name, def string }{
			{"list_find", `/test r:=list_find(l, {1})`},
			{"list_bsearch", `/test r:=list_bsearch(l, {1})`},
			{"script-shift", `/let w=%1%; /shift%; /while ({#}) /if ({1} =~ w) /result 1%; /endif%; /shift%; /done`},
		} {
			b.Run(fmt.Sprintf("%s/%d", way.name, n), func(b *testing.B) {
				dataBench(b, func(in *Interp) {
					fill(in, n)
					in.EvalExpr(`l:=list_sort(l)`)
					in.Define("find", way.def)
					command := fmt.Sprintf("/find k%d", n/2)
					if way.name == "script-shift" {
						command = fmt.Sprintf("/eval /find k%d %%%%{words}", n/2)
					}
					in.Define("go", command)
				}, "/go")
			})
		}
	}
}

func BenchmarkDataSort(b *testing.B) {
	for _, n := range []int{10, 100, 1000} {
		r := rand.New(rand.NewPCG(1, 1))
		words := make([]string, n)
		for i := range words {
			words[i] = fmt.Sprint(r.IntN(1000000))
		}
		for _, way := range []struct{ name, command string }{
			{"list_sort", `/test r:=list_sort(l, "num")`},
			{"list_sort-by", `/test r:=list_sort(l, "by=up")`},
			// A quicksort over words, the usual way in a script.
			{"script-quicksort", `/set r=$(/eval /qs %{words})`},
		} {
			b.Run(fmt.Sprintf("%s/%d", way.name, n), func(b *testing.B) {
				dataBench(b, func(in *Interp) {
					for _, w := range words {
						in.EvalExpr(`list_push(l,` + w + `)`)
					}
					in.SetVar("words", Str(strings.Join(words, " ")))
					in.Define("up", "/return {1} - {2}")
					in.Define("qs", `/if ({#} <= 1) /echo %*%; /return%; /endif%; /let p=%1%; /shift%; /let lo=%; /let hi=%; `+
						`/while ({#}) /if ({1} < p) /let lo=%lo %1%; /else /let hi=%hi %1%; /endif%; /shift%; /done%; `+
						`/let a=$(/eval /qs %%lo)%; /let z=$(/eval /qs %%hi)%; /echo %a %p %z`)
					in.Define("go", way.command)
				}, "/go")
			})
		}
	}
}

// A line that only the last pattern matches.
func BenchmarkDataPatternSet(b *testing.B) {
	for _, n := range []int{10, 500, 5000} {
		pattern := func(i int) string { return fmt.Sprintf("*monster%04d attacks*", i) }
		line := fmt.Sprintf("The monster%04d attacks you with a rusty sword!", n-1)
		for _, way := range []string{"patset_first", "script-if-chain"} {
			b.Run(fmt.Sprintf("%s/%d", way, n), func(b *testing.B) {
				dataBench(b, func(in *Interp) {
					in.SetVar("line", Str(line))
					if way == "patset_first" {
						in.EvalExpr(`p:=patset_new()`)
						for i := range n {
							in.EvalExpr(fmt.Sprintf(`patset_add(p,%d,"%s")`, i, pattern(i)))
						}
						in.Define("go", `/test r:=patset_first(p, line)`)
						return
					}
					var body strings.Builder
					for i := range n {
						fmt.Fprintf(&body, "/if (line =/ '%s') /result %d%%; /endif%%; ", pattern(i), i)
					}
					in.Define("go", body.String())
				}, "/go")
			})
		}
	}
}

// Records with a given field value among 1000.
func BenchmarkDataTableFind(b *testing.B) {
	for _, way := range []struct{ name, index string }{{"indexed", `, list_new("room")`}, {"scan", ""}} {
		b.Run(way.name, func(b *testing.B) {
			dataBench(b, func(in *Interp) {
				in.EvalExpr(`t:=table_new("id"` + way.index + `)`)
				for i := range 1000 {
					in.EvalExpr(fmt.Sprintf(`table_put(t, map_new("id",%d,"room",%d))`, i, i%100))
				}
				in.Define("go", `/test r:=table_find(t, "room", 42)`)
			}, "/go")
		})
	}
}
