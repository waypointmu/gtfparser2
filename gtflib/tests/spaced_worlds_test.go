// World names typed with spaces (12-worlds, WLD-15).
package gtflibtest

import (
	"fmt"
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type dialer struct {
	worlds
	asked []string
}

func (d *dialer) Connect(r engine.ConnectRequest) error {
	d.asked = append(d.asked, fmt.Sprintf("connect %s %s %s tls=%v", r.World.Name, r.World.Host, r.World.Port, r.TLS))
	return nil
}

func (d *dialer) Disconnect(name string) (bool, error) {
	d.asked = append(d.asked, "dc "+name)
	return true, nil
}

func (d *dialer) Foreground(name string) error {
	d.asked = append(d.asked, "fg "+name)
	return d.worlds.Foreground(name)
}

func TestSpacedWorldNames(t *testing.T) {
	for _, entry := range []string{"stdlib.tf"} {
		for _, saved := range []string{"Dragon_Realms", "Dragon Realms", "Dragon's_Realms"} {
			t.Chdir(t.TempDir())
			typedName := "dragon realms"
			if saved == "Dragon's_Realms" {
				typedName = "Dragon s Realms"
			}
			d := &dialer{}
			d.host.worlds = []engine.WorldDef{{Name: saved, Host: "h", Port: "1"}}
			e := engine.New(d, engine.WithLibDirs(libDir))
			e.Run("/load -q "+libDir+"/"+entry, engine.Source{})
			e.RunDue()
			check := func(line string, want ...string) {
				t.Helper()
				d.asked, d.shown = nil, nil
				e.Type(line)
				e.RunDue()
				if !slices.Equal(d.asked, want) {
					t.Errorf("%s, %q, %s: got %q, want %q (%q)", entry, saved, line, d.asked, want, d.shown)
				}
			}
			connected := "connect " + saved + " h 1 tls=false"
			check("/connect "+typedName, connected)
			check("/connect -x "+typedName, "connect "+saved+" h 1 tls=true")
			check("/world "+typedName, connected)
			check("/world -x "+typedName, "connect "+saved+" h 1 tls=true")
			check("/world", connected)
			check("/connect other.host 4000", "connect  other.host 4000 tls=false")
			check("/world other.host 4000", "connect  other.host 4000 tls=false")
			check("/connect no such world")
			check("/connect nowhere else", "connect  nowhere else tls=false")

			d.open = []string{"first", saved}
			check("/fg "+typedName, "fg "+saved)
			d.at = 0
			check("/world "+typedName, "fg "+saved)
			check("/dc "+typedName, "dc "+saved)
			d.shown = nil
			e.Type("/require -q complete.tf")
			e.Type("/test echo(gtf__world_words(names('world')))")
			e.RunDue()
			want := []string{saved}
			if saved == "Dragon Realms" {
				want = []string{"Dragon_Realms"}
			}
			same(t, "offered", d.shown, want)
		}
	}
}

func TestSpacedWorldAddAndComplete(t *testing.T) {
	p := &pad{}
	e := plain(t, p)
	e.Run(`/addworld "Dragon Realms" h 1`, engine.Source{})
	w, ok := e.WorldByName("dragon realms")
	if !ok || w.Name != "Dragon_Realms" || w.DisplayName != "Dragon Realms" {
		t.Errorf("added: %v %+v %q", ok, w, p.shown)
	}
}
