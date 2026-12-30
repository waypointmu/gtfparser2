package lang

import (
	"strings"
	"testing"
)

// A key is found however it is written, as clash detection sees it.
func TestKeyNotation(t *testing.T) {
	in, h := newTest(nil)
	in.Exec(`/def -b"^[x" = /echo alt-x`)
	for _, seq := range []string{`^[x`, "\x1bx", `\27x`, `\033x`, `^[x`} {
		h.out = nil
		if !in.RunBinding(seq) || strings.Join(h.out, "") != "alt-x" {
			t.Errorf("%q: %q", seq, h.out)
		}
	}
	h.out = nil
	in.Exec(`/unbind \27x`)
	if in.RunBinding(`^[x`) {
		t.Errorf("still bound: %q", h.out)
	}
}
