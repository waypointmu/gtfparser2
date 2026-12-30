package lang

import (
	"slices"
	"testing"
)

// The wrapping of LOG-03, as tf wraps at wrapsize 20.
func TestWrapText(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"aaaa bbbb cccc dddd eeee ffff gggg", []string{"aaaa bbbb cccc ", "    dddd eeee ffff ", "    gggg"}},
		{"abcdefghijklmnopqrstuvwxyz", []string{"abcdefghijklmnopqrs", "    tuvwxyz"}},
		{"aaaaaaaaaaaaaaa/bbbbbbbbbbbb", []string{"aaaaaaaaaaaaaaa/", "    bbbbbbbbbbbb"}},
		{"short", []string{"short"}},
	} {
		if got := wrapText(c.in, 20, 4); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.in, got)
		}
	}
}
