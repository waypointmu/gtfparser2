package lang

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func (h *testHost) take() string {
	s := strings.Join(h.out, "\n")
	h.out = nil
	return s
}

func wantOut(t *testing.T, h *testHost, want string) {
	t.Helper()
	if got := h.take(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPlatformVariables(t *testing.T) {
	in, h := newTest(nil)
	in.Type("/set gtf_os=mine")
	in.Type("/test gtf_platform := 'x'")
	wantOut(t, h, "! gtf_os is read-only\n! gtf_platform is read-only")

	in.SetPlatform(Platform{Kind: "web", OS: "js", Capabilities: []string{"dialogs"}, ScreenReader: true})
	in.Run("/echo %gtf_platform %gtf_os %gtf_dialogs %gtf_has_charset_menu %gtf_reader [%gtf_clipboard]")
	in.Run("/echo %{gtf_capabilities}")
	wantOut(t, h, "web js 1 0 1 []\n[\"dialogs\"]")
	in.Type("/unset gtf_os")
	in.Type("/test list_push(gtf_capabilities, 'x')")
	in.Run("/echo %gtf_os %{gtf_capabilities}")
	if got := h.take(); !strings.HasSuffix(got, `js ["dialogs"]`) || strings.Count(got, "read-only") != 2 {
		t.Errorf("got %q", got)
	}
	// A local of the name is the script's own.
	in.Run("/def l = /let gtf_os=local%%; /echo %%gtf_os%; /l")
	if got := h.take(); !strings.HasSuffix(got, "local") {
		t.Errorf("got %q", got)
	}
}

func TestTypedFunction(t *testing.T) {
	in, h := newTest(nil)
	in.Type("/def t = /echo $[typed()]")
	in.Type("/t")
	in.Exec("/t")
	in.Type("/def -t'go' tr = /t")
	in.ProcessLine(Line{Text: "go"})
	wantOut(t, h, "1\n0\n0")
	// A user's macro of the name wins.
	in.Type("/def typed = /result 'mine'")
	in.Type("/t")
	wantOut(t, h, "mine")
}

func TestStorage(t *testing.T) {
	files := memFS{
		"a.tf": `/def a_set = /test store_set("k", {*})
/def a_get = /echo a=$[store_get("k", "none")]`,
		"b.tf": `/def b_get = /echo b=$[store_get("k", "none")]
/def b_set = /test store_set("k", "of b")`,
	}
	in, h := newTest(files)
	mem := MemoryStorage{}
	in.SetStorage(mem)
	in.LoadFileQuiet("a.tf")
	in.LoadFileQuiet("b.tf")
	in.Type("/a_set hello there")
	in.Type("/b_get")
	in.Type("/b_set")
	in.Type("/a_get")
	in.Type("/b_get")
	wantOut(t, h, "b=none\na=hello there\nb=of b")

	// Kept by the host, so another engine reads it.
	in2, h2 := newTest(files)
	in2.SetStorage(mem)
	in2.LoadFileQuiet("a.tf")
	in2.Type("/a_get")
	wantOut(t, h2, "a=hello there")

	// Scopes, data values, keys, delete.
	in.SetFront("w1")
	in.Run(`/test store_set("m", list_new(1, 2)), store_set("g", 7, "global")`)
	in.Run(`/echo $[store_keys()] $[list_len(store_get("m"))] $[store_get("g", "-")] $[store_get("g", "-", "global")]`)
	wantOut(t, h, `["m"] 2 - 7`)
	in.SetFront("w2")
	in.Run(`/echo $[store_get("m", "no")] $[store_delete("g", "global")] $[store_delete("g", "global")]`)
	wantOut(t, h, "no 1 0")

	// Over quota fails and keeps the old value.
	in.SetStoreQuota(20)
	in.Run(`/test store_set("q", "short")`)
	in.Run(`/echo $[store_set("q", "abcdefghijklmnopqrstuvwxyz")] $[store_get("q")]`)
	if got := h.take(); !strings.Contains(got, "quota") || !strings.HasSuffix(got, "0 short") {
		t.Errorf("got %q", got)
	}
	in.Type("/def store_get = /result 'user'")
	in.Run("/echo $[store_get('q')]")
	wantOut(t, h, "user")

	// Code below user needs the capability.
	in.Do(perm.Source{}, func() { in.Run(`/echo [$[store_set("x", 1)]]`) })
	if got := h.take(); !strings.HasSuffix(got, "[0]") {
		t.Errorf("untrusted: %q", got)
	}
}

func TestOnDone(t *testing.T) {
	in, h := newTest(nil)
	now := time.Unix(0, 0)
	in.Now = func() time.Time { return now }
	turn := func() { now = now.Add(2 * time.Second); in.RunDue() }

	in.Type("/repeat -1 2 /echo tick")
	in.Type("/ondone -p1 = /echo done $[map_get(event_data(), 'ok')]")
	turn()
	wantOut(t, h, "tick")
	turn()
	wantOut(t, h, "tick")
	turn()
	wantOut(t, h, "done 1")
	turn()
	wantOut(t, h, "")

	// Killed, and registered after the end: next turn, never at once.
	in.Type("/repeat -1 2 /echo tick")
	id := in.lastPID
	in.Type("/ondone -p" + Int(int64(id)).String() + " = /echo k $[map_get(event_data(), 'ok')] $[map_get(event_data(), 'reason')]")
	in.Kill(id)
	in.Type("/ondone -p1 = /echo late")
	wantOut(t, h, "")
	turn()
	wantOut(t, h, "k 0 cancelled\nlate")

	// Streams and connects.
	in.Run("/set s=$[tfopen('', 'q')]")
	in.Run("/eval /ondone -h%s = /echo closed")
	in.Type("/test tfclose(s)")
	in.Type("/ondone -cw1 = /echo up $[map_get(event_data(), 'ok')] $[map_get(event_data(), 'result')]")
	in.Type("/ondone -cw2 = /echo up $[map_get(event_data(), 'ok')] $[map_get(event_data(), 'reason')]")
	turn()
	wantOut(t, h, "closed")
	in.FireHook(HookEvent{Name: "CONNECT", Args: []string{"w1"}, World: "w1"})
	in.FireHook(HookEvent{Name: "CONFAIL", Args: []string{"w2", "refused"}, World: "w2"})
	h.take()
	turn()
	wantOut(t, h, "up 1 w1\nup 0 refused")

	in.Type("/ondone -p999 = /echo no")
	if got := h.take(); !strings.Contains(got, "no process 999") {
		t.Errorf("got %q", got)
	}
	in.Type("/def ondone = /echo mine %*")
	in.Type("/ondone x")
	wantOut(t, h, "mine x")
}

func TestUnload(t *testing.T) {
	files := memFS{
		"pkg.tf": `/set pkg_var=1
/set shared=pkg
/def pkg_cmd = /echo pkg
/def -t'ping' pkg_trig = /echo pong
/def -h'user:ev' = /echo ev
/def -b'^Xz' pkg_bind = /echo bound
/def make = /def made = /echo made%; /set made_var=1
/repeat -60 i /echo timer
/test tfopen('', 'q')
/load -q child.tf
/require -q lib.tf`,
		"child.tf": "/def child_cmd = /echo child",
		"lib.tf":   "/loaded lib.tf\n/def lib_cmd = /echo lib",
		"other.tf": "/def other_cmd = /echo other",
	}
	in, h := newTest(files)
	in.LoadFileQuiet("other.tf")
	in.LoadFileQuiet("pkg.tf")
	in.Type("/make")
	in.Type("/set shared=user")
	in.Type("/ondone -p1 = /echo x")
	h.take()

	in.Type("/unload pkg.tf")
	got := h.take()
	if !strings.Contains(got, "Unloaded pkg.tf") || !strings.Contains(got, "Kept variable shared") {
		t.Errorf("report: %q", got)
	}
	for _, name := range []string{"pkg_cmd", "pkg_trig", "pkg_bind", "make", "made", "child_cmd"} {
		if in.Macro(name) != nil {
			t.Errorf("%s is still defined", name)
		}
	}
	for _, name := range []string{"other_cmd", "lib_cmd"} {
		if in.Macro(name) == nil {
			t.Errorf("%s was removed", name)
		}
	}
	for name, want := range map[string]bool{"pkg_var": false, "made_var": false, "shared": true} {
		if _, ok := in.Var(name); ok != want {
			t.Errorf("%s set: %v", name, ok)
		}
	}
	// Left is the callback of the typed /ondone.
	if len(in.Processes()) != 1 || len(in.streams) != 0 {
		t.Errorf("left: %v %v", in.Processes(), in.streams)
	}
	in.ProcessLine(Line{Text: "ping"})
	in.Type("/emit ev")
	in.RunDue()
	// The typed /ondone is not the file's: its process was ended.
	wantOut(t, h, "x")
	// It loads again from nothing.
	if err := in.LoadFile("pkg.tf"); err != nil || in.Macro("child_cmd") == nil {
		t.Error("reload", err)
	}
	h.take()
	in.Type("/unload nothing.tf")
	if got := h.take(); !strings.Contains(got, "not loaded") {
		t.Errorf("got %q", got)
	}
	// A lower lane cannot unload a higher unit.
	in.Do(perm.Source{}, func() {
		if _, err := in.Unload("other.tf"); err == nil {
			t.Error("untrusted unload")
		}
	})
	in.Type("/def unload = /echo mine")
	h.take()
	in.Type("/unload other.tf")
	wantOut(t, h, "mine")
}

// paste and cat as a library would write them.
const readers = `/def paste = \
  /let line=%;\
  /while (tfread(line) >= 0 & line !~ ".") /send -- %{*} %{line}%; /done%;\
  /echo end %{line}
/def cat = \
  /let line=%; /let all=%;\
  /while (tfread(line) >= 0 & line !~ ".") /@test all := strcat(all, line)%; /done%;\
  /eval -s0 %{all}`

func TestReadTypedLine(t *testing.T) {
	in, h := newTest(memFS{"r.tf": readers})
	in.LoadFileQuiet("r.tf")

	in.Type("/paste say")
	if in.Reading() != 1 {
		t.Fatal("not reading", h.take())
	}
	in.Type("/echo $[nread()]") // collected, not run
	in.ProcessLine(Line{Text: "from the game"})
	in.Type("two  %x ")
	wantOut(t, h, "> say /echo $[nread()]\n> say two  %x ")
	in.Type(".")
	wantOut(t, h, "end .")
	if in.Reading() != 0 {
		t.Error("still reading")
	}

	in.Type("/cat")
	in.Type("/echo one")
	in.Type(" two")
	in.Type(".")
	wantOut(t, h, "one two")

	// End of input, and inside a capture.
	in.Type("/def one = /let l=%; /test tfread(l)%; /echo got %l %?")
	in.Type("/def two = /echo [$(/one)]")
	in.Type("/two")
	in.Type("abc")
	wantOut(t, h, "[got abc 3]")
	in.Type("/one")
	in.EndRead()
	wantOut(t, h, "got  -1")

	// Cancelled: nothing more runs, and the next line is run as usual.
	in.Type("/one")
	if in.CancelReads() != 1 {
		t.Error("cancel")
	}
	in.Type("/echo back")
	wantOut(t, h, "back")

	// Only what a person typed may read.
	refused := "! tfread: keyboard can only be read from a command line command."
	for _, run := range []func(){
		func() { in.Run("/one") },
		func() { in.Exec("/one") },
		func() { in.Type("/def -t'go' tr = /one"); in.ProcessLine(Line{Text: "go"}) },
	} {
		run()
		got := h.take()
		if !strings.Contains(got, "keyboard can only be read") || in.Reading() != 0 {
			t.Errorf("want %q, got %q", refused, got)
		}
	}
}

// A read is set aside apart from a run that Pump holds.
func TestReadBesideSlicedRun(t *testing.T) {
	in, h := newTest(memFS{"r.tf": readers})
	in.LoadFileQuiet("r.tf")
	yield := false
	in.SetYield(func() bool { return yield })
	typed := perm.Source{Channel: perm.Typed, Typed: true}
	in.Do(typed, func() { in.StartExec("/paste p", "", func(Value) {}) })
	in.Run("/set max_iter=100000")
	yield = true
	done := false
	in.StartExec("/eval /let i=0%; /while (i < 2000) /test ++i%; /done%; /echo long %i", "", func(Value) { done = true })
	if done || !in.Suspended() {
		t.Fatal("the loop did not yield")
	}
	// The line goes to the read although another run is held.
	in.Do(typed, func() { in.StartExec("x", "", func(Value) {}) })
	wantOut(t, h, "> p x")
	if !in.Suspended() {
		t.Fatal("the held run was lost")
	}
	in.Type(".")
	wantOut(t, h, "end .")
	yield = false
	for !in.Resume() {
	}
	if !done {
		t.Error("loop not finished")
	}
	wantOut(t, h, "long 2000")
}

// A library file and its mark outlive the file that required it, and loading
// adds no entry for the host to the registry.
func TestUnloadLeavesLibraries(t *testing.T) {
	in, h := newTest(memFS{
		"a.tf":   "/require -q lib.tf\n/loaded a",
		"lib.tf": "/loaded L\n/echo in lib",
	})
	in.LoadFileQuiet("a.tf")
	if n := len(in.Files()); n != 3 { // builtin, a.tf, lib.tf
		t.Errorf("registry: %v", in.Files())
	}
	h.take()
	in.Type("/unload a.tf")
	in.Type("/require -q lib.tf")
	if got := h.take(); strings.Contains(got, "in lib") {
		t.Errorf("the library ran again: %q", got)
	}
	// a's own mark went with it.
	if in.recordLoaded("a", in.principal()) {
		t.Error("mark kept")
	}
}

// %reader_announce is a preference: the application's value is where it
// starts, and the person's stays.
func TestReaderAnnounceIsWritable(t *testing.T) {
	in, h := newTest(nil)
	in.SetPlatform(Platform{ReaderAnnounce: "all"})
	show := "/test echo(reader_announce)"
	if got := runLines(in, h, show); got != "all" {
		t.Errorf("first: %q", got)
	}
	in.SetPlatform(Platform{ReaderAnnounce: "new"})
	if got := runLines(in, h, show); got != "new" {
		t.Errorf("the application again: %q", got)
	}
	if got := runLines(in, h, "/set reader_announce=none\n"+show); got != "none" {
		t.Errorf("set: %q", got)
	}
	in.SetPlatform(Platform{ReaderAnnounce: "all"})
	if got := runLines(in, h, show); got != "none" {
		t.Errorf("after the application again: %q", got)
	}
}

func TestNameAliases(t *testing.T) {
	in, h := newTest(nil)
	in.SetPlatform(Platform{OS: "linux"})
	if err := in.EnableHookEvents("GTF_BOOT_DONE", "VARCHANGE"); err != nil {
		t.Fatal(err)
	}
	in.Type("/set old_front=gui")
	in.Type("/test var_alias('old_os', 'gtf_os'), var_alias('old_front', 'gtf_front'), hook_alias('OLD_DONE', 'GTF_BOOT_DONE')")
	in.Type("/def -hVARCHANGE v = /echo changed %*")
	in.Type("/def -hOLD_DONE d = /echo done")
	// One variable under both names, current values and read-only alike.
	in.SetPlatform(Platform{OS: "darwin"})
	h.take()
	in.Run("/echo %old_os %gtf_os %gtf_front")
	in.Type("/set old_os=mine")
	wantOut(t, h, "darwin darwin gui\n! gtf_os is read-only")
	in.Type("/set old_front=tui")
	wantOut(t, h, "changed gtf_front tui\nchanged old_front tui")
	in.Type("/trigger -hGTF_BOOT_DONE")
	wantOut(t, h, "done")
	in.FireHookArgs("old_done")
	wantOut(t, h, "done")
	in.Type("/test hook_alias('LOAD', 'GTF_BOOT_DONE')")
	if got := h.take(); !strings.Contains(got, "already a hook event") {
		t.Errorf("got %q", got)
	}
}

// A variable only the host fills takes no value from the name aliased to it.
func TestAliasToHostVariable(t *testing.T) {
	in, h := newTest(nil)
	in.Type("/set old_os=mine")
	in.Type("/test var_alias('old_os', 'gtf_os')")
	in.Run("/echo [%old_os][%gtf_os]")
	wantOut(t, h, "[][]")
}
