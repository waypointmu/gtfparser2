package gtflibtest

import (
	"fmt"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// SKY-75: the alternate key sets, loaded before or after the keys are bound.
func TestKeySets(t *testing.T) {
	bound := func(e *engine.Engine, seq string) string {
		e.Type("/def -i -q probe = /set got=%; /foreach _b in macro_query(map_new(\"bind\", {1}))%; /set got=$[map_get(_b, \"body\")]%; /done")
		e.Type("/probe " + seq)
		e.RunDue()
		return e.Var("got")
	}
	for _, x := range []struct {
		file string
		want map[string]string
	}{
		{"kb-bash.tf", map[string]string{"^B": "/dokey_left", "^S": "/dokey_pause", "^[>": "/dokey_recallend", "^A": "/dokey_home", "^T": "/echo mine"}},
		{"kb-emacs.tf", map[string]string{"^B": "/dokey_left", "^K": "/gtf__emacs_kill_line", "^A": "/key_home", "^V": "/dokey_page", "^T": "/echo mine"}},
	} {
		for _, before := range []bool{true, false} {
			t.Run(fmt.Sprint(x.file, before), func(t *testing.T) {
				p := &pad{}
				e := plain(t, p)
				e.Type("/def -i -b'^T' = /echo mine")
				if before {
					e.Type("/defaultkeys off")
				}
				e.Type("/require " + x.file)
				if before {
					e.Type("/defaultkeys on")
				}
				e.RunDue()
				for seq, want := range x.want {
					if got := bound(e, seq); got != want {
						t.Errorf("%s before=%v %q: %q, want %q", x.file, before, seq, got, want)
					}
				}
				e.Type("/defaultkeys off")
				e.RunDue()
				for seq := range x.want {
					if got := bound(e, seq); (got != "") != (seq == "^T") {
						t.Errorf("%s off %q: %q", x.file, seq, got)
					}
				}
			})
		}
	}
}
