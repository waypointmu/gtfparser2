// A default the person replaced before the library loaded stays theirs.
package gtflibtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

var replaceable = strings.Fields("tick_warn tick_action proxy_connect proxy_command complete _complete_from_list " +
	"complete_user_defined complete_input_history complete_dynamic complete_worldname complete_sockname " +
	"complete_macroname complete_variable complete_filename complete_hostname complete_context key_esc_tab " +
	"key_up MACROFILE HILITEFILE GAGFILE TRIGFILE BINDFILE HOOKFILE WORLDFILE LOGFILE")

func body(e *engine.Engine, name string) string {
	for _, d := range e.Definitions() {
		if d.Name == name {
			return d.Body
		}
	}
	return ""
}

func TestDefaultsYield(t *testing.T) {
	for _, load := range []string{"/load -q ", "/load -q -lib gtflib "} {
		for _, lane := range []engine.Source{admin, typed} {
			t.Chdir(t.TempDir())
			h := &host{}
			e := engine.New(h, engine.WithLibDirs(libDir))
			for _, name := range replaceable {
				e.Run("/def "+name+" = /echo mine "+name, lane)
			}
			e.Run(load+filepath.Join(libDir, "stdlib.tf"), admin)
			e.RunDue()
			complaints(t, load, h.shown)
			for _, name := range replaceable {
				if got := body(e, name); got != "/echo mine "+name {
					t.Errorf("%s%s: %q", load, name, got)
				}
			}
			for _, d := range e.Definitions() {
				if strings.HasPrefix(d.Name, "~gtf_default_") {
					t.Errorf("left: %s", d.Name)
				}
			}
		}
	}
}

// Without one, the default is there.
func TestDefaultsDefined(t *testing.T) {
	t.Chdir(t.TempDir())
	e := engine.New(&host{}, engine.WithLibDirs(libDir))
	e.Run("/load -q -lib gtflib "+filepath.Join(libDir, "stdlib.tf"), admin)
	for _, name := range replaceable {
		if body(e, name) == "" {
			t.Errorf("%s: not defined", name)
		}
	}
}
