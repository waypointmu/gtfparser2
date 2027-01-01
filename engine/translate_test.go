package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func translating(t *testing.T, s engine.Seams) *engine.Engine {
	t.Helper()
	e, err := engine.Open(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.DefineWorld(engine.WorldDef{Name: "cn", Host: "h", Port: "1"}); err != nil {
		t.Fatal(err)
	}
	e.Type("/connect cn")
	e.Connected("cn")
	e.SetFront("cn")
	return e
}

// say types a line in cn, in a run that may suspend.
func say(e *engine.Engine, line string) {
	e.Submit(engine.Work{Input: &engine.Input{Text: line, World: "cn"}, Source: engine.Typed})
	e.Pump(engine.Slice{})
}

func game(e *engine.Engine, text string) *engine.LineResult {
	var r *engine.LineResult
	e.Submit(engine.Work{Line: &engine.Line{World: "cn", Text: text}, Done: func(o engine.Outcome) { r = o.Line }})
	e.Pump(engine.Slice{})
	return r
}

func resume(e *engine.Engine) {
	e.Submit(engine.Work{Due: true, Source: engine.Typed})
	e.Pump(engine.Slice{})
}

func shown(h *nullhost.Host) (all []string) {
	for _, o := range h.Out {
		all = append(all, o.Text)
	}
	return all
}

func TestTranslateIncoming(t *testing.T) {
	h := nullhost.New()
	e := translating(t, h.Seams())
	say(e, `/def -F -p9 -mglob -t"*" tr = /set ref=$[line_ref()]%; /test echo_under(0, "now")%; `+
		`/await r := op_translate({*}, "en", "zh", "in")%; /test echo_under(ref, map_get(r, "result"))`)
	say(e, `/def -t"龙来了" got = /set count=$[count + 1]`)
	e.ExecIn("cn", "/set count=0", engine.Source{})
	h.Out = nil
	r := game(e, "龙来了")
	if r.Ref == 0 || len(r.Added) != 1 || e.Var("count") != "1" {
		t.Fatalf("%+v %v", r, shown(h))
	}
	if len(h.Out) != 2 || h.Out[0].Ref != r.Ref || h.Out[1].Under != r.Ref || h.Out[1].Text != "now" {
		t.Fatalf("%+v", h.Out)
	}
	if len(h.Translations) != 1 {
		t.Fatal(h.Translations)
	}
	q := h.Translations[0]
	if q.Text != "龙来了" || q.To != "en" || q.From != "zh" || q.Direction != "in" || q.World != "cn" {
		t.Fatalf("%+v", q)
	}
	// The answer is itself text a trigger would match: none sees it.
	if !e.CompleteTranslation(q.ID, "龙来了", nil) {
		t.Fatal("not completed")
	}
	resume(e)
	last := h.Out[len(h.Out)-1]
	if last.Text != "龙来了" || last.Under != r.Ref || e.Var("count") != "1" {
		t.Errorf("%+v count %s", last, e.Var("count"))
	}
}

func TestTranslateOutgoing(t *testing.T) {
	h := nullhost.New()
	e := translating(t, h.Seams())
	// A SEND hook cannot wait, so it holds the line (by counting) and sends
	// the answer from an /async callback.
	say(e, `/def -hSEND out = /async sender op_translate({*}, "zh", "en", "out")`)
	say(e, `/def sender = /if ({1}) /test send(map_get(event_data(), "result"))%; /endif`)
	say(e, "hello there")
	if len(h.Sent["cn"]) != 0 || len(h.Translations) != 1 {
		t.Fatal("not held:", h.Sent, h.Translations, shown(h))
	}
	e.CompleteTranslation(h.Translations[0].ID, "你好", nil)
	resume(e)
	if got := strings.Join(h.Sent["cn"], "|"); got != "你好" {
		t.Fatal(got, shown(h))
	}
	// A failure is reported and nothing is sent.
	say(e, "again")
	e.CompleteTranslation(h.Translations[1].ID, "", errors.New("no network"))
	resume(e)
	if len(h.Sent["cn"]) != 1 {
		t.Error(h.Sent)
	}
	// Cancelling tells the translator.
	say(e, "third")
	e.StopAll()
	if len(h.Cancelled) != 1 || h.Cancelled[0] != h.Translations[2].ID {
		t.Error("cancel:", h.Cancelled)
	}
}

// /async -o runs the callbacks in the order the operations started, so that
// answers that come back out of order are still sent in the order typed.
func TestTranslateOutgoingInOrder(t *testing.T) {
	h := nullhost.New()
	e := translating(t, h.Seams())
	say(e, `/def -hSEND out = /async -o sender op_translate({*}, "zh", "en", "out")`)
	say(e, `/def sender = /if ({1}) /(send(map_get(event_data(), "result")))%; /endif`)
	for _, line := range []string{"first", "second", "third"} {
		say(e, line)
	}
	answer := func(i int, text string, err error) {
		e.CompleteTranslation(h.Translations[i].ID, text, err)
		resume(e)
	}
	answer(2, "3", nil)
	answer(1, "2", nil)
	if len(h.Sent["cn"]) != 0 {
		t.Fatal("sent early:", h.Sent)
	}
	answer(0, "1", nil)
	if got := strings.Join(h.Sent["cn"], "|"); got != "1|2|3" {
		t.Error(got, shown(h))
	}
}

func TestTranslateSecret(t *testing.T) {
	for name, secret := range map[string]func(*engine.Engine, bool){
		"secret input": func(e *engine.Engine, on bool) { e.SetSecretInput(on) },
		"echo off":     func(e *engine.Engine, on bool) { e.SetLocalEcho(!on) },
	} {
		h := nullhost.New()
		e := translating(t, h.Seams())
		say(e, `/def -hSEND out = /set seen=%*%; /test op_translate({*}, "zh")`)
		secret(e, true)
		say(e, "hunter2")
		say(e, `/test op_translate("hunter2", "zh", "", "in")`)
		if got := strings.Join(h.Sent["cn"], "|"); got != "hunter2" || len(h.Translations) != 0 || e.Var("seen") != "" {
			t.Errorf("%s: sent %q translations %v seen %q %v", name, got, h.Translations, e.Var("seen"), shown(h))
		}
		for _, l := range e.EditHistory() {
			if l == "hunter2" {
				t.Error(name, "kept in input history")
			}
		}
		// An unsent secret is not quoted in the warning.
		e.ExecIn("cn", "/dc", engine.Source{})
		h.Out = nil
		say(e, "hunter2")
		if strings.Contains(strings.Join(shown(h), "\n"), "hunter2") {
			t.Error(name, shown(h))
		}
		e.Type("/connect cn")
		secret(e, false)
		say(e, "hello")
		if len(h.Translations) != 1 {
			t.Error(name, "after:", h.Translations)
		}
	}
}

func TestTranslateAbsent(t *testing.T) {
	h := nullhost.New()
	s := h.Seams()
	s.Translator = nil
	e := translating(t, s)
	say(e, `/def m = /await r := op_translate("x", "en")%; /set why=$[map_get(r, "result")]%; /set have=$[translate_available()]`)
	say(e, "/m")
	resume(e)
	if e.Var("why") != "not available" || e.Var("have") != "0" {
		t.Error(e.Var("why"), e.Var("have"), shown(h))
	}
	for _, seam := range e.Wiring() {
		if seam.Name == "translator" && seam.State != "absent" {
			t.Error(seam.State)
		}
	}
}
