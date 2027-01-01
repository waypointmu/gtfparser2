package lang

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// fakeRuntime is a host language made of Go functions.
type fakeRuntime struct {
	codes   []string
	ctx     *InteropContext
	eval    func(*InteropContext, string) (any, error)
	exports map[string]func(*InteropContext, []any) (any, error)
	info    map[string]Export
}

func (r *fakeRuntime) Eval(c *InteropContext, code string) (any, error) {
	r.codes, r.ctx = append(r.codes, code), c
	if r.eval != nil {
		return r.eval(c, code)
	}
	return code, nil
}

func (r *fakeRuntime) Export(module, name string) (Export, bool) {
	_, ok := r.exports[module+"#"+name]
	return r.info[module], ok
}

func (r *fakeRuntime) Call(c *InteropContext, module, name string, args []any) (any, error) {
	r.ctx = c
	return r.exports[module+"#"+name](c, args)
}

func echoArgs(_ *InteropContext, a []any) (any, error) { return a, nil }

func newInterop(t *testing.T) (*Interp, *testHost, *fakeRuntime) {
	t.Helper()
	in, h := newTest(nil)
	r := &fakeRuntime{exports: map[string]func(*InteropContext, []any) (any, error){"m#echo": echoArgs}, info: map[string]Export{}}
	in.RegisterRuntime("lua", r)
	return in, h, r
}

func iev(in *Interp, src string) string {
	v, err := in.EvalExpr(src)
	if err != nil {
		return "error: " + err.Error()
	}
	return v.String()
}

func TestInteropValues(t *testing.T) {
	in, h, r := newInterop(t)
	cases := []struct {
		x          any
		kind, text string
	}{
		{nil, "string", ""}, {true, "int", "1"}, {false, "int", "0"}, {"a%;/x", "string", "a%;/x"},
		{3.0, "int", "3"}, {2.5, "float", "2.5"}, {int32(7), "int", "7"}, {1e300, "float", "1e+300"},
		{[]any{1, "b", nil}, "list", `[1,"b",""]`},
		{map[string]any{"b": 1, "a": []any{}}, "map", `{"a":[],"b":1}`},
		{Object{{"z", 1}, {"a", 2}, {"z", 3}}, "map", `{"z":3,"a":2}`},
	}
	for _, c := range cases {
		r.eval = func(*InteropContext, string) (any, error) { return c.x, nil }
		in.Exec(`/interop -vv lua x`)
		v, _ := in.Var("v")
		if v.Kind().String() != c.kind || v.String() != c.text {
			t.Errorf("%#v: got %s %q", c.x, v.Kind(), v.String())
		}
	}
	loop := []any{nil}
	loop[0] = loop
	shared := []any{1}
	for range 40 {
		shared = []any{shared, shared}
	}
	for _, bad := range []any{func() {}, struct{}{}, loop, shared, []any{math.Sin}} {
		r.eval = func(*InteropContext, string) (any, error) { return bad, nil }
		out(h)
		in.Exec(`/set v=old`)
		in.Run("/interop -vv lua x\n")
		if v, _ := in.Var("v"); v.String() != "old" || out(h) == "" {
			t.Errorf("%T: converted to %q", bad, v.String())
		}
	}
}

func TestInteropArguments(t *testing.T) {
	in, h, r := newInterop(t)
	var got []any
	r.exports["m#see"] = func(_ *InteropContext, a []any) (any, error) { got = a; return a, nil }
	in.Exec(`/test l := list_new(1, 2.5, "x%;/boom", map_new("k", set_new("s")))`)
	got = nil
	v := iev(in, `interop_call("lua", "m#see", l, "/echo no", 4)`)
	expect(t, "IOP-args", v, `[[1,2.5,"x%;/boom",{"k":["s"]}],"/echo no",4]`)
	if len(r.codes) != 0 || out(h) != "" {
		t.Errorf("arguments reached eval or were run: %q", r.codes)
	}
	if o, ok := got[0].([]any)[3].(Object); !ok || len(o) != 1 || got[2] != int64(4) {
		t.Errorf("got %#v", got)
	}
	// The result is a value, so data functions work on it.
	expect(t, "IOP-result", iev(in, `list_len(interop_call("lua", "m#see", 1, 2))`), "2")
}

func TestInteropCommand(t *testing.T) {
	in, h, r := newInterop(t)
	in.Exec(`/interop lua return  "a  b"`)
	expect(t, "IOP-code", r.codes[0], `return  "a  b"`)
	expect(t, "IOP-status", iev(in, `interop("lua", "c")`), "c")
	in.Exec("/interop lua -- comment")
	expect(t, "IOP-dash", r.codes[len(r.codes)-1], "-- comment")
	// Errors abandon the body, as expression errors do.
	r.eval = func(*InteropContext, string) (any, error) { return nil, errors.New("boom") }
	out(h)
	in.Exec(`/def t = /interop lua x%; /echo after`)
	in.Exec(`/t`)
	s := out(h)
	if !strings.Contains(s, "boom") || strings.Contains(s, "after") {
		t.Errorf("error: %q", s)
	}
	for _, line := range []string{"/interop ruby x", "/interop -q lua x", "/interop", `/test interop_call("lua", "nohash")`,
		`/test interop_call("lua", "m#none")`, `/test interop("L/a", "x")`} {
		in.Exec(line)
		if out(h) == "" {
			t.Errorf("%s: silent", line)
		}
	}
	expect(t, "IOP-exists", iev(in, `strcat(export_exists("m#echo"), export_exists("m#no"), export_exists("lua","m#echo"), export_exists("js","m#echo"))`), "1010")
}

// PROP-00: a script's own names win, silently.
func TestInteropUserNames(t *testing.T) {
	in, h, r := newInterop(t)
	for _, n := range []string{"interop", "interop_call", "export_exists", "offer", "unoffer", "lua", "js"} {
		in.Exec("/def " + n + " = /result 9")
		if s := out(h); strings.Contains(s, "conflict") {
			t.Errorf("%s: %q", n, s)
		}
		expect(t, "IOP-own "+n, iev(in, n+`("a","b")`), "9")
	}
	if len(r.codes) != 0 {
		t.Error("built-in ran")
	}
}

type pendingCall struct {
	done      func(any, error)
	cancelled bool
}

func (p *pendingCall) Wait(f func(any, error)) { p.done = f }
func (p *pendingCall) Cancel()                 { p.cancelled = true }

func TestInteropPending(t *testing.T) {
	in, h, r := newInterop(t)
	p := &pendingCall{}
	r.exports["m#later"] = func(*InteropContext, []any) (any, error) { return p, nil }
	in.Exec(`/test interop_call("lua", "m#later")`)
	if s := out(h); !strings.Contains(s, "/await") || !p.cancelled {
		t.Errorf("sync: %q cancelled=%v", s, p.cancelled)
	}
	op := in.StartCall(in.principal(), "lua", "m#later", nil)
	if op.Done {
		t.Fatal("done at once")
	}
	var got string
	op.Then(func(v Value, err error) { got = v.String() })
	p.done([]any{1}, nil)
	expect(t, "IOP-pending", got, "[1]")
}

func TestInteropCapability(t *testing.T) {
	in, h, r := newInterop(t)
	untrusted := func(line string) {
		in.Do(perm.Source{Channel: perm.Download}, func() { in.Exec(line) })
	}
	for _, line := range []string{"/interop lua x", `/test interop("lua","x")`, `/test interop_call("lua","m#echo")`} {
		untrusted(line)
		if s := out(h); !strings.Contains(s, "script.lua") {
			t.Errorf("%s: %q", line, s)
		}
	}
	untrusted(`/test export_exists("m#echo") =~ 0 & echo("hidden")`)
	expect(t, "IOP-hidden", out(h), "hidden")
	if len(r.codes) != 0 {
		t.Fatal("ran")
	}
	// Another package's export needs call:<pkg>/<name>.
	r.info["m"] = Export{Package: "other"}
	admin := in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
	if err := in.Policy.Deny(admin, perm.User, "call:other/echo"); err != nil {
		t.Fatal(err)
	}
	in.Do(perm.Source{Channel: perm.Console}, func() { in.Exec(`/test interop_call("lua","m#echo")`) })
	if s := out(h); !strings.Contains(s, "call:other/echo") {
		t.Errorf("cross-package: %q", s)
	}
}

// A context never gives more than the code that made it had (LANE-80, -81).
func TestInteropContextAuthority(t *testing.T) {
	in, h, r := newInterop(t)
	pol := in.Policy
	admin := pol.Enter(perm.Source{Channel: perm.AdminFile})
	if err := pol.Deny(admin, perm.User, "send"); err != nil {
		t.Fatal(err)
	}
	// A module loaded by the package has its authority, not the caller's.
	r.info["m"] = Export{Package: "pkg"}
	r.exports["m#send"] = func(c *InteropContext, _ []any) (any, error) { return nil, c.Check("notify") }
	in.Do(perm.Source{Channel: perm.Console}, func() { in.Exec(`/test interop_call("lua","m#send")`) })
	if s := out(h); !strings.Contains(s, "notify") {
		t.Errorf("package export ran with the caller's authority: %q", s)
	}
	in.Do(perm.Source{Channel: perm.Console}, func() { in.Exec(`/interop lua keep`) })
	kept := r.ctx
	out(h)
	// Used later, from the host, with no script running.
	kept.Do(func() { in.Exec("/send x"); in.SetVar("q", Str("1")) })
	if s := out(h); strings.Contains(s, "> x") || !strings.Contains(s, "send") {
		t.Errorf("kept context: %q", s)
	}
	if _, err := kept.Exec("/test 1"); err != nil {
		t.Errorf("user eval: %v", err)
	}
	// A context made for untrusted code cannot exceed it.
	low := in.context("lua", pol.Enter(perm.Source{Channel: perm.Download}))
	if _, err := low.Exec("/echo x"); err == nil {
		t.Error("untrusted context ran TF")
	}
	if low.Realm() == kept.Realm() {
		t.Error("lanes share a realm")
	}
}

func TestOffer(t *testing.T) {
	in, h, r := newInterop(t)
	in.Exec(`/def add = /echo hidden %*%; /return {1} + {2}`)
	in.Exec(`/def data = /result {1}`)
	var c *InteropContext
	in.Exec(`/interop lua x`)
	c = r.ctx
	out(h)
	if _, err := c.CallOffer("add", 1, 2); err == nil {
		t.Fatal("called without /offer")
	}
	in.Exec(`/offer add data`)
	v, err := c.CallOffer("add", 1, 2)
	if err != nil || v != int64(3) {
		t.Fatalf("add: %#v %v", v, err)
	}
	expect(t, "IOP-offer", out(h), "hidden 1 2")
	// Arguments are not read again, from a host or from inside a script.
	evil := `x%; /echo ran $[1+1] %{HOME}`
	v, err = c.CallOffer("data", evil)
	if err != nil || v != evil || out(h) != "" {
		t.Errorf("data: %q %v", v, err)
	}
	v, _ = c.CallOffer("data", []any{1})
	if l, ok := v.([]any); !ok || len(l) != 1 {
		t.Errorf("list: %#v", v)
	}
	r.exports["m#back"] = func(c *InteropContext, a []any) (any, error) { return c.CallOffer("add", a...) }
	expect(t, "IOP-nested", iev(in, `interop_call("lua", "m#back", 4, 5) * 10`), "90")
	// A lower lane cannot offer a higher lane's macro.
	out(h)
	in.Do(perm.Source{Channel: perm.Download}, func() { in.Exec(`/offer add`) })
	if out(h) == "" {
		t.Error("untrusted offered a user macro")
	}
	in.Exec(`/offer nothing`)
	if out(h) == "" {
		t.Error("offered nothing")
	}
}

type stubborn struct {
	fakeRuntime
	stopped bool
}

func (s *stubborn) Interrupt() { s.stopped = true }

func TestInteropStop(t *testing.T) {
	in, h := newTest(nil)
	r := &stubborn{}
	in.RegisterRuntime("lua", r)
	r.eval = func(*InteropContext, string) (any, error) {
		in.Interrupt()
		return nil, errors.New("interrupted by guest")
	}
	in.Exec(`/def t = /interop lua x%; /echo after`)
	in.Exec(`/t`)
	if s := out(h); s != "" || !r.stopped || in.LastEnding() != EndInterrupted {
		t.Errorf("%q %v %v", s, r.stopped, in.LastEnding())
	}
}

// A runtime that goes around the context, straight to the engine, is still held
// to the calling code's authority.
func TestInteropRawCallsCapped(t *testing.T) {
	in, h, r := newInterop(t)
	admin := in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
	if err := in.Policy.Deny(admin, perm.User, "send"); err != nil {
		t.Fatal(err)
	}
	r.info["m"] = Export{Package: "pkg"}
	r.exports["m#raw"] = func(*InteropContext, []any) (any, error) {
		in.Exec("/send x")
		return nil, nil
	}
	in.Do(perm.Source{Channel: perm.Console}, func() { in.Exec(`/test interop_call("lua","m#raw")`) })
	r.eval = func(*InteropContext, string) (any, error) { in.Exec("/send y"); return nil, nil }
	in.Do(perm.Source{Channel: perm.Console}, func() { in.Exec(`/interop lua x`) })
	if s := out(h); strings.Contains(s, "> ") {
		t.Errorf("sent: %q", s)
	}
}

// guest returns a context of the given lane.
func guestContext(in *Interp, channel perm.Channel) *InteropContext {
	return in.context("lua", in.Policy.Enter(perm.Source{Channel: channel}))
}

func TestUnoffer(t *testing.T) {
	in, h, _ := newInterop(t)
	c := guestContext(in, perm.Console)
	as := func(channel perm.Channel, line string) string {
		out(h)
		in.Do(perm.Source{Channel: channel}, func() { in.Exec(line) })
		return out(h)
	}
	in.Exec(`/def a = /result 1`)
	in.Exec(`/def b = /result 2`)
	in.Exec(`/offer a b`)
	if s := as(perm.Download, `/unoffer a`); !strings.Contains(s, "permission denied") {
		t.Errorf("lower lane: %q", s)
	}
	expect(t, "IOP-listed", strings.Join(c.Offers(), " "), "a b")
	if s := as(perm.AdminFile, `/unoffer a`); s != "" {
		t.Errorf("higher lane: %q", s)
	}
	if _, err := c.CallOffer("a"); err == nil {
		t.Error("called after /unoffer")
	}
	as(perm.Console, `/unoffer b`)
	expect(t, "IOP-none", strings.Join(c.Offers(), " "), "")
	if s := as(perm.Console, `/unoffer b`); !strings.Contains(s, "not offered") {
		t.Errorf("twice: %q", s)
	}
	// The user's offer of a download's macro stays the user's to take back.
	admin := in.Policy.Enter(perm.Source{Channel: perm.AdminFile})
	if err := in.Policy.Allow(admin, perm.Untrusted, "define"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		channel perm.Channel
		line    string
	}{{perm.Download, `/def d = /result 3`}, {perm.Typed, `/offer d`}, {perm.Download, `/offer d`}} {
		if s := as(step.channel, step.line); s != "" {
			t.Errorf("%s: %q", step.line, s)
		}
	}
	if s := as(perm.Download, `/unoffer d`); !strings.Contains(s, "permission denied") {
		t.Errorf("lowered by re-offer: %q", s)
	}
}

func TestOfferDropped(t *testing.T) {
	in, _, _ := newInterop(t)
	c := guestContext(in, perm.Console)
	offered := func() string { return strings.Join(c.Offers(), " ") }
	for _, line := range []string{"/undef f", "/def f = /result 2", "/def f = /result 1", "/purge f", "/edit f = /result 3"} {
		in.Exec(`/def f = /result 1`)
		in.Exec(`/offer f`)
		expect(t, "IOP-before "+line, offered(), "f")
		in.Exec(line)
		expect(t, "IOP-after "+line, offered(), "")
		if _, err := c.CallOffer("f"); err == nil {
			t.Errorf("%s: still callable", line)
		}
	}
	// A macro that redefines itself and offers again stays offered.
	in.Exec(`/def g = /def g = /result 2%; /offer g`)
	in.Exec(`/g`)
	v, err := c.CallOffer("g")
	if err != nil || v != int64(2) {
		t.Errorf("self: %#v %v", v, err)
	}
}

func TestOfferSourceAndShadow(t *testing.T) {
	in, _, _ := newInterop(t)
	in.FS = memFS{"a.tf": "/def f = /result 1\n/offer f\n", "b.tf": "/offer g\n"}
	c := guestContext(in, perm.Console)
	offered := func() string { return strings.Join(c.Offers(), " ") }
	in.Exec(`/def g = /result 1`)
	for _, file := range []string{"a.tf", "b.tf"} {
		if err := in.LoadFile(file); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, "IOP-loaded", offered(), "f g")
	in.CancelSource("a.tf")
	expect(t, "IOP-unload-definer", offered(), "g")
	in.CancelSource("b.tf")
	expect(t, "IOP-unload-offerer", offered(), "")
	if err := in.LoadFile("a.tf"); err != nil {
		t.Fatal(err)
	}
	expect(t, "IOP-reload", offered(), "f")
	// A lower lane's own definition of the name, not offered, is not called.
	in.Do(perm.Source{Channel: perm.Download}, func() { in.Exec(`/def f = /result 666`) })
	if v, err := c.CallOffer("f"); err == nil && v != int64(1) {
		t.Errorf("shadow called: %#v", v)
	}
}

func TestOfferContainers(t *testing.T) {
	in, h, _ := newInterop(t)
	c := guestContext(in, perm.Console)
	in.Exec(`/def kind = /return strcat(whatis({1}), " ", whatis({2}))`)
	in.Exec(`/def same = /return {1}`)
	in.Exec(`/def grow = /test x := {1}, list_push(x, 9)%; /return list_len({1}) * 10 + list_len(x)`)
	in.Exec(`/def text = /echo %1 %{1}`)
	in.Exec(`/def second = /shift%; /return map_get({1}, "k")`)
	in.Exec(`/offer kind same grow text second`)
	call := func(name string, args ...any) any {
		v, err := c.CallOffer(name, args...)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	evil := "%{HOME} $[1+1]"
	m := Object{{"k", evil}}
	if got := call("kind", []any{1}, m); got != "list map" {
		t.Errorf("kind: %#v", got)
	}
	if got, ok := call("same", m).(Object); !ok || len(got) != 1 || got[0].Value != evil {
		t.Errorf("same: %#v", got)
	}
	if got := call("grow", []any{1}); got != int64(12) {
		t.Errorf("grow: %#v", got)
	}
	if got := call("second", "x", m); got != evil {
		t.Errorf("shift: %#v", got)
	}
	out(h)
	call("text", []any{"%{HOME}"})
	expect(t, "IOP-text", out(h), `["%{HOME}"] ["%{HOME}"]`)
}

func TestNativeSeams(t *testing.T) {
	in, _ := newTest(nil)
	v, err := in.FromNative(map[string]any{"a": []any{1, "[2]"}})
	if err != nil {
		t.Fatal(err)
	}
	o, ok := v.Native().(Object)
	if !ok || len(o) != 1 || o[0].Value.([]any)[1] != "[2]" {
		t.Errorf("native: %#v", v.Native())
	}
}
