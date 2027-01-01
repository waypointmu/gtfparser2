package gtflibtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// screen is a host with a terminal of a given width and counted connections.
type screen struct {
	host
	columns int
	sockets []engine.Socket
}

func (s *screen) ScreenSize() (int, int, int)      { return s.columns, 24, 22 }
func (s *screen) IsTerminal() bool                 { return true }
func (s *screen) Sockets() ([]engine.Socket, bool) { return s.sockets, true }

type activity struct {
	t *testing.T
	e *engine.Engine
	s *screen
}

func newActivity(t *testing.T, module string, worlds ...string) activity {
	t.Helper()
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &screen{columns: 100}
	for _, w := range append([]string{"Home"}, worlds...) {
		s.sockets = append(s.sockets, engine.Socket{World: w, Connected: true})
		s.worlds = append(s.worlds, engine.WorldDef{Name: w, Type: "telnet"})
	}
	e := engine.New(s, engine.WithLibDirs(lib))
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	e.Run("/require -q "+module, engine.Source{})
	complaints(t, "loading", s.shown)
	s.shown = nil
	a := activity{t, e, s}
	a.front("Home")
	return a
}

func (a activity) socket(world string) *engine.Socket {
	for i := range a.s.sockets {
		if a.s.sockets[i].World == world {
			return &a.s.sockets[i]
		}
	}
	a.t.Fatal("no socket", world)
	return nil
}

// front brings a world to the foreground, where nothing is unseen.
func (a activity) front(world string) {
	for i := range a.s.sockets {
		a.s.sockets[i].Current = a.s.sockets[i].World == world
	}
	a.socket(world).Unseen = 0
	a.e.SetWorld(world)
	a.hook("WORLD", world)
}

func (a activity) hook(name, world string) {
	a.e.FireHook(engine.HookEvent{Name: name, World: world, Args: []string{world}, NoMessage: true})
}

// text is a line arriving in a background world.
func (a activity) text(world string) {
	a.socket(world).Unseen++
	a.hook("BGTEXT", world)
}

func (a activity) field(want string) {
	a.t.Helper()
	if got := a.e.Var("activity_status"); got != want {
		a.t.Errorf("activity_status = %q, want %q", got, want)
	}
}

func (a activity) says(command, want string) {
	a.t.Helper()
	a.s.shown = nil
	a.e.Run("/echo -- [$("+command+")]", engine.Source{})
	same(a.t, command, a.s.shown, []string{"[" + want + "]"})
}

// ACT-20, ACT-21: order, counts, the "!" and leaving the field.
func TestActivityField(t *testing.T) {
	a := newActivity(t, "activity_status.tf", "Bee", "Cee", "Two Words")
	a.field("")
	a.text("Cee")
	a.text("Bee")
	a.text("Cee")
	a.text("Two Words")
	a.field("Cee:2 Bee:1 Two Word:1")
	row, _ := a.e.StatusRow(0, 100, nil)
	if !strings.Contains(row, "Home________(Cee:2 Bee:1 Two Word:1)") || strings.Contains(row, "Active") {
		t.Errorf("status %q", row)
	}

	a.socket("Bee").Connected = false
	a.hook("DISCONNECT", "Bee")
	a.field("Cee:2 !Bee:1 Two Word:1")

	a.front("Cee")
	a.field("!Bee:1 Two Words:1")
	a.front("Home")
	a.text("Cee")
	a.field("!Bee:1 Two Word:1 Cee:1")

	// A line that was not counted (gagged) makes no entry.
	for _, w := range []string{"Bee", "Two Words", "Cee"} {
		a.socket(w).Unseen = 0
	}
	a.hook("BGTEXT", "Bee")
	a.field("")
	if row, _ := a.e.StatusRow(0, 100, nil); strings.Contains(row, "(") {
		t.Errorf("status %q", row)
	}
	complaints(t, "activity", a.s.shown)
}

// ACT-23: abbreviations.
func TestStatusAbbr(t *testing.T) {
	a := newActivity(t, "activity_status.tf")
	for _, c := range [][3]string{
		{"12", "Mighty_Kingdom-of.Things", "Mighty_K-o.T"},
		{"5", "Mighty_Kingdom-of.Things", "MKo.T"},
		{"0", "Dragon Realms", "DR"},
		{"5", "Dragon Realms", "Dra R"},
		{"3", "Dragon Realms", "D R"},
		{"8", "Abc Def", "Abc Def"},
		{"5", "a b c d", "abc d"},
		{"0", "ABCdefGHI", "ABCGHI"},
		{"0", "abc123def456", "a123d456"},
		{"5", "Room 101 North", "R101N"},
		{"3", "-lead-trail-", "lt-"},
		{"0", "1234567", "1234567"},
		{"-3", "Dragon Realms", "DR"},
		{"0", "Éclair Über", "ÉÜ"},
	} {
		a.says("/status_abbr "+c[0]+" "+c[1], c[2])
	}
}

// ACT-22, ACT-24: the columns of a label and a world's own short text.
func TestStatusLabel(t *testing.T) {
	const long = "Mighty_Kingdom-of.Things"
	a := newActivity(t, "activity_status.tf", long, "a")
	// No entries: the whole field less 5.
	a.says("/status_label "+long, long)
	a.text(long)
	a.text("a")
	// 41 columns, two entries: 15 each.
	a.field("Mighty_King-o.T:1 a:1")
	// A short text of one's own serves a name that does not fit.
	a.e.Run("/set_status_abbr "+long+" Realm%; /set_status_abbr a unused%; /update_activity", engine.Source{})
	a.field("Realm:1 a:1")
	a.s.columns = 80
	a.hook("RESIZE", "")
	a.field("Realm:1 a:1")
	a.says("/status_label "+long, "Realm")
	a.e.Run("/unset_status_abbr "+long+"%; /update_activity", engine.Source{})
	a.field("MKo.T:1 a:1")

	a.e.Run("/set_status_abbr Two Words 2W", engine.Source{})
	if got := a.e.Var("status_abbr__Two_32_Words"); got != "2W" {
		t.Errorf("stored %q", got)
	}
	a.e.Run("/set_status_abbr a", engine.Source{})
	if got := a.e.Var("status_abbr__a"); got != "unused" {
		t.Errorf("one argument changed it: %q", got)
	}
	complaints(t, "labels", a.s.shown)
}

// ACT-25: a trigger colours its world's entry until the world is visited.
func TestActivityColor(t *testing.T) {
	a := newActivity(t, "activity_status.tf", "Bee", "Cee")
	a.e.Run(`/def -q -wBee -t"red*" r = /activity_color Cred%; /def -q -wBee -t"blue*" b = /activity_color Cblue`, engine.Source{})
	colour := func() string {
		row, spans := a.e.StatusRow(0, 100, nil)
		from, to := strings.Index(row, "Bee:"), strings.Index(row, "Bee:")+5
		for _, s := range spans {
			if s.Start == from && s.End == to {
				return s.Attrs
			}
		}
		return ""
	}
	a.text("Cee")
	a.socket("Bee").Unseen++
	a.e.ProcessLine(engine.Line{World: "Bee", Text: "red alert"})
	a.hook("BGTEXT", "Bee")
	a.field("Cee:1 Bee:1")
	if got := colour(); got != "Cred" {
		t.Errorf("colour %q", got)
	}
	a.e.ProcessLine(engine.Line{World: "Bee", Text: "blue sky"})
	a.text("Bee")
	if got := colour(); got != "Cblue" {
		t.Errorf("last colour %q", got)
	}
	a.front("Bee")
	a.front("Home")
	a.text("Bee")
	if got := colour(); got != "" {
		t.Errorf("colour kept: %q", got)
	}
	complaints(t, "colour", a.s.shown)
}

// ACT-26: the second layout.
func TestActivityStatus2(t *testing.T) {
	a := newActivity(t, "activity_status2.tf", "Bee")
	a.text("Bee")
	a.e.Run("/set insert=off", engine.Source{})
	row, spans := a.e.StatusRow(0, 100, nil)
	// @more 8, world 11, and from the right: clock 5, kbnum 4, mail 6, log 1, then insert.
	at := 100 - (1 + 1 + 6 + 1 + 4 + 1 + 5) - 1
	if !strings.Contains(row, "(Bee:1)") || row[at:at+1] != "O" {
		t.Errorf("status %q", row)
	}
	found := false
	for _, s := range spans {
		found = found || s.Start == at && s.End == at+1 && strings.Contains(s.Attrs, "r")
	}
	if !found {
		t.Errorf("O is not reverse: %v", spans)
	}
	// The empty read field before it is not drawn reverse.
	for _, s := range spans {
		if s.Start == at-1 {
			t.Errorf("empty field is styled: %v", spans)
		}
	}
	if got := a.e.Var("status_field_defaults"); got == "" {
		t.Error("defaults lost")
	}
	complaints(t, "activity_status2", a.s.shown)
}
