package engine

import (
	"slices"
	"testing"
)

type historyHost struct {
	out []string
	got []HistoryRecord
}

func (h *historyHost) Echo(s string)            { h.out = append(h.out, s) }
func (h *historyHost) Send(_, _ string) bool    { return true }
func (h *historyHost) HasWorld(n string) bool   { return n == "w" }
func (h *historyHost) WorldType(string) string  { return "" }
func (h *historyHost) Recorded(r HistoryRecord) { h.got = append(h.got, r) }

// A host that supplies nothing has the engine's buffers, and hears of lines.
func TestHistorySeam(t *testing.T) {
	h := &historyHost{}
	e := New(h)
	e.ProcessLine(Line{World: "w", Text: "one", Attrs: "Cred"})
	e.RecordHistory(HistoryID{Kind: HistoryLocal}, HistoryLine{Text: "client's own"})
	e.Type("/recall -q -g 2")
	e.Type("/recall -wnosuch 1")
	want := []string{"one", "client's own", "% RECALL -w: No world nosuch"}
	if !slices.Equal(h.out, want) {
		t.Errorf("shown %q", h.out)
	}
	if l := e.History(HistoryID{Kind: HistoryWorld, World: "w"}); len(l) != 1 || l[0].Attrs != "Cred" {
		t.Errorf("world history %+v", l)
	}
	if len(h.got) == 0 || h.got[0].Origin != FromWorld || h.got[1].Origin != FromHost {
		t.Errorf("received %+v", h.got)
	}
	if got := e.EditHistory(); len(got) != 2 {
		t.Errorf("edit history %q", got)
	}
}
