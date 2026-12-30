//go:build unix

package perm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLANE20_LANE21_RealFiles(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "a.rc")
	if err := os.WriteFile(f, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	pol := New()
	pol.FS = OS{}
	l, err := pol.Load(LoadRequest{Channel: UserFile, Path: f})
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f, []byte("new"), 0o600)
	if string(l.Data) != "old" {
		t.Error("content changed after check")
	}
	if os.Geteuid() != 0 {
		_, err = pol.Load(LoadRequest{Channel: AdminFile, Path: f})
		no(t, err)
	}
}
