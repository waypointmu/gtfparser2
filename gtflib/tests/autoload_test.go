package gtflibtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// autoloaded is the table as /autoload lists it: file and names.
func autoloaded(e *engine.Engine, h *host) map[string][]string {
	table := map[string][]string{}
	for _, l := range said(e, h, "/autoload", engine.Source{}) {
		if f := strings.Fields(l); len(f) > 2 && f[0] == "/autoload" {
			table[f[1]] = f[2:]
		}
	}
	return table
}

func loaded(e *engine.Engine, name string) bool {
	return e.FileLoaded(filepath.Join(libDir, name))
}

// Every name in the table is one its file defines.
func TestAutoloadTable(t *testing.T) {
	e, h, _ := start(t)
	table := autoloaded(e, h)
	if len(table) < 10 {
		t.Fatal("table:", table)
	}
	for file := range table {
		if loaded(e, file) {
			t.Errorf("%s was loaded at start", file)
		}
	}
	for file, names := range table {
		e.Run("/require -q "+file, engine.Source{})
		for _, n := range names {
			if b := body(e, n); b == "" || strings.HasPrefix(b, "/@loadcall") {
				t.Errorf("%s does not define %s", file, n)
			}
		}
	}
	if left := autoloaded(e, h); len(left) != 0 {
		t.Error("left:", left)
	}
}

// The first use loads the file and gets the arguments whole, as a command or a
// function.
func TestAutoloadFirstUse(t *testing.T) {
	for _, c := range []struct{ file, run, want string }{
		{"lisp.tf", `/test echo(car("a  b", "c"))`, "a  b"},
		{"lisp.tf", `/eval /echo $(/cdr x y z)`, "y z"},
		{"textencode.tf", `/test echo(textencode("a  b"))`, "a_32__32_b"},
		{"tr.tf", `/test echo(tr("ab ", "xy_", "a b a"))`, "x_y_x"},
		{"stack-q.tf", `/test echo((s := "one two", pop("s")))`, "one|one"}, // /pop prints what it takes, too,
		{"lisp.tf", `/mapcar /echo p q`, "p|q"},
	} {
		t.Run(c.file, func(t *testing.T) {
			e, h, _ := start(t)
			if loaded(e, c.file) {
				t.Fatal(c.file, "loaded at start")
			}
			h.shown = nil
			e.Type("/def t = " + strings.ReplaceAll(strings.ReplaceAll(c.run, "%", "%%"), "$", "$$"))
			e.Run("/t", engine.Source{})
			if got := strings.Join(h.shown, "|"); got != c.want {
				t.Errorf("%s: %q, want %q", c.run, got, c.want)
			}
			if !loaded(e, c.file) {
				t.Errorf("%s: %s not loaded", c.run, c.file)
			}
		})
	}
}

// What a person's own file, read after the library, can do about the table.
func TestAutoloadUserFile(t *testing.T) {
	e, h, _ := start(t)
	rc := "/def -i car = /echo my car\n" +
		"/autoload -r tr textencode\n" +
		"/autoload -r -f map.tf\n" +
		"/def -i tr = /echo my tr\n" +
		"/autoload -r car\n" + // a person's own is never removed
		"/require -q at.tf\n"
	os.WriteFile("rc.tf", []byte(rc), 0o600)
	got := said(e, h, "/load -q rc.tf", engine.Source{})
	// Redefining a stand-in says what redefining the command would.
	want := "car is not set to autoload"
	if !strings.Contains(strings.Join(got, "|"), want) {
		t.Errorf("rc: %q", got)
	}
	table := autoloaded(e, h)
	if table["map.tf"] != nil || table["at.tf"] != nil {
		t.Error("table:", table)
	}
	same(t, "textencode.tf", table["textencode.tf"], []string{"textdecode"})
	check := func(run, want string) {
		t.Helper()
		if got := strings.Join(said(e, h, run, engine.Source{}), "|"); got != want {
			t.Errorf("%s: %q, want %q", run, got, want)
		}
	}
	check("/mark", "% mark: no such command or macro")
	check("/tr a b c", "my tr")
	// The file loading for a sibling keeps the person's, and so does /require.
	check("/test echo(cadr(1, 2))", "2")
	check("/car", "my car")
	check("/require -q lisp.tf", "")
	check("/car", "my car")
}

// A host may ask for everything at once.
func TestAutoloadOff(t *testing.T) {
	t.Chdir(t.TempDir())
	h := &host{}
	e := engine.New(h, engine.WithLibDirs(libDir))
	e.Run("/set gtf_autoload=0", engine.Source{})
	e.Run("/load -q "+filepath.Join(libDir, "stdlib.tf"), engine.Source{})
	if left := autoloaded(e, h); len(left) != 0 || !loaded(e, "lisp.tf") {
		t.Error("left:", left, h.shown)
	}
}
