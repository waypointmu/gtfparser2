package lang

import "testing"

// Attributes stay with a value in containers and through /quote, which the
// reference cases cannot show: tf has no lists.
func TestStyledInContainers(t *testing.T) {
	v := Styled("ab", []HistorySpan{{Start: 0, End: 2, Attrs: "Cred"}})
	if got := encodeAttr(v.String(), v.Spans()); got != "@{Cred}ab@{n}" {
		t.Fatalf("encode: %q", got)
	}
	a := &argList{}
	a.join("m", []Value{Str("x"), v})
	if got := a.after(1); encodeAttr(got.String(), got.Spans()) != "@{Cred}ab@{n}" {
		t.Fatalf("after: %q %v", got.String(), got.Spans())
	}
}

func TestEncodeAttrRoundTrip(t *testing.T) {
	for _, code := range []string{"a@@b", "@{u}a@{n}b", "@{urB}a@{nCred,Cbgblue}b@{n}", "@{f}a@{d}b@{n}"} {
		text, spans, err := markup(code)
		if err != nil {
			t.Fatal(err)
		}
		again, spans2, err := markup(encodeAttr(text, spans))
		if err != nil || again != text || len(spans2) != len(spans) {
			t.Fatalf("%q: %q %v %v", code, again, spans2, err)
		}
	}
}
