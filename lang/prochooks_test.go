package lang

import (
	"strings"
	"testing"
	"time"
)

type shHost struct{ *testHost }

func (shHost) Shell(c string) ([]string, int, error) { return []string{"ran " + c}, 0, nil }

// As tf 5.0: PROCESS and KILL take the pid, SHELL the type and the command;
// a gag hides SHELL's message and nothing else.
func TestProcessAndShellHooks(t *testing.T) {
	in, h := newTest(memFS{})
	in.Host = shHost{h}
	clock := time.Unix(1000, 0)
	in.Now = func() time.Time { return clock }
	run := func(line string) string {
		h.out = nil
		in.Exec(line)
		return strings.Join(h.out, "|")
	}
	check := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
	run("/def -hPROCESS p = /echo P %*")
	run("/def -hKILL k = /echo K %*")

	check(run("/repeat -30 2 /echo tick"), "P 1")
	check(run("/kill 1"), "K 1")
	check(run("/repeat -0 2 /echo two"), "P 2")
	h.out = nil
	for i := 0; i < 2; i++ {
		clock = clock.Add(time.Second)
		in.RunDue()
	}
	check(strings.Join(h.out, "|"), "two|two|K 2")
	check(run("/repeat -S 1 /echo sync"), "P 3|sync|K 3")

	check(run("/sh ls  x"), "% Executing command: ls  x|ran ls  x")
	check(run("/sh -q ls"), "ran ls")
	run("/def -ag -hSHELL s = /echo S %# %1 %-1")
	check(run("/sh ls x"), "S 3 command ls x|ran ls x")
}
