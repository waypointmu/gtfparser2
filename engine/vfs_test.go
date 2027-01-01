package engine_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// vhost is a host whose files are f alone, with no logger of its own.
func vhost(t *testing.T, f engine.FS, l engine.Locations, opts ...engine.Option) (*engine.Engine, func(string) string) {
	t.Helper()
	h := nullhost.New()
	s := h.Seams()
	s.Files, s.Locations, s.Logs = f, &l, nil
	e, err := engine.Open(s, opts...)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	return e, func(line string) string {
		e.TypeIn(engine.System, line)
		var out []string
		for _, o := range h.Out[seen:] {
			out = append(out, o.Text)
		}
		seen = len(h.Out)
		return strings.Join(out, "\n")
	}
}

// Nothing reaches the disk: every file below also exists on disk with other
// text, at the same path, and the disk is as it was afterwards.
func TestMemoryOnlyHost(t *testing.T) {
	disk := t.TempDir()
	disk, _ = filepath.EvalSymlinks(disk)
	names := []string{"a.tf", "lib/l.tf", "data", "home/mine.tf"}
	for _, n := range append(names, "diskonly") {
		p := filepath.Join(disk, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("/echo DISK\n"), 0o644)
	}
	m := vfs.NewMem(map[string]string{
		disk + "/a.tf":         "/echo A-mem\n",
		disk + "/lib/l.tf":     "/echo L-mem\n",
		disk + "/data":         "one\ntwo\n",
		disk + "/home/mine.tf": "/echo mine-mem\n",
		disk + "/memonly/x":    "x\n",
	})
	m.Dir = disk
	// A policy that would read the disk is put on the seam too.
	pol := perm.New()
	pol.FS = perm.OS{}
	l := engine.Locations{Home: disk + "/home", LibDirs: []string{disk + "/lib"}}
	_, type_ := vhost(t, m, l, engine.WithPolicy(pol))
	want := func(line, sub string) {
		t.Helper()
		if out := type_(line); !strings.Contains(out, sub) || strings.Contains(out, "DISK") {
			t.Errorf("%s: %q, want %q", line, out, sub)
		}
	}
	text := func(name, want string) {
		t.Helper()
		if got, _ := m.Text(disk + "/" + name); !strings.Contains(got, want) {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
	want("/load -q a.tf", "A-mem")
	want("/load -q l.tf", "L-mem")
	want("/require -q l.tf", "")
	want("/load -q ~/mine.tf", "mine-mem")
	want("/load -q diskonly", "No such file")
	want("/test echo(file_lines('data'))", "two")
	want("/test echo(file_lines('diskonly'))", "")
	want("/quote -S /echo q '"+disk+"/data", "q one")
	want("/test echo(dir_list('.'))", "memonly/")
	want("/test file_write('w', file_lines('data'))", "")
	text("w", "one\ntwo")
	want("/test fwrite('f', 'line')", "")
	text("f", "line")
	want("/test h:=tfopen('s', 'w')", "")
	want("/test tfwrite(h, 'now')", "")
	text("s", "now") // readable before the close
	want("/def zz = /echo z", "")
	want("/save saved", "Writing")
	text("saved", "zz")
	want("/addworld q host 1", "")
	want("/saveworld worlds", "Writing")
	text("worlds", "addworld")
	want("/log logfile", "Logging to file")
	want("/echo logged", "logged")
	text("logfile", "logged")
	want("/lcd memonly", "")
	want("/test echo(file_lines('x'))", "x")
	want("/lcd nothere", "No such file")
	want("/lcd", disk+"/memonly")

	// The disk is untouched.
	var found []string
	filepath.WalkDir(disk, func(p string, d fs.DirEntry, _ error) error {
		if !d.IsDir() {
			b, _ := os.ReadFile(p)
			if string(b) != "/echo DISK\n" {
				t.Errorf("%s changed", p)
			}
			found = append(found, p)
		}
		return nil
	})
	if len(found) != len(names)+1 {
		t.Errorf("disk has %q", found)
	}
}

// One file is one file, however it is named, on a virtual file system.
func TestVirtualIdentity(t *testing.T) {
	m := vfs.NewMem(map[string]string{"/home/u/mine.tf": "/echo ran\n"})
	m.Dir = "/home/u"
	m.Symlink("/home/u/mine.tf", "/home/u/link.tf")
	e, type_ := vhost(t, m, engine.Locations{Home: "/home/u"})
	if out := type_("/load -q ~/mine.tf"); !strings.Contains(out, "ran") {
		t.Fatal(out)
	}
	for _, again := range []string{"mine.tf", "./mine.tf", "/home/u/mine.tf", "link.tf"} {
		if out := type_("/load -q -o " + again); strings.Contains(out, "ran") {
			t.Errorf("%s ran again", again)
		}
	}
	if got := e.LoadedFiles(); !slices.Equal(got, []string{"/home/u/mine.tf"}) {
		t.Errorf("loaded %q", got)
	}
}

// A file system that only reads keeps the same identity, and a policy's own
// file system does not get round it.
type readOnlyFS map[string]string

func (f readOnlyFS) ReadFile(p string) ([]byte, error) {
	if s, ok := f[p]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}
func (readOnlyFS) Getwd() (string, error) { return "/home/u", nil }

func TestNarrowFS(t *testing.T) {
	f := readOnlyFS{"mine.tf": "/echo ran\n", "/home/u/mine.tf": "/echo ran\n"}
	pol := perm.New()
	pol.FS = perm.OS{}
	e, type_ := vhost(t, f, engine.Locations{Home: "/home/u"}, engine.WithPolicy(pol))
	if out := type_("/load -q ~/mine.tf"); !strings.Contains(out, "ran") {
		t.Fatal(out)
	}
	if out := type_("/load -q -o mine.tf"); strings.Contains(out, "ran") {
		t.Error("ran again")
	}
	if got := e.LoadedFiles(); !slices.Equal(got, []string{"/home/u/mine.tf"}) {
		t.Errorf("loaded %q", got)
	}
}

// Rules and lanes see where middleware leads, and take ownership from the same
// file system.
func TestMiddlewareChecked(t *testing.T) {
	m := vfs.NewMem(map[string]string{"/etc/app/admin.rc": "/def who = /echo admin\n", "/tmp/x": "x"})
	f := vfs.Redirect(m, "/shortcut", "/etc/app")
	e, type_ := vhost(t, f, engine.Locations{AdminFiles: []string{"/shortcut/admin.rc"}})
	// Writable by the user: not run as admin.
	if err := e.LoadStartFiles(); err == nil {
		t.Error("a user-writable file ran as admin")
	}
	for _, p := range []string{"/", "/etc", "/etc/app", "/etc/app/admin.rc"} {
		m.Own(p, perm.RankAdmin)
	}
	if err := e.LoadStartFiles(); err != nil {
		t.Fatal(err)
	}
	if out := type_("/who"); !strings.Contains(out, "admin") {
		t.Error(out)
	}
	if err := e.Policy().Deny(e.Policy().Enter(perm.Source{Channel: perm.SystemFile}), perm.User, "fs:read:/etc/app"); err != nil {
		t.Fatal(err)
	}
	m.Symlink("/etc/app", "/tmp/way")
	for _, p := range []string{"/shortcut/admin.rc", "/tmp/way/admin.rc"} {
		if out := type_("/test echo(file_lines('" + p + "'))"); strings.Contains(out, "/def who") {
			t.Errorf("%s got round the rule: %s", p, out)
		}
	}
}

func TestStartFilesAndLibDirs(t *testing.T) {
	m := vfs.NewMem(map[string]string{
		"/home/u/tfrc":   "/echo tfrc\n",
		"/home/u/.tfrc2": "/echo no\n",
		"/w/.tfrc":       "/echo dot\n",
		"/lib/std.tf":    "/echo installed\n",
		"/over/std.tf":   "/echo override\n",
	})
	l := engine.TerminalLocations()
	l.Home, l.WorkDir, l.AdminFiles = "/home/u", "/w", nil
	l.LibDirs, l.InstalledLibDir = []string{"/lib"}, ""
	h := nullhost.New()
	s := h.Seams()
	s.Files, s.Locations = m, &l
	e, err := engine.Open(s)
	if err != nil {
		t.Fatal(err)
	}
	said := func() (out string) {
		for _, o := range h.Out {
			if o.Kind == engine.Out {
				out += o.Text + ";"
			}
		}
		h.Out = nil
		return out
	}
	if err := e.LoadStartFiles("std.tf"); err != nil {
		t.Fatal(err)
	}
	if got := said(); got != "installed;tfrc;" {
		t.Errorf("start: %q", got)
	}
	if e.LibDir() != "/lib" {
		t.Error(e.LibDir())
	}
	now := e.Locations()
	now.LibDirs, now.InstalledLibDir = []string{"/over", "/lib"}, "/lib"
	now.UserFiles = []string{"./.tfrc"}
	e.SetLocations(now)
	if err := e.LoadStartFiles("std.tf"); err != nil {
		t.Fatal(err)
	}
	if got := said(); got != "override;dot;" || e.LibDir() != "/lib" {
		t.Errorf("after: %q %s", got, e.LibDir())
	}
	now.InstalledLibDir = "/over"
	e.SetLocations(now)
	if e.LibDir() != "/over" {
		t.Error("TFLIBDIR did not follow:", e.LibDir())
	}
}

// The script engine's packages use the disk only through package vfs.
func TestNoDirectDiskUse(t *testing.T) {
	banned := map[string][]string{
		"os": {"Open", "OpenFile", "Create", "ReadFile", "WriteFile", "Stat", "Lstat", "ReadDir", "Mkdir", "MkdirAll",
			"Remove", "RemoveAll", "Rename", "Getwd", "Chdir", "Readlink", "UserHomeDir", "Getenv", "Environ", "DirFS"},
		"filepath": {"Abs", "EvalSymlinks", "Walk", "WalkDir", "Glob"},
	}
	allowed := map[string]bool{
		"../lang/paths.go filepath.EvalSymlinks": true, // for vfs.Disk only
		"locations.go os.UserHomeDir":            true, // TerminalLocations
	}
	var files []string
	for _, dir := range []string{".", "../lang", "../bundle", "../data", "../match"} {
		g, _ := filepath.Glob(dir + "/*.go")
		if dir == "." {
			g, _ = filepath.Glob("*.go")
		}
		files = append(files, g...)
	}
	set := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := s.X.(*ast.Ident); ok && slices.Contains(banned[x.Name], s.Sel.Name) {
					if at := name + " " + x.Name + "." + s.Sel.Name; !allowed[at] {
						t.Error(at)
					}
				}
			}
			return true
		})
	}
}
