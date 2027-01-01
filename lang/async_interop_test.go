package lang

import (
	"errors"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type pendingResult struct {
	done      func(any, error)
	cancelled bool
}

func (p *pendingResult) Wait(done func(any, error)) { p.done = done }
func (p *pendingResult) Cancel()                    { p.cancelled = true }

func step(in *Interp) {
	for _, pid := range in.Due() {
		in.StartProcess(pid, func(bool) {})
	}
}

// ASYNC-02, PROP-51: /await waits for another language's call and eval.
func TestASYNCInterop(t *testing.T) {
	in, h, r := newInterop(t)
	var p pendingResult
	r.eval = func(*InteropContext, string) (any, error) { return &p, nil }
	in.Exec(`/def m = /await r := op_eval('lua', 'x')%; /test echo(strcat(map_get(r,'ok'), ' ', map_get(r,'result')))`)
	in.Exec(`/def c = /await r := op_call('m#echo', 'hi')%; /test echo(strcat(map_get(r,'ok'), ' ', json_encode(map_get(r,'result'))))`)
	in.StartExec("/m", "", func(Value) {})
	if p.done == nil {
		t.Fatalf("not waiting: %q", h.out)
	}
	p.done("later", nil)
	step(in)
	in.StartExec("/c", "", func(Value) {})
	step(in)
	in.StartExec("/m", "", func(Value) {})
	p.done(nil, errors.New("bad"))
	step(in)
	got := strings.Join(h.out, "\n")
	if want := "1 later\n1 [\"hi\"]\n0 bad"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Stopping the wait gives the promise up.
	in.StartExec("/m", "", func(Value) {})
	in.CancelAll()
	if !p.cancelled {
		t.Error("not cancelled")
	}
}

// PROP-21: guest errors and refusals are caught.
func TestPROP21Interop(t *testing.T) {
	in, h, r := newInterop(t)
	r.eval = func(*InteropContext, string) (any, error) { return nil, errors.New("guest broke") }
	in.Define("m", `/try %; /interop lua x%; /catch e %; /test echo(map_get(e,'kind')) %; /test echo(map_get(e,'message')) %; /endtry`)
	in.Define("f", `/try %; /test interop('lua', 'x')%; /catch e %; /test echo(map_get(e,'kind')) %; /endtry`)
	in.Exec("/m")
	in.Exec("/f")
	sys := in.Policy.Enter(perm.Source{Channel: perm.Builtin})
	if err := in.Policy.Deny(sys, "user", "script.lua"); err != nil {
		t.Fatal(err)
	}
	in.Exec("/m")
	in.Exec("/f")
	got := h.out
	if len(got) != 6 || got[0] != "expression" || !strings.Contains(got[1], "guest broke") || got[2] != "expression" ||
		got[3] != "permission" || got[5] != "permission" {
		t.Errorf("got %q", got)
	}
}

// PROP-34: another language emits through its context.
func TestPROP34Interop(t *testing.T) {
	in, h, r := newInterop(t)
	var n int
	r.eval = func(c *InteropContext, _ string) (any, error) {
		var err error
		n, err = c.Emit("hp", map[string]any{"v": 3})
		return nil, err
	}
	in.Exec(`/def -h'user:hp' x = /test echo(strcat(event_lane(), ' ', map_get(event_data(),'v')))`)
	in.Exec("/interop lua x")
	if n != 1 || strings.Join(h.out, "\n") != "user 3" {
		t.Errorf("n=%d %q", n, h.out)
	}
}
