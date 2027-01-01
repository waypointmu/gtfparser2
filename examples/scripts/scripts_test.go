package scripts_test

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type app struct{ log []string }

func (a *app) Output(o engine.Output) { a.log = append(a.log, o.Text) }

func (a *app) Send(_ engine.Context, line string) error {
	a.log = append(a.log, "> "+line)
	return nil
}

func TestScripts(t *testing.T) {
	for _, c := range []struct {
		file, line, typed, want string
	}{
		{"greet.tf", "Ann waves.", "", "> wave Ann"},
		{"combat.tf", "HP: 7", "", "> flee"},
		{"inventory.tf", "You pick up a lamp.", "/loot", "Carrying: a lamp."},
	} {
		a := &app{}
		e, err := engine.Open(engine.Seams{Display: a, Network: a})
		if err != nil {
			t.Fatal(err)
		}
		e.DefineWorld(engine.WorldDef{Name: "game"})
		e.SetFront("game")
		e.Connected("game")
		e.TypeIn(engine.System, "/load -q "+c.file)
		e.ProcessLine(engine.Line{World: "game", Text: c.line})
		if c.typed != "" {
			e.TypeIn(engine.World("game"), c.typed)
		}
		if got := strings.Join(a.log, "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: no %q in:\n%s", c.file, c.want, got)
		}
	}
}
