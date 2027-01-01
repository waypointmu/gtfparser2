// Command gtf2-adapter drives this engine for the runner in conformance/. The
// protocol is the "Adapter contract" of conformance/README.md: one JSON request
// per line on stdin, events on stdout, each request ended by "done".
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type request struct {
	Op     string `json:"op"`
	Path   string `json:"path"`
	Text   string `json:"text"`
	World  string `json:"world"`
	LibDir string `json:"libdir"`
}

type event struct {
	Ev    string `json:"ev"`
	Text  string `json:"text,omitempty"`
	World string `json:"world,omitempty"` // send: a world other than the first
}

// host reports what the engine shows and sends.
type host struct {
	enc     *json.Encoder
	suspend bool     // suspend every run at every statement, to test SEAM-RUN-05
	world   string   // world in front, or ""
	open    []string // connected worlds
	main    string   // the world whose lines the runner calls "w"
	worlds  []string // every world a request or script has defined
	defs    []lang.WorldDef
	part    string // sent with /send -n: no line end yet
	logs    []logFile
}

// HasWorld makes /def -w reject a world that was never defined.
func (h *host) HasWorld(name string) bool {
	return slices.ContainsFunc(h.worlds, func(w string) bool { return strings.EqualFold(w, name) })
}

func (h *host) emit(ev, text string) {
	if err := h.enc.Encode(event{Ev: ev, Text: text}); err != nil {
		os.Exit(1) // the runner is gone
	}
}

func (h *host) Echo(line string) {
	h.log("-l", line)
	h.emit("show", line)
}

func (h *host) Warn(line string) { h.Echo(line) }

func (h *host) AddWorld(w lang.WorldDef) (bool, error) {
	redefined := h.HasWorld(w.Name)
	if !redefined {
		h.worlds = append(h.worlds, w.Name)
	}
	h.define(w)
	return redefined, nil
}

func (h *host) Disconnect(world string) (bool, error) {
	i := h.connected(world)
	if i < 0 {
		return false, nil
	}
	h.open = slices.Delete(h.open, i, i+1)
	if strings.EqualFold(world, h.world) {
		h.world = ""
	}
	return true, nil
}

// Shell runs a command for /quote ! and /sys.
func (h *host) Shell(command string) ([]string, int, error) {
	out, err := exec.Command("/bin/sh", "-c", command).CombinedOutput()
	status := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, 0, err
		}
		status = exit.ExitCode()
	}
	var lines []string
	if s := strings.TrimSuffix(string(out), "\n"); s != "" {
		lines = strings.Split(s, "\n")
	}
	return lines, status, nil
}

func (h *host) connected(world string) int {
	return slices.IndexFunc(h.open, func(w string) bool { return strings.EqualFold(w, world) })
}

func (h *host) Send(world, line string) bool {
	if world == "" {
		world = h.world
	}
	if !h.SendRaw(world, "") {
		return false
	}
	e := event{Ev: "send", Text: h.part + line}
	if !strings.EqualFold(world, h.main) {
		e.World = world
	}
	if err := h.enc.Encode(e); err != nil {
		os.Exit(1)
	}
	h.part = ""
	return true
}

// SendRaw keeps text without a line end: the runner reads the server's lines,
// so it shows as the start of the next one sent.
func (h *host) SendRaw(world, text string) bool {
	if world == "" {
		world = h.world
	}
	if h.connected(world) < 0 {
		return false
	}
	h.part += text
	return true
}

// know defines a test world if it is not there.
func (h *host) know(name string) {
	if h.HasWorld(name) {
		return
	}
	h.worlds = append(h.worlds, name)
	port := "<port>"
	if name != "w" {
		port = "<port2>"
	}
	h.define(lang.WorldDef{Name: name, Host: testWorld.Host, Port: port})
}

func handle(in *lang.Interp, h *host, q request) (err error) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(os.Stderr, "panic: %v\n%s", p, debug.Stack())
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	switch q.Op {
	case "library":
		in.LibDirs = []string{q.LibDir}
		load(in, h, filepath.Join(q.LibDir, "stdlib.tf"))
	case "load":
		load(in, h, q.Path)
	case "world":
		h.know(q.World)
	case "connect":
		h.know(q.World)
		if h.connected(q.World) < 0 {
			h.open = append(h.open, q.World)
		}
		h.world, h.main = q.World, q.World
		in.SetFront(q.World)
	case "type":
		h.log("-i", q.Text)
		if h.suspend {
			finish(in, func() { in.Do(typed, func() { in.StartExec(q.Text, "", func(lang.Value) {}) }) })
		} else {
			in.Type(q.Text)
		}
		in.RunDue() // a client runs the timers that have come due
	case "game":
		from := q.World
		if from == "" {
			from = h.main
		}
		if h.connected(from) < 0 {
			return errors.New("game line without a connection")
		}
		h.log("-w", q.Text)
		if h.suspend {
			finish(in, func() {
				in.StartLine(lang.Line{World: from, Text: q.Text}, func(r lang.LineResult) { show(h, from, r) })
			})
		} else {
			gameLine(in, h, from, q.Text)
		}
		in.RunDue()
	default:
		return fmt.Errorf("unknown op %q", q.Op)
	}
	return nil
}

// load runs a script file as /load -q, which is how the runner gives it to tf;
// a file that cannot be opened is a message.
func load(in *lang.Interp, h *host, path string) {
	report := func(err error) {
		if err != nil {
			h.Warn("% " + err.Error())
		}
	}
	if h.suspend {
		finish(in, func() { in.StartLoadQuiet(path, report) })
	} else {
		report(in.LoadFileQuiet(path))
	}
}

var typed = perm.Source{Channel: perm.Typed, Typed: true}

// finish starts a run and resumes it until it has ended (flag -suspend).
func finish(in *lang.Interp, start func()) {
	start()
	for !in.Resume() {
	}
}

// eachStatement makes the engine check, and so ask to yield, at every
// statement.
type eachStatement struct{}

func (eachStatement) Statement(lang.Position, string, int) {}

// firstMacro is where the reference's /list numbering starts in the recorded
// cases: its script library has used the numbers below.
const firstMacro = 751

func newEngine(h *host) *lang.Interp {
	in := lang.New(h)
	if h.suspend {
		in.Tracer = eachStatement{}
		in.SetYield(func() bool { return true })
	}
	return in
}

func main() {
	out := bufio.NewWriter(os.Stdout)
	suspend := flag.Bool("suspend", false, "suspend and resume every run at every statement")
	flag.Parse()
	// The recorder defines world "w" before it loads any script.
	h := &host{enc: json.NewEncoder(out), suspend: *suspend, worlds: []string{"w"}, defs: []lang.WorldDef{testWorld}}
	h.enc.SetEscapeHTML(false)
	in := newEngine(h)
	dec := json.NewDecoder(os.Stdin)
	numbered := false
	for {
		var q request
		if err := dec.Decode(&q); err != nil {
			if err != io.EOF {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
		// With the library loaded the numbering is the engine's own.
		if !numbered && q.Op != "library" {
			in.SetNextMacroNumber(firstMacro)
		}
		numbered = true
		err := handle(in, h, q)
		if err != nil {
			h.emit("error", err.Error())
		}
		h.emit("done", "")
		if out.Flush() != nil || err != nil {
			return // the engine's state is unknown after an error
		}
	}
}
