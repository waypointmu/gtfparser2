package lang

import (
	"strings"
	"testing"
)

// A setting that changes how text compiles applies to the next run of a
// /repeat -S.
func TestRepeatSyncSeesBackslash(t *testing.T) {
	in, h := newTest(memFS{})
	in.Exec(`/repeat -S 2 /echo a\\\\b%; /set backslash=off`)
	if got, want := strings.Join(h.out, "|"), `a\\b|a\\\\b`; got != want {
		t.Errorf("got %q", got)
	}
}
