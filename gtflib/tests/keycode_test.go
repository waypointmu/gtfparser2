// A host that names its keys, in raw bytes, as a phone app does.
package gtflibtest

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type named struct {
	host
	codes map[string]string
}

func (n *named) Keycode(name string) string { return n.codes[name] }

func TestRawKeycodes(t *testing.T) {
	codes := map[string]string{"Up": "\x1b[A", "Home": "\x1bOH", "F1": "\x1bOP", "F2": "\x1bOQ", "F3": "\x1bOR",
		"F4": "\x1bOS", "F5": "\x1b[15~", "Delete": "\x1b[3~", "PgUp": "\x1b[5~"}
	sources := map[string]engine.Source{"none": {}, "system": {Channel: perm.SystemFile}, "admin": admin,
		"user": {Channel: perm.UserFile}, "typed": typed}
	for name, first := range sources {
		for _, late := range []bool{false, true} {
			t.Chdir(t.TempDir())
			h := &named{codes: codes}
			p := engine.Platform{Kind: "mobile", NoKeyboard: late}
			e := engine.New(h, engine.WithLibDirs(libDir), engine.WithPlatform(p))
			if name != "none" {
				e.Run("/def -i -b'^[OQ' = /echo app", first)
				e.Run("/def -i -b'^A' = /echo app", first)
			}
			e.Run("/load -q -lib gtflib "+filepath.Join(libDir, "stdlib.tf"), admin)
			e.SetPlatform(engine.Platform{Kind: "mobile"})
			e.RunDue()
			complaints(t, name, h.shown)
			bound := map[string]string{}
			for _, b := range e.KeyBindings() {
				bound[strings.ReplaceAll(b.Key, "\x1b", "^[")] = b.Body
			}
			// F2 has no default: nothing is bound to it.
			want := ""
			if name != "none" {
				want = "/echo app"
			}
			if bound["^[OP"] != "/key_f1" || bound["^[OQ"] != want {
				t.Errorf("%s: F1 %q, F2 %q", name, bound["^[OP"], bound["^[OQ"])
			}
		}
	}
}
