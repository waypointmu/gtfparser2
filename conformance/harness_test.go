package main

import (
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"
)

func TestScreenLines(t *testing.T) {
	got := screenLines([]byte("    \rone\n\rtwo\r\n\r\npartial"))
	if !slices.Equal(got, []string{"one", "two", ""}) {
		t.Fatalf("%q", got)
	}
}

func TestStripTelnet(t *testing.T) {
	got := string(stripTelnet([]byte("\xff\xfb\x01a\xff\xfa\x18x\xff\xf0b\xff\xff\r\n")))
	if got != "ab\xff\r\n" {
		t.Fatalf("%q", got)
	}
}

func TestMessageOrderIgnored(t *testing.T) {
	a := &Result{Shown: []string{"% m", "x", "y"}, Status: "1"}
	b := &Result{Shown: []string{"x", "y", "% m"}, Status: "1"}
	if d := diff(a, b); d != nil {
		t.Fatal(d)
	}
	b.Shown = []string{"y", "x", "% m"}
	if diff(a, b) == nil {
		t.Fatal("output order must count")
	}
}

func TestCrashNeverRecorded(t *testing.T) {
	if forbidden(&Result{Shown: []string{"% macro: internal error: x"}}) == "" {
		t.Fatal("internal error accepted")
	}
}

// A write to a run that never reads must end when the run's deadline does, and
// its children must die with it.
func TestDeadlineKillsGroup(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "sleep 60 & wait")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	dog, err := startGroup(cmd, 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer dog.stop()
	start := time.Now()
	if _, err := in.Write(make([]byte, 4<<20)); err == nil {
		t.Fatal("write to a stuck run succeeded")
	}
	cmd.Wait()
	if !dog.fired.Load() || time.Since(start) > 5*time.Second {
		t.Fatal("deadline did not end the run")
	}
	for i := 0; syscall.Kill(-dog.pgid, 0) == nil; i++ {
		if i > 200 {
			t.Fatal("group still alive")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
