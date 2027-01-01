// Command telnet is a very small telnet client with TF scripting.
//
//	go run ./examples/telnet host port
//
// See docs/guides/tutorial-telnet-app.md.
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

const world = "game"

// app is what the engine needs from you: somewhere to show text and somewhere
// to send it.
type app struct {
	conn io.Writer
	out  io.Writer
}

func (a app) Output(o engine.Output) {
	if !o.Gag && o.Kind != engine.Trace {
		fmt.Fprintln(a.out, o.Text)
	}
}

func (a app) Send(_ engine.Context, line string) error {
	_, err := io.WriteString(a.conn, line+"\r\n")
	return err
}

// run connects the engine to conn and to the person typing on in. Only this
// goroutine calls the engine; the two readers just pass it what they read.
func run(conn net.Conn, in io.Reader, out io.Writer) error {
	a := app{conn, out}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		return err
	}
	if err := e.DefineWorld(engine.WorldDef{Name: world}); err != nil {
		return err
	}
	e.SetFront(world)
	e.Connected(world)

	done := make(chan struct{})
	defer close(done)

	server := make(chan []byte)
	go func() {
		defer close(server)
		buf := make([]byte, 4096)
		var t telnet
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				text, reply := t.filter(buf[:n])
				conn.Write(reply)
				select {
				case server <- text:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	typed := make(chan string)
	go func() {
		defer close(typed)
		s := bufio.NewScanner(in)
		for s.Scan() {
			select {
			case typed <- s.Text():
			case <-done:
				return
			}
		}
	}()

	// Work goes through the queue so that a script may /await.
	work := func(w engine.Work) error {
		if _, err := e.Submit(w); err != nil {
			return err
		}
		for e.Pump(engine.Slice{}) == engine.PumpMore {
		}
		return nil
	}
	line := func(text string) error {
		return work(engine.Work{Line: &engine.Line{World: world, Text: text}})
	}

	var lines splitter
	for {
		var timer <-chan time.Time // nil: no timer is waiting
		if at, ok := e.NextDue(); ok {
			timer = time.After(time.Until(at))
		}
		var prompt <-chan time.Time
		if len(lines.rest) > 0 {
			prompt = time.After(200 * time.Millisecond)
		}

		var err error
		select {
		case data, open := <-server:
			if !open {
				e.Disconnected(world, "closed by the server")
				return nil
			}
			for _, text := range lines.add(data) {
				if err = line(text); err != nil {
					break
				}
			}
		case <-prompt: // text with no newline, such as "Name:"
			err = line(lines.take())
		case text, open := <-typed:
			if !open {
				return nil // end of input (Ctrl-D)
			}
			err = work(engine.Work{
				Input:  &engine.Input{Text: text, World: world},
				Source: engine.Source{Channel: perm.Typed, Typed: true},
			})
		case <-timer:
			err = work(engine.Work{Due: true})
		}
		if err != nil {
			return err
		}
	}
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: telnet host port")
		os.Exit(2)
	}
	conn, err := net.Dial("tcp", net.JoinHostPort(os.Args[1], os.Args[2]))
	if err == nil {
		defer conn.Close()
		err = run(conn, os.Stdin, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
