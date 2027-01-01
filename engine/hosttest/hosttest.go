// Package hosttest checks an application's own wiring of the engine's seams
// (docs/specification/host-contract.md, section 7). The application supplies
// a Subject made of its real adapters over fake sockets and views:
//
//	func TestMyWiring(t *testing.T) {
//		hosttest.Run(t, func(t *testing.T) hosttest.Subject {
//			app := newTestApp(t)
//			return hosttest.Subject{Engine: app.Engine, Connect: app.FakeConnect,
//				Received: app.FakeWorldLines, View: app.ViewText, Step: app.RunLoopOnce}
//		})
//	}
//
// The kit uses two worlds, A and B, and the system view ("Home"). A check
// whose part of the Subject is nil, or whose seam is absent, is skipped and
// says so, so that a green run still shows the gaps.
package hosttest

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// Subject is one fresh application under test.
type Subject struct {
	// Engine must have been made with engine.Open.
	Engine *engine.Engine
	// Connect defines the world, brings up its fake connection and tells the
	// engine, as the application's own user interface would. Required.
	Connect func(world string)
	// Received is the lines the fake server of a world has been sent so far.
	// Required.
	Received func(world string) []string
	// View is the text the person would see in a context's view. Required.
	View func(c engine.Context) string
	// Step runs one turn of the application's own loop, so that its timers
	// are what drive the engine's. Required.
	Step func()
	// Front is the view the application shows; nil skips that check.
	Front func() engine.Context
	// Rename and Remove do what the application's UI does; nil skips.
	Rename func(old, name string)
	Remove func(world string)
	// Mail makes new mail arrive in a mailbox the application is watching,
	// and lets it report; nil skips that check.
	Mail func(file string)
}

var (
	worldA = engine.World("A")
	worldB = engine.World("B")
)

// Run runs every check, each on a Subject of its own.
func Run(t *testing.T, make func(t *testing.T) Subject) {
	t.Helper()
	for _, c := range []struct {
		name  string
		check func(t *testing.T, s Subject)
	}{
		{"SEAM-APP-40 a reply goes to the line's world", reply},
		{"SEAM-APP-41 output is in the right view", views},
		{"SEAM-APP-42 typed text goes where it was typed", typed},
		{"SEAM-APP-43 timers reach their world", timers},
		{"SEAM-APP-44 /fg moves the view", front},
		{"SEAM-APP-45 connect and disconnect hooks", hooks},
		{"SEAM-APP-46 rename and removal", renames},
		{"SEAM-APP-47 absent seams say so", absent},
		{"SEAM-APP-48 a callback keeps the run's context", callback},
		{"SEAM-APP-49 a typed line goes to the script that reads", reading},
		{"SEAM-APP-54 new mail is announced", mail},
		{"SEAM-APP-35 messages with no world are in Home", boot},
		{"SEAM-APP-50 /ondone runs from the app's loop", ondone},
		{"SEAM-APP-51 the platform is told", platform},
		{"SEAM-APP-52 stored values come back", storage},
		{"SEAM-APP-53 /version names the application", identity},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := make(t)
			if s.Engine == nil || s.Connect == nil || s.Received == nil || s.View == nil || s.Step == nil {
				t.Fatal("hosttest: the Subject lacks Engine, Connect, Received, View or Step")
			}
			if len(s.Engine.Wiring()) == 0 {
				t.Fatal("hosttest: the engine was not made with engine.Open")
			}
			s.Connect("A")
			s.Connect("B")
			s.Engine.SetFront("A")
			c.check(t, s)
		})
	}
}

// does types line in a view.
func does(s Subject, c engine.Context, line string) {
	s.Engine.TypeIn(c, line)
	s.Step()
}

// line has a world send text.
func line(s Subject, world, text string) {
	s.Engine.ProcessLine(engine.Line{World: world, Text: text})
	s.Step()
}

func got(s Subject, world, text string) bool {
	for _, l := range s.Received(world) {
		if l == text {
			return true
		}
	}
	return false
}

// shows checks that text is in the view of in and of no other of the three.
func shows(t *testing.T, s Subject, in engine.Context, text string) {
	t.Helper()
	for _, c := range []engine.Context{engine.System, worldA, worldB} {
		name := c.Name
		if name == "" {
			name = "Home"
		}
		if has := strings.Contains(s.View(c), text); has != (c == in) {
			t.Errorf("%q in view %s: %v", text, name, has)
		}
	}
}

func reply(t *testing.T, s Subject) {
	does(s, engine.System, `/def -t"kit ping" = kit pong`)
	line(s, "B", "kit ping")
	if !got(s, "B", "kit pong") || got(s, "A", "kit pong") {
		t.Errorf("A received %q, B received %q", s.Received("A"), s.Received("B"))
	}
}

func views(t *testing.T, s Subject) {
	does(s, engine.System, `/def -t"kit go" = /echo from-trigger%; /test nosuchfunction()`)
	line(s, "B", "kit go")
	shows(t, s, worldB, "from-trigger")
	shows(t, s, worldB, "nosuchfunction")
	does(s, engine.System, "/echo from-home")
	shows(t, s, engine.System, "from-home")
}

func typed(t *testing.T, s Subject) {
	does(s, worldA, "kit in a")
	does(s, worldB, "kit in b")
	does(s, engine.System, "kit in home")
	if !got(s, "A", "kit in a") || !got(s, "B", "kit in b") || got(s, "A", "kit in b") || got(s, "B", "kit in a") {
		t.Errorf("A received %q, B received %q", s.Received("A"), s.Received("B"))
	}
	if got(s, "A", "kit in home") || got(s, "B", "kit in home") {
		t.Error("text typed in Home was sent to a world")
	}
	if !strings.Contains(strings.ToLower(s.View(engine.System)), "not connected") {
		t.Errorf("Home does not say the line went nowhere: %q", s.View(engine.System))
	}
	met(t, s, "input")
}

// wait runs the app's loop until done, for 5s at most.
func wait(s Subject, done func() bool) {
	for until := time.Now().Add(5 * time.Second); !done() && time.Now().Before(until); {
		time.Sleep(20 * time.Millisecond)
		s.Step()
	}
}

// met checks that the kit's driving satisfied a required seam.
func met(t *testing.T, s Subject, name string) {
	t.Helper()
	for _, seam := range s.Engine.Wiring() {
		if seam.Name == name && seam.State != "connected" {
			t.Errorf("seam %s is %s after being driven: %s", name, seam.State, seam.Note)
		}
	}
}

// boot is what a start file's failure looks like: a message with no world is
// in Home, though a world is in front.
func boot(t *testing.T, s Subject) {
	does(s, engine.System, "/load kit-no-such-file.tf")
	shows(t, s, engine.System, "kit-no-such-file")
}

func timers(t *testing.T, s Subject) {
	does(s, engine.System, "/repeat -1 -wB 1 kit later")
	does(s, engine.System, "/repeat -S -wB 1 kit synced")
	both := func() bool { return got(s, "B", "kit later") && got(s, "B", "kit synced") }
	if wait(s, both); !both() {
		t.Errorf("after 5s B received %q; is NextDue waited for and RunDue called?", s.Received("B"))
	}
	met(t, s, "timers")
}

func front(t *testing.T, s Subject) {
	does(s, worldA, "/fg B")
	if name := s.Engine.Front(); name != "B" {
		t.Errorf("the engine's front is %q", name)
	}
	if s.Front == nil {
		t.Skip("skipped: the Subject has no Front")
	}
	c := s.Front()
	if c.Name != "B" {
		t.Errorf("the application shows %q; is the Views seam wired?", c.Name)
	}
	does(s, c, "kit after fg")
	if !got(s, "B", "kit after fg") {
		t.Errorf("a line typed after /fg B: B received %q", s.Received("B"))
	}
}

func hooks(t *testing.T, s Subject) {
	does(s, engine.System, `/def -h"CONNECT C" = /echo kit-up`)
	does(s, engine.System, `/def -h"DISCONNECT B" = /echo kit-down`)
	s.Connect("C")
	s.Step()
	if !strings.Contains(s.View(engine.World("C")), "kit-up") {
		t.Errorf("CONNECT did not run in C: %q", s.View(engine.World("C")))
	}
	s.Engine.Disconnected("B", "")
	s.Step()
	shows(t, s, worldB, "kit-down")
}

func renames(t *testing.T, s Subject) {
	if s.Rename == nil || s.Remove == nil {
		t.Skip("skipped: the Subject has no Rename and Remove")
	}
	does(s, engine.System, `/def -wB -t"kit ping" = kit pong`)
	does(s, engine.System, "/repeat -1 -wB 1 kit moved")
	s.Rename("B", "D")
	wait(s, func() bool { return got(s, "D", "kit moved") })
	if !got(s, "D", "kit moved") {
		t.Errorf("a timer set before the rename did not reach the world: D received %q", s.Received("D"))
	}
	line(s, "D", "kit ping")
	if !got(s, "D", "kit pong") {
		t.Errorf("after the rename D received %q", s.Received("D"))
	}
	s.Remove("D")
	does(s, engine.System, "/list -s -t\"kit ping\"")
	s.Engine.TypeIn(engine.System, `/test echo(strcat("kit-left=", $(/list -s -wD)))`)
	s.Step()
	if !strings.Contains(s.View(engine.System), "kit-left=\n") && !strings.HasSuffix(s.View(engine.System), "kit-left=") {
		t.Error("the removed world's macros are still there")
	}
}

// absent tries one command of every seam that is not wired. Seams that are
// wired are not touched: the kit must not quit or run anything.
func absent(t *testing.T, s Subject) {
	probes := map[string]string{
		"connections": "/connect A", "shell": "/sh true", "client": "/quit", "mail": "/set MAIL=kit-mbox",
		"terminal.limit": "/limit kit", "terminal.input-line": "/test kbgoto(1)", "terminal.dokey": "/dokey page",
		"terminal.keycode": `/test keycode("f1")`, "terminal.bell": "/beep 1", "terminal.pager": "/test morescroll(1)",
	}
	for _, seam := range s.Engine.Wiring() {
		probe, ok := probes[seam.Name]
		if !ok {
			continue
		}
		if seam.State != "absent" {
			t.Logf("wired, not probed: %s", seam.Name)
			continue
		}
		before := strings.Count(s.View(worldA), "not supported")
		does(s, worldA, probe)
		if strings.Count(s.View(worldA), "not supported") == before {
			t.Errorf("%s is absent and %s said nothing", seam.Name, probe)
		}
	}
}

func mail(t *testing.T, s Subject) {
	for _, seam := range s.Engine.Wiring() {
		if seam.Name == "mail" && seam.State == "absent" {
			t.Skip("no Mail seam")
		}
	}
	if s.Mail == nil {
		t.Skip("Subject.Mail is nil")
	}
	does(s, engine.System, "/set MAIL=kit-mbox")
	s.Mail("kit-mbox")
	s.Step()
	shows(t, s, engine.System, "new mail in kit-mbox")
	s.Engine.TypeIn(engine.System, "/test echo(strcat(\"kit-mail=\", nmail()))")
	shows(t, s, engine.System, "kit-mail=1")
}

func callback(t *testing.T, s Subject) {
	s.Engine.RegisterCommand("kit_callback", func(e *engine.Engine, _ string) engine.Value {
		e.TypeIn(engine.System, "/echo kit-nested")
		return engine.Bool(true)
	})
	does(s, engine.System, `/def -t"kit call" = /kit_callback%; /echo kit-after`)
	line(s, "B", "kit call")
	shows(t, s, engine.System, "kit-nested")
	shows(t, s, worldB, "kit-after")
}

func reading(t *testing.T, s Subject) {
	does(s, engine.System, "/def kit_read = /let l=%; /test tfread(l)%; /echo kit-read=%l")
	does(s, worldA, "/kit_read")
	if s.Engine.Reading() != 1 {
		t.Fatalf("nothing reads: %q", s.View(worldA))
	}
	does(s, worldA, "kit taken")
	if got(s, "A", "kit taken") {
		t.Error("the line a script read was also sent")
	}
	shows(t, s, worldA, "kit-read=kit taken")
}

func ondone(t *testing.T, s Subject) {
	// A closed stream's callback is due at once: only the app's loop runs it.
	does(s, engine.System, "/def kit_wait = /test kit_s := tfopen('', 'q')%; "+
		"/eval /ondone -h%%kit_s = /echo kit-done%; /test tfclose(kit_s)")
	does(s, worldB, "/kit_wait")
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		if strings.Contains(s.View(worldB), "kit-done") {
			return
		}
		time.Sleep(20 * time.Millisecond)
		s.Step()
	}
	t.Errorf("after 5s B's view is %q; is NextDue waited for and RunDue called?", s.View(worldB))
}

func platform(t *testing.T, s Subject) {
	for _, seam := range s.Engine.Wiring() {
		if seam.Name == "platform" && seam.State == "absent" {
			t.Skip("skipped: no Platform")
		}
	}
	does(s, engine.System, `/test echo(strcat("kit-platform=[", gtf_platform, "]"))`)
	if v := s.View(engine.System); !strings.Contains(v, "kit-platform=[") || strings.Contains(v, "kit-platform=[]") {
		t.Errorf("the platform has no Kind: %q", v)
	}
}

// storage leaves nothing behind in the application's store.
func storage(t *testing.T, s Subject) {
	does(s, engine.System, `/test echo(strcat("kit-store=", store_set("kit_test", "v", "global"), "/", store_get("kit_test", "-", "global")))`)
	does(s, engine.System, `/test store_delete("kit_test", "global")`)
	if v := s.View(engine.System); !strings.Contains(v, "kit-store=1/v") {
		t.Errorf("store_set then store_get: %q", v)
	}
}

func identity(t *testing.T, s Subject) {
	for _, seam := range s.Engine.Wiring() {
		if seam.Name == "identity" && seam.State == "absent" {
			t.Skip("skipped: no Identity")
		}
	}
	// What each command adds to the view.
	added := func(line string) string {
		n := len(s.View(worldA))
		does(s, worldA, line)
		return strings.Trim(s.View(worldA)[n:], "\n")
	}
	// /ver is the number alone, out of what /version says where the
	// application gives one.
	if version, ver := added("/version"), added("/ver"); version == "" || ver == "" || strings.ContainsAny(ver, " \n%") {
		t.Errorf("/version %q, /ver %q", version, ver)
	}
}
