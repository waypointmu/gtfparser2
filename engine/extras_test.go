package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type extrasHost struct{ out []string }

func (h *extrasHost) Echo(s string)         { h.out = append(h.out, s) }
func (h *extrasHost) Send(_, s string) bool { h.out = append(h.out, "> "+s); return true }
func (h *extrasHost) Warn(s string)         { h.out = append(h.out, s) }
func (h *extrasHost) take() (s string)      { s, h.out = strings.Join(h.out, "\n"), nil; return s }

func TestExtrasThroughEngine(t *testing.T) {
	h := &extrasHost{}
	e := engine.New(h, engine.WithPlatform(engine.Platform{Kind: "desktop", OS: "darwin"}))
	if e.Var("gtf_os") != "darwin" || e.Var("gtf_platform") != "desktop" {
		t.Error("platform")
	}
	e.SetPlatform(engine.Platform{Kind: "mobile"})
	if e.Var("gtf_platform") != "mobile" {
		t.Error("platform not changed")
	}

	path := filepath.Join(t.TempDir(), "p.tf")
	os.WriteFile(path, []byte("/def p = /let l=%; /test tfread(l)%; /echo read %l\n"), 0o600)
	if err := e.LoadFile(path, engine.Source{}); err != nil {
		t.Fatal(err)
	}
	// Typed directly, and queued as a host with a single thread does.
	e.Type("/p")
	if e.Reading() != 1 {
		t.Fatal(h.take())
	}
	e.Type("one")
	if got := h.take(); got != "read one" {
		t.Errorf("got %q", got)
	}
	for _, line := range []string{"/p", "two"} {
		if _, err := e.Submit(engine.Work{Input: &engine.Input{Text: line}, Source: engine.Typed}); err != nil {
			t.Fatal(err)
		}
		e.Pump(engine.Slice{})
	}
	if got := h.take(); got != "read two" || e.Reading() != 0 {
		t.Errorf("got %q", got)
	}
	e.Type("/p")
	if e.StopAll() == 0 || e.Reading() != 0 {
		t.Error("StopAll leaves the read")
	}
	h.take()

	r, err := e.Unload(path, engine.Typed)
	if err != nil || r.Macros != 1 {
		t.Error(r, err)
	}
}

// Names are shared by every lane: server text may not give one.
func TestAliasNotFromBelowUser(t *testing.T) {
	h := &extrasHost{}
	e := engine.New(h, engine.WithPlatform(engine.Platform{OS: "linux"}))
	for _, script := range []string{`/test var_alias("x_os", "gtf_os")`, `/test hook_alias("X_DONE", "GTF_BOOT_DONE")`} {
		e.Run(script, engine.Source{Channel: perm.Server})
		if got := h.take(); !strings.Contains(got, "not allowed") {
			t.Errorf("%s: %q", script, got)
		}
	}
	if v := e.Var("x_os"); v != "" {
		t.Errorf("x_os is %q", v)
	}
}
