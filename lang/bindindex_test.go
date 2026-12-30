package lang

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// The index answers as a look at every macro would, through definitions,
// replacements and removals.
func TestBindIndex(t *testing.T) {
	in, _ := newTest(memFS{})
	keys := []string{"a", "b", "ab", "abc", "^a", `\1`, "^ab", "ba", "c"}
	r := rand.New(rand.NewPCG(1, 2))
	for step := range 3000 {
		key, name := keys[r.IntN(len(keys))], fmt.Sprintf("m%d", r.IntN(6))
		switch r.IntN(4) {
		case 0:
			in.Run("/undef " + name)
		case 1:
			in.Run("/unbind " + key)
		case 2:
			in.Run("/def -b'" + key + "' " + name + " = /echo")
		default:
			in.Run("/def -b'" + key + "' = /echo")
		}
		for _, k := range keys {
			for _, n := range []string{"", "m0"} {
				m := &Macro{Name: n, Options: []DefOption{{'b', k}}}
				var want []int
				clash := false
				want0 := keyBytes(k)
				for _, d := range in.numbered {
					o := d.option('b')
					if o == "" || d.Principal.Jail() != m.Principal.Jail() || n != "" && strings.EqualFold(d.Name, n) {
						continue
					}
					switch have := keyBytes(o); {
					case have == want0:
						want = append(want, d.Num)
					case strings.HasPrefix(want0, have), strings.HasPrefix(have, want0):
						clash = true
					}
				}
				same, refused := in.keyClash(m)
				var got []int
				for _, d := range same {
					got = append(got, d.Num)
				}
				slices.Sort(got)
				slices.Sort(want)
				if clash != (refused != "") || !clash && !slices.Equal(got, want) {
					t.Fatalf("step %d, %q %q: got %v %q, want %v, clash %v", step, n, k, got, refused, want, clash)
				}
			}
		}
	}
	if len(in.numbered) == 0 {
		t.Fatal("nothing was bound")
	}
}
