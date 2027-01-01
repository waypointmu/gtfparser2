// Package refhost is a small complete host for a terminal: worlds over TCP,
// one screen, timers and files. It runs no shell unless it is given one. It is
// a reference to read and copy, not a client: it keeps only the last lines of
// each view and knows just enough telnet to drop the negotiation.
//
// One goroutine, the one in Run or Step, owns the engine. The goroutines that
// read sockets and the keyboard only send it what they read.
package refhost

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

const scrollback = 1000

// Options configures New. The zero value is a host with no shell that writes
// nowhere.
type Options struct {
	Screen io.Writer
	// Shell, if set, runs /sh and /quote !. Without it there is none.
	Shell engine.Shell
	// Storage keeps store_set() values; without it they are lost on exit.
	Storage engine.Storage
	// Engine options, such as engine.WithLibDirs.
	Engine []engine.Option
}

// Host is the application.
type Host struct {
	Engine *engine.Engine

	screen io.Writer
	worlds []engine.WorldDef
	conns  map[string]net.Conn // by world name, lower case
	views  map[string][]string // by context name, lower case; "" is Home
	shown  engine.Context      // the view on the screen
	events chan func()
	done   chan struct{}
	quit   bool
}

// New returns a host and its engine.
func New(o Options) (*Host, error) {
	h := &Host{screen: o.Screen, conns: map[string]net.Conn{}, views: map[string][]string{},
		events: make(chan func(), 64), done: make(chan struct{})}
	if h.screen == nil {
		h.screen = io.Discard
	}
	s := engine.Seams{Display: h, Network: h, Views: h, Worlds: h, Connections: h, Client: h, Shell: o.Shell,
		Platform: h, Storage: o.Storage, Identity: h}
	var err error
	h.Engine, err = engine.Open(s, o.Engine...)
	return h, err
}

func key(name string) string { return strings.ToLower(name) }

// Close ends the connections and the readers.
func (h *Host) Close() {
	select {
	case <-h.done:
		return
	default:
	}
	close(h.done)
	for _, c := range h.conns {
		c.Close()
	}
}

// Output keeps a line in its view and writes it if that view, or Home, is what
// the person sees.
func (h *Host) Output(o engine.Output) {
	if o.Gag || o.Kind == engine.Trace {
		return
	}
	k := key(o.Context.Name)
	h.views[k] = append(h.views[k], o.Text)
	if n := len(h.views[k]) - scrollback; n > 0 {
		h.views[k] = h.views[k][n:]
	}
	if o.Context.Kind == engine.KindSystem || strings.EqualFold(o.Context.Name, h.shown.Name) {
		fmt.Fprintln(h.screen, o.Text)
	}
}

// View is the text of a context's view.
func (h *Host) View(c engine.Context) string { return strings.Join(h.views[key(c.Name)], "\n") }

// Shown is the view on the screen.
func (h *Host) Shown() engine.Context { return h.shown }

// Send writes a line to a world's connection.
func (h *Host) Send(c engine.Context, line string) error { return h.write(c.Name, line+"\r\n") }

// SendRaw writes text with no end of line.
func (h *Host) SendRaw(world, text string) bool { return h.write(world, text) == nil }

func (h *Host) write(world, text string) error {
	c := h.conns[key(world)]
	if c == nil {
		return engine.ErrNotConnected
	}
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := io.WriteString(c, text)
	return err
}

// Focus puts a view on the screen.
func (h *Host) Focus(c engine.Context) error {
	h.shown = c
	if text := h.View(c); text != "" {
		fmt.Fprintln(h.screen, "---- "+c.Name+" ----\n"+text)
	}
	return nil
}

// Platform is a terminal on this system.
func (h *Host) Platform() engine.Platform {
	return engine.Platform{Kind: "terminal", OS: runtime.GOOS}
}

// Identity is what /version says.
func (h *Host) Identity() engine.Identity {
	return engine.Identity{Name: "refhost", Variant: "terminal"}
}

// Client does /quit.
func (h *Host) Client(action, _ string) error {
	if action != "quit" {
		return engine.ErrUnsupported
	}
	h.quit = true
	return nil
}

// Connect dials the world in the background; the engine hears when it is up.
func (h *Host) Connect(r engine.ConnectRequest) error {
	name := r.World.Name
	if name == "" {
		name = "(unnamed)"
		h.AddWorld(engine.WorldDef{Name: name, Host: r.World.Host, Port: r.World.Port, Temporary: true})
	}
	if r.TLS || r.World.TLS {
		return errors.New("this host has no TLS")
	}
	if h.conns[key(name)] != nil {
		return errors.New(name + " is already connected")
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(r.World.Host, r.World.Port), 10*time.Second)
	if err != nil {
		return err
	}
	h.conns[key(name)] = c
	go h.read(c)
	// Not from inside the command that asked.
	go h.post(func() {
		if w, ok := h.worldOf(c); ok {
			h.Engine.Connected(w)
		}
	})
	return nil
}

// Disconnect closes a world's connection.
func (h *Host) Disconnect(world string) (bool, error) {
	c := h.conns[key(world)]
	if c == nil {
		return false, nil
	}
	delete(h.conns, key(world))
	c.Close()
	return true, nil
}

// worldOf is the world a connection belongs to now.
func (h *Host) worldOf(c net.Conn) (string, bool) {
	for k, x := range h.conns {
		if x != c {
			continue
		}
		if i := h.index(k); i >= 0 {
			return h.worlds[i].Name, true
		}
		return k, true
	}
	return "", false
}

func (h *Host) post(f func()) {
	select {
	case h.events <- f:
	case <-h.done:
	}
}

func (h *Host) read(c net.Conn) {
	in := bufio.NewReader(c)
	for {
		b, err := in.ReadBytes('\n')
		if text := string(bytes.TrimRight(stripTelnet(b), "\r\n")); err == nil {
			h.post(func() {
				if w, ok := h.worldOf(c); ok {
					h.Engine.ProcessLine(engine.Line{World: w, Text: text})
				}
			})
			continue
		}
		h.post(func() {
			if w, ok := h.worldOf(c); ok {
				delete(h.conns, key(w))
				h.Engine.Disconnected(w, "")
			}
		})
		return
	}
}

// stripTelnet drops telnet commands (IAC ...), which this host never answers.
func stripTelnet(b []byte) []byte {
	if bytes.IndexByte(b, 255) < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != 255 || i+1 >= len(b) {
			out = append(out, b[i])
			continue
		}
		switch c := b[i+1]; {
		case c == 255:
			out = append(out, 255)
			i++
		case c >= 251: // WILL, WONT, DO, DONT
			i += 2
		default:
			i++
		}
	}
	return out
}

// The world table.

func (h *Host) index(name string) int {
	return slices.IndexFunc(h.worlds, func(w engine.WorldDef) bool { return strings.EqualFold(w.Name, name) })
}

// HasWorld, WorldType, WorldList, AddWorld, RemoveWorld and RenameWorld are
// the Worlds seam.
func (h *Host) HasWorld(name string) bool { return h.index(name) >= 0 }

func (h *Host) WorldType(name string) string {
	if i := h.index(name); i >= 0 {
		return h.worlds[i].Type
	}
	return ""
}

func (h *Host) WorldList() []engine.WorldDef { return slices.Clone(h.worlds) }

func (h *Host) AddWorld(w engine.WorldDef) (bool, error) {
	if i := h.index(w.Name); i >= 0 {
		h.worlds[i] = w
		return true, nil
	}
	h.worlds = append(h.worlds, w)
	return false, nil
}

func (h *Host) RemoveWorld(name string) error {
	if h.conns[key(name)] != nil {
		return engine.ErrWorldInUse
	}
	if i := h.index(name); i >= 0 {
		h.worlds = slices.Delete(h.worlds, i, i+1)
	}
	delete(h.views, key(name))
	return nil
}

func (h *Host) RenameWorld(old, name string) error {
	if i := h.index(old); i >= 0 {
		h.worlds[i].Name = name
	}
	from, to := key(old), key(name)
	if c := h.conns[from]; c != nil {
		delete(h.conns, from)
		h.conns[to] = c
	}
	if v := h.views[from]; v != nil {
		delete(h.views, from)
		h.views[to] = v
	}
	if strings.EqualFold(h.shown.Name, old) {
		h.shown.Name = name
	}
	return nil
}

// The loop.

// Step runs what has arrived and what is due, waiting up to wait for it.
func (h *Host) Step(wait time.Duration) {
	limit := time.NewTimer(wait)
	defer limit.Stop()
	for {
		due, stop := h.due()
		select {
		case f := <-h.events:
			f()
		case <-due:
			h.Engine.RunDue()
		case <-limit.C:
			stop()
			return
		}
		stop()
	}
}

// due is a channel that fires when the engine next has work; nil if none.
func (h *Host) due() (<-chan time.Time, func()) {
	at, ok := h.Engine.NextDue()
	if !ok {
		return nil, func() {}
	}
	t := time.NewTimer(time.Until(at))
	return t.C, func() { t.Stop() }
}

// Run reads lines typed at keyboard into the view on the screen until it ends,
// /quit, or ctx is done.
func (h *Host) Run(ctx context.Context, keyboard io.Reader) error {
	lines := make(chan string)
	failed := make(chan error, 1)
	go func() {
		s := bufio.NewScanner(keyboard)
		for s.Scan() {
			select {
			case lines <- s.Text():
			case <-h.done:
				return
			}
		}
		failed <- s.Err()
	}()
	for !h.quit {
		due, stop := h.due()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			// End of input: a script that reads gets -1. One that goes on
			// asking is stopped.
			for i := 0; i < 100 && h.Engine.EndRead(); i++ {
			}
			h.Engine.CancelReads()
			return err
		case l := <-lines:
			h.Engine.TypeIn(h.shown, l)
		case f := <-h.events:
			f()
		case <-due:
			h.Engine.RunDue()
		}
		stop()
	}
	return nil
}
