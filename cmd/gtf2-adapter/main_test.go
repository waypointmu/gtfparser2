package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/lang"
)

func TestHandle(t *testing.T) {
	var out bytes.Buffer
	h := &host{enc: json.NewEncoder(&out)}
	in := lang.New(h)
	for _, q := range []request{
		{Op: "type", Text: "lost"}, // no world yet: a message, nothing sent
		{Op: "connect", World: "w"},
		{Op: "type", Text: "north"},
		{Op: "game", Text: "a line"},
	} {
		if err := handle(in, h, q); err != nil {
			t.Fatal(err)
		}
	}
	want := `{"ev":"show","text":"% Not connected."}
{"ev":"send","text":"north"}
{"ev":"show","text":"a line"}
`
	if out.String() != want {
		t.Errorf("got:\n%s", out.String())
	}
	if handle(in, h, request{Op: "nonsense"}) == nil {
		t.Error("unknown op accepted")
	}
}

// The adapter defines the worlds it is told to connect, and numbers macros as
// the recorded cases do.
func TestLMAC_9_NoWorld(t *testing.T) {
	var out bytes.Buffer
	h := &host{enc: json.NewEncoder(&out)}
	in := newEngine(h)
	in.SetNextMacroNumber(firstMacro) // as main does without a library
	for _, text := range []string{`/def -w"nosuch" a = 1`, "/def b = 1", "/list b"} {
		if err := handle(in, h, request{Op: "type", Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	want := `{"ev":"show","text":"% DEF -w: No world nosuch"}
{"ev":"show","text":"% 751: /def b = 1"}
`
	if out.String() != want {
		t.Errorf("got:\n%s", out.String())
	}
}
