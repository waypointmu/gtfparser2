package lang

import (
	"io"
	"strings"
	"testing"
)

// run runs script a line at a time and returns what was shown.
func runLines(in *Interp, h *testHost, script string) string {
	h.out = nil
	for _, l := range strings.Split(script, "\n") {
		in.Run(l)
	}
	return strings.Join(h.out, "\n")
}

func TestCeilings(t *testing.T) {
	in, h := newTest(nil)
	in.SetCeilings(Ceilings{Statements: 1000, StringSize: 100, Output: 30, Loads: 2, Recursion: 20})
	for _, c := range []struct{ script, want string }{
		{"/set max_instr=0\n/def l = /while (1) /set x=1%%; /done\n/l", "instruction"},
		{"/test strlen(strrep(\"a\", 101))", "string size limit (100 bytes)"},
		{"/test strlen(pad(\"a\", 101))", "string size limit (100 bytes)"},
		{"/test strcat(strrep(\"a\", 60), strrep(\"b\", 60))", "string size limit (100 bytes)"},
		{"/def o = /while (1) /echo 0123456789%%; /done\n/o", "output limit (30 bytes) exceeded"},
		{"/set max_recur=0\n/def r = /r\n/r", "recursion"},
		{"/echo still alive", "still alive"},
	} {
		if got := runLines(in, h, c.script); !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q in it", c.script, got, c.want)
		}
	}
}

func TestDisableAndHelp(t *testing.T) {
	in, h := newTest(nil)
	if !in.Disable("echo", true) || in.Disable("nosuch", true) {
		t.Error("Disable")
	}
	if got := runLines(in, h, "/echo hi"); !strings.Contains(got, "/echo: disabled") {
		t.Errorf("disabled: %q", got)
	}
	in.Disable("echo", false)
	if got := runLines(in, h, "/echo hi"); got != "hi" {
		t.Errorf("enabled again: %q", got)
	}
	in.SetHelp("echo", "shows text", "/echo text")
	var found bool
	for _, b := range in.Builtins() {
		if b.Name == "echo" && !b.Function && b.Help == "shows text" && b.Usage == "/echo text" {
			found = true
		}
	}
	if !found {
		t.Error("Builtins lacks echo with its help")
	}
}

func TestIdentity(t *testing.T) {
	in, h := newTest(nil)
	if got := runLines(in, h, "/version\n/ver"); !strings.HasPrefix(got, "% gtfparser2 version 1.0") || !strings.HasSuffix(got, "\n1.0") {
		t.Errorf("no identity: %q", got)
	}
	in.SetIdentity(Identity{Name: "X", Version: "1.0", Variant: "v", Commit: "s", Year: 2026, Holder: "Rick Bird", Engine: "E", EngineVersion: "2"})
	want := "% X version 1.0 [s] (v).\n% Copyright (C) 2026 Rick Bird.\n% Engine: E-2, " + joinSome(" ", "gtfparser2-1.0", wrapped("[", joinSome(":", Branch, Commit), "]"))
	if got := runLines(in, h, "/version"); got != want {
		t.Errorf("version: %q", got)
	}
	if got := runLines(in, h, `/test echo(strcat(version, "|", app_name, "|", app_version, "|", TFVERSION))`); got != "X version 1.0 (v)|X|1.0|2" {
		t.Errorf("variables: %q", got)
	}
}

func TestEnvironmentAndGlobals(t *testing.T) {
	in, _ := newTest(nil)
	in.ImportEnvironment([]string{"TERM=xterm", "HOMEX=/h", "quiet=on", "bad name=1"})
	in.Run("/set a=1")
	seen := map[string]GlobalVar{}
	for _, v := range in.Globals() {
		seen[v.Name] = v
	}
	if v := seen["TERM"]; v.Value != "xterm" || !v.FromEnv || !v.Exported {
		t.Errorf("TERM %+v", v)
	}
	if v := seen["a"]; v.Value != "1" || v.FromEnv {
		t.Errorf("a %+v", v)
	}
	if seen["quiet"].Value != "off" {
		t.Errorf("quiet %+v", seen["quiet"])
	}
	if s, ok := in.SpecialInfo("quiet"); !ok || len(s.Words) != 2 {
		t.Errorf("SpecialInfo %+v %v", s, ok)
	}
}

func TestRestoreLimitPreview(t *testing.T) {
	in, h := newTest(nil)
	runLines(in, h, "/recordline -g live")
	in.RestoreHistory(HistoryID{Kind: HistoryGlobal}, []HistoryLine{{Text: "old1"}, {Text: "old2"}})
	got := runLines(in, h, "/recall -g 3")
	if i, j := strings.Index(got, "old1"), strings.Index(got, "live"); i < 0 || j < i {
		t.Errorf("restored order: %q", got)
	}
	in.noteLimit("limit", "a*")
	if !in.PassesLimit("", HistoryLine{Text: "abc"}) || in.PassesLimit("", HistoryLine{Text: "xyz"}) {
		t.Error("PassesLimit")
	}
	var changes []MacroChange
	in.ObserveMacros(func(c MacroChange) { changes = append(changes, c) })
	runLines(in, h, "/def -1 -ah -t\"hit\" t = /echo ran\n/def u = x\n/undef u")
	if len(changes) != 3 || changes[0].Name != "t" || !changes[2].Removed {
		t.Errorf("changes %+v", changes)
	}
	h.out = nil
	for range 2 {
		if r := in.Preview(Line{Text: "hit"}); r.Attrs == "" {
			t.Errorf("preview %+v", r)
		}
	}
	if len(h.out) != 0 || len(changes) != 3 {
		t.Errorf("preview ran or used the shot: %q %+v", h.out, changes)
	}
}

func TestAddresses(t *testing.T) {
	for _, c := range []struct {
		in, host, port string
		tls, ok        bool
	}{
		{"telnet://h", "h", "23", false, true},
		{"telnets://h", "h", "992", true, true},
		{"tls://h:5", "h", "5", true, true},
		{"wss://h/x", "wss://h/x", "443", true, true},
		{"http://h:81/x", "ws://h:81/x", "81", false, true},
		{"ftp://h", "", "", false, false},
		{"telnet://h:0", "", "", false, false},
		{"telnet://h:70000", "", "", false, false},
		{"h", "", "", false, false},
	} {
		host, port, tls, ok := gameAddress(c.in)
		if host != c.host || port != c.port || tls != c.tls || ok != c.ok {
			t.Errorf("%s: %q %q %v %v", c.in, host, port, tls, ok)
		}
	}
	for _, c := range []struct {
		in   string
		want []string
		ok   bool
	}{
		{`-n"My Game" w h 23`, []string{"-nMy Game", "w", "h", "23"}, true},
		{`"a b" -ok="c \" d" p"q`, []string{"a b", `-ok=c " d`, `p"q`}, true},
		{`"open`, nil, false},
	} {
		got, ok := addworldWords(c.in)
		if ok != c.ok || strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %q %v", c.in, got, ok)
		}
	}
}

// closingFS keeps data only when a file is closed.
type closingFS struct{ memFS }

type closingFile struct {
	fs   closingFS
	path string
	text []byte
}

func (f *closingFile) Write(b []byte) (int, error) { f.text = append(f.text, b...); return len(b), nil }
func (f *closingFile) Close() error                { f.fs.memFS[f.path] += string(f.text); return nil }

func (c closingFS) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	if !appendTo {
		c.memFS[p] = ""
	}
	return &closingFile{fs: c, path: p}, nil
}

// ENH-07: what is written is readable before the stream is closed.
func TestWritesDoNotWaitForClose(t *testing.T) {
	in, h := newTest(nil)
	files := closingFS{memFS{}}
	in.FS = files
	runLines(in, h, "/set h=$[tfopen('f', 'w')]\n/test tfflush(h, 'on')\n/test tfwrite(h, 'one')")
	if files.memFS["f"] != "one\n" {
		t.Errorf("file holds %q, shown %q", files.memFS["f"], h.out)
	}
}
