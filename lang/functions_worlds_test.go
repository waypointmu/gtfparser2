package lang

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func TestMoreFunctions(t *testing.T) {
	runCases(t, []ruleCase{
		{"FN-strchr", `/test echo(strcat(strchr("héllo","l"), " ", strchr("abc","c",-1), " ", strchr("abc","a",9), " ", strchr("abc","")))`, "2 2 -1 -1"},
		{"FN-strrchr", `/test echo(strcat(strrchr("hello","l"), " ", strrchr("hello","l",2), " ", strrchr("abc","a",-9), " ", strrchr("abc","z")))`, "3 2 0 -1"},
		{"FN-strcmp", `/test echo(strcat(strcmp("ab","a"), " ", strcmp("a","b"), " ", strcmp("a","a")))`, "98 -1 0"},
		{"FN-strncmp", `/test echo(strcat(strncmp("abc","abd",2), " ", strncmp("a","b",0), " ", strncmp("abc","abd",-1)))`, "0 0 -1"},
		{"FN-pad", `/test echo(strcat("[", pad("a",3,"b",-3,"c"), "]"))`, "[  ab  c]"},
		{"FN-ascii", `/test echo(strcat(ascii("A"), " ", ascii("")))`, "65 0"},
		{"FN-rand", `/test echo(strcat(rand(1), " ", rand(-3), " ", rand(7,7), " ", rand(9,2)))`, "0 0 7 9"},
		{"FN-ftime", "/set TZ=UTC\n" + `/test echo(ftime("%Y-%m-%d %H:%M:%S %j %Q", 90061))`, "1970-01-02 01:01:01 002 Q"},
		{"FN-mktime", "/set TZ=UTC\n" + `/test echo(strcat(mktime(1970,1,2), " ", mktime(2025,1,1,0,0,0,2000000)))`, "86400.0 -1.0"},
		{"FN-C02", "/def current_origin = /result \"mine\"\n/test echo(current_origin())", "mine"},
		{"FN-encode_attr", `/test echo(strcat(encode_attr("a@b"), " ", decode_attr("@{B}x@@@{n}")))`, "a@@b x@"},
		{"FN-decode_ansi", `/test echo(decode_ansi(strcat("a", char(27), "[1;31mb", char(7))))`, "ab"},
		{"FN-echo", `/echo -p @{B}bold@{n} x` + "\n/echo -aB -- -y\n/echo -w hi", "bold x\n-y\n! echo: No world "},
		{"STUB-01", `/test echo(gmcp("x"))`, "! gmcp: not supported by this client\n0"},
		{"KEY-11", `/test echo(strcat(kbhead(), kbpoint(), kbmatch()))`, "0-1"},
		{"KEY-15", "/def dokey_zz = /echo zz\n/dokey ZZ\n/dokey zap", "zz\n! DOKEY: No editing function zap"},
		{"MAC-30", "/def a=1\n/def t = /undef a b%;/echo %?\n/t", "! UNDEF: Macro \"b\" was not defined.\n1"},
		{"MAC-34", "/def -p3 -t\"a'b\" -F m = x\n/def -p3 n = y\n/list", "% 1: /def -Fp3 -mglob -t'a\\'b' m = x\n% 2: /def n = y"},
		{"MAC-35", "/def -aBu -t\"b\" n = c\n/list -s", "% 1: (underline) (bold) 'b' n "},
		{"MAC-37", "/def a=1\n/edit a=2\n/list a\n/edit nosuch=1", "% 1: /def a = 2\n! EDIT: macro nosuch does not exist"},
		{"VARC-04", "/set zz1=a b\n/listvar zz*\n/listvar -s zz*", "/set zz1=a b\nzz1"},
		{"VARC-05", "/def t = /export nosuch\n/t", "! EXPORT: nosuch not defined."},
		{"LOAD-07", "/loaded T\n/loaded T\n/echo on", "on"},
		{"RES-01", "/restrict file\n/restrict none\n/sh true\n/load x", "! Restriction level can not be lowered.\n! SH: restricted\n! LOAD: restricted"},
	})
}

func TestRequire(t *testing.T) { // LOAD-07
	in, h := newTest(memFS{"f.tf": "/loaded T\n/echo in"})
	for _, line := range []string{"/load -q f.tf", "/load -q f.tf", "/require -q f.tf"} {
		in.Type(line)
	}
	if got := strings.Join(h.out, " "); got != "in in" {
		t.Errorf("got %q", got)
	}
}

// fullHost has every part a test here needs.
type fullHost struct {
	testHost
	input   string
	point   int
	worlds  []WorldDef
	open    []string
	current string
	bells   int
}

func (h *fullHost) HasWorld(n string) bool {
	return slices.ContainsFunc(h.worlds, func(w WorldDef) bool { return w.Name == n })
}
func (h *fullHost) InputLine() (string, int)     { return h.input, h.point }
func (h *fullHost) SetInputLine(s string, p int) { h.input, h.point = s, p }
func (h *fullHost) Bell() bool                   { h.bells++; return true }
func (h *fullHost) WorldList() []WorldDef        { return slices.Clone(h.worlds) }
func (h *fullHost) RemoveWorld(n string) error {
	h.worlds = slices.DeleteFunc(h.worlds, func(w WorldDef) bool { return w.Name == n })
	return nil
}
func (h *fullHost) RenameWorld(old, name string) error {
	for i := range h.worlds {
		if h.worlds[i].Name == old {
			h.worlds[i].Name = name
		}
	}
	return nil
}
func (h *fullHost) Sockets() ([]Socket, bool) {
	var list []Socket
	for i, n := range h.open {
		list = append(list, Socket{World: n, Connected: true, Current: n == h.current, Unseen: i, Idle: time.Second})
	}
	return list, true
}
func (h *fullHost) Foreground(n string) error { h.current = n; return nil }
func (h *fullHost) Connect(r ConnectRequest) error {
	h.open, h.current = append(h.open, r.World.Name), r.World.Name
	return nil
}

func newFull() (*Interp, *fullHost) {
	h := &fullHost{testHost: testHost{connected: true}, worlds: []WorldDef{
		{Name: "default", Character: "u", Password: "p"},
		{Name: "bb", Type: "tiny", Host: "h2", Port: "24", TLS: true},
		{Name: "aa", Host: "h1", Port: "23", Character: "ch", Password: `p"w`},
	}}
	in := New(h)
	in.FS = memFS{}
	return in, h
}

func typed(in *Interp, h *fullHost, lines ...string) string {
	h.out = nil
	for _, l := range lines {
		in.Type(l)
	}
	return strings.Join(h.out, "\n")
}

func TestInputLine(t *testing.T) { // KEY-05, KEY-11, KEY-12
	in, h := newFull()
	typed(in, h, "/input one two", "/dokey wleft", "/input big ")
	if h.input != "one big two" || h.point != 8 {
		t.Fatalf("input %q at %d", h.input, h.point)
	}
	got := typed(in, h, `/test echo(strcat(kbhead(), "|", kbtail(), "|", kblen(), " ", kbwordleft(), " ", kbwordright()))`)
	if got != "one big |two|11 4 11" {
		t.Errorf("got %q", got)
	}
	typed(in, h, "/dokey bword", "/dokey deol", "/dokey home", "/dokey left")
	if h.input != "one " || h.point != 0 || h.bells != 1 {
		t.Errorf("input %q at %d, %d bells", h.input, h.point, h.bells)
	}
}

func TestBindings(t *testing.T) { // KEY-07, KEY-08
	in, h := newFull()
	typed(in, h, "/bind ^Xq = /echo pressed %kbnum")
	in.SetVar("kbnum", Str("3"))
	h.out = nil
	if !in.RunBinding("^Xq") || strings.Join(h.out, "") != "pressed 3" {
		t.Errorf("got %q", h.out)
	}
	if got := typed(in, h, "/unbind ^Xq", "/unbind ^Xq"); got != "! UNBIND: No binding for ^Xq" {
		t.Errorf("got %q", got)
	}
}

func TestWorlds(t *testing.T) {
	in, h := newFull()
	for _, c := range []struct{ id, line, want string }{
		{"WORLD-15", "/listworlds -s", "aa\nbb"},
		{"WORLD-15-c", "/listworlds -c -Ttiny", `/test addworld("bb", "tiny", "h2", "24", "", "", "", "x")`},
		{"FN-world_info", `/test echo(strcat(world_info("aa","host"), ":", world_info("aa","port")))`, "h1:23"},
		{"CONN-01", "/connect aa", ""},
		{"CONN-02", "/connect nosuch", "! CONNECT: nosuch: no such world"},
		{"CONN-05", "/connect bb", ""},
		{"FN-fg_world", `/test echo(strcat(fg_world(), " ", is_open("aa"), is_connected("zz"), nactive(), " ", idle("aa")))`, "bb 101 1.0"},
		{"CONN-05-fg", "/fg aa", ""},
		{"CONN-05-cycle", "/test echo(strcat(fg_world(), fg_world()))", "aaaa"},
		{"WORLD-14", "/def -waa m = x", ""},
		{"WORLD-14-rename", "/renameworld aa cc", "% World renamed."},
		{"WORLD-14-macro", "/list m", "% 1: /def -w'cc' m = x"},
		{"WORLD-04", "/unworld cc", ""},
	} {
		if got := typed(in, h, c.line); c.id != "WORLD-04" && got != c.want {
			t.Errorf("%s: got %q want %q", c.id, got, c.want)
		}
	}
	if h.HasWorld("cc") || len(in.numbered) != 0 {
		t.Errorf("unworld left %v and %d macros", h.worlds, len(in.numbered))
	}
}

func TestSaveWorld(t *testing.T) { // WORLD-16
	line := saveLine(WorldDef{Name: "default", Character: "u", Password: `p"w`})
	if want := `/test addworld("default", "", "", "", "u", "p\"w")`; line != want {
		t.Errorf("got %s", line)
	}
}

func TestFakeRecv(t *testing.T) { // FN-fake_recv
	in, h := newTest(memFS{})
	in.SetFront("w")
	in.Type("/def -t\"hit *\" = /echo got %{P0}%1 %2")
	in.Type("/def -ag -t\"secret\" s")
	for _, l := range []string{`/test echo(fake_recv("hit me"))`, `/test fake_recv("secret")`} {
		in.Type(l)
	}
	if got := strings.Join(h.out, "|"); got != "got hit me|hit me|1" {
		t.Errorf("got %q", got)
	}
}

// Built-ins that reach outside the engine need a capability (CAP-40 on).
func TestMoreCapabilities(t *testing.T) {
	in, h := newFull()
	src := perm.Source{Channel: perm.Server}
	in.Do(src, func() {
		for _, l := range []string{"/quit", `/test getpid()`, `/test fake_recv("x","aa")`, "/bind ^A = x", "/lcd /"} {
			in.Exec(l)
		}
	})
	denied := 0
	for _, l := range h.out {
		if strings.HasPrefix(l, "! ") {
			denied++
		}
	}
	if denied != 5 {
		t.Errorf("%d refused: %s", denied, strconv.Quote(strings.Join(h.out, "\n")))
	}
}
