package lang

import (
	"strings"
	"testing"
	"time"
)

func jailSec(t *testing.T, script string) (sec, *time.Time) {
	s := newSec(t, memFS{"/j.tf": script})
	clock := time.Unix(1000, 0)
	s.in.Now = func() time.Time { return clock }
	s.user("/load -jail -world w1 -grant send,hook,define,timer,lines,command:go /j.tf")
	return s, &clock
}

func sends(out string) int { return strings.Count(out, "> x") }

func (s sec) all() string { return strings.Join(s.h.out, "\n") }

func (s sec) line(text string) string {
	s.h.out = nil
	s.in.ProcessLine(Line{World: "w1", Text: text})
	return strings.Join(s.h.out, "\n")
}

const floodJail = "/def -t\"go\" flood = /set i=0%; /while (i < 200) /set i=$[i+1]%; /send x%{i}%; /done\n"

func TestJAIL13SendRate(t *testing.T) {
	s, clock := jailSec(t, floodJail)
	s.line("go")
	if n := sends(s.all()); n != 50 {
		t.Fatalf("sent %d of 200", n)
	}
	// Another second, another breach; the third disables the jail.
	for i := 0; i < 2; i++ {
		*clock = clock.Add(2 * time.Second)
		s.h.out = nil
		out := s.line("go")
		if i == 1 {
			s.has(out, "disabled after 3")
		}
	}
	*clock = clock.Add(2 * time.Second)
	s.h.out = nil
	s.line("go")
	if sends(s.all()) != 0 {
		t.Errorf("a disabled jail sent %d", sends(s.all()))
	}
	s.user("/script resume /j.tf")
	s.line("go")
	if sends(s.all()) != 50 {
		t.Errorf("resumed jail sent %d", sends(s.all()))
	}
}

func TestJAIL13NoEscape(t *testing.T) {
	// Timers, processes, /eval and a nested jail share the one rate.
	s, clock := jailSec(t, "/def -t\"go\" a = /set i=0%; /while (i < 40) /set i=$[i+1]%; /send x%{i}%; /done%; /repeat -0 1 /set i=0%; /while (i < 40) /set i=$[i+1]%; /send x%{i}%; /done%; "+
		"/quote -S -dexec `/set i=0%; /while (i < 40) /set i=$[i+1]%; /send x%{i}%; /done\n")
	s.line("go")
	*clock = clock.Add(10 * time.Millisecond)
	s.in.RunDue()
	if n := sends(s.all()); n > 50 {
		t.Errorf("sent %d in one second", n)
	}
}

func TestJAIL13Budgets(t *testing.T) {
	s, _ := jailSec(t, "/def -p2 -F -t\"go\" loop = /while (1) /set n=1%; /done\n")
	s.user("/def -p1 -t\"go\" mine = /echo mine ran")
	for i := 0; i < 2; i++ {
		out := s.line("go")
		s.has(out, "exceeded its statements budget")
		s.has(out, "mine ran")
	}
	s.has(s.line("go"), "disabled after 3")
	out := s.line("go")
	s.lacks(out, "exceeded")
	s.has(out, "mine ran")
}

func TestJAIL13Timers(t *testing.T) {
	s, _ := jailSec(t, "/def -t\"go\" many = /set i=0%; /while (i < 100) /set i=$[i+1]%; /repeat -100 1 /echo t%; /done\n"+
		"/def -t\"quotes\" q = /set i=0%; /while (i < 100) /set i=$[i+1]%; /quote -100 -dexec `/echo -- -%; /done\n")
	s.line("go")
	s.line("quotes")
	timers, procs := 0, 0
	for _, p := range s.in.procs {
		if p.Quote {
			procs++
		} else {
			timers++
		}
	}
	if timers != 64 || procs > 16 {
		t.Errorf("%d timers, %d processes", timers, procs)
	}
	// The user's are not counted with them.
	s.user("/repeat -100 1 /echo u")
	if len(s.in.procs) != timers+procs+1 {
		t.Errorf("the user's timer was refused")
	}
}

func TestJAIL13ExportedCommand(t *testing.T) {
	s, clock := jailSec(t, "/def go = /while (1) /set n=1%; /done\n/export go\n")
	out := s.user("/def u = /go%; /echo after", "/u")
	s.has(out, "exceeded its statements budget")
	s.has(out, "after")
	*clock = clock.Add(time.Second)
	s.user("/u")
	s.user("/u")
	s.has(s.user("/u"), "is disabled")
}

// A jail made inside a jail has no limits of its own.
func TestJAIL13Nested(t *testing.T) {
	s := newSec(t, memFS{
		"/j.tf": "/def -t\"go\" a = /set i=0%; /while (i < 40) /set i=$[i+1]%; /send x%; /done\n/load -jail -grant send,define,lines /k.tf\n",
		"/k.tf": "/def -F -t\"go\" b = /set i=0%; /while (i < 40) /set i=$[i+1]%; /send x%; /done\n",
	})
	s.user("/load -jail -world w1 -grant send,define,lines,fs:read /j.tf")
	if len(s.in.jails) != 2 {
		t.Fatalf("%d jails", len(s.in.jails))
	}
	s.line("go")
	if n := sends(s.all()); n != 50 {
		t.Errorf("sent %d of 80", n)
	}
}
