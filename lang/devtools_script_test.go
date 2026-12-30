package lang

import (
	"strings"
	"testing"
)

// PROP-50, PROP-51.
func TestExportCall(t *testing.T) {
	in, h, r := newInterop(t)
	r.exports["m#map"] = func(*InteropContext, []any) (any, error) { return map[string]any{"a": 1}, nil }
	in.Exec(`/test r := map_get(export_call("m#map"), "a")`)
	in.Exec(`/test s := export_call("lua", "m#echo", "x", 2)`)
	for name, want := range map[string]string{"r": "1", "s": `["x",2]`} {
		if v, _ := in.Var(name); v.String() != want {
			t.Errorf("%s = %q, want %q (%q)", name, v.String(), want, h.out)
		}
	}
	in.Exec(`/test export_call("m#nosuch")`)
	if !strings.Contains(strings.Join(h.out, "\n"), "no export") {
		t.Errorf("no export: %q", h.out)
	}
}

// DBG-22 from script.
func TestMacroEnable(t *testing.T) {
	in, h := newTest(nil)
	in.Exec(`/def -h"SEND zz" m = /echo ran`)
	for _, line := range []string{
		`/test echo(macro_enable("m", 0) + 0)`,
		`/test echo(map_get(list_get(macro_query(map_new("name", "m")), 0), "enabled") + 0)`,
		`/trigger -hSEND zz`,
		`/test echo(macro_enable("/m", 1) + 0)`,
		`/trigger -hSEND zz`,
		`/test echo(macro_enable("nosuch", 1) + 0)`,
	} {
		in.Exec(line)
	}
	if got := strings.Join(h.out, "|"); got != "1|0|zz|1|zz|ran|0" {
		t.Errorf("got %q", got)
	}
}
