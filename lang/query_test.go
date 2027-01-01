package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func TestQueries(t *testing.T) {
	in, h := newTest(nil)
	in.FS = osFS{}
	t.Chdir(t.TempDir())
	say := func(expr, want string) {
		t.Helper()
		h.out = nil
		in.Type("/test echo(" + expr + ")")
		ctxWant(t, expr, strings.Join(h.out, "|"), want)
	}
	in.Type("/set e=")
	in.Type(`/def a*b = x`)
	in.Type(`/def -t"hello *" -p3 axxb = y`)
	say(`list_len(words("  a  b "))`, "2")
	say(`shell_quote("it's")`, `'it'\''s'`)
	say(`list_join(range(2,4), ",")`, "2,3,4")
	say(`list_len(range(4,2))`, "0")
	say(`var_exists("e")`, "1")
	say(`var_exists("nope")`, "0")
	say(`list_len(macro_query(map_new("name","a*b")))`, "1")
	say(`map_get(list_get(macro_query(map_new("trigger","hello *")),0),"priority")`, "3")
	say(`list_join(names("macro","a"), ",")`, "a*b,axxb")
	say(`file_write("f.txt", list_new("one","two"))`, "1")
	say(`file_write("f.txt", list_new("three"), "a")`, "1")
	say(`list_join(file_lines("f.txt"), ",")`, "one,two,three")
	say(`list_join(dir_list("."), ",")`, "f.txt")
	say(`macro_delete(map_get(list_get(macro_query(map_new("name","a*b")),0),"id"))`, "1")
	say(`list_join(names("macro","a"), ",")`, "axxb")
	// A user macro of the name wins.
	in.Type("/def words = /return 7")
	say(`words("a b")`, "7")

	// Private things are not listed to a lower lane.
	in.Type("/protect -l private axxb")
	h.out = nil
	in.Do(perm.Source{Channel: perm.Server}, func() { in.Exec(`/test echo(list_len(names("macro","ax")))`) })
	if out := strings.Join(h.out, "|"); strings.HasSuffix(out, "1") {
		t.Errorf("a private macro was listed: %q", out)
	}
}
