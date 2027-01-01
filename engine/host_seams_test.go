package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// SEAM-APP-73: what the application hides or rewrites is not kept as it came.
func TestAmendedLineInHistory(t *testing.T) {
	h := &host{}
	e := engine.New(h)
	e.SetLineFilters(nil, func(l engine.Line, r *engine.LineResult) {
		switch {
		case strings.HasPrefix(l.Text, "secret"):
			r.Gag, r.NoHistory, r.NoLog, r.Added = true, true, true, nil
		case strings.HasPrefix(l.Text, "code"):
			r.Text, r.Added = "code ****", nil
		}
	})
	user := engine.Source{Channel: perm.Typed, Typed: true}
	// Lines with and without a trigger take different paths.
	e.Run("/def -t'* seen' s = /test echo_under(0, strcat('under ', {*}))", user)
	for _, text := range []string{"secret one", "secret two seen", "code 1234", "code 5678 seen", "plain"} {
		e.ProcessLine(engine.Line{World: "w", Text: text, Styled: text})
	}
	for _, kind := range []engine.HistoryKind{engine.HistoryWorld, engine.HistoryGlobal} {
		var kept []string
		for _, l := range e.History(engine.HistoryID{Kind: kind, World: "w"}) {
			kept = append(kept, l.Text)
			if strings.Contains(l.Text, "****") && l.Styled != nil {
				t.Errorf("the form it came in is kept: %v", l.Styled)
			}
		}
		all := strings.Join(kept, "|")
		if strings.Contains(all, "secret") || strings.Contains(all, "1234") || strings.Contains(all, "5678 seen|") ||
			!strings.Contains(all, "code ****") || !strings.Contains(all, "plain") {
			t.Errorf("history %v: %q", kind, kept)
		}
	}
}

// SEAM-APP-74.
func TestLiftRestriction(t *testing.T) {
	h := &host{}
	e := engine.New(h)
	peer := engine.Source{Channel: perm.Typed, Typed: true, Origin: "peer"}
	e.Run("/restrict world", peer)
	if got := e.Policy().OriginLevel("peer"); got != 3 {
		t.Fatalf("level: %d", got)
	}
	e.Run("/lift", peer) // no command of the name
	if !e.LiftRestriction("peer", 0) || e.LiftRestriction("peer", 0) || e.LiftRestriction("other", 0) {
		t.Error("lift")
	}
	if got := e.Policy().OriginLevel("peer"); got != 0 {
		t.Errorf("level after: %d", got)
	}
}

// SEAM-APP-75 and SEAM-APP-76.
func TestSocketLabelAndWorldNameWords(t *testing.T) {
	app := &connector{}
	e, err := engine.Open(engine.Seams{Display: app, Network: app, Connections: app})
	if err != nil {
		t.Fatal(err)
	}
	user := engine.Source{Channel: perm.Typed, Typed: true}
	e.Connected("w#2")
	e.SetSocket("w#2", engine.SocketStatus{Label: "w (2)"})
	app.shown = nil
	e.Run("/listsockets", user)
	e.Run("/listsockets -s", user)
	if got := strings.Join(app.shown, "\n"); !strings.Contains(got, "w (2)  ") || !strings.HasSuffix(got, "\nw#2") {
		t.Errorf("sockets: %q", app.shown)
	}

	e.SetWorldNameMessage(func(name string) string { return "no world can be called '" + name + "'" })
	app.shown = nil
	e.Run("/test addworld('', 'tiny', 'h', '1')", user)
	e.Run("/test addworld('a b', 'tiny', 'h', '1')", user)
	got := strings.Join(app.shown, "\n")
	if !strings.Contains(got, "no world can be called ''") || !strings.Contains(got, "no world can be called 'a b'") {
		t.Errorf("words: %q", app.shown)
	}
	if err := e.DefineWorld(engine.WorldDef{Name: "a b"}); !errors.Is(err, engine.ErrWorldName) {
		t.Errorf("typed: %v", err)
	}
}

// connector is an application of the seams, without a SocketHost.
type connector struct{ shown []string }

func (c *connector) Output(o engine.Output)              { c.shown = append(c.shown, o.Text) }
func (c *connector) Send(engine.Context, string) error   { return nil }
func (c *connector) Connect(engine.ConnectRequest) error { return nil }
func (c *connector) Disconnect(string) (bool, error)     { return true, nil }
