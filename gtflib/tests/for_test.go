package gtflibtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// /for runs its passes with the engine's /for_range. slowfor is the
// definition it replaced, with /while and /eval; both must behave alike.
const slowfor = `/def -i slowfor = \
  /if (!gtf__varname({1})) /return 0%; /endif%; \
  /let _for_max=0%; \
  /let _for_more=0%; \
  /let _for_status=1%; \
  /let %{1}=0%; \
  /eval /@test %{1} := (%%{2}), _for_max := (%%{3}), _for_more := %{1} <= _for_max%; \
  /while (_for_more) \
    /eval %-3%; \
    /(_for_status := ++%{1}, _for_more := _for_status <= _for_max)%; \
  /done%; \
  /return _for_status
`

// Each script uses LOOP for the command under test.
var loops = []string{
	`/LOOP i 1 3 /echo - %%{i} $$[i * 2]%; /echo st=%?`,
	`/LOOP i 3 1 /echo no%; /echo st=%?`,
	`/let n=2%; /LOOP i 1 n /LOOP j 1 i /echo - %%%{i}.%%%{j}`,
	`/LOOP i 1+1 2*2 /echo - %%{i}`,
	`/LOOP i 1 10 /if (i == 2) /test i := 8%%; /endif%%; /echo - %%{i}`,
	`/LOOP i 1 4 /if (i == 2) /break%%; /endif%%; /echo - %%{i}%; /echo st=%?`,
	`/let n=0%; /while (n < 2) /test ++n%; /LOOP i 1 3 /break%; /echo after %{n}%; /done`,
	`/LOOP x 1 3 /if (x == 2) /return 7%%; /endif%%; /echo - %%{x}%; /echo st=%?`,
	`/LOOP i 1 3 /nosuch%%{i}`,
	`/LOOP i 1 3 /test substr()%%; /echo - %%{i}`,
	`/LOOP i 1 2 /test echo(strcat("x",)%; /echo st=%?`,
	`/LOOP i 1 3 /result i%; /echo st=%?`,
	`/LOOP i 1 2 /let q=%%{i}%%; /echo - %%{q}%; /echo after q=[%q]`,
	`/LOOP i 1 3 /echo - %%{i} %1 %*`,
	`/LOOP i 1 2 %; /echo st=%?`,
	`/LOOP 1x 1 2 /echo no%; /echo st=%?`,
	`/try%; /LOOP i 1 3 /if (i == 2) /throw boom%%; /endif%%; /echo - %%{i}%; /catch%; /echo caught%; /endtry%; /LOOP i 1 2 /echo - %%{i}`,
	`/set g=0%; /LOOP i 1 3 /set g=$$[g + i]%; /echo g=%g`,
}

func TestForDifferential(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	run := func(name, script string) []string {
		t.Chdir(t.TempDir())
		h := &host{}
		e := engine.New(h, engine.WithLibDirs(lib))
		e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
		h.shown = nil
		os.WriteFile("loop.tf", []byte(slowfor+"/def t = "+strings.ReplaceAll(script, "LOOP", name)+"\n/t hello world\n"), 0o644)
		e.Run("/load -q loop.tf", engine.Source{})
		for i, l := range h.shown {
			// Messages may name the command that was running.
			h.shown[i] = strings.ReplaceAll(strings.ReplaceAll(l, "slowfor: ", ""), "for: ", "")
		}
		return h.shown
	}
	for _, script := range loops {
		t.Log(script)
		want := run("slowfor", script)
		same(t, script, run("for", script), want)
		if len(want) == 0 {
			t.Errorf("%s: no output to compare", script)
		}
	}
}
