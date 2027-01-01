package gtflibtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// TOL-26: the definition's own lines, from the files that have it.
func TestQmac(t *testing.T) {
	e, h, _ := start(t)
	e.SetWorld("w")
	src := "; above\n/def one = /echo one\n/def two = \\\n  /echo a%; \\\n; inside\n  /echo b\n\n/def -t\"z*\" -p3 trigz = /echo t\n/def one2=x\n"
	if err := os.WriteFile("m.tf", []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Type("/load -q m.tf")
	e.Type("/undef two")
	for _, c := range []struct {
		typed string
		want  []string
	}{
		{"/qmac one", []string{":| /def one = /echo one"}},
		{"/qmac two", []string{":| /def two = \\", ":|   /echo a%; \\", ":| ; inside", ":|   /echo b"}},
		{"/qmac say > trigz", []string{"say > /def -t\"z*\" -p3 trigz = /echo t"}},
		{"/qmac nosuch", nil},
		{"/qmac o*", nil},
		{"/set qmac_prefix=>>", nil},
		{"/qmac one2", []string{">> /def one2=x"}},
	} {
		h.sent = nil
		e.Type(c.typed)
		e.RunDue()
		same(t, c.typed, h.sent, c.want)
	}
}

// TOL-24, TOL-26: neither is there without a shell to run or on a handheld.
func TestQuoterPlatforms(t *testing.T) {
	for _, kind := range []string{"web", "mobile"} {
		t.Run(kind, func(t *testing.T) {
			e, _ := on(t, engine.Platform{Kind: kind}, "stdlib.tf")
			e.Type("/require -q quoter.tf")
			e.Type("/require -q qmac.tf")
			for _, name := range []string{"qsh", "qmac"} {
				if _, ok := e.Definition(name); ok {
					t.Errorf("/%s defined", name)
				}
			}
			if _, ok := e.Definition("qfile"); !ok {
				t.Error("no /qfile")
			}
		})
	}
}

// TOL-24: a host with a shell has /qsh.
func TestQshWithShell(t *testing.T) {
	lib, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	e := engine.New(shellHost{&host{}}, engine.WithLibDirs(lib))
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	if _, ok := e.Definition("qsh"); !ok {
		t.Error("no /qsh")
	}
}

type shellHost struct{ *host }

func (shellHost) Shell(string) ([]string, int, error) { return nil, 0, nil }
