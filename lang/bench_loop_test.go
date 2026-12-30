package lang

import (
	"fmt"
	"testing"
)

// The loop workloads; one op is one
// iteration (E2: one call of fib).
func benchScript(b *testing.B, script, command string, ops int) {
	in, h := newTest(nil)
	in.FS = memFS{"b.tf": "/set max_instr=0\n" + script}
	if err := in.LoadFile("b.tf"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		in.Exec(command)
		h.out = h.out[:0]
		n++
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(n*ops), "ns/it")
}

const goLoop = "/def go = /let i=0%;/while (i < {1}) "
const goEnd = "%;/test ++i%; /done%;/echo done=%i\n"

func BenchmarkC0(b *testing.B) { benchScript(b, goLoop+"/test 1"+goEnd, "/go 1000", 1000) }
func BenchmarkC1Empty(b *testing.B) {
	benchScript(b, "/def e0 = /test 1\n"+goLoop+"/e0"+goEnd, "/go 1000", 1000)
}
func BenchmarkC1Params(b *testing.B) {
	benchScript(b, "/def p3 = /test {3}\n"+goLoop+"/p3 a b c"+goEnd, "/go 1000", 1000)
}
func BenchmarkE1(b *testing.B) {
	benchScript(b, "/def go = /let i=0%;/let s=0%;/while (i < {1}) /test s += 1%;/test ++i%; /done%;/echo s=%s\n", "/go 1000", 1000)
}
func BenchmarkE2(b *testing.B) {
	benchScript(b, "/def fib = /if ({1} < 2) /return {1}%; /else /return fib({1} - 1) + fib({1} - 2)%; /endif\n", "/test fib(15)", 1973)
}
func BenchmarkV1(b *testing.B) {
	benchScript(b, goLoop+"/set g=%i%;/let l=%g"+goEnd, "/go 1000", 1000)
}

func BenchmarkEvalDistinct(b *testing.B) {
	benchScript(b, goLoop+"/eval /test x := %i"+goEnd, "/go 1000", 1000)
}
func BenchmarkSplit(b *testing.B) {
	long := ""
	for i := range 700 {
		long += fmt.Sprintf("w%d ", i)
	}
	benchScript(b, "/set long="+long+"\n/def words = /while ({#}) /test ++n%; /shift%; /done\n"+
		"/def go = /set n=0%;/let i=0%;/while (i < {1}) /eval /words %%long%;/test ++i%; /done\n", "/go 15", 15*700)
}
func BenchmarkStrcat(b *testing.B) {
	benchScript(b, "/def go = /let s=x%;/let i=1%;/while (i < {1}) /test s := strcat(s, \"x\")%;/test ++i%; /done\n", "/go 3000", 3000)
}
func BenchmarkEvalFresh(b *testing.B) {
	benchScript(b, "/set k=0\n"+goLoop+"/eval /test x := %{k}%; /test ++k"+goEnd, "/go 1000", 1000)
}
func BenchmarkRepeatSync(b *testing.B) {
	benchScript(b, "/def go = /repeat -S %1 /test 1\n", "/go 1000", 1000)
}
