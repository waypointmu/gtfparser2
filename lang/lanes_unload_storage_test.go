package lang

// Lanes and jails over /ondone, /unload, storage and reading typed lines.

import (
	"strings"
	"testing"
	"time"
)

func TestLanesUnload(t *testing.T) {
	s := newSec(t, memFS{"/home/mine.tf": "/def mine=/echo mine\n",
		"/home/j.tf": "/unload /home/mine.tf\n"})
	s.user("/load /home/mine.tf")
	s.has(s.evil("/unload /home/mine.tf"), "denied")
	s.in.SetFront("mud")
	s.has(s.user("/load -jail -grant define,lines /home/j.tf"), "UNLOAD")
	s.has(s.user("/mine"), "mine")

	s.user("/deny user -c unload")
	s.has(s.user("/unload /home/mine.tf"), "denied")
	s.has(s.user("/mine"), "mine")
}

func TestLanesOnDone(t *testing.T) {
	s := newSec(t, memFS{"/home/j.tf": "/set h=$[tfopen('', 'q')]\n/eval /ondone -h%h = /send from-jail\n" +
		"/test tfclose(h)\n/ondone -cother = /echo other-world\n"})
	now := time.Unix(0, 0)
	s.in.Now = func() time.Time { return now }
	turn := func() string {
		s.h.out = nil
		now = now.Add(time.Second)
		s.in.RunDue()
		return strings.Join(s.h.out, "\n")
	}
	s.in.SetFront("mud")

	// The callback runs as whoever registered it: this jail may not send.
	out := s.user("/load -jail -grant define,hook,files,lines /home/j.tf") + turn()
	s.lacks(out, "> from-jail")
	s.lacks(out, "other-world")

	// Untrusted code may not register, and with "hook" still cannot wait on a
	// higher lane's process.
	s.user("/repeat -60 1 /echo x")
	wait := "/ondone -p" + Int(int64(s.in.lastPID)).String() + " = /echo seen"
	s.has(s.evil(wait), "denied")
	s.admin("/allow untrusted hook")
	s.has(s.evil(wait), "no process")

	s.user("/deny user -c ondone")
	before := len(s.in.add.done)
	s.user("/ondone -cmud = /echo seen")
	if len(s.in.add.done) != before {
		t.Error("a denied ondone registered")
	}
}

func TestLanesStorageAndRead(t *testing.T) {
	s := newSec(t, memFS{
		"/home/own.tf": "/def own_put=/test store_set('k', 'secret')\n",
		"/home/j.tf": "/test echo(strcat('jail=', store_get('k', 'none'), '/', store_set('k', 'x', 'global')))\n" +
			"/def j_read=/let l=%;/test tfread(l)%;/echo read=%l\n/export j_read\n",
	})
	mem := MemoryStorage{}
	s.in.SetStorage(mem)
	s.in.SetFront("mud")
	s.user("/load /home/own.tf", "/own_put")
	out := s.user("/load -jail -grant define,lines,store -expose none /home/j.tf")
	s.has(out, "jail=none/0")
	// A jail without the input capability does not get the person's next line.
	s.user("/j_read")
	if s.in.Reading() != 0 {
		t.Error("the jail reads the keyboard")
	}
}
