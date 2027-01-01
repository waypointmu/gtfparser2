// The library is for any application that embeds the engine: it needs no other
// library.
package gtflibtest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

var loads = regexp.MustCompile(`/(?:load|require)(?:once)?(?: +-[a-z]+)* +([A-Za-z0-9_-]+\.tf)`)

func TestLibraryLoadsOnlyItsOwnFiles(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(libDir, "*.tf"))
	if err != nil || len(files) == 0 {
		t.Fatal("no library files", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if m := loads.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, ";") &&
				!slices.Contains(files, filepath.Join(libDir, m[1])) {
				t.Errorf("%s:%d: loads %s, which is not in the library", filepath.Base(file), i+1, m[1])
			}
		}
	}
}

// Alone, in a host of any platform that supplies nothing else, it loads without
// a word.
func TestLibraryAlone(t *testing.T) {
	for _, kind := range []string{"", "terminal", "desktop", "web", "mobile"} {
		t.Chdir(t.TempDir())
		h := &host{}
		e := engine.New(h, engine.WithLibDirs(libDir), engine.WithPlatform(engine.Platform{Kind: kind}))
		e.Run("/load -q -lib gtflib stdlib.tf", admin)
		e.RunDue()
		complaints(t, kind, h.shown)
	}
}
