package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"
)

func main() {
	var (
		script = flag.String("script", "", "file of console lines to run, with a clock only .tick moves")
		worlds = flag.String("worlds", "alpha,beta", "worlds to define and connect")
		admin  = flag.String("admin", "", "file to load with the admin lane first")
		load   = flag.String("load", "", "user script to load first")
	)
	flag.Parse()
	app, err := New(os.Stdout, Options{Worlds: strings.Split(*worlds, ","), Fake: *script != ""})
	if err != nil {
		fail(err)
	}
	for lane, path := range map[string]string{"admin": *admin, "user": *load} {
		if path != "" {
			if err := app.LoadAs(lane, path); err != nil {
				fail(err)
			}
		}
	}
	if *script != "" {
		text, err := os.ReadFile(*script)
		if err != nil {
			fail(err)
		}
		app.Script(string(text))
		return
	}
	app.console()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gtf2-devharness:", err)
	os.Exit(1)
}

// Script runs console lines, echoing each; "#" starts a comment.
func (a *App) Script(text string) {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fmt.Fprintf(a.out, "> %s\n", line)
		a.Command(line)
		if a.quit {
			return
		}
	}
}

// console is the interactive loop. The engine stays on this goroutine; input
// and Ctrl-C arrive over channels, so a running script can be paused (Ctrl-C).
func (a *App) console() {
	a.say("type .help; Ctrl-C pauses a running script; .quit, Ctrl-D or Ctrl-C twice leaves")
	lines := make(chan string)
	go func() {
		s := bufio.NewScanner(os.Stdin)
		for s.Scan() {
			lines <- s.Text()
		}
		close(lines)
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	idle := make(chan struct{}, 1) // Ctrl-C with nothing running
	go func() {
		for range signals {
			if !a.busy.Load() {
				select {
				case idle <- struct{}{}:
				default:
				}
			} else if d := a.live.Load(); d != nil {
				d.Pause() // safe from any goroutine
			} else {
				a.E.Interrupt() // as is this
			}
		}
	}()
	a.loop(lines, idle)
}

// loop runs until .quit, the end of input or a second Ctrl-C at the prompt.
func (a *App) loop(lines <-chan string, idle <-chan struct{}) {
	armed := false
	for !a.quit {
		var timer <-chan time.Time
		if t, ok := a.E.NextDue(); ok {
			timer = time.After(max(time.Until(t), 0))
		}
		fmt.Fprint(a.out, "> ")
		select {
		case line, ok := <-lines:
			if !ok {
				return
			}
			armed = false
			a.busy.Store(true)
			a.Command(line)
			a.busy.Store(false)
		case <-timer:
			a.busy.Store(true)
			a.Due()
			a.busy.Store(false)
		case <-idle:
			if armed {
				return
			}
			armed = true
			a.say("Ctrl-C again, or .quit, to leave")
		}
	}
}
