package lang

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// A file is one file however it is reached, within a run too.
func TestLoadOnceThroughLinks(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(dir, "real")
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(real, 0o700))
	must(os.WriteFile(filepath.Join(real, "a.tf"), []byte("/echo - a\n"), 0o600))
	must(os.WriteFile(filepath.Join(real, "b.tf"), []byte("/echo - b\n"), 0o600))
	must(os.Symlink(real, filepath.Join(dir, "d")))
	must(os.Symlink("a.tf", filepath.Join(real, "alias.tf")))
	main := ""
	for _, name := range []string{"real/a.tf", "d/a.tf", "d/alias.tf", "real/alias.tf", "d/b.tf", "real/b.tf"} {
		main += "/load -q -o " + filepath.Join(dir, name) + "\n"
	}
	must(os.WriteFile(filepath.Join(dir, "main.tf"), []byte(main), 0o600))
	in, h := newTest(nil)
	in.FS = vfs.Disk{}
	in.Run("/load -q " + filepath.Join(dir, "main.tf"))
	if !slices.Equal(h.out, []string{"a", "b"}) {
		t.Errorf("shown %q", h.out)
	}
}
