package lang

import "testing"

// PROP-30
func TestPROP30(t *testing.T) {
	lines(t, `/on greet = /echo hello %*
/test emit('greet', 'bob')
/emit greet al`, "hello bob\nhello al")
	lines(t, `/def -h'user:hp low*' h = /echo hp %*
/emit hp low 3
/emit hp high`, "hp low 3")
	// A user's own /emit and emit() win.
	lines(t, `/def emit = /echo mine %*
/emit x`, "mine x")
	lines(t, `/def emit = /return "mine"
/test echo(emit('x'))`, "mine")
}

// PROP-31
func TestPROP31(t *testing.T) {
	lines(t, `/def -p1 -h'user:e' a = /echo a $[map_get(event_data(), 'n')] %; /nosuch
/def -p1 -h'user:e' b = /echo b $[event_lane()]
/test emit('e', map_new('n', 5))`, "b user\na 5\n! a: nosuch: no such command or macro")
}

// PROP-32
func TestPROP32(t *testing.T) {
	lines(t, `/on n = /echo one
/on n = /echo two
/test echo(strcat("ran ", emit('n')))`, "two\none\nran 2")
	out := runFile(t, `/set c=0
/on r = /test ++c%; /emit r
/emit r
/test echo(c)`, true)
	if want := "! EMIT: events nested too deeply\n8"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// PROP-34: the application's seam.
func TestPROP34(t *testing.T) {
	in, h := newTest(nil)
	var heard []Event
	in.Listen("hp", func(e Event) { heard = append(heard, e) })
	in.Exec("/def -h'user:hp' x = /test echo(strcat('got ', map_get(event_data(),'v')))")
	v, err := in.DecodeJSON(`{"v":7}`)
	if err != nil {
		t.Fatal(err)
	}
	n, err := in.Emit("hp", "", v)
	if n != 1 || err != nil || len(h.out) != 1 || h.out[0] != "got 7" {
		t.Errorf("n=%d err=%v out=%q", n, err, h.out)
	}
	in.Exec("/emit hp text")
	if len(heard) != 2 || !heard[0].FromHost || heard[1].FromHost || heard[1].JSON() != `"text"` {
		t.Errorf("heard %+v", heard)
	}
}

// /on takes /def's options.
func TestOnOptions(t *testing.T) {
	lines(t, `/on -p1 e = /echo low
/on -p5 e high* = /echo high %*
/on -Fp9 -E'1' e = /echo top
/emit e high=1`, "top\nhigh high=1\nlow")
	lines(t, `/on -z e = /echo x`, "! ON: invalid option z")
}
