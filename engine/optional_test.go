package engine_test

import (
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type client struct {
	*host
	rows []int
}

func (c *client) Feature(name string) (bool, bool) { return true, name == "ssl" }
func (c *client) Keycode(name string) string       { return "<" + name + ">" }
func (c *client) StatusChanged(row int)            { c.rows = append(c.rows, row) }

func TestOptionalHostInterfacesForwarded(t *testing.T) {
	c := &client{host: &host{}}
	e := engine.New(c)
	e.Type("/test echo(strcat(features(\"ssl\"), features(\"process\"), keycode(\"f1\")))")
	want(t, c.out, "10<F1>")
	e.Type("/status_add foo:5")
	if !slices.Contains(c.rows, 0) || len(e.StatusFields(0)) == 0 {
		t.Errorf("rows %v, out %q", c.rows, c.out)
	}
}

func TestMissingOptionalHostInterfaces(t *testing.T) {
	e, h, _ := setup()
	e.Type("/test echo(strcat(features(\"ssl\"), features(\"process\"), keycode(\"f1\")))")
	want(t, h.out, "00")
	e.Type("/status_add foo:5")
}
