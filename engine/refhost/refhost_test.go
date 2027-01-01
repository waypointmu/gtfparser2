package refhost_test

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/hosttest"
	"github.com/waypointmu/gtfparser2/v2/engine/refhost"
)

// server is a fake world that keeps the lines it is sent.
type server struct {
	mu    sync.Mutex
	lines []string
}

func (s *server) received() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lines...)
}

func listen(t *testing.T) (*server, string, string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback:", err)
	}
	s := &server{}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				in := bufio.NewScanner(c)
				for in.Scan() {
					s.mu.Lock()
					s.lines = append(s.lines, strings.TrimRight(in.Text(), "\r"))
					s.mu.Unlock()
				}
			}()
		}
	}()
	host, port, _ := net.SplitHostPort(l.Addr().String())
	return s, host, port
}

// The reference host passes the kit an application would run on itself.
func TestKit(t *testing.T) {
	hosttest.Run(t, func(t *testing.T) hosttest.Subject {
		h, err := refhost.New(refhost.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(h.Close)
		servers := map[string]*server{}
		names := map[string]string{} // the name now, to the server's
		step := func() { h.Step(30 * time.Millisecond) }
		return hosttest.Subject{
			Engine: h.Engine,
			Connect: func(world string) {
				s, host, port := listen(t)
				servers[world] = s
				def := engine.WorldDef{Name: world, Host: host, Port: port}
				h.AddWorld(def)
				if err := h.Connect(engine.ConnectRequest{World: def}); err != nil {
					t.Fatal(err)
				}
				step()
			},
			Received: func(world string) []string {
				if old, ok := names[world]; ok {
					world = old
				}
				return servers[world].received()
			},
			View:  h.View,
			Step:  step,
			Front: h.Shown,
			Rename: func(old, name string) {
				h.RenameWorld(old, name)
				h.Engine.WorldRenamed(old, name)
				names[name] = old
				step()
			},
			Remove: func(world string) {
				h.Disconnect(world)
				h.RemoveWorld(world)
				h.Engine.WorldRemoved(world)
				step()
			},
		}
	})
}

func TestRun(t *testing.T) {
	var screen strings.Builder
	h, err := refhost.New(refhost.Options{Screen: &screen})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.Run(ctx, strings.NewReader("/echo hello\n/sh ls\n/quit\nnot reached\n")); err != nil {
		t.Fatal(err)
	}
	if got := screen.String(); !strings.Contains(got, "hello") || !strings.Contains(got, "not supported") ||
		strings.Contains(got, "not reached") {
		t.Errorf("screen:\n%s", got)
	}
}
