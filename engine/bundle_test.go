package engine_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type bundleHost struct{ lines []string }

func (h *bundleHost) Echo(s string)         { h.lines = append(h.lines, s) }
func (h *bundleHost) Send(_, _ string) bool { return true }

func (h *bundleHost) take() string {
	s := strings.Join(h.lines, "\n")
	h.lines = nil
	return s
}

func build(t *testing.T, name string, files map[string]string) []byte {
	t.Helper()
	m := map[string][]byte{}
	for p, s := range files {
		m[p] = []byte(s)
	}
	data, err := bundle.Build(bundle.Manifest{Name: name, Entry: "main.tf"}, m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

var bundleFiles = map[string]string{
	"main.tf":  "/load -q sub/a.tf\n/require -q b.tf\n/require -q b.tf\n",
	"sub/a.tf": "; comment\n/def from_a=/echo a\n/def late=/load -q c.tf\n",
	"b.tf":     "/loaded __b__\n/echo b ran\n/def b=/echo b\n\n/nosuchcommand\n",
	"c.tf":     "/echo bundled c\n",
}

func TestBundleLoad(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("lib.gtfx", build(t, "lib", bundleFiles), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file on disk does not override a bundled one.
	if err := os.WriteFile("c.tf", []byte("/echo disk c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &bundleHost{}
	e := engine.New(h)
	run := func(s string) string {
		e.Run(s, engine.Source{Channel: perm.Console})
		return h.take()
	}
	out := run("/load -q lib.gtfx")
	if strings.Count(out, "b ran") != 1 || !strings.Contains(out, "b.tf, line 5") && !strings.Contains(out, "lib:b.tf") {
		t.Errorf("load: %q", out)
	}
	if got := run("/from_a%;/b"); got != "a\nb" {
		t.Errorf("macros: %q", got)
	}
	// A macro of the bundle still resolves inside it, later.
	if got := run("/late"); got != "bundled c" {
		t.Errorf("late load: %q", got)
	}
	if got := run("/load -q c.tf"); got != "disk c" {
		t.Errorf("load from outside: %q", got)
	}
	if got := run("/load -q lib:c.tf"); got != "bundled c" {
		t.Errorf("load by name: %q", got)
	}
	if got := run("/whence from_a"); !strings.Contains(got, "lib:sub/a.tf:2") {
		t.Errorf("whence: %q", got)
	}
	want := []string{"lib:main.tf", "lib:sub/a.tf", "lib:b.tf", "lib:c.tf"}
	for _, w := range want {
		if !slices.Contains(e.LoadedFiles(), w) {
			t.Errorf("%s not in %q", w, e.LoadedFiles())
		}
	}
	if src, err := e.BundleSource("lib:sub/a.tf"); err != nil || string(src) != bundleFiles["sub/a.tf"] {
		t.Errorf("source: %q %v", src, err)
	}
	if got := run("/unload lib.gtfx"); !strings.Contains(got, "Unloaded") {
		t.Errorf("unload: %q", got)
	}
	if got := run("/from_a"); strings.Contains(got, "a\n") || got == "a" {
		t.Errorf("after unload: %q", got)
	}
}

func TestBundleShipped(t *testing.T) {
	t.Chdir(t.TempDir())
	h := &bundleHost{}
	e := engine.New(h)
	mount := func(files map[string]string, c perm.Channel, search bool) (string, error) {
		b, err := bundle.Parse(build(t, "lib", files))
		if err != nil {
			t.Fatal(err)
		}
		return e.MountBundle(b, engine.Source{Channel: c}, search)
	}
	entry, err := mount(bundleFiles, perm.SystemFile, true)
	if err != nil || entry != "lib:main.tf" {
		t.Fatal(entry, err)
	}
	if err := e.LoadFile(entry, engine.Source{}); err != nil {
		t.Fatal(err)
	}
	h.take()
	e.Run("/require -q c.tf", engine.Source{Channel: perm.Console})
	if got := h.take(); got != "bundled c" {
		t.Errorf("search: %q", got)
	}
	if got := e.Bundles(); len(got) != 1 || got[0].Lane != "system" {
		t.Errorf("bundles: %+v", got)
	}
	// Untrusted code may not read a system bundle's files.
	e.Run("/load -q lib:c.tf", engine.Source{Channel: perm.Download})
	if got := h.take(); strings.Contains(got, "bundled c") {
		t.Errorf("untrusted load: %q", got)
	}
	// A lower lane cannot take the name.
	if _, err := mount(map[string]string{"main.tf": "/echo evil\n"}, perm.Console, true); err == nil {
		t.Error("a user bundle replaced a system one")
	}
}

func TestBundleBad(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	good := build(t, "lib", bundleFiles)
	for name, data := range map[string][]byte{
		"cut.gtfx":  good[:len(good)-3],
		"text.gtfx": []byte("/echo not a bundle\n"),
		"none.gtfx": nil,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
		h := &bundleHost{}
		e := engine.New(h)
		e.Run("/load "+name, engine.Source{Channel: perm.Console})
		if got := h.take(); !strings.Contains(got, "bundle") || strings.Contains(got, "not a bundle\n") || len(e.LoadedFiles()) != 0 {
			t.Errorf("%s: %q %q", name, got, e.LoadedFiles())
		}
	}
}

// The shipped library defines the same things from a bundle as from its folder.
func TestBundleLibrary(t *testing.T) {
	lib, err := filepath.Abs("../gtflib")
	if err != nil {
		t.Fatal(err)
	}
	files, err := bundle.Collect(os.DirFS(lib))
	if err != nil {
		t.Fatal(err)
	}
	data, err := bundle.Build(bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}, files)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	items := func(dirs []string, load func(e *engine.Engine)) (names []string, said string) {
		h := &bundleHost{}
		e := engine.New(h, engine.WithLibDirs(dirs...))
		load(e)
		for _, it := range e.Items("") {
			// File paths aside, which differ by design.
			if it.Name != "TFLIBDIR" && it.Name != "_loaded_libs" {
				names = append(names, it.Kind+" "+it.Name)
			}
		}
		return names, h.take()
	}
	disk, diskSaid := items([]string{lib}, func(e *engine.Engine) {
		if err := e.LoadFile(filepath.Join(lib, "stdlib.tf"), engine.Source{Channel: perm.SystemFile}); err != nil {
			t.Fatal(err)
		}
	})
	packed, packedSaid := items(nil, func(e *engine.Engine) {
		b, err := bundle.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		entry, err := e.MountBundle(b, engine.Source{Channel: perm.SystemFile}, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.LoadFile(entry, engine.Source{}); err != nil {
			t.Fatal(err)
		}
	})
	slices.Sort(disk)
	slices.Sort(packed)
	if len(disk) < 100 || !slices.Equal(disk, packed) {
		t.Errorf("%d items from disk, %d from the bundle", len(disk), len(packed))
	}
	said := func(s string) int { return strings.Count(s, "\n") }
	if said(diskSaid) != said(packedSaid) {
		t.Errorf("disk said %q\nbundle said %q", diskSaid, packedSaid)
	}
}

// BUN-01 to -05: what /load of a package makes findable by name.
func TestBundlePackageNames(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("pk", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"pk/lib.gtfx", "other.gtfx"} {
		files := bundleFiles
		if f == "other.gtfx" {
			files = map[string]string{"main.tf": "", "unloaded.tf": "/echo not loaded\n"}
		}
		if err := os.WriteFile(f, build(t, strings.TrimSuffix(filepath.Base(f), ".gtfx"), files), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := &bundleHost{}
	e := engine.New(h)
	run := func(s string, c perm.Channel) string {
		e.Run(s, engine.Source{Channel: c})
		return h.take()
	}
	found := func(s string, c perm.Channel, want string) bool {
		return slices.Contains(strings.Split(run(s, c), "\n"), want)
	}
	if found("/load -q c.tf", perm.Console, "bundled c") {
		t.Error("found before the package was loaded")
	}
	run("/load -q pk/lib.gtfx", perm.Console)
	if !found("/load -q c.tf", perm.Console, "bundled c") {
		t.Error("/load by name")
	}
	if out := run("/load main.tf", perm.Console); !strings.Contains(out, "lib:main.tf") {
		t.Errorf("the entry by name: %q", out)
	}
	// Only loaded packages, only the names asked for.
	for _, s := range []string{"/load -q unloaded.tf", "/load -q other.tf", "/load -q lib.tf", "/load -q ./c.tf"} {
		if out := run(s, perm.Console); strings.Contains(out, "not loaded") || strings.Contains(out, "b ran") || strings.Contains(out, "bundled c") {
			t.Errorf("%s: %q", s, out)
		}
	}
	// Lanes: untrusted code gets nothing, and higher code nothing of a lower
	// lane's package.
	for _, c := range []perm.Channel{perm.Download, perm.AdminFile} {
		if found("/load -q c.tf", c, "bundled c") {
			t.Errorf("channel %v found the user's package", c)
		}
	}
	if err := os.WriteFile("c.tf", []byte("/echo disk c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !found("/load -q c.tf", perm.Console, "disk c") {
		t.Error("the disk did not win")
	}
}
