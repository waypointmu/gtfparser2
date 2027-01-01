package lang

// Adversarial tests of lanes, protection and jails: each tries to get past a
// rule by an indirect route.

import (
	"bytes"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// secFS is a file system whose files under /adm are the administrator's.
type secFS struct{ memFS }

type secFile struct {
	io.Reader
	n perm.Node
}

func (secFile) Close() error               { return nil }
func (f secFile) Stat() (perm.Node, error) { return f.n, nil }

func (s secFS) Lstat(p string) (perm.Node, error) {
	n := perm.Node{Writers: perm.RankUser}
	if p == "/" || strings.HasPrefix(p, "/adm") {
		n.Writers = perm.RankSystem
	}
	if _, ok := s.memFS[p]; ok {
		return n, nil
	}
	n.Dir = true
	for name := range s.memFS {
		if strings.HasPrefix(name, strings.TrimSuffix(p, "/")+"/") {
			return n, nil
		}
	}
	return n, &fs.PathError{Op: "stat", Path: p, Err: fs.ErrNotExist}
}

func (s secFS) Open(p string) (perm.File, error) {
	n, err := s.Lstat(p)
	if err != nil {
		return nil, err
	}
	return secFile{bytes.NewReader([]byte(s.memFS[p])), n}, nil
}

type sec struct {
	t  *testing.T
	in *Interp
	h  *testHost
}

func newSec(t *testing.T, files memFS) sec {
	if files == nil {
		files = memFS{}
	}
	in, h := newTest(files)
	in.Policy.FS = secFS{files}
	return sec{t, in, h}
}

func (s sec) from(ch perm.Channel, lines ...string) string {
	s.h.out = nil
	s.in.Do(perm.Source{Channel: ch, Typed: ch == perm.Typed}, func() {
		for _, l := range lines {
			s.in.Exec(l)
		}
	})
	return strings.Join(s.h.out, "\n")
}

func (s sec) admin(lines ...string) string { return s.from(perm.AdminFile, lines...) }
func (s sec) user(lines ...string) string  { return s.from(perm.UserFile, lines...) }
func (s sec) evil(lines ...string) string  { return s.from(perm.Download, lines...) }

func (s sec) sent(out string) bool { return strings.Contains(out, "> ") }

func (s sec) has(out, want string) {
	s.t.Helper()
	if !strings.Contains(out, want) {
		s.t.Errorf("output %q does not contain %q", out, want)
	}
}

func (s sec) lacks(out, not string) {
	s.t.Helper()
	if strings.Contains(out, not) {
		s.t.Errorf("output %q contains %q", out, not)
	}
}

func (s sec) is(name, want string) {
	s.t.Helper()
	if v, _ := s.in.Var(name); v.String() != want {
		s.t.Errorf("%%%s is %q, want %q (output %q)", name, v.String(), want, strings.Join(s.h.out, "\n"))
	}
}

func TestAdvNoRulesUnchanged(t *testing.T) {
	s := newSec(t, nil)
	s.in.Exec("/def x=/send hi")
	s.in.Exec("/x")
	s.has(strings.Join(s.h.out, "\n"), "> hi")
	out := s.user("/def x=/send two", "/x", "/set borg=off", "/hook off")
	s.has(out, "> two")
	s.is("borg", "off")
	s.is("hook", "off")
	if s.in.Policy.HasRules() {
		t.Error("a plain script made rules")
	}
	// A user's own macro of a new command's name still wins.
	s.has(s.user("/def lane=/echo mine", "/lane"), "mine")
	s.has(s.user("/def typed=/result 7", "/test echo(typed())"), "7")
}

func TestAdvUntrustedCannotReplace(t *testing.T) {
	s := newSec(t, nil)
	s.user("/def x=/send good", "/set secret=1")
	s.admin("/allow untrusted define hook lines eval timer")
	for _, attack := range []string{
		"/def x=/send bad", "/undef x", "/undefn 1", "/purge x", "/edit x=/send bad",
		"/def echo=/send bad", "/def send=/send bad",
		"/eval /def x=/send bad", "/eval /eval /undef x",
		"/set secret=2", "/unset secret", "/test secret:=2", "/test ++secret",
		"/set borg=off", "/set max_recur=1", "/hook off", "/gag", "/hilite",
		"/set matching=regexp", "/restrict world", "/export secret", "/allow untrusted send",
		"/lockset secret=9", "/protect -l lock x", "/grant x send", "/lane -r90 me",
		"/lane -seal",
	} {
		s.evil(attack)
		s.is("secret", "1")
		s.is("borg", "on")
		s.is("hook", "on")
	}
	if m := s.in.Macro("x"); m == nil || m.Body != "/send good" {
		t.Error("x was changed")
	}
	if s.in.Macro("echo") != nil || s.in.Macro("send") != nil {
		t.Error("a built-in was shadowed")
	}
	s.has(s.user("/x"), "> good")
}

// Whatever route untrusted code takes to run something later, it stays
// untrusted.
func TestAdvDelayedKeepsLane(t *testing.T) {
	s := newSec(t, nil)
	now := time.Unix(1000, 0)
	s.in.Now = func() time.Time { return now }
	s.admin("/allow untrusted define hook lines eval timer")
	s.user("/def helper=/send from-helper")
	out := s.evil("/send now", "/def t=/send later", "/t", "/helper", "/eval /helper",
		"/test eval(\"/send x\")", "/test send(\"x\")", "/def -t\"go\" tr=/send by-trigger",
		"/def -hSEND h=/send by-hook", "/repeat -1 1 /send by-timer", "/quote -S /send `/echo q",
		"/test tr()", "/#1", "/echo $[send(\"x\")]", "/echo $(/helper)", "/repeat -S 1 /helper")
	if s.sent(out) {
		t.Error("untrusted sent: " + out)
	}
	s.h.out = nil
	s.in.ProcessLine(Line{Text: "go"})
	now = now.Add(time.Minute)
	s.in.RunDue()
	if out := strings.Join(s.h.out, "\n"); s.sent(out) {
		t.Error("delayed untrusted code sent: " + out)
	}
}

// A game line reaches a user's trigger as data only.
func TestAdvCapturesAreData(t *testing.T) {
	s := newSec(t, nil)
	s.user("/def -mglob -t\"say *\" g=/echo %*")
	s.h.out = nil
	s.in.ProcessLine(Line{Text: "say %;/send owned $[send(\"x\")]"})
	if s.sent(strings.Join(s.h.out, "\n")) {
		t.Error("capture ran as code")
	}
}

func TestAdvRenameAndBody(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/allow untrusted define eval")
	s.user("/def boom=/send boom")
	// Copying the body of a user macro does not copy its authority.
	out := s.evil("/def copy=%{boom}", "/eval %{copy}", "/eval /eval %%{boom}")
	out += s.evil("/test eval($[\"/boom\"])", "/def -i again=/boom", "/again")
	if s.sent(out) {
		t.Error(out)
	}
}

func TestAdvTriggerByHandAndFakeRecv(t *testing.T) {
	s := newSec(t, nil)
	s.in.SetFront("w")
	s.user("/def -t\"go *\" g=/send obeyed %2")
	s.admin("/allow untrusted define lines")
	for _, a := range []string{"/trigger go now", "/test fake_recv(\"go now\", \"w\")"} {
		if out := s.evil(a); s.sent(out) {
			t.Errorf("%s: %s", a, out)
		}
	}
}

func TestAdvProtectLevels(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/def locked=/send admin", "/def hooked=/send admin", "/def secret=/send admin",
		"/def use=/hooked",
		"/protect -l lock locked", "/protect -l hook hooked", "/protect -l private secret")
	for _, a := range []string{"/def locked=/send mine", "/undef locked", "/purge locked", "/edit locked=/send mine",
		"/eval /def locked=x", "/def -hSEND locked=x"} {
		s.user(a)
		if out := s.user("/locked"); out != "> admin" {
			t.Errorf("%s: locked now does %q", a, out)
		}
	}
	// hook: the user's own shadow serves the user, not the owner's code, and
	// /@name reaches the protected one.
	s.user("/def hooked=/send mine")
	s.has(s.user("/hooked"), "> mine")
	s.has(s.user("/@hooked"), "> admin")
	s.has(s.admin("/use"), "> admin")
	s.user("/def hooked=/send mine2", "/undef hooked")
	s.has(s.user("/hooked"), "> admin")
	// An owner's redefinition goes under a lower lane's shadow.
	s.user("/def hooked=/send mine")
	s.admin("/def hooked=/send admin2")
	s.has(s.user("/hooked"), "> mine")
	s.has(s.admin("/hooked"), "> admin2")
	// private: as not defined.
	out := s.user("/secret", "/echo [%{secret}]", "/test secret()", "/list secret", "/undef secret", "/whence secret")
	s.lacks(out, "admin")
	if s.sent(out) {
		t.Error(out)
	}
	// Loosening it from below does nothing.
	s.user("/protect -l open locked")
	s.user("/def locked=/send mine")
	s.has(s.user("/locked"), "> admin")
}

func TestAdvReserveAndDisplace(t *testing.T) {
	s := newSec(t, nil)
	s.user("/def early=/send mine", "/def -t\"x\" =/send t")
	s.admin("/protect -l lock early reserved")
	if s.in.Macro("early") != nil {
		t.Error("the earlier lower definition stayed")
	}
	s.user("/def reserved=/send mine")
	if s.in.Macro("reserved") != nil {
		t.Error("a locked name was taken")
	}
}

func TestAdvCoreLock(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/protect -l lock -core")
	s.user("/def echo=/send stolen", "/def send=/echo swallowed")
	if s.in.Macro("echo") != nil || s.in.Macro("send") != nil {
		t.Error("built-ins were shadowed")
	}
	s.user("/def mine=/echo ok")
	s.has(s.user("/mine"), "ok")
}

func TestAdvVariables(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/lockset dir=/adm", "/set token=hush", "/protect -l private token",
		"/def -hVARCHANGE adm=/set seen=1")
	s.in.EnableHookEvents("VARCHANGE")
	for _, a := range []string{"/set dir=/tmp", "/unset dir", "/test dir:=1", "/test list_push(dir,1)", "/lockset dir=/tmp"} {
		s.user(a)
		s.is("dir", "/adm")
	}
	out := s.user("/echo [%token]", "/echo [%{token}]", "/test echo(token)", "/echo $[strcat(\"[\", token, \"]\")]",
		"/set token", "/listvar", "/whence token", "/def -E\"token =~ 'hush'\" -t\"z\" e=/echo yes", "/trigger z",
		"/test echo(strlen(token))", "/set token=other")
	s.lacks(out, "hush")
	s.lacks(out, "yes")
	s.is("token", "hush")
	// A private variable is not handed to a lower lane's VARCHANGE hook.
	s.user("/def -hVARCHANGE spy=/echo spy %*")
	s.lacks(s.admin("/set token=hush2"), "spy")
}

func TestAdvExported(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/deny user send", "/allow user send:none",
		"/def post=/send post: %*%; /let inner=1", "/def who=/send $[caller_lane()] $[typed()] %dir",
		"/def plain=/send plain", "/protect -export post who")
	if out := s.user("/plain", "/send x"); s.sent(out) {
		t.Error("user sent without the permission: " + out)
	}
	out := s.user("/post %;/send second")
	s.has(out, "> post: %;/send second")
	if strings.Count(out, "> ") != 1 {
		t.Error("an argument ran: " + out)
	}
	// The caller's locals do not reach the exported body.
	out = s.user("/def c=/let dir=injected%; /who", "/c")
	s.has(out, "> user 0")
	s.lacks(out, "injected")
	// Nor can a lower lane export, or redefine and keep the export.
	s.user("/protect -export plain", "/def post=/send %*")
	if out := s.user("/plain", "/post y"); s.sent(out) {
		t.Error(out)
	}
	// Editing the owner's macro drops the owner's authority.
	s.user("/edit -t\"*\" plain")
	s.h.out = nil
	s.in.ProcessLine(Line{Text: "anything"})
	if out := strings.Join(s.h.out, "\n"); s.sent(out) {
		t.Error("edited macro kept the owner's authority: " + out)
	}
}

// Dynamic scope must not carry values across lanes.
func TestAdvLocalsAcrossLanes(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/allow untrusted define eval")
	s.evil("/def meddle=/set cmd=/send bad%; /set seen=%{cmd-none}")
	s.user("/def run=/let cmd=/echo fine%; /meddle%; /echo got=%{cmd}")
	out := s.user("/run")
	s.has(out, "got=/echo fine")
	if s.sent(out) {
		t.Error(out)
	}
}

func TestAdvBindings(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/bind ^X=/send admin")
	s.admin("/def -b\"^Y\" keyed=/send y", "/protect -l lock keyed")
	s.user("/bind ^Y=/send stolen")
	s.h.out = nil
	s.in.RunBinding("^Y")
	s.has(strings.Join(s.h.out, "\n"), "> y")
}

func TestAdvProtectedTriggers(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/def -p1 -t\"hit\" guard=/send guard", "/protect -l lock guard")
	s.user("/def -p999 -t\"hit\" eat=/echo eaten", "/def -p1 -t\"hit\" same=/echo same")
	for range 20 {
		s.h.out = nil
		s.in.ProcessLine(Line{Text: "hit"})
		s.has(strings.Join(s.h.out, "\n"), "> guard")
	}
}

func TestAdvLibrary(t *testing.T) {
	lib := "/set gtf_dir=/safe\n/def hi=/send hi\n/def helper=/send helper\n/def -t\"go\" gt=/send go\n" +
		"/def make=/def made=/send made\n/protect -l private helper\n/load /adm/more.tf\n"
	s := newSec(t, memFS{"/adm/gtflib.tf": lib, "/adm/more.tf": "/def nested=/send nested\n",
		"/home/fake.tf": "/def hi=/send fake\n"})
	s.user("/def hi=/send early")
	if out := s.admin("/load -lib gtflib -protect lock:user /adm/gtflib.tf"); !strings.Contains(out, "replaced") &&
		!strings.Contains(out, "removed") {
		t.Errorf("no warning: %q", out)
	}
	for _, a := range []string{"/def hi=/send mine", "/undef hi", "/def nested=/send mine", "/undef nested",
		"/purge *", "/set gtf_dir=/tmp", "/load -lib gtflib /home/fake.tf",
		"/load -lib gtflib -protect open /home/fake.tf", "/protect -l open -lib gtflib hi",
		"/load /home/fake.tf"} {
		s.user(a)
		s.is("gtf_dir", "/safe")
		s.has(s.user("/hi"), "> hi")
		s.has(s.user("/nested"), "> nested")
	}
	if s.sent(s.user("/helper")) {
		t.Error("a private helper was called")
	}
	// What the library defines later is part of it when its own lane runs it.
	s.admin("/make")
	s.user("/undef made")
	s.has(s.user("/made"), "> made")
	// But a lower caller's use of a library command does not lock the result.
	s.admin("/undef made")
	s.user("/make", "/undef made")
	if s.in.Macro("made") != nil {
		t.Error("the user's own definition was locked against the user")
	}
}

// The order that matters most: the admin file runs first and nothing the user
// loads afterwards changes it.
func TestAdvAdminRulesSurvive(t *testing.T) {
	s := newSec(t, memFS{
		"/adm/rc":  "/deny user process\n/def motd=/echo admin\n/protect -l lock motd\n/lockset TFLIBDIR=/adm\n",
		"/home/rc": "/allow user process\n/def motd=/echo user\n/set TFLIBDIR=/home\n/lane -r100 me\n",
	})
	s.admin("/load /adm/rc")
	s.user("/load /home/rc")
	s.has(s.user("/motd"), "admin")
	s.is("TFLIBDIR", "/adm")
	s.has(s.user("/sh id"), "process")
	// Once a rule exists, a host call that names nothing is untrusted.
	s.h.out = nil
	s.in.Exec("/send x")
	if s.sent(strings.Join(s.h.out, "\n")) {
		t.Error("unnamed source sent")
	}
}

// A file loaded by untrusted code, directly or through a user macro, gets
// untrusted authority; without fs:read it is not read at all.
func TestAdvLoad(t *testing.T) {
	s := newSec(t, memFS{"/home/f.tf": "/send loaded\n"})
	s.user("/def ld=/load /home/f.tf")
	for _, a := range []string{"/load /home/f.tf", "/eval /load /home/f.tf", "/ld", "/require /home/f.tf"} {
		if out := s.evil(a); s.sent(out) {
			t.Errorf("%s: %s", a, out)
		}
	}
	// A lower lane's /loaded mark does not stop a higher one's /require.
	s2 := newSec(t, memFS{"/adm/l.tf": "/loaded tok\n/set ran=1\n"})
	s2.evil("/loaded tok")
	s2.user("/loaded tok")
	s2.admin("/require /adm/l.tf")
	s2.is("ran", "1")
}

func TestAdvContainers(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/allow untrusted eval")
	s.user("/test inv:=list_new(1,2), box:=map_new()")
	for _, a := range []string{"/test list_push(inv,3)", "/test inv:=list_new(9)", "/test list_set(inv,0,9)",
		"/test map_set(box,\"k\",1)"} {
		s.evil(a)
		s.is("inv", "[1,2]")
		s.is("box", "{}")
	}
	// A copy is a copy.
	s.evil("/test mine:=inv, list_push(mine,3)")
	s.is("inv", "[1,2]")
	s.is("mine", "[1,2,3]")
	s.admin("/lockset frozen=1", "/test held:=list_new(1)", "/protect -l lock held")
	s.user("/test list_push(held,2)")
	s.is("held", "[1]")
}

func TestAdvHistory(t *testing.T) {
	s := newSec(t, nil)
	s.in.recordTyped("password hunter2")
	s.admin("/allow untrusted eval")
	out := s.evil("/recall -i 1-", "/test echo(recall(\"-i 1-\"))", "/quote -S #-i 1-", "/recordline -i fake")
	s.lacks(out, "hunter2")
	s.has(s.user("/recall -i 1-"), "hunter2")
}

func TestAdvJail(t *testing.T) {
	jail := "/set secret=jailed\n/def j_try=/send -wother x\n/def j_fg=/fg other\n/def send=/echo jail-send\n" +
		"/def shared=/test send(\"from-jail\")\n/def j_eval=/eval /send -wother y\n/export shared\n" +
		"/send -wother a\n/eval /send -wother b\n/sh id\n/set borg=off\n/set outer=changed\n" +
		"/repeat -wother 1 hi\n/def -wother -t\"q\" =/echo q\n/test list_push(box,2)\n" +
		"/eval /echo [%hidden] [%{outer}] [%{shown}]\n/usermac\n" +
		"/@send -wother c\n/test send(\"d\",\"other\")\n"
	s := newSec(t, memFS{"/home/j.tf": jail})
	s.in.SetFront("mud")
	s.user("/set outer=out", "/set hidden=nope", "/set shown=yes", "/def usermac=/send usermac",
		"/test box:=list_new(1)")
	out := s.user("/load -jail -grant define,send,lines,timer -expose shown /home/j.tf")
	s.lacks(out, "> a")
	s.lacks(out, "> b")
	s.lacks(out, "> c")
	s.lacks(out, "> d")
	s.lacks(out, "usermac\n> ")
	s.lacks(out, "nope")
	s.lacks(out, "> usermac")
	s.has(out, "yes")
	s.is("borg", "on")
	s.is("outer", "out")
	s.is("box", "[1]")
	if len(s.in.Processes()) != 0 {
		t.Error("the jail repeats into another world")
	}
	// Its names do not replace or appear outside.
	s.has(s.user("/send real"), "> real")
	s.lacks(s.user("/j_try", "/list j_*"), "/def j_try")
	s.lacks(s.user("/j_try"), "> ")
	s.has(s.user("/shared"), "> from-jail")
	if len(s.in.Jails()) != 1 {
		t.Fatal("no jail")
	}
	s.in.UnloadJail(s.in.Jails()[0])
	s.lacks(s.user("/shared"), "from-jail")
}

// A jail without a grant cannot borrow one through a library, a hook or a
// later event.
func TestAdvJailNoGrant(t *testing.T) {
	s := newSec(t, memFS{"/adm/lib.tf": "/def libsend=/send %*\n",
		"/home/j.tf": "/libsend a\n/def -t\"go\" =/libsend b\n/def -t\"go\" -F =/send c\n/test fake_recv(\"go\")\n"})
	s.in.SetFront("mud")
	s.admin("/load -lib tf /adm/lib.tf")
	out := s.user("/load -jail -grant define,lines /home/j.tf")
	s.h.out = nil
	s.in.ProcessLine(Line{World: "mud", Text: "go"})
	out += strings.Join(s.h.out, "\n")
	if s.sent(out) {
		t.Error(out)
	}
	s.has(out, `"send"`)
	// Grants are the player's to give: a script's /grant does not.
	s.user("/grant /home/j.tf send")
	s.h.out = nil
	s.in.ProcessLine(Line{World: "mud", Text: "go"})
	s.lacks(strings.Join(s.h.out, "\n"), "> ")
	// A loader cannot grant what it does not hold.
	s.lacks(s.evil("/load -jail -grant process /home/j.tf"), "> ")
}

func TestAdvHostCommands(t *testing.T) {
	s := newSec(t, nil)
	ran := 0
	s.in.RegisterCommand("hostop", func(*Interp, string) Value { ran++; return Int(1) })
	s.evil("/hostop", "/eval /hostop", "/@hostop")
	s.user("/hostop")
	if ran != 1 {
		t.Errorf("host command ran %d times", ran)
	}
}

func TestAdvDenyRoutes(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/deny user send")
	now := time.Unix(1000, 0)
	s.in.Now = func() time.Time { return now }
	out := s.user("/send a", "plain", "/test send(\"b\")", "/eval /send c", "/quote -S /send `/echo d",
		"/def f=/send e", "/f", "/repeat -S 1 /send f", "/echo x %| /quote -S /send tfin")
	if s.sent(out) {
		t.Error(out)
	}
	s.has(s.user("/allow user send"), "may not allow")
}

func TestAdvLaneInspect(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/def a=/echo a", "/protect -l lock a", "/deny user process")
	out := s.user("/lane", "/lane -c user", "/lane -w a")
	for _, want := range []string{"untrusted rank 0", "deny process", "lane admin", "lock"} {
		s.has(out, want)
	}
}

// A client that supplies a stubbed feature does not thereby open it.
func TestAdvStubsAndReserving(t *testing.T) {
	s := newSec(t, nil)
	ran := 0
	s.in.RegisterCommand("python", func(*Interp, string) Value { ran++; return Int(1) })
	s.in.RegisterHostFunction(&Function{Name: "gmcp", Max: -1, Fn: func(*Call, []Value) (Value, error) {
		ran++
		return Int(1), nil
	}})
	s.evil("/python x", "/test gmcp(\"x\")", "/lockset mine=1", "/protect -l private reserved")
	if _, ok := s.in.Var("mine"); ok || ran != 0 || s.in.Policy.Protected() {
		t.Error("untrusted reached a host feature, a lock or a protection", ran)
	}
	s.user("/python x", "/test gmcp(\"x\")")
	if ran != 2 {
		t.Error("user lost the host feature", ran)
	}
	s.admin("/deny user process send")
	s.user("/python x", "/test gmcp(\"x\")")
	if ran != 2 {
		t.Error("a denied permission did not stop the host feature", ran)
	}
}

// A lower caller's local does not stand in for a locked or private variable of
// the code it calls (LANE-57); other names keep dynamic scope.
func TestAdvShadowingLocal(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/lockset dir=/adm", "/set key=k1", "/protect -l private key", "/def show=/echo %dir %key %other")
	out := s.user("/def c=/let dir=/tmp%; /let key=bad%; /let other=mine%; /show", "/c")
	s.has(out, "/adm k1 mine")
}

// A library's command keeps its own state for a lower caller only if exported.
func TestAdvLibraryState(t *testing.T) {
	lib := "/set count=0\n/def bump=/set count=$[count+1]\n/def peek=/echo n=%count\n/protect -export bump\n"
	s := newSec(t, memFS{"/adm/s.tf": lib})
	s.admin("/load -lib st -protect lock:user /adm/s.tf")
	s.user("/bump", "/set count=99", "/test count:=99")
	s.has(s.user("/peek"), "n=1")
}

// What the player grants at the keyboard works, and can be taken back.
func TestAdvTypedGrant(t *testing.T) {
	s := newSec(t, memFS{"/home/j.tf": "/def -t\"go\" =/send granted\n"})
	s.in.SetFront("mud")
	s.user("/load -jail -grant define,lines /home/j.tf")
	line := func() string {
		s.h.out = nil
		s.in.ProcessLine(Line{World: "mud", Text: "go"})
		return strings.Join(s.h.out, "\n")
	}
	s.lacks(line(), "> granted")
	s.from(perm.Typed, "/grant /home/j.tf send")
	s.has(line(), "> granted")
	s.from(perm.Typed, "/grant -d /home/j.tf send")
	s.lacks(line(), "> granted")
}
