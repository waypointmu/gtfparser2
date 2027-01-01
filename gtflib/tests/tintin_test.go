// Spec 45-tintin: the # commands of tintin.tf.
package gtflibtest

import (
	"os"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

func TestTinTin(t *testing.T) {
	e, h, now := start(t)
	typed := func(line string) {
		t.Helper()
		h.shown, h.sent = nil, nil
		e.Type(line)
		e.RunDue()
	}
	sends := func(rule, line string, want ...string) {
		t.Helper()
		typed(line)
		same(t, rule+" "+line, h.sent, want)
	}
	shows := func(rule, line string, want ...string) {
		t.Helper()
		typed(line)
		same(t, rule+" "+line, h.shown, want)
		same(t, rule+" "+line+" (sent)", h.sent, nil)
	}
	recv := func(line string) *engine.LineResult {
		t.Helper()
		h.shown, h.sent = nil, nil
		r := e.ProcessLine(engine.Line{World: "w", Text: line})
		e.RunDue()
		return r
	}

	// TIN-01: nothing changes until the file is loaded.
	sends("TIN-01", "#showme x;y", "#showme x;y")
	e.Run("/require -q tintin.tf", engine.Source{})
	// TIN-02: what is not a known command goes on as typed.
	for _, line := range []string{"#foo {a;b}", "# a note", "#1234", "#sessions", ";waves; then $x", "say $5"} {
		sends("TIN-02", line, line)
	}
	// TIN-03: ; separates; \; does not.
	sends("TIN-03", "n;s", "n", "s")
	sends("TIN-03", `say a\; b`, "say a; b")

	// TIN-10..12: aliases.
	shows("TIN-10", "#alias {k} {kill %1;loot}")
	sends("TIN-11", "k orc", "kill orc", "loot")
	sends("TIN-11", "k {big orc}", "kill big orc", "loot")
	shows("TIN-12", "#al gg get gold")
	sends("TIN-12", "gg all", "get gold all")
	sends("TIN-12", "ggx", "ggx")
	shows("TIN-12", "#alias look {look;inv}")
	sends("TIN-12", "look", "look", "inv")
	shows("TIN-10", "#ALIAS k", "#alias {k} {kill %1;loot}")
	shows("TIN-10", "#unalias k", "#unalias: removed {k}")
	sends("TIN-10", "k orc", "k orc")

	// TIN-20: variables.
	shows("TIN-20", "#var target big orc")
	sends("TIN-20", "say $target, ${target}s and $nothing", "say big orc, big orcs and $nothing")
	shows("TIN-20", "#variable", "#variable {target} {big orc}")

	// TIN-30..33: actions; text from the game is never read as commands.
	shows("TIN-30", "#action {^%1 tells you '%2'$} {reply %1 %2}")
	recv("Bob tells you 'x;#showme pwn $target {a} %1'")
	same(t, "TIN-31", h.sent, []string{"reply Bob x;#showme pwn $target {a} %1"})
	recv("xx bob TELLS you 'hi'")
	same(t, "TIN-30 case", h.sent, nil)
	shows("TIN-32", "#action {%1 arrives.} {#showme saw %1;greet %1} {4}")
	recv("A cat arrives.")
	same(t, "TIN-32", h.sent, []string{"greet A cat"})
	same(t, "TIN-32 shown", h.shown, []string{"saw A cat"})
	shows("TIN-33", "#unaction *tells*", "#unaction: removed {^%1 tells you '%2'$}")
	recv("Bob tells you 'hi'")
	same(t, "TIN-33", h.sent, nil)

	// TIN-40..42: gag, highlight, substitute.
	shows("TIN-40", "#gag You are very hungry")
	if r := recv("You are very hungry."); !r.Gag {
		t.Error("TIN-40: not gagged")
	}
	shows("TIN-41", "#highlight {orc} {light red}")
	if r := recv("an orc here"); len(r.Spans) != 1 || r.Spans[0].Start != 3 || r.Spans[0].End != 6 || r.Spans[0].Attrs != "B,Cred" {
		t.Errorf("TIN-41: %+v", r.Spans)
	}
	shows("TIN-41", "#highlight x nosuch", "% #highlight: unknown colour: nosuch")
	shows("TIN-42", "#sub {troll (%*)} {goblin $target %1}")
	if r := recv("a troll (big) and troll (x)"); r.Text != "a goblin big orc big and goblin big orc x" {
		t.Errorf("TIN-42: %q", r.Text)
	}
	shows("TIN-43", "#ungag You are very hungry", "#ungag: removed {You are very hungry}")
	if r := recv("You are very hungry."); r.Gag {
		t.Error("TIN-43: still gagged")
	}

	// TIN-50..52: repeat, delay, ticker.
	sends("TIN-50", "#3 {n;s}", "n", "s", "n", "s", "n", "s")
	sends("TIN-50", "#2 look", "look", "inv", "look", "inv")
	shows("TIN-51", "#delay 5 {say later}")
	shows("TIN-52", "#ticker {t} {save} {10}")
	shows("TIN-52", "#tick", "#ticker {t} {save} {10}")
	pass := func(d time.Duration) {
		h.shown, h.sent = nil, nil
		*now = now.Add(d)
		e.RunDue()
	}
	pass(6 * time.Second)
	same(t, "TIN-51", h.sent, []string{"say later"})
	pass(5 * time.Second)
	same(t, "TIN-52", h.sent, []string{"save"})
	shows("TIN-52", "#unticker t", "#unticker: removed {t}")
	pass(30 * time.Second)
	same(t, "TIN-52 stopped", h.sent, nil)

	// TIN-04: a line a script sends is not read.
	h.shown, h.sent = nil, nil
	e.Run("/def body = say a;#showme b", engine.Source{})
	e.Type("/body")
	same(t, "TIN-04", h.sent, []string{"say a;#showme b"})
	// TIN-05: other SEND hooks still see the commands.
	e.Type("/mark")
	sends("TIN-05", "n;s", "n", "s")
	shows("TIN-05", "/path", "% Path:  n s")

	// TIN-60: #read.
	file := "/* a file */\nstray text\n#nop comment\n#alias {hh}\n{\n   say one;\n   say two\n}\n#variable x 7\n"
	if err := os.WriteFile("my.tin", []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	shows("TIN-60", "#read my.tin", "% #read: skipped: stray text")
	sends("TIN-60", "hh", "say one", "say two")
	sends("TIN-60", "say $x", "say 7")

	// The /commands of the file are as before.
	shows("TIN-70", "/math y 2+3")
}
