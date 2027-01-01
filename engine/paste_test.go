package engine_test

import (
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// /paste and /cat of the library read the lines typed after them (IO-30..48).
func TestPasteAndCat(t *testing.T) {
	for _, c := range []struct {
		lines, sent []string
	}{
		{[]string{"/paste say", "a", "b  ", "."}, []string{"w|say a", "w|say b"}},
		{[]string{"/paste", "  in  ", "", "."}, []string{"w|:|   in", "w|:| "}},
		{[]string{"/paste say", "x", "/abort", "after"}, []string{"w|say x", "w|after"}},
		{[]string{"/paste -p say", "line one", "  line two", "", "third", "."}, []string{"w|say line one line two", "w|say ", "w|say third"}},
		{[]string{"/paste -t say", "abc", "   def", "mno", "."}, []string{"w|say abcdef", "w|say mno"}},
		{[]string{"/paste -x", "/echo z", "."}, []string{"w|:| /echo z"}},
		{[]string{"/paste -x -n", "/send z", "."}, []string{"w|z"}},
		{[]string{"/cat", "/send one", "two %x", "."}, []string{"w|onetwo %x"}},
		{[]string{"/cat %", "/send a", "/send b", "."}, []string{"w|a", "w|b"}},
	} {
		a := &worldApp{}
		e, err := engine.Open(engine.Seams{Display: a, Network: a})
		if err != nil {
			t.Fatal(err)
		}
		e.Connected("w")
		e.SetFront("w")
		e.Exec("/set TFLIBDIR=../gtflib", engine.Source{})
		e.Exec("/load ../gtflib/io.tf", engine.Source{})
		a.sent = nil
		for _, l := range c.lines {
			e.Type(l)
		}
		if !slices.Equal(a.sent, c.sent) {
			t.Errorf("%q: sent %q, out %q", c.lines, a.sent, a.out)
		}
	}
}
