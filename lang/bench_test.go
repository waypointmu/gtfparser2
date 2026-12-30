package lang

import (
	"fmt"
	"testing"
)

func BenchmarkVarWriteGlobal(b *testing.B) {
	in, _ := newTest(nil)
	in.Define("t", "/set n=0%;/while (n < 1000) /test ++n%; /set x=%n%; /done")
	b.ReportAllocs()
	for b.Loop() {
		in.Run("/t")
	}
}

// triggers defines n triggers of the usual shapes, none matching the plain line.
func triggers(n int) *Interp {
	in, _ := newTest(nil)
	for i := range n {
		var pattern, style string
		switch i % 4 {
		case 0:
			pattern, style = fmt.Sprintf("* tells you 'code%d *", i), "glob"
		case 1:
			pattern, style = fmt.Sprintf("You receive item%d.", i), "glob"
		case 2:
			pattern, style = fmt.Sprintf("^\\[chan%d\\] (\\w+): (.*)$", i), "regexp"
		default:
			pattern, style = fmt.Sprintf("monster%d arrives", i), "substr"
		}
		in.Define(fmt.Sprintf("tr%d", i), "/test 1", DefOption{'m', style}, DefOption{'t', pattern})
	}
	return in
}

func benchLines(b *testing.B, text string) {
	for _, n := range []int{10, 100, 500} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			in := triggers(n)
			b.ReportAllocs()
			for b.Loop() {
				in.ProcessLine(Line{Text: text})
			}
		})
	}
}

func BenchmarkLineNoMatch(b *testing.B) {
	benchLines(b, "The guard captain walks slowly north, muttering about the weather.")
}

func BenchmarkLineOneMatch(b *testing.B) {
	benchLines(b, "You receive item1.")
}

// Without the index every pattern is tried; this is the figure it replaces.
func BenchmarkLineNoIndex500(b *testing.B) {
	in := triggers(500)
	text := "The guard captain walks slowly north, muttering about the weather."
	for b.Loop() {
		for _, m := range in.numbered {
			m.spec.pattern.Match(text)
		}
	}
}

func BenchmarkOneShot500(b *testing.B) {
	in := triggers(500)
	b.ReportAllocs()
	for b.Loop() {
		in.Define("", "", DefOption{'n', "1"}, DefOption{'t', "once upon a time"})
		in.ProcessLine(Line{Text: "once upon a time"})
	}
}
