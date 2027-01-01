package lang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

type countedReads struct {
	vfs.Disk
	n *int
}

func (f countedReads) ReadFile(p string) ([]byte, error) {
	data, err := f.Disk.ReadFile(p)
	if err == nil {
		*f.n++
	}
	return data, err
}

// /load -o and /require do not read a file that has run.
func TestLoadOnceDoesNotRead(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "lib")
	t.Chdir(dir)
	write := func(name, text string) {
		os.MkdirAll(filepath.Dir(name), 0o700)
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("lib/a.tf", "/test ran := strcat(ran, 'a')\n")
	in := New(nil)
	var reads int
	in.FS = countedReads{n: &reads}
	in.LibDirs = []string{lib}
	run := func(line string) (ran string, read int) {
		before := reads
		in.Type(line)
		v, _ := in.Var("ran")
		return v.String(), reads - before
	}
	for _, c := range []struct {
		line, ran string
		reads     int
	}{
		{"/load -q -o a.tf", "a", 1},
		{"/load -q -o a.tf", "a", 0},
		{"/require -q a.tf", "a", 0},
		{"/load -q a.tf", "aa", 1},
	} {
		if ran, n := run(c.line); ran != c.ran || n != c.reads {
			t.Errorf("%s: ran %q, %d reads; want %q, %d", c.line, ran, n, c.ran, c.reads)
		}
	}
	// A nearer file of the name is another file.
	write("a.tf", "/test ran := strcat(ran, 'b')\n")
	if ran, _ := run("/load -q -o a.tf"); ran != "aab" {
		t.Error("the nearer file:", ran)
	}
	// Permission to read is still asked.
	admin := in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
	if err := in.Policy.Deny(admin, perm.User, "fs:read"); err != nil {
		t.Fatal(err)
	}
	var said []string
	in.Host = sayingHost{&said}
	if _, n := run("/load -q -o a.tf"); n != 0 || len(said) == 0 {
		t.Errorf("without fs:read: %d reads, said %q", n, said)
	}
}

type sayingHost struct{ said *[]string }

func (h sayingHost) Echo(s string)       { *h.said = append(*h.said, s) }
func (h sayingHost) Warn(s string)       { *h.said = append(*h.said, s) }
func (sayingHost) Send(_, _ string) bool { return true }
