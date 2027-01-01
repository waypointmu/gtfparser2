package lang

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

// The index gives every trigger whose literal is in the line and no other,
// whatever was added and removed before.
func TestTrigIndexAgainstSearch(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	word := func(n int) string {
		const set = "abAB 1é"
		var b []byte
		for range n {
			b = append(b, set[r.IntN(len(set))])
		}
		return string(b)
	}
	var x trigIndex
	var live []*Macro
	for i := range 4000 {
		if len(live) > 0 && r.IntN(3) == 0 {
			j := r.IntN(len(live))
			x.remove(live[j])
			live = slices.Delete(live, j, j+1)
		} else {
			lit := match.Literal{Text: word(r.IntN(9)), Fold: r.IntN(2) == 0}
			if lit.Fold {
				lit.Text = strings.Map(func(c rune) rune {
					if c >= 'A' && c <= 'Z' {
						return c + 'a' - 'A'
					}
					return c
				}, lit.Text)
			}
			m := &Macro{Num: i, spec: trigSpec{literal: lit}}
			x.add(m)
			live = append(live, m)
		}
		text := word(r.IntN(40))
		var want []string
		for _, m := range live {
			lit := m.spec.literal
			for i := 0; i <= len(text); i++ {
				if lit.Text == "" || literalAt(lit, text, i) {
					want = append(want, fmt.Sprint(m.Num))
					break
				}
			}
		}
		var got []string
		for _, m := range x.candidates(text, nil) {
			got = append(got, fmt.Sprint(m.Num))
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("step %d, line %q: got %v, want %v", i, text, got, want)
		}
	}
}
