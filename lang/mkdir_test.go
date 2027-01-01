package lang

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// A host without a shell makes a directory, the owner's alone, and writes in it.
func TestFileMkdirNeedsNoShell(t *testing.T) {
	in, _ := newTest(memFS{})
	in.FS = vfs.Disk{}
	dir := filepath.Join(t.TempDir(), "a", "tf-hist")
	in.Exec("/test ok := file_mkdir('" + dir + "') & file_mkdir('" + dir + "')")
	if v, _ := in.Var("ok"); v.String() != "1" {
		t.Fatalf("file_mkdir gave %q", v.String())
	}
	if i, err := os.Stat(dir); err != nil || !i.IsDir() || i.Mode().Perm() != 0o700 {
		t.Fatalf("directory: %v %v", i, err)
	}
	in.Exec("/test fwrite('" + dir + "/l', 'x')")
	if _, err := os.Stat(dir + "/l"); err != nil {
		t.Error(err)
	}
}

func TestMemMakeDirRefusesFile(t *testing.T) {
	m := vfs.NewMem(map[string]string{"/f": "x"})
	if m.MakeDir("/f/d") == nil {
		t.Error("made a directory under a file")
	}
	if err := m.MakeDir("/d/e"); err != nil {
		t.Error(err)
	}
}
