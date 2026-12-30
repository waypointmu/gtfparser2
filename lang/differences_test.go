package lang

import (
	"strings"
	"testing"
)

// The owner's deliberate differences from tf. A change toward tf here is a
// bug.
func TestDifferencesFromTF(t *testing.T) {
	for _, c := range []struct{ name, script, want string }{
		{"unicode characters", `/test echo(strcat(ascii("é"), " ", char(233), char(8364), " ", toupper("àéîõü", 2), " ", tolower("ÀÉ")))`,
			"233 é€ ÀÉîõü àé"},
		{"glob case in all alphabets", `/test echo(strcat("Москва" =/ "*москва*", "RENÉ" =/ "*René*", "ÄB" =/ "äb"))`, "111"},
		{"plus overflows to float, ++ is an error", "/test echo(whatis(9223372036854775807 + 1))\n" +
			"/set i=9223372036854775807\n/test ++i\n/test echo(i)", "float\n! expression: integer overflow in ++i\n9223372036854775807"},
		{"size limit", `/test echo(strrep("ab", 9000000))` + "\n" + `/test echo(pad("a", 17000000))` + "\n" +
			`/test echo(replace("a", "aaaaaaaaaa", strrep("a", 4000000)))`, "!size limit\n!size limit\n!size limit"},
		{"gmcp can be turned on", "/set gmcp=on\n/test echo(gmcp)", "on"},
	} {
		in, h := newTest(nil)
		for _, l := range strings.Split(c.script, "\n") {
			in.Run(l)
		}
		got := strings.Split(strings.Join(h.out, "\n"), "\n")
		want := strings.Split(c.want, "\n")
		ok := len(got) == len(want)
		for i := 0; ok && i < len(want); i++ {
			if part, warned := strings.CutPrefix(want[i], "!"); warned {
				ok = strings.HasPrefix(got[i], "!") && strings.Contains(got[i], strings.TrimPrefix(part, " expression: "))
			} else {
				ok = got[i] == want[i]
			}
		}
		if !ok {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
	}
}

func TestSpecialVariables(t *testing.T) {
	for _, c := range []struct{ script, want string }{
		{"/set quiet=\n/set quiet", "! Invalid quiet value \"\".  Valid values are: off (0), on (1)\n% quiet=off"},
		{"/test quiet:=5", "! Invalid quiet value 5.  Valid values are: off (0), on (1)"},
		{"/set alert_attr=zz9", "! invalid display attribute 'z'"},
		{"/set histsize=0", "! histsize must be an integer greater than or equal to 1"},
		{"/set wrapspace=-1", "! wrapspace must be an integer greater than or equal to 0"},
		{"/test echo(strcat(wraplog, \" \", bamf, \" \", max_kbnum, \" \", status_pad))", "off off 999 _"},
		{"/def t = /def = x%; /def if = y\n/t", "! DEF: \"if\" is a reserved word."},
		{"/def t = /undefn 9999\n/t", "! UNDEFN: no macro with number 9999"},
		{"/def t = /set max_recur=-1\n/t", "! t: max_recur must be an integer greater than or equal to 0"},
		{"/def -F -P0h -t\"x\" q\n/list q", "% 1: /def -Fp1 -P0h -t'x' q "},
		{"/status_clear -r0\n/status_add -x -A -r0 a:1:Br b:1:nBx c:1:BCbgred,ur,Cblue d:1:f\n/test echo(status_fields())",
			"a:1:rB b:1:nxB c:1:urBCblue,Cbgred d:1"},
	} {
		in, h := newTest(nil)
		for _, l := range strings.Split(c.script, "\n") {
			in.Run(l)
		}
		if got := strings.Join(h.out, "\n"); got != c.want {
			t.Errorf("%q: got %q, want %q", c.script, got, c.want)
		}
	}
}

func TestLoadOnce(t *testing.T) {
	files := memFS{
		"f.tf":          "/test echo(\"f\")",
		"/lib/s.tf":     "/test echo(\"s\")",
		"mine.tf":       "/test echo(\"mine\")",
		"try.tf":        "/def t = /try%; /load -q nosuch%; /catch e%; /test echo(map_get(e, 'kind'))%; /endtry",
		"outer.tf":      "/load f.tf",
		"marked.tf":     "/loaded tok\n/test echo(\"marked\")",
		"self.tf":       "/test echo(\"self\")\n/load -o self.tf",
		"/lib/dir/n.tf": "/test echo(\"n\")",
	}
	for _, c := range []struct{ name, script, want string }{
		{"-o runs once", "/load -o f.tf\n/load -o f.tf\n/test echo(_loaded_libs =/ \"*f.tf\")",
			"! Loading commands from f.tf.\nf\n1"},
		{"-o in itself", "/load -q -o self.tf", "self"},
		{"-o after a plain load", "/load -q f.tf\n/load -o f.tf", "f"},
		{"plain load runs again", "/load -q f.tf\n/load -q f.tf", "f\nf"},
		{"require of a library file", "/load -q s.tf\n/require s.tf\n/require -q dir/n.tf\n/require dir/n.tf", "s\nn"},
		{"require after -o", "/load -q -o mine.tf\n/require -q mine.tf\n/require -q -o f.tf\n/require -q -o f.tf", "mine\nf"},
		{"require of another file is as tf", "/require -q mine.tf\n/require -q mine.tf", "mine\nmine"},
		{"loaded marker", "/require -q marked.tf\n/require -q marked.tf\n/load -q marked.tf\n/test echo(_loaded_libs)",
			"marked\nmarked\ntok"},
		{"quiet is inherited", "/load -q outer.tf", "f"},
		{"announced, also nested", "/load outer.tf", "! Loading commands from outer.tf.\n! Loading commands from f.tf.\nf"},
		{"list of files", "/load -q outer.tf\n/test x:=loaded_files()\n/test echo(strcat(list_len(x), \" \", list_get(x, 1) =/ \"*f.tf\"))",
			"f\n2 1"},
		{"try hides a missing file", "/load -q try.tf\n/t", "load"},
		{"a macro wins", "/def loaded_files = /result 7\n/test echo(loaded_files())", "7"},
	} {
		in, h := newTest(files)
		in.LibDirs = []string{"/lib"}
		for _, l := range strings.Split(c.script, "\n") {
			in.Run(l)
		}
		if got := strings.Join(h.out, "\n"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestListingAndCaptures(t *testing.T) {
	for _, c := range []struct{ name, script, want string }{
		{"earlier regexp captures do not leak", "/test regmatch(\"(q)q\", \"qq\")\n/def -p2 -F -mregexp -t\"x(y)\" a = /test echo({P0})\n/def -p1 -F -mglob -t\"*\" b = /test echo({P0})\n/trigger xy", "xy\nqq"},
		{"failed compile clears captures", "/test regmatch(\"(x)\", \"x\")\n/test regmatch(\"(\", \"x\")\n/test echo(strcat(\"[\", {P0}, \"]\"))", "! regmatch: regexp error: character 1: missing closing parenthesis\n[]"},
		{"empty hook pattern", "/def -F -msimple -h\"BGTEXT \" b = /test echo(\"hit\")\n/trigger -hBGTEXT xy", "xy"},
		{"listvar", "/set qqv=Hello\n/listvar -msubstr qq ll\n/listvar -s -mregexp ^qqv$$\n/listvar -v qqv H*", "/set qqv=Hello\nqqv\nHello"},
		{"list -t", "/def q1 = x\n/def -t\"abc\" q2 = y\n/list -s -t\"{*}\" q*", "% 1: q1 \n% 2: (trig) 'abc' q2 "},
		{"purge error names the option", "/purge -t\"[\"", "! PURGE -t: glob error: unmatched '['"},
		{"identical redefinition", "/def r = x\n/def r = x", ""},
		{"strlen of invalid UTF-8", "/test echo(strcat(strlen(\"\xc0\xaf\"), strlen(\"\xff\xfe\"), strlen(\"a\x80b\")))", "123"},
	} {
		if got := runFile(t, c.script, true); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
