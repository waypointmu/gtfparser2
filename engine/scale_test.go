package engine_test

// Cost must grow with the size of a file or a table, not with its square.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

type quietHost struct{ said []string }

func (h *quietHost) Echo(l string)         { h.said = append(h.said, l) }
func (h *quietHost) Send(_, _ string) bool { return true }

// wholeStore saves a whole file at every close, as a browser's or a database's
// store does; saved counts the bytes.
type wholeStore struct {
	*vfs.Mem
	saved int
}

type wholeFile struct {
	io.WriteCloser
	s    *wholeStore
	path string
}

func (f wholeFile) Close() error {
	b, _ := f.s.Mem.ReadFile(f.path)
	f.s.saved += len(b)
	return f.WriteCloser.Close()
}

func (s *wholeStore) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	w, err := s.Mem.OpenWrite(p, appendTo)
	return wholeFile{w, s, p}, err
}

// scaled loads gtflib and script into an engine on a wholeStore.
func scaled(t *testing.T, script string) (*engine.Engine, *quietHost, *wholeStore) {
	t.Helper()
	store := &wholeStore{Mem: vfs.NewMem(map[string]string{"/a.tf": script})}
	files, err := filepath.Glob("../gtflib/*.tf")
	if err != nil || len(files) == 0 {
		t.Fatal("no library", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		store.Put("/lib/"+filepath.Base(f), string(b))
	}
	h := &quietHost{}
	e := engine.New(h, engine.WithFS(store), engine.WithLibDirs("/lib"))
	e.Run("/load -q /lib/stdlib.tf", engine.Source{})
	return e, h, store
}

func numbered(n int, format string) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, format, i)
	}
	return b.String()
}

// Writing line by line, saving definitions and logging save the file a bounded
// number of times, however many lines there are.
func TestWritesDoNotRewritePerLine(t *testing.T) {
	const n = 2000
	script := numbered(n, "/def m%[1]d = /echo -- body %[1]d\n") +
		"/def writeall = /let h=$[tfopen(\"w.txt\", \"w\")]%; /for i 1 %1 /test tfwrite(h, \"a line\")%; /test tfclose(h)\n" +
		"/def logall = /log out.log%; /for i 1 %1 /echo a line %%i%; /log off\n"
	e, h, store := scaled(t, script)
	e.Run("/load -q /a.tf", engine.Source{})
	for _, c := range []struct{ run, file string }{
		{"/savedef saved.tf", "/saved.tf"},
		{fmt.Sprintf("/writeall %d", n), "/w.txt"},
		{fmt.Sprintf("/logall %d", n), "/out.log"},
	} {
		h.said, store.saved = nil, 0
		e.Run(c.run, engine.Source{})
		text, ok := store.Text(c.file)
		if lines := strings.Count(text, "\n"); !ok || lines < n {
			t.Fatalf("%s: %d lines written, said %q", c.run, lines, h.said[:min(3, len(h.said))])
		}
		if store.saved > 3*len(text) {
			t.Errorf("%s: saved %d bytes for a file of %d", c.run, store.saved, len(text))
		}
	}
}

// What a script wrote is there for anything that reads before the run ends.
func TestWrittenBeforeRead(t *testing.T) {
	e, h, _ := scaled(t, "/def go = /let h=$[tfopen(\"w.txt\", \"w\")]%; /test tfwrite(h, \"one\")%; "+
		"/let r=$[tfopen(\"w.txt\", \"r\")]%; /let x=%; /test tfread(r, x)%; /echo -- read %x\n")
	e.Run("/load -q /a.tf", engine.Source{})
	h.said = nil
	e.Run("/go", engine.Source{})
	if len(h.said) != 1 || h.said[0] != "read one" {
		t.Errorf("said %q", h.said)
	}
}

// Four times the input may not cost more than nine times as long: linear work
// costs four, quadratic sixteen.
func TestGrowsLinearly(t *testing.T) {
	if testing.Short() {
		t.Skip("timing")
	}
	for _, c := range []struct {
		name, run string
		script    func(n int) string
	}{
		{"long body", "/big", func(n int) string {
			return "/def big = \\\n" + numbered(n, "  /set a=%[1]d%%; \\\n") + "  /set z=1\n"
		}},
		{"load", "", func(n int) string { return numbered(n, "/def -t\"monster%[1]d arrives\" t%[1]d = /echo x\n") }},
		{"purgedef", "/purgedef m*", func(n int) string { return numbered(n, "/def m%[1]d = /echo x\n") }},
		{"listhilite", "/listhilite", func(n int) string { return numbered(n, "/def -F -ah -t\"thing%[1]d *\" t%[1]d\n") }},
		{"file_lines", "/lines", func(n int) string { return numbered(n, "-p - line %[1]d\n") }},
	} {
		cost := func(n int) time.Duration {
			best := time.Duration(1 << 62)
			for range 5 {
				e, _, store := scaled(t, c.script(n))
				start := time.Now()
				if c.name == "file_lines" {
					store.Put("/lines.tf", `/def lines = /let h=$[tfopen("a.tf", "r")]%; /let l=%; `+
						`/while (tfread(h, l) >= 0) /recordline -l - %{l}%; /done%; /test tfclose(h)`)
					e.Run("/load -q /lines.tf", engine.Source{})
					start = time.Now()
					e.Run(c.run, engine.Source{})
				} else {
					e.Run("/load -q /a.tf", engine.Source{})
					if c.run != "" {
						start = time.Now()
						e.Run(c.run, engine.Source{})
					}
				}
				best = min(best, time.Since(start))
			}
			return best
		}
		small, big := cost(1500), cost(6000)
		if big > 9*small && big > 20*time.Millisecond {
			t.Errorf("%s: %v for 1500, %v for 6000", c.name, small, big)
		}
	}
}
