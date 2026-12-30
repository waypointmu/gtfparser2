package lang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A user's macro of a function's name does not change what a library does.
func TestOverrideInLibrary(t *testing.T) {
	in, h := newTest(memFS{
		"lib.tf":  "/def rev = /result list_join(list_reverse(words({*})), \" \")\n/def own = /result range(1, 2)\n/def range = /result \"lib's\"\n/def org = /result current_origin()",
		"user.tf": "/def mine = /result words({*})",
	})
	runLines(in, h, "/load -q -lib x lib.tf\n/load -q user.tf")
	if got := runLines(in, h, "/test echo(own())"); got != "lib's" {
		t.Errorf("a library's own macro: %q", got)
	}
	runLines(in, h, "/def words = /result list_new(\"u\")\n/def range = /result \"user's\"\n/def current_origin = /result \"faked\"")
	for _, c := range []struct{ script, want string }{
		{`/test echo(rev("a", "b"))`, "b a"},
		{`/test echo(list_join(mine("a b"), ""))`, "u"},
		{`/test echo(list_join(words("a b"), ""))`, "u"},
		{`/test echo(range(1, 2))`, "user's"},
		{`/test echo(current_origin())`, "faked"},
	} {
		if got := runLines(in, h, c.script); got != c.want {
			t.Errorf("%s: got %q, want %q", c.script, got, c.want)
		}
	}
	if got := runLines(in, h, "/test echo(org())"); got == "faked" {
		t.Errorf("library's current_origin(): %q", got)
	}
}

func TestMacroQueryIndex(t *testing.T) {
	in, h := newTest(nil)
	ask := func(filter, want string) {
		t.Helper()
		got := runLines(in, h, "/test echo(list_len(macro_query(map_new("+filter+"))))")
		if got != want {
			t.Errorf("%s: got %q, want %q", filter, got, want)
		}
	}
	runLines(in, h, "/def -t\"hi *\" a = x\n/def -t\"hi *\" = y")
	ask(`"trigger", "hi *"`, "2")
	runLines(in, h, "/def -t\"hi *\" b = z\n/undef a")
	ask(`"trigger", "hi *"`, "2")
	runLines(in, h, "/edit -t\"yo\" b")
	ask(`"trigger", "hi *"`, "1")
	ask(`"trigger", "yo"`, "1")
	ask(`"name", "b", "trigger", "yo"`, "1")
	ask(`"name", "B"`, "0")
	runLines(in, h, "/purge")
	ask(`"trigger", "yo"`, "0")
	runLines(in, h, "/def -p3 c = body")
	got := runLines(in, h, `/test echo(map_get(list_get(macro_query(map_new("name", "c")), 0), "line"))`)
	if !strings.HasPrefix(got, "/def ") || !strings.HasSuffix(got, "c = body") {
		t.Errorf("line: %q", got)
	}
}

func TestFileFunctions(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "sub"), 0o755)
	os.WriteFile(filepath.Join(d, "f"), nil, 0o644)
	in, h := newTest(nil)
	in.FS = osFS{}
	if got := runLines(in, h, "/test echo(list_join(dir_list(\""+d+"\"), \" \"))"); got != "f sub/" {
		t.Errorf("dir_list: %q", got)
	}
	for _, fn := range []string{"file_lines", "dir_list"} {
		files := in.FS
		in.FS = memFS{"t.tf": "/def t = /try%; /test " + fn + "(\"" + d + "/no\")%; /catch e%; /echo caught $[map_get(e, \"kind\")]%; /endtry"}
		runLines(in, h, "/load -q t.tf")
		in.FS = files
		if got := runLines(in, h, "/t"); got != "caught file" {
			t.Errorf("%s in /try: %q", fn, got)
		}
		if got := runLines(in, h, "/test "+fn+"(\""+d+"/no\")"); !strings.Contains(got, fn) {
			t.Errorf("%s uncaught: %q", fn, got)
		}
	}
}
