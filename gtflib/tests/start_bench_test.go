package gtflibtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

func startDefs() string {
	var d strings.Builder
	for i := range 500 {
		fmt.Fprintf(&d, "/def m%d = /if ({1} =~ \"a\") /echo %%{1} $[%d + 1]%%; /else /echo %%*%%; /endif\n", i, i)
	}
	return d.String()
}

// The time to start an engine, load the library and, for the second, 500
// definitions from a file.
func benchStart(b *testing.B, defs bool) {
	lib, _ := filepath.Abs("..")
	b.Chdir(b.TempDir())
	d := filepath.Join(b.TempDir(), "defs.tf")
	if err := os.WriteFile(d, []byte(startDefs()), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		h := &host{}
		e := engine.New(h, engine.WithLibDirs(lib))
		e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
		if defs {
			e.Run("/load -q "+d, engine.Source{})
		}
		if len(h.shown) > 0 {
			b.Fatal(h.shown)
		}
	}
}

func BenchmarkStartLibraryDefs(b *testing.B) { benchStart(b, true) }
func BenchmarkStartLibrary(b *testing.B)     { benchStart(b, false) }
