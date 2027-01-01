package lang

// Load time of a library from its folder and from a bundle, and what compiling
// takes of it: the most that compiled code in a bundle could save.
//
//	go test ./lang -run x -bench Bundle -benchmem

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

func gtflibBundle(b *testing.B) (dir string, files map[string][]byte, data []byte) {
	dir, err := filepath.Abs("../gtflib")
	if err == nil {
		files, err = bundle.Collect(os.DirFS(dir))
	}
	if err == nil {
		data, err = bundle.Build(bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}, files)
	}
	if err != nil {
		b.Fatal(err)
	}
	return dir, files, data
}

func BenchmarkBundleLoadDisk(b *testing.B) {
	dir, _, _ := gtflibBundle(b)
	for b.Loop() {
		in := New(nullHost{})
		in.LibDirs = []string{dir}
		if err := in.LoadFile(filepath.Join(dir, "stdlib.tf")); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBundleLoadGtfx(b *testing.B) {
	_, _, data := gtflibBundle(b)
	path := filepath.Join(b.TempDir(), "gtflib.gtfx")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		in := New(nullHost{})
		if err := in.LoadFile(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBundleNewOnly(b *testing.B) {
	for b.Loop() {
		New(nullHost{})
	}
}

// Read the header and table, unpack and check every file.
func BenchmarkBundleUnpack(b *testing.B) {
	_, _, data := gtflibBundle(b)
	for b.Loop() {
		x, err := bundle.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		for _, f := range x.Files() {
			if _, err := x.Source(f.Path); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// Split into lines and compile, running nothing.
func BenchmarkBundleCompile(b *testing.B) {
	_, files, _ := gtflibBundle(b)
	in := New(nullHost{})
	in.entryWho = in.Policy.Enter(perm.Source{Channel: perm.UserFile})
	lines := 0
	for b.Loop() {
		lines = 0
		for name, text := range files {
			r := newLineReader(&Source{Name: name}, string(text), func(int, string) {})
			for {
				l, _, ok := r.read()
				if !ok {
					break
				}
				if _, err := in.compileBody(l.text, l.smap, in.mode(true)); err != nil {
					b.Fatal(err)
				}
				lines++
			}
		}
	}
	b.ReportMetric(float64(lines), "lines")
}
