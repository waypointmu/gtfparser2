package engine_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type relayHost struct {
	shown, asked []string
	relays       bool
}

func (h *relayHost) Echo(line string)        { h.shown = append(h.shown, line) }
func (h *relayHost) Send(_, _ string) bool   { return true }
func (h *relayHost) HasWorld(string) bool    { return true }
func (h *relayHost) WorldType(string) string { return "" }
func (h *relayHost) WorldList() []engine.WorldDef {
	return []engine.WorldDef{{Name: "Dragon_Realms", Host: "h", Port: "1"}}
}
func (h *relayHost) Connect(r engine.ConnectRequest) error {
	h.asked = append(h.asked, "direct "+r.World.Host+" "+r.World.Port)
	return nil
}

type relaying struct{ *relayHost }

func (h relaying) ConnectRelay(relay string, r engine.ConnectRequest) error {
	h.asked = append(h.asked, fmt.Sprintf("relay %q %s %s", relay, r.World.Host, r.World.Port))
	return nil
}

// /connect -L connects; -r goes to the host's relay, or says there is none.
func TestConnectRelay(t *testing.T) {
	for _, offered := range []bool{false, true} {
		h := &relayHost{}
		var host engine.Host = h
		if offered {
			host = relaying{h}
		}
		e := engine.New(host)
		for line, want := range map[string]string{
			"/connect -L other 2":            "direct other 2",
			"/connect -L dragon realms":      "direct h 1",
			"/connect -r other 2":            `relay "" other 2`,
			"/connect -r home other 2":       `relay "home" other 2`,
			"/connect -r Dragon Realms":      `relay "" h 1`,
			"/connect -r home Dragon Realms": `relay "home" h 1`,
			"/connect -rhome other 2":        `relay "home" other 2`,
		} {
			h.shown, h.asked = nil, nil
			e.Type(line)
			e.RunDue()
			if !offered && want[0] == 'r' {
				if len(h.asked) != 0 || !slices.Equal(h.shown, []string{"% Relay connections are not supported on this platform."}) {
					t.Errorf("%s: %q %q", line, h.asked, h.shown)
				}
			} else if !slices.Equal(h.asked, []string{want}) {
				t.Errorf("%s: %q %q, want %q", line, h.asked, h.shown, want)
			}
		}
	}
}
