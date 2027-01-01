package vfs

import (
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func read(t *testing.T, f FS, p string) string {
	t.Helper()
	b, err := f.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, f FS, p, text string, appendTo bool) {
	t.Helper()
	w, err := f.OpenWrite(p, appendTo)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, text)
	w.Close()
}

func list(t *testing.T, f FS, p string) []string {
	t.Helper()
	l, err := f.ReadDir(p)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestMem(t *testing.T) {
	m := NewMem(map[string]string{"/a/b": "1", "/a/c/d": "2"})
	m.Symlink("/a", "/l")
	w, err := m.OpenWrite("/l/b", true)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, "+")
	if read(t, m, "/a/b") != "1+" { // before Close
		t.Error("write not readable at once")
	}
	if got := list(t, m, "/l"); !slices.Equal(got, []string{"b", "c/"}) {
		t.Errorf("list %v", got)
	}
	if r, _ := Real(m, "/l/c/d"); r != "/a/c/d" {
		t.Errorf("real %q", r)
	}
	if _, err := m.ReadFile("/none"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

func TestOverlay(t *testing.T) {
	up := NewMem(map[string]string{"/d/a": "up"})
	low := NewMem(map[string]string{"/d/a": "low", "/d/b": "low b", "/e/x": "x"})
	low.Own("/d", perm.RankSystem)
	f := Overlay(up, ReadOnly(low))
	if read(t, f, "/d/a") != "up" || read(t, f, "/d/b") != "low b" {
		t.Error("layers")
	}
	write(t, f, "/d/b", "!", true)
	if read(t, f, "/d/b") != "low b!" {
		t.Error("copy up")
	}
	if s, _ := low.Text("/d/b"); s != "low b" {
		t.Error("lower written")
	}
	if got := list(t, f, "/d"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("list %v", got)
	}
	// A directory of both is no better protected than the weaker one.
	if i, _ := f.Stat("/d"); i.Writers != perm.RankUser {
		t.Error("rank", i.Writers)
	}
}

func TestMiddleware(t *testing.T) {
	m := NewMem(map[string]string{"/real/a": "A", "/real/secret": "S"})
	var log []string
	f := Hook(Redirect(NewCache(m), "/virtual", "/real"), func(op Op, p string) error {
		log = append(log, op.String()+" "+p)
		if strings.HasSuffix(p, "secret") {
			return fs.ErrPermission
		}
		return nil
	})
	p, err := f.Resolve("/virtual/a")
	if err != nil || p != "/real/a" {
		t.Fatal(p, err)
	}
	if again, _ := f.Resolve(p); again != p {
		t.Error("not idempotent")
	}
	read(t, f, p)
	m.Put("/real/a", "changed behind")
	if read(t, f, p) != "A" {
		t.Error("not cached")
	}
	write(t, f, p, "B", false)
	if read(t, f, p) != "B" {
		t.Error("cache not dropped")
	}
	if _, err := f.ReadFile("/real/secret"); !errors.Is(err, fs.ErrPermission) {
		t.Error(err)
	}
	if !slices.Contains(log, "read /real/a") {
		t.Errorf("log %v", log)
	}
	if _, err := ReadOnly(m).OpenWrite("/x", false); !errors.Is(err, ErrReadOnly) {
		t.Error(err)
	}
}
