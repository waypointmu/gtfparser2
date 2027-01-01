// Loading in a real host: it has commands of its own under the library's
// names, and says whatever the engine reports.
package gtflibtest

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

var entries = []string{"stdlib.tf"}

// The files a script may load by name afterwards.
var byName = []string{"textutil.tf", "grep.tf", "tintin.tf", "kbregion.tf", "charset.tf", "alias.tf"}

// names lists every macro the library makes.
func names(t *testing.T) []string {
	e, h, _ := start(t, byName...)
	h.shown = nil
	e.Run(`/test echo(list_join(names("macro"), " "))`, typed)
	all := strings.Fields(strings.Join(h.shown, " "))
	if len(all) < 200 {
		t.Fatalf("macros: %d", len(all))
	}
	return all
}

// Loading says nothing, whatever the host's commands are called, and the
// person's own CONFLICT and REDEF hooks work afterwards.
func TestLoadingIsSilent(t *testing.T) {
	taken := names(t)
	for _, entry := range entries {
		for _, load := range []string{"/load -q ", "/load -q -lib gtflib "} {
			t.Run(entry+load, func(t *testing.T) {
				t.Chdir(t.TempDir())
				h := &host{}
				e := engine.New(h, engine.WithLibDirs(libDir))
				for _, name := range taken {
					if !strings.HasPrefix(name, "~") && !strings.HasPrefix(name, "gtf_") {
						e.RegisterCommand(name, func(*engine.Engine, string) engine.Value { return engine.Value{} })
					}
				}
				e.Run(load+filepath.Join(libDir, entry), admin)
				for _, m := range byName {
					e.Run("/require -q "+m, admin)
				}
				e.RunDue()
				complaints(t, "loading", h.shown)

				e.RegisterCommand("zzcmd", func(*engine.Engine, string) engine.Value { return engine.Value{} })
				h.shown = nil
				e.Type("/def zzcmd = /:")
				if !slices.ContainsFunc(h.shown, func(l string) bool { return strings.Contains(l, "conflicts") }) {
					t.Errorf("no warning for a person's own definition: %q", h.shown)
				}
				h.shown = nil
				e.Type("/def -hCONFLICT mine = /echo mine")
				e.Run("/undef zzcmd", typed)
				e.Type("/def zzcmd = /echo")
				if !slices.Contains(h.shown, "mine") {
					t.Errorf("the person's hook: %q", h.shown)
				}
			})
		}
	}
}

// The commands tf offers without being asked are there after loading.
func TestCommandsAreThere(t *testing.T) {
	for _, entry := range entries {
		t.Run(entry, func(t *testing.T) {
			t.Chdir(t.TempDir())
			e := engine.New(&host{}, engine.WithLibDirs(libDir))
			e.Run("/load -q -lib gtflib "+filepath.Join(libDir, entry), admin)
			e.RunDue()
			for _, name := range strings.Fields("alias unalias purgealias tick tickon tickoff ticksize tickset " +
				"mark map path revert unpath unmark savepath dopath speedwalk edmac edvar edworld reedit getline name " +
				"pcmd pfxon pfxoff qdef qfile qtf qworld qmud watch unwatch tr at relog " +
				"getfile putfile trig nohilite nogag paste cat push pop " +
				"car unique textencode clock for toggle world retry psh complete") {
				if _, ok := e.Definition(name); !ok {
					t.Errorf("no /%s", name)
				}
			}
		})
	}
}

// STA: the library leaves the padding of the status line as the engine has it.
func TestStatusPadding(t *testing.T) {
	e, _, _ := start(t)
	if got := e.Var("status_pad"); got != "_" {
		t.Errorf("status_pad: %q", got)
	}
}

// Each file is quiet on its own, as a person loads or requires it, whatever
// the host's commands are called.
func TestEachFileIsSilent(t *testing.T) {
	taken := names(t)
	files, err := filepath.Glob(filepath.Join(libDir, "*.tf"))
	if err != nil || len(files) < 40 {
		t.Fatal(len(files), err)
	}
	for _, load := range []string{"/load -q ", "/require -q "} {
		for _, file := range files {
			if filepath.Base(file) == "savehist.tf" {
				continue // it only says it was removed
			}
			t.Chdir(t.TempDir())
			h := &host{}
			e := engine.New(h, engine.WithLibDirs(libDir))
			for _, name := range taken {
				if !strings.HasPrefix(name, "~") && !strings.HasPrefix(name, "gtf_") {
					e.RegisterCommand(name, func(*engine.Engine, string) engine.Value { return engine.Value{} })
				}
			}
			e.Run(load+file, typed)
			e.RunDue()
			complaints(t, load+filepath.Base(file), h.shown)
		}
	}
}
