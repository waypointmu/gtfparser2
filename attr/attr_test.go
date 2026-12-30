package attr

import (
	"reflect"
	"testing"
)

func TestSpans(t *testing.T) {
	s := Add(nil, 2, 6, "Cred")
	s = Add(s, 4, 8, "B")
	want := []Span{{2, 4, "Cred"}, {4, 6, "B,Cred"}, {6, 8, "B"}}
	if !reflect.DeepEqual(s, want) {
		t.Fatal(s)
	}
	s = Add(s, 0, 10, "u")
	want = []Span{{0, 2, "u"}, {2, 4, "u,Cred"}, {4, 6, "B,u,Cred"}, {6, 8, "B,u"}, {8, 10, "u"}}
	if !reflect.DeepEqual(s, want) {
		t.Fatal(s)
	}
}

func TestANSI(t *testing.T) {
	spans := []Span{{2, 4, "Cred"}, {5, 6, "B,Cbgrgb500"}}
	out := ToANSI("abcdefg", "", spans)
	text, back := FromANSI(out)
	if text != "abcdefg" || !reflect.DeepEqual(back, spans) {
		t.Fatalf("%q %v", out, back)
	}
	text, back = FromANSI("\x1b[31mhi\x1b[39;49;0m\x1b[2J there")
	if text != "hi there" || !reflect.DeepEqual(back, []Span{{0, 2, "Cred"}}) {
		t.Fatalf("%q %v", text, back)
	}
	if got := Merge("u,Cred", "Cblue"); got != "u,Cblue" {
		t.Error(got)
	}
}

// PROP-74: true colours are kept, written back without commas, and drawn as
// the nearest of the cube where only an index will do.
func TestTrueColour(t *testing.T) {
	for _, s := range []string{"B,C255,0,128", "B,C#ff0080"} {
		st, ok := Parse(s)
		if !ok || st.String() != "B,C#ff0080" {
			t.Errorf("%s: %q %v", s, st.String(), ok)
		}
		if r, g, b, direct := st.Fg.RGB(); !direct || r != 255 || g != 0 || b != 128 {
			t.Errorf("%s: %d %d %d", s, r, g, b)
		}
		if n, _ := st.Fg.Index(); n != 16+36*5+3 {
			t.Errorf("index %d", n)
		}
	}
	if got := ToANSI("x", "Cbg#010203", nil); got != "\x1b[48;2;1;2;3mx\x1b[0m" {
		t.Errorf("%q", got)
	}
}
