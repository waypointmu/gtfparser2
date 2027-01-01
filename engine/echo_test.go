package engine_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestAppEcho(t *testing.T) {
	h := nullhost.New()
	s := h.Seams()
	s.Logs = nil // the engine writes them
	e, err := engine.Open(s)
	if err != nil {
		t.Fatal(err)
	}
	e.Type("/log -g /all.log")
	e.RegisterCommand("say_it", func(e *engine.Engine, args string) engine.Value {
		e.Echo(engine.Line{Text: "said " + args, Attrs: "Cred"})
		return engine.Value{}
	})
	e.Type("/say_it one")
	e.Type("/eval /set got=$(/say_it two)")
	e.Warn("", "careful")
	var shown []string
	for _, o := range h.Out {
		shown = append(shown, o.Text+"|"+o.Attrs)
	}
	all := strings.Join(shown, "\n")
	if !strings.Contains(all, "said one|Cred") || strings.Contains(all, "said two") || !strings.Contains(all, "careful") {
		t.Errorf("shown: %q", all)
	}
	if got := e.Var("got"); got != "said two" {
		t.Errorf("captured: %q", got)
	}
	var hist []string
	for _, l := range e.History(engine.HistoryID{Kind: engine.HistoryLocal}) {
		hist = append(hist, l.Text)
	}
	if s := strings.Join(hist, "\n"); !strings.Contains(s, "said one") || !strings.Contains(s, "careful") {
		t.Errorf("history: %q", s)
	}
	if log := h.Files["/all.log"]; !strings.Contains(log, "said one") || !strings.Contains(log, "careful") {
		t.Errorf("log: %q %v", log, h.Files)
	}
}
