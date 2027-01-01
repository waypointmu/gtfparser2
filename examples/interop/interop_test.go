package interop

import (
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type host struct{ out []string }

func (h *host) Echo(s string)         { h.out = append(h.out, s) }
func (h *host) Send(_, s string) bool { h.out = append(h.out, "> "+s); return true }
func (h *host) take() string          { s := strings.Join(h.out, "\n"); h.out = nil; return s }

func setup(t *testing.T) (*engine.Engine, *host, *Lua, *JS) {
	h := &host{}
	e := engine.New(h)
	l, j := NewLua(), NewJS()
	t.Cleanup(func() { l.Close(); j.Close() })
	e.RegisterRuntime("lua", l)
	e.RegisterRuntime("js", j)
	return e, h, l, j
}

func run(e *engine.Engine, line string) { e.Exec(line, engine.Typed) }

func check(t *testing.T, e *engine.Engine, h *host, line, want string) {
	t.Helper()
	h.take()
	run(e, line)
	if got := h.take(); got != want {
		t.Errorf("%s\n got: %q\nwant: %q", line, got, want)
	}
}

func fails(t *testing.T, e *engine.Engine, h *host, line, part string) {
	t.Helper()
	h.take()
	run(e, line)
	if got := h.take(); !strings.Contains(got, part) {
		t.Errorf("%s\n got: %q\nwant it to contain %q", line, got, part)
	}
}

func TestValues(t *testing.T) {
	e, h, _, _ := setup(t)
	for _, lang := range []struct{ name, data, id string }{
		{"lua", `return {a={1,2.5,true,false,"s"}, b={}}`, `tf.export("m","id",function(x) return x end)`},
		{"js", `({a:[1,2.5,true,false,"s",null], b:[]})`, `tf.export("m","id",x => x)`},
	} {
		run(e, "/interop -vv "+lang.name+" "+lang.data)
		want := `{"a":[1,2.5,1,0,"s"],"b":[]}`
		if lang.name == "js" {
			want = `{"a":[1,2.5,1,0,"s",""],"b":[]}`
		}
		check(t, e, h, `/test echo(strcat(v))`, want)
		check(t, e, h, `/test echo(strcat(map_get(v,"a")))`, want[5:strings.Index(want, `,"b"`)])
		run(e, "/interop "+lang.name+" "+lang.id)
		check(t, e, h, `/test echo(strcat(interop_call("`+lang.name+`", "m#id", v)))`, want)
		run(e, `/test x := "'); print('pwned'); (' ]] \" %{HOME}"`)
		check(t, e, h, `/test echo(interop_call("`+lang.name+`", "m#id", x) =~ x)`, "1")
		check(t, e, h, `/test echo(export_exists("`+lang.name+`", "m#id"))`, "1")
	}
	fails(t, e, h, `/interop lua return print`, "function")
	fails(t, e, h, `/interop lua local t={}; t.t=t; return t`, "cycle")
	fails(t, e, h, `/interop js (function(){})`, "function")
	fails(t, e, h, `/interop js var o={}; o.o=o; o`, "cycle")
	fails(t, e, h, `/interop lua error("kaput")`, "kaput")
	fails(t, e, h, `/interop js throw new Error("kaput")`, "kaput")
	check(t, e, h, `/test echo(strcat(interop("js", "({'__proto__': 1})")))`, "{}")
	run(e, `/test m := map_new("__proto__", 1)`)
	run(e, `/interop js tf.export("m","keys",x => Object.keys(x))`)
	check(t, e, h, `/test echo(strcat(interop_call("js", "m#keys", m)))`, `["__proto__"]`)
}

func TestOfferAndPrint(t *testing.T) {
	e, h, _, _ := setup(t)
	run(e, `/def greet = /return strcat("hi ", {1})`)
	fails(t, e, h, `/interop lua return tf.call("greet", "x")`, "not offered")
	run(e, `/offer greet`)
	check(t, e, h, `/interop lua print(tf.call("greet", "Bob"))`, "hi Bob")
	check(t, e, h, `/interop js print(tf.call("greet", "Ann"))`, "hi Ann")
	check(t, e, h, `/interop lua tf.exec("/send north")`, "> north")
	run(e, `/def tally = /return strcat(whatis({1}), list_len({1}), whatis({2}), map_get({2}, "k"))`)
	run(e, `/offer tally`)
	check(t, e, h, `/interop lua print(tf.call("tally", {1,2}, {k="%{HOME}"}))`, "list2map%{HOME}")
	check(t, e, h, `/interop js print(tf.call("tally", [1,2], {k:"$[1]"}))`, "list2map$[1]")
	check(t, e, h, `/interop lua print(table.concat(tf.offers(), ","))`, "greet,tally")
	check(t, e, h, `/interop js print(tf.offers().join())`, "greet,tally")
	run(e, `/unoffer greet`)
	check(t, e, h, `/interop js print(tf.offers().join())`, "tally")
	fails(t, e, h, `/interop lua return tf.call("greet", "x")`, "not offered")
}

// What untrusted code plants does not run with the user's authority.
func TestRealms(t *testing.T) {
	e, h, _, _ := setup(t)
	admin := e.Policy().Enter(perm.Source{Channel: perm.AdminFile})
	if err := e.Policy().Allow(admin, perm.Untrusted, "script.lua"); err != nil {
		t.Fatal(err)
	}
	download := engine.Source{Channel: perm.Download}
	e.Exec(`/interop lua mine = "planted"; tf.export("m","f",function() return tf.exec("/send stolen") end)`, download)
	check(t, e, h, `/interop lua print(tostring(mine))`, "nil")
	// The untrusted export stays untrusted when the user calls it.
	fails(t, e, h, `/test interop_call("lua","m#f")`, "eval")
	fails(t, e, h, `/interop lua tf.export("m","f",function() end)`, "another lane")
}

func TestPromise(t *testing.T) {
	e, h, _, _ := setup(t)
	check(t, e, h, `/test echo(interop("js", "Promise.resolve(5)"))`, "5")
	fails(t, e, h, `/test interop("js", "Promise.reject(new Error('no'))")`, "no")
	fails(t, e, h, `/test interop("js", "new Promise(r => { globalThis.go = r })")`, "/await")
}

func TestInterrupt(t *testing.T) {
	for _, line := range []string{"/interop lua while true do end", "/interop js for(;;){}"} {
		e, h, _, _ := setup(t)
		time.AfterFunc(50*time.Millisecond, e.Interrupt)
		check(t, e, h, line, "")
	}
}
