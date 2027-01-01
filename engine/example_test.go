package engine_test

import (
	"fmt"
	"io"
	"net"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// app is the least an application needs: the Display and Network seams.
type app struct{ conns map[string]io.Writer }

func (a *app) Output(o engine.Output) {
	view := o.Context.Name
	if view == "" {
		view = "Home"
	}
	fmt.Printf("[%s %s] %s\n", view, o.Kind, o.Text)
}

func (a *app) Send(c engine.Context, line string) error {
	conn := a.conns[c.Name]
	if conn == nil {
		return engine.ErrNotConnected
	}
	_, err := fmt.Fprintf(conn, "%s\n", line)
	return err
}

// The minimal working app of docs/specification/host-contract.md, with a
// printer standing for the world's connection.
func Example_minimalApp() {
	a := &app{conns: map[string]io.Writer{}}
	e, err := engine.Open(engine.Seams{Display: a, Network: a}) // everything else has a default
	if err != nil {
		panic(err) // only if a required seam is nil
	}

	var conn net.Conn // yours: net.Dial("tcp", "host:23")
	_ = conn
	a.conns["A"] = sent{}

	e.DefineWorld(engine.WorldDef{Name: "A", Host: "h", Port: "23"})
	e.SetFront("A")
	e.Connected("A")                                          // runs CONNECT in A
	e.TypeIn(engine.System, `/def -t"You wave." = wave back`) // typed in Home
	e.ProcessLine(engine.Line{World: "A", Text: "You wave."}) // triggers, in A
	e.TypeIn(engine.World("A"), "look")                       // typed in A's view
	e.TypeIn(engine.System, "/echo hello from Home")
	e.TypeIn(engine.World("A"), "/repeat -0.001 1 /echo time is up")

	// The application's loop: wait until NextDue, then RunDue.
	for at, ok := e.NextDue(); ok; at, ok = e.NextDue() {
		time.Sleep(time.Until(at))
		e.RunDue()
	}

	for _, s := range e.Wiring()[:5] { // what is, and is not, wired
		fmt.Println(s.Name, s.State)
	}
	// Output:
	// [A notice] % Connected to A.
	// A server got: wave back
	// [A world] You wave.
	// A server got: look
	// [Home out] hello from Home
	// [A out] time is up
	// display connected
	// network connected
	// input connected
	// front connected
	// timers connected
}

// sent prints what the world is sent.
type sent struct{}

func (sent) Write(b []byte) (int, error) {
	fmt.Printf("A server got: %s", b)
	return len(b), nil
}
