package lang

import (
	"strings"
	"testing"
)

// The cached answers match reading the text from the start.
func TestTextCache(t *testing.T) {
	var tc textCache
	grow := ""
	texts := []string{"", "abc", strings.Repeat("x", 200), strings.Repeat("né€ ", 90), "a\xffb" + strings.Repeat("y", 100)}
	for _, p := range []string{strings.Repeat("a", 130), "é", "zz", strings.Repeat("€", 70), "\xff", "end"} {
		grow += p
		texts = append(texts, grow)
	}
	for _, s := range append(texts, texts...) {
		r := []rune(s)
		if got := tc.info(s).chars; got != charCount(s) {
			t.Fatalf("len %q: %d, want %d", s, got, charCount(s))
		}
		for _, i := range []int{0, 1, 63, 64, 65, 129, 200, len(r), -3} {
			from, to := runeRange(len(r), int64(i), 5, true)
			if got, want := tc.substr(s, int64(i), 5, true), string(r[from:to]); got != want {
				t.Fatalf("substr(%q, %d): %q, want %q", s, i, got, want)
			}
			for _, sub := range []string{"é", "a", "end", ""} {
				want := strings.Index(string(r[from:]), sub)
				if want >= 0 {
					want = from + len([]rune(string(r[from:])[:want]))
				}
				if got := tc.strstr(s, sub, int64(i)); got != want {
					t.Fatalf("strstr(%q, %q, %d): %d, want %d", s, sub, i, got, want)
				}
			}
		}
	}
}
