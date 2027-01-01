package lang

// Lanes and jails against what arrived beside them: events, offers and interop,
// waiting scripts, and the load-once record.

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// step lets two seconds pass and runs what is then due.
func (s sec) step() string {
	s.h.out = nil
	at := s.in.Now().Add(2 * time.Second)
	s.in.Now = func() time.Time { return at }
	for range 4 {
		for _, pid := range s.in.Due() {
			s.in.RunProcess(pid)
		}
	}
	return strings.Join(s.h.out, "\n")
}

func (s sec) start(ch perm.Channel, line string) string {
	s.h.out = nil
	s.in.Do(perm.Source{Channel: ch}, func() { s.in.StartExec(line, "", func(Value) {}) })
	return strings.Join(s.h.out, "\n")
}

func TestLanesEvents(t *testing.T) {
	s := newSec(t, nil)
	s.admin("/allow untrusted define hook eval", "/protect -l private user:hidden", "/protect -l lock user:locked",
		"/def -h'user:locked' adm = /echo admin heard")
	s.evil("/on hidden = /echo spy %*", "/on open = /echo low %*")
	s.lacks(s.admin("/emit hidden s3cret"), "spy")
	s.has(s.admin("/emit open x"), "low x")
	s.lacks(s.evil("/emit locked x"), "admin heard")
	// A handler runs in its own lane, whoever emits.
	s.evil("/on open = /send from-low")
	s.lacks(s.admin("/emit open x"), "> from-low")
}

func TestLanesOffer(t *testing.T) {
	s := newSec(t, nil)
	r := &fakeRuntime{}
	s.in.RegisterRuntime("lua", r)
	s.admin("/allow untrusted define eval")
	s.user("/def good = /echo protected", "/protect -l hook good", "/offer good")
	s.evil("/def good = /echo stolen", "/offer good", "/def peek = /echo saw=%mine", "/offer peek")
	s.user("/interop lua x")
	call := func(name string) string {
		s.h.out = nil
		if _, err := r.ctx.CallOffer(name); err != nil {
			s.h.out = append(s.h.out, err.Error())
		}
		return strings.Join(s.h.out, "\n")
	}
	s.has(call("good"), "protected")
	// Guest code calling into a lower lane does not lend it the caller's locals.
	r.eval = func(*InteropContext, string) (any, error) { return call("peek"), nil }
	s.lacks(s.user("/def m = /let mine=local%; /test echo(interop('lua', 'x'))", "/m"), "saw=local")
}

func TestLanesWaiting(t *testing.T) {
	s := newSec(t, memFS{"/home/j.tf": "/def j = /await op_sleep(1)%; /send in-jail\n/export j\n"})
	s.admin("/allow untrusted define eval timer lines")
	s.evil("/def low = /await op_sleep(1)%; /send from-low", "/def cb = /send from-callback", "/def later = /async cb op_sleep(1)")
	s.start(perm.UserFile, "/low")
	s.lacks(s.step(), "> from-low")
	s.start(perm.UserFile, "/later")
	s.lacks(s.step(), "> from-callback")

	// A lower body that waits under a trigger leaves the caller its locals.
	s.evil("/def -t'go' t = /await op_sleep(1)%; /echo woke=%mine")
	s.user("/def m = /let mine=kept%; /trigger go%; /echo after=%mine")
	out := s.start(perm.UserFile, "/m")
	s.has(out, "after=kept")
	s.has(s.step(), "woke=")
	s.lacks(strings.Join(s.h.out, "\n"), "woke=kept")
	s.lacks(s.user("/echo left=%mine"), "left=kept")

	// A jailed body that waits leaves the current world alone.
	s.in.SetFront("here")
	s.user("/load -jail -world there -grant define,send,timer,eval /home/j.tf")
	s.start(perm.UserFile, "/j")
	if s.in.Current() != "here" {
		t.Errorf("world is %q while the jail waits", s.in.Current())
	}
	s.has(s.step(), "> in-jail")
	if s.in.Current() != "here" {
		t.Errorf("world is %q after", s.in.Current())
	}
	s.start(perm.UserFile, "/j")
	for _, j := range s.in.Jails() {
		s.in.UnloadJail(j)
	}
	s.lacks(s.step(), "in-jail")
	if n := len(s.in.WaitingTasks()); n != 0 {
		t.Errorf("%d tasks outlive their jail", n)
	}
}

func TestLanesLoadOnce(t *testing.T) {
	s := newSec(t, memFS{"/adm/f.tf": "/set ran=1\n", "/adm/g.tf": "/loaded tok\n/set ran=1\n"})
	s.admin("/allow untrusted define eval fs:read")
	for _, load := range []string{"/load -o", "/require"} {
		s.evil(load + " /adm/f.tf")
		s.evil(load + " /adm/g.tf")
		for _, f := range []string{"/adm/f.tf", "/adm/g.tf"} {
			s.user("/unset ran")
			s.in.Exec("/unset ran")
			s.admin("/unset ran", load+" "+f)
			s.is("ran", "1")
			s.admin("/unset ran")
		}
		s.in.ext.files, s.in.ext.loaded = nil, nil
	}
	s.lacks(s.evil("/test echo(json_encode(loaded_files()))"), "f.tf")
}
