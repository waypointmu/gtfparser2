package lang

import (
	"reflect"
	"testing"
)

func TestPartialHilite(t *testing.T) {
	h := &testHost{}
	in := New(h)
	in.Type(`/def -P1Cred -t"(gold)" x`)
	r := in.ProcessLine(Line{Text: "gold, you see gold here"})
	want := []HistorySpan{{Start: 0, End: 4, Attrs: "Cred"}, {Start: 14, End: 18, Attrs: "Cred"}}
	if !reflect.DeepEqual(r.Spans, want) || r.Attrs != "" {
		t.Fatalf("%v %q", r.Spans, r.Attrs)
	}
	if got := in.Preview(Line{Text: "gold"}).Spans; len(got) != 1 {
		t.Errorf("preview: %v", got)
	}
	in.Type("/undef x")
	in.Type(`/def -PLu;Rr;0B -t"b+" y`)
	r = in.ProcessLine(Line{Text: "abbc", Spans: []HistorySpan{{Start: 3, End: 4, Attrs: "Cblue"}}})
	want = []HistorySpan{{Start: 0, End: 1, Attrs: "u"}, {Start: 1, End: 3, Attrs: "B"}, {Start: 3, End: 4, Attrs: "r,Cblue"}}
	if !reflect.DeepEqual(r.Spans, want) {
		t.Errorf("%v", r.Spans)
	}
}
