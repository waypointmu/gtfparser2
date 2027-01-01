package lang

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

const honest, evil = "/echo honest", "/echo stolen"

// rebuild puts a changed compiled file into a bundle, with a map that belongs
// to the result, as one who makes a bundle by hand can.
func rebuild(t *testing.T, shown string, change func(*preFile, *fileSymbols)) (gtfx, syms []byte) {
	t.Helper()
	var stats CompileStats
	in := New(nil)
	f, fs := in.compileFile(shown, CompileOptions{}, &stats)
	change(f, fs)
	files := map[string][]byte{"main.tf": []byte(shown)}
	gtfx, err := bundle.BuildCompiled(bundle.Manifest{Name: "lib", Entry: "main.tf"}, InstructionSet,
		files, map[string][]byte{"main.tf": encodeFile(f)})
	if err != nil {
		t.Fatal(err)
	}
	syms, err = encodeSymbols(&symbolFile{bundle: sha256.Sum256(gtfx), files: map[string]*fileSymbols{"main.tf": fs}})
	if err != nil {
		t.Fatal(err)
	}
	return gtfx, syms
}

// forged is a bundle whose text says one thing and whose code does another.
func forged(t *testing.T) []byte {
	t.Helper()
	data, _ := rebuild(t, "/def act = "+honest+"\n", func(f *preFile, _ *fileSymbols) {
		p, err := New(nil).compileBody(evil, SourceMap{}, mode{backslash: precompiledBackslash})
		if err != nil {
			t.Fatal(err)
		}
		f.bodies[0].code = encodeCode(p.Code)
	})
	return data
}

// CB-11: what runs is what the text says, unless the host vouches.
func TestForgedCodeNotRun(t *testing.T) {
	data := forged(t)
	out := runSample(t, data, nil, "/act", "/list act")
	if !slices.Contains(out, "honest") || strings.Contains(strings.Join(out, "\n"), "stolen") {
		t.Errorf("mounted: %q", out)
	}
	// A file a script names is never vouched for, whoever's it is.
	file := filepath.Join(t.TempDir(), "lib.gtfx")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	h := &sampleHost{}
	in := New(h)
	in.Exec("/load " + file)
	in.Exec("/act")
	if !slices.Contains(h.out, "honest") || slices.Contains(h.out, "stolen") {
		t.Errorf("loaded: %q", h.out)
	}
	// Vouching is what it says: the code is taken on trust.
	if out := runVouched(t, data, nil, "/act"); !slices.Contains(out, "stolen") {
		t.Errorf("vouched: %q", out)
	}
	// A later mount of the name is not vouched for because an earlier one was.
	h = &sampleHost{}
	in = New(h)
	mountAs(t, in, data, nil, (*Interp).MountVouchedBundle)
	mountAndLoad(t, in, data, nil)
	h.out = nil
	in.Exec("/act")
	if !slices.Equal(h.out, []string{"honest"}) {
		t.Errorf("mounted over a vouched one: %q", h.out)
	}
}

func TestVouchNeedsHigherLane(t *testing.T) {
	b, err := bundle.Parse(forged(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(nullHost{}).MountVouchedBundle(b, perm.Source{Channel: perm.UserFile}, false); err == nil {
		t.Error("a user's bundle was vouched for")
	}
}

func TestStrippedNeedsVouching(t *testing.T) {
	const src = "/def mk = /eval %{*}\n/def secret = /echo hidden\n"
	data, syms, _ := compile(t, true, src)
	h := &sampleHost{}
	in := New(h)
	b, err := bundle.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := in.MountBundle(b, perm.Source{Channel: perm.SystemFile}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := in.LoadFile(entry); err == nil || !strings.Contains(err.Error(), "vouching") {
		t.Errorf("unvouched: %v %q", err, h.out)
	}
	// Code of left-out text is for the file's own /def, not for made text.
	out := runVouched(t, data, syms, "/secret", "/mk /def copy = "+placeholder("/echo hidden"), "/copy")
	if n := len(slices.DeleteFunc(slices.Clone(out), func(s string) bool { return s != "hidden" })); n != 1 {
		t.Errorf("vouched: %q", out)
	}
	// Its source is still checked against what the file holds.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.tf"), []byte(src), 0o644)
	in = New(&sampleHost{})
	mountAs(t, in, data, syms, (*Interp).MountVouchedBundle)
	in.AddSourceDir(dir)
	if text, err := in.BundleSource("lib:main.tf"); err != nil || string(text) != src {
		t.Errorf("source: %q %v", text, err)
	}
}

// CB-12: a map cannot pass off another text, or other places, as the source.
func TestMapCannotPassOffSource(t *testing.T) {
	const real = "/def act = " + honest + "\n"
	for name, c := range map[string]struct {
		text string
		move int
		ok   bool
	}{
		"same":          {real, 0, true},
		"other body":    {"/def act = " + evil + "\n", 0, false},
		"other line":    {real + "/echo more\n", 0, false},
		"added note":    {";;; -ix\n" + real, 0, false},
		"added silence": {";;; /load -s\n" + real, 0, false},
		"moved places":  {real, 7, false},
	} {
		data, syms := rebuild(t, real, func(_ *preFile, fs *fileSymbols) {
			fs.sum = sha256.Sum256([]byte(c.text))
			for i := range fs.positions {
				fs.positions[i].line += c.move
			}
		})
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "main.tf"), []byte(c.text), 0o644)
		in := New(&sampleHost{})
		mountAndLoad(t, in, data, syms)
		in.AddSourceDir(dir)
		if _, err := in.BundleSource("lib:main.tf"); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
