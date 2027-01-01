package engine_test

import (
	"errors"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

func TestSockets(t *testing.T) {
	a := &app{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.DefineWorld(engine.WorldDef{Name: "bad name"}); !errors.Is(err, engine.ErrWorldName) {
		t.Error(err)
	}
	if err := e.DefineWorld(engine.WorldDef{Name: "x", Host: "h"}); !errors.Is(err, engine.ErrWorldAddress) {
		t.Error(err)
	}
	if err := e.DefineWorld(engine.WorldDef{Name: "m", Host: "mud", Port: "23"}); err != nil {
		t.Fatal(err)
	}
	e.SetSocket("m", engine.SocketStatus{State: engine.SocketConnecting, Address: "10.0.0.1"})
	s := e.Sockets()
	if len(s) != 1 || s[0].State != engine.SocketConnecting || s[0].Connected || s[0].Host != "mud" || s[0].Address != "10.0.0.1" {
		t.Fatalf("%+v", s)
	}
	e.Connected("m")
	e.SetSocket("m", engine.SocketStatus{LoggedIn: true, Address: "10.0.0.1"})
	s = e.Sockets()
	if len(s) != 1 || s[0].State != engine.SocketConnected || !s[0].LoggedIn || s[0].Port != "23" {
		t.Fatalf("%+v", s)
	}
	e.Disconnected("m", "")
	if len(e.Sockets()) != 0 {
		t.Error(e.Sockets())
	}
}
