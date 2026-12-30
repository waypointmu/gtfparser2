package lang

import (
	"strings"
	"testing"
)

// suspending makes an engine whose Start runs yield at every check.
func suspending(t *testing.T, script string) (*Interp, *testHost) {
	t.Helper()
	in, h := newTest(memFS{"t.tf": script})
	if err := in.LoadFile("t.tf"); err != nil {
		t.Fatal(err)
	}
	in.SetYield(func() bool { return true })
	return in, h
}

// resume runs on to the end and returns how often the run was suspended.
func resume(t *testing.T, in *Interp) (n int) {
	t.Helper()
	for in.Suspended() {
		if n++; n > 100000 {
			t.Fatal("no progress")
		}
		in.Resume()
	}
	return n
}

const shadow = `Warning:  Local variable "x" overshadows global variable of same name.`

const countTo = "/def count = /let i=0%;/while (i < {1}) /test ++i%;/done%;/echo %{2} %i\n"

func TestSEAM_RUN_05_SuspendAndResume(t *testing.T) {
	in, h := suspending(t, countTo)
	var result Value
	ended := false
	if in.StartExec("/count 2000 a", "", func(v Value) { result, ended = v, true }) || ended {
		t.Fatal("not suspended")
	}
	if len(in.ex.frames) != 0 || in.nest != 0 {
		t.Fatal("engine not idle while suspended")
	}
	if n := resume(t, in); n < 4 || !ended || result.String() != "1" {
		t.Errorf("resumed %d times, ended %v, result %q", n, ended, result.String())
	}
	if got := strings.Join(h.out, "|"); got != "a 2000" {
		t.Error(got)
	}
}

func TestSEAM_RUN_02_DirectCallsNeverSuspend(t *testing.T) {
	in, h := suspending(t, countTo)
	in.Exec("/count 2000 a")
	in.Run("/count 2000 b")
	if in.Suspended() || len(h.out) != 2 {
		t.Errorf("%v %q", in.Suspended(), h.out)
	}
}

func TestSEAM_RUN_06_ReadsAndCallsWhileSuspended(t *testing.T) {
	in, h := suspending(t, "/set x=global\n/def long = /let x=local%;"+
		"/let i=0%;/while (i < 1000) /test ++i%;/done%;/echo %x %i\n/def look = /echo seen %x\n")
	in.StartExec("/long", "", func(Value) {})
	for range 3 {
		in.Resume()
	}
	if !in.Suspended() {
		t.Fatal("not suspended")
	}
	if v, _ := in.Var("x"); v.String() != "global" {
		t.Errorf("read %q", v.String())
	}
	in.Run("/look")
	in.Run("/set x=changed")
	ended := in.StartExec("/eval /look", "", func(Value) {}) // a second run does not suspend
	if !ended {
		t.Error("second run suspended")
	}
	resume(t, in)
	if got := strings.Join(h.out, "|"); got != "! long: "+shadow+"|seen global|seen changed|local 1000" {
		t.Error(got)
	}
	if v, _ := in.Var("x"); v.String() != "changed" {
		t.Errorf("global %q", v.String())
	}
}

func TestSEAM_RUN_31_AbortSuspended(t *testing.T) {
	in, h := suspending(t, "/set x=global\n/def spin = /let x=local%;/while (1) /test 1%;/done%;/echo no\n")
	ended := false
	in.StartExec("/spin", "", func(Value) { ended = true })
	in.Resume()
	in.Resume()
	in.Abort()
	if in.Suspended() || !ended || in.LastEnding() != EndInterrupted || len(h.out) != 1 {
		t.Fatalf("suspended %v ended %v %v %q", in.Suspended(), ended, in.LastEnding(), h.out)
	}
	in.Run("/echo %x")
	if got := strings.Join(h.out[1:], "|"); got != "global" {
		t.Error(got)
	}
	// Interrupt stops a suspended run even if other calls came between.
	in.StartExec("/spin", "", func(Value) {})
	in.Interrupt()
	in.Exec("/echo between")
	in.Resume()
	if in.Suspended() || h.out[len(h.out)-1] != "between" {
		t.Errorf("%v %q", in.Suspended(), h.out)
	}
}

func TestSEAM_RUN_23_LineAcrossSlices(t *testing.T) {
	in, _ := suspending(t, "/def -F -t\"hit *\" slow = /let i=0%;/while (i < 600) /test ++i%;/done%;"+
		"/test substitute(strcat(\"got \", {2}))\n/def -F -p0 -t\"got *\" after = /echo after %{2}\n")
	h := in.Host.(*testHost)
	in.SetFront("home")
	var r LineResult
	if in.StartLine(Line{World: "w", Text: "hit me"}, func(got LineResult) { r = got }) {
		t.Fatal("not suspended")
	}
	if in.Current() != "home" {
		t.Errorf("world while suspended %q", in.Current())
	}
	// Another line is processed apart, and its substitution is its own.
	if other := in.ProcessLine(Line{Text: "got it"}); other.Text != "got it" {
		t.Errorf("%+v", other)
	}
	resume(t, in)
	if r.Text != "got me" || !r.Changed || r.Count != 2 || in.Current() != "home" {
		t.Errorf("%+v %q", r, in.Current())
	}
	if got := strings.Join(h.out, "|"); got != "after it|after me" {
		t.Error(got)
	}
}

func TestSEAM_RUN_05_HooksLoadAndProcesses(t *testing.T) {
	in, h := suspending(t, "")
	in.FS = memFS{"l.tf": "/set a=1\n/test 1\n/set b=2\n/def -hCONNECT c = /echo connect %*\n" +
		"/def -hPROMPT p = /echo prompt %*\n/echo loaded\n"}
	var loadErr error
	in.StartLoad("l.tf", func(err error) { loadErr = err })
	resume(t, in)
	in.Exec("/repeat -P 2 /echo never")
	in.StartHook(HookEvent{Name: "CONNECT", Args: []string{"w"}, NoMessage: true}, func(*HookResult) {})
	resume(t, in)
	in.Exec("/repeat -P -1 1 /test echo('one')%;/echo two")
	in.Exec("/repeat -P -1 1 /echo three")
	handled, ended := false, false
	in.StartPrompt("", "> ", func(b bool) { handled, ended = b, true })
	resume(t, in)
	if loadErr != nil || !handled || !ended {
		t.Fatal(loadErr, handled, ended)
	}
	if got := strings.Join(h.out, "|"); !strings.HasPrefix(got, "loaded|connect w|prompt >") || !strings.Contains(got, "one|two|three") {
		t.Error(got)
	}
}
