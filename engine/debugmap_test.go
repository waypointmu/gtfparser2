package engine_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// The debugger points at lines of the file a macro was loaded from, whatever
// the compiler merged: run these with -tags nofuse too.

const mapScript = `; line 1
/def go = \
  /let n=0%; \
  /while (n < 2) \
    /test ++n%; \
    /if (n == 2) \
      /echo two%; \
    /endif%; \
  /done%; \
  /(n := n + 10)%; \
  /for i 1 2 \
    /test n += i%%; \
    /test n += 100%; \
  /eval \
    /test n += 1000%%; \
    /echo end %%{n}
`

type stop struct {
	line int
	n    string // the local n of the innermost frame that has it
}

// debugRun loads mapScript, from a loose file or a bundle, breaks at the lines
// and runs /go, going on each time as mode says.
// how is "file", "bundle", "compiled" (with the sources in a folder) or "map"
// (compiled, without them).
func debugRun(t *testing.T, how string, lines []int, mode engine.StepMode) []stop {
	t.Helper()
	lib, err := filepath.Abs("../gtflib")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	h := &bundleHost{}
	e := engine.New(h, engine.WithLibDirs(lib))
	src := engine.Source{Channel: perm.Console}
	e.Run("/load -q "+filepath.Join(lib, "stdlib.tf"), engine.Source{})
	file, load := "dbgmap.tf", "dbgmap.tf"
	switch how {
	case "file":
		os.WriteFile(load, []byte(mapScript), 0o644)
	case "bundle":
		file, load = "lib:main.tf", "lib.gtfx"
		os.WriteFile(load, build(t, "lib", map[string]string{"main.tf": mapScript}), 0o644)
	default:
		file, load = "lib:main.tf", "lib.gtfx"
		data, syms, _, err := lang.Compile(bundle.Manifest{Name: "lib", Entry: "main.tf"},
			map[string][]byte{"main.tf": []byte(mapScript)}, lang.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(load, data, 0o644)
		os.WriteFile(load+".map", syms, 0o644)
		if how == "compiled" {
			os.Mkdir("src", 0o755)
			os.WriteFile("src/main.tf", []byte(mapScript), 0o644)
		}
	}
	e.Run("/load -q "+load, src)
	var stops []stop
	var d *engine.Debugger
	d, err = e.AttachDebugger(engine.Viewer{}, engine.DebugHooks{})
	if err != nil {
		t.Fatal(err)
	}
	if how == "compiled" {
		d.AddSourceDir("src")
	}
	if text, err := d.SourceText(file); how == "map" {
		if err == nil {
			t.Fatal("a source without sources")
		}
		if at, err := d.Statements(file); err != nil || len(at) == 0 {
			t.Fatalf("statements: %v %v", at, err)
		}
	} else if err != nil || text != mapScript {
		t.Fatalf("source of %s: %v\n%s", file, err, text)
	}
	for _, l := range lines {
		b, err := d.SetBreakpoint(engine.Breakpoint{Kind: engine.BreakLine, File: file, Line: l})
		if err != nil {
			t.Fatal(err)
		}
		file = b.File
	}
	if _, err := e.Submit(engine.Work{Input: &engine.Input{Text: "/go"}}); err != nil {
		t.Fatal(err)
	}
	for e.Pump(engine.Slice{}) == engine.PumpPaused {
		if len(stops) > 200 {
			t.Fatal("does not end")
		}
		frames := d.Frames()
		s := stop{line: frames[0].Line}
		if !strings.HasSuffix(frames[0].File, "dbgmap.tf") && frames[0].File != "lib:main.tf" {
			// Code of the library, which /for steps into.
			s = stop{}
		}
		for i := range frames {
			scopes, err := d.Scopes(i)
			if err != nil {
				t.Fatal(err)
			}
			for _, sc := range scopes {
				for _, v := range sc.Vars {
					if v.Name == "n" && sc.Kind == "tf-locals" && s.n == "" {
						s.n = v.Value
					}
				}
			}
			if s.n != "" {
				break
			}
		}
		stops = append(stops, s)
		if err := d.Resume(mode); err != nil {
			t.Fatal(err)
		}
	}
	if out := h.take(); !strings.HasSuffix(out, "two\nend 1215") {
		t.Errorf("output %q", out)
	}
	return stops
}

func lines(stops []stop) (out []string) {
	for _, s := range stops {
		if s.line != 0 {
			out = append(out, fmt.Sprintf("%d:%s", s.line, s.n))
		}
	}
	return out
}

func TestDebuggerLinesAfterOptimisation(t *testing.T) {
	for _, name := range []string{"file", "bundle", "compiled", "map"} {
		t.Run(name+"/breakpoints", func(t *testing.T) {
			got := lines(debugRun(t, name, []int{5, 7, 10, 12, 13, 15, 16}, engine.Continue))
			want := []string{"5:0", "5:1", "7:2", "10:2", "12:12", "13:13", "12:113", "13:115", "15:215", "16:1215"}
			if !slices.Equal(got, want) {
				t.Errorf("stops %q\n want %q", got, want)
			}
		})
		for mode, want := range map[engine.StepMode][]string{
			engine.StepInto: {"4:0", "5:0", "6:1", "4:1", "5:1", "6:2", "7:2", "4:2", "10:2", "11:12",
				"12:12", "13:13", "12:113", "13:115", "14:215", "15:215", "16:1215"},
			engine.StepOver: {"4:0", "5:0", "6:1", "4:1", "5:1", "6:2", "7:2", "4:2", "10:2", "11:12", "14:215"},
		} {
			t.Run(fmt.Sprintf("%s/step%d", name, mode), func(t *testing.T) {
				got := lines(debugRun(t, name, []int{4}, mode))
				if !slices.Equal(got, want) {
					t.Errorf("stops %q\n want %q", got, want)
				}
			})
		}
	}
}
