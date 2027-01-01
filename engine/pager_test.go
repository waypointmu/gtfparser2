package engine_test

import (
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type keys struct {
	*host
	line  string
	point int
}

func (k *keys) InputLine() (string, int)     { return k.line, k.point }
func (k *keys) SetInputLine(s string, p int) { k.line, k.point = s, p }

func TestMoreForwarding(t *testing.T) {
	h := &keys{host: &host{}}
	e := engine.New(h)
	e.SetWorld("w")
	e.Type("/input abc")
	if h.line != "abc" || h.point != 3 {
		t.Errorf("input %q at %d", h.line, h.point)
	}
	e.Type("/bind ^A = /echo bound")
	if !e.PressKey("^A") || e.PressKey("^B") {
		t.Error("PressKey")
	}
	// What the host lacks: the current world stands for the socket list.
	e.Type(`/test echo(fake_recv("line"))`)
	e.Type("/quit")
	e.Type("/suspend")
	want(t, h.out, "bound", "line", "1", "% QUIT: not supported by this client")
}
