package main

// Engines under test, driven through the adapter contract (README.md).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type request struct {
	Op     string `json:"op"`
	Path   string `json:"path,omitempty"`
	Text   string `json:"text,omitempty"`
	World  string `json:"world,omitempty"`
	LibDir string `json:"libdir,omitempty"`
}

type event struct {
	Ev    string `json:"ev"`
	Text  string `json:"text"`
	World string `json:"world"` // send: set for a world other than "w"
}

type adapter struct {
	attrs  bool // the case compares attributes
	cmd    *exec.Cmd
	in     io.WriteCloser
	lines  chan []byte
	stderr *strings.Builder
}

const opTimeout = 20 * time.Second

func startAdapter(argv []string, dir string) (*adapter, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	a := &adapter{cmd: cmd, lines: make(chan []byte, 256), stderr: &strings.Builder{}}
	cmd.Stderr = a.stderr
	var err error
	if a.in, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			a.lines <- []byte(sc.Text())
		}
		close(a.lines)
	}()
	return a, nil
}

// call sends one request and collects events up to "done".
func (a *adapter) call(q request, r *Result) error {
	var req bytes.Buffer
	appendRequest(&req, q)
	if _, err := a.in.Write(req.Bytes()); err != nil {
		return fmt.Errorf("adapter gone during %s: %w", q.Op, err)
	}
	timer := time.NewTimer(opTimeout)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return fmt.Errorf("timeout in %s", q.Op)
		case l, ok := <-a.lines:
			if !ok {
				return fmt.Errorf("engine exited during %s: %s", q.Op, firstLines(a.stderr.String(), 3))
			}
			if err := addEvent(l, r, a.attrs); err == errDone {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
}

func appendRequest(b *bytes.Buffer, q request) {
	j, _ := json.Marshal(q)
	b.Write(j)
	b.WriteByte('\n')
}

var errDone = errors.New("done")

// addEvent records one line of adapter output; errDone ends a request.
func addEvent(l []byte, r *Result, attrs bool) error {
	var e event
	if err := json.Unmarshal(l, &e); err != nil {
		return fmt.Errorf("bad adapter output %q", l)
	}
	switch e.Ev {
	case "show":
		for _, l := range strings.Split(e.Text, "\n") {
			if attrs {
				l = mark(l)
			} else {
				l = plain(l)
			}
			r.Shown = append(r.Shown, l)
		}
	case "send":
		if e.World != "" && e.World != "w" {
			e.Text = e.World + "> " + e.Text
		}
		r.Sent = append(r.Sent, e.Text)
	case "done":
		return errDone
	case "error":
		return errors.New(e.Text)
	default:
		return fmt.Errorf("unknown event %q", e.Ev)
	}
	return nil
}

func (a *adapter) close() {
	a.in.Close()
	done := make(chan struct{})
	go func() {
		for range a.lines {
		}
		a.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		a.cmd.Process.Kill() // our own child only
		<-done
	}
}

func firstLines(s string, n int) string {
	l := strings.SplitN(s, "\n", n+1)
	if len(l) > n {
		l = l[:n]
	}
	return strings.Join(l, " / ")
}

const statusProbe = "/eval /echo @@ST=%?"

// runEngine runs one case against an adapter.
func runEngine(c *Case, argv []string, lib string) (*Result, error) {
	dir, err := tempDir()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "case.tf")
	if err := os.WriteFile(script, []byte(c.Script), 0o644); err != nil {
		return nil, err
	}
	a, err := startAdapter(argv, dir)
	if err != nil {
		return nil, err
	}
	a.attrs = c.Attrs
	defer a.close()
	r, discard := &Result{}, &Result{}
	if lib != "" {
		if err := a.call(request{Op: "library", LibDir: lib}, discard); err != nil {
			return r, err
		}
	}
	if c.Two { // both worlds are defined before the script loads, as on tf
		for _, w := range []string{"w", "v"} {
			if err := a.call(request{Op: "world", World: w}, discard); err != nil {
				return r, err
			}
		}
	}
	if err := a.call(request{Op: "load", Path: script}, r); err != nil {
		return r, err
	}
	if c.Two {
		if err := a.call(request{Op: "connect", World: "v"}, discard); err != nil {
			return r, err
		}
	}
	if c.NeedsGame() {
		if err := a.call(request{Op: "connect", World: "w"}, discard); err != nil {
			return r, err
		}
	}
	for _, s := range c.Steps {
		if s.Wait > 0 {
			// The adapter runs due processes after a request, so send one
			// that shows nothing and keeps %? while the time passes.
			for end := time.Now().Add(s.Wait); time.Now().Before(end); {
				time.Sleep(50 * time.Millisecond)
				if err := a.call(request{Op: "type", Text: "/test {?}"}, r); err != nil {
					return r, err
				}
			}
			continue
		}
		q := request{Op: "type", Text: s.Text}
		if s.Game {
			q.Op = "game"
			if s.Peer {
				q.World = "v"
			}
		}
		if err := a.call(q, r); err != nil {
			return r, err
		}
	}
	st := &Result{}
	if err := a.call(request{Op: "type", Text: statusProbe}, st); err != nil {
		return r, err
	}
	r.Status = takeStatus(st.Shown)
	sortWorlds(r)
	if c.Two {
		dropScreen(r)
	}
	normalize(r, Places{Dir: dir, Lib: lib})
	return r, nil
}

func takeStatus(lines []string) string {
	for _, l := range lines {
		if v, ok := strings.CutPrefix(l, "@@ST="); ok {
			return v
		}
	}
	return "<no status>"
}

// tempDir returns a new temporary directory with symlinks resolved, so both
// engines report the same path.
func tempDir() (string, error) {
	d, err := os.MkdirTemp("", "conf-")
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(d)
}
