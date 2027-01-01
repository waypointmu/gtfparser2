package gtflibtest

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// menuClient answers /charset_menu: it takes the sets in allow.
func menuClient(e *engine.Engine, allow string) {
	e.Run(`/def -i charset_menu = /return regmatch("^(`+allow+`)$$$$", "%%2")`, typed)
}

// CHS-01 to CHS-08.
func TestCharsetMenu(t *testing.T) {
	menu := []string{"1) Win-1251", "[2] - KOI8-R", "3 for UTF8", "Enter your charset:"}
	for _, c := range []struct {
		rule, allow string
		lines       []string
		set         string
		sent        []string
		after       time.Duration
	}{
		{rule: "CHS-05", allow: ".*", lines: menu, sent: []string{"3"}},
		{rule: "CHS-07", allow: "KOI8-R", lines: menu, sent: []string{"2"}},
		{rule: "CHS-07 none", allow: "none", lines: menu},
		{rule: "CHS-02", allow: ".*", lines: menu, after: 60 * time.Second},
		{rule: "CHS-03", allow: ".*", lines: []string{"1. cp866  2. KOI-8R  3. gb", "Code page?"}, sent: []string{"2"}},
		{rule: "CHS-04 one option", allow: ".*", lines: []string{"1) UTF-8", "Enter charset:"}},
		{rule: "CHS-04 no question", allow: ".*", lines: []string{"1) UTF-8", "2) KOI8", "Your name:"}},
		{rule: "CHS-04 previous line", allow: ".*", lines: []string{"1) GBK", "2) Other", "Select one", "> "}, sent: []string{"1"}},
		{rule: "CHS-06", allow: ".*", lines: []string{"Are you using Big5 font/code? (y/n)?"}, sent: []string{"n"}},
		{rule: "CHS-06 choose", allow: ".*", lines: []string{"Please choose GB or Big5:"}, sent: []string{"gb"}},
		{rule: "CHS-05 one line", allow: ".*", lines: []string{"1) GB 2) BIG5 3) UTF-8", "Select your charset:"}, sent: []string{"3"}},
		{rule: "CHS-05 one line prompt", allow: ".*", lines: []string{"Select charset: 1) GB 2) BIG5 3) UTF-8:"}, sent: []string{"3"}},
		{rule: "CHS-05 asked first", allow: ".*", lines: []string{"Select charset: 1) GB 2) BIG5 3) UTF-8", "> "}, sent: []string{"3"}},
		{rule: "CHS-06 no prompt", allow: ".*", lines: []string{"Please choose GB or Big5 at the next screen."}},
		{rule: "CHS-09", allow: ".*", set: "/set gtf_cs_re_ask=zeichensatz", lines: []string{"1) GB", "2) UTF-8", "Zeichensatz:"}, sent: []string{"2"}},
		{rule: "CHS-03 default", allow: ".*", lines: []string{"1) GB", "2) UTF-8", "Select one [ENTER = 2]:"}, sent: []string{"2"}},
		{rule: "CHS-03 default alone", allow: ".*", lines: []string{"1. GBK", "2. Big5", "3. KOI8", "4. UTF-8", "[ENTER = 4]:"}, sent: []string{"4"}},
		{rule: "CHS-03 range", allow: ".*", lines: []string{"1) GB  2) UTF-8", "Select your charset [1-2] (default 1):"}, sent: []string{"2"}},
		{rule: "CHS-05 one line default", allow: ".*", lines: []string{"Select: 1 for GBK, 2 for UTF8, 3 for BIG5 (press enter for 1):"}, sent: []string{"2"}},
		{rule: "CHS-06 big5 code", allow: ".*", lines: []string{"Please input gb for GB code, big5 for Big5 code.", "> "}, sent: []string{"gb"}},
		{rule: "CHS-05 big5 code", allow: ".*", lines: []string{"1) gb code", "2) big5 code", "> "}, sent: []string{"1"}},
		{rule: "CHS-06 or", allow: ".*", lines: []string{"GB or BIG5?"}, sent: []string{"gb"}},
		{rule: "CHS-06 or bare", allow: ".*", lines: []string{"gb or big5", "", "> "}, sent: []string{"gb"}},
		{rule: "CHS-06 slash", allow: ".*", lines: []string{"Which do you want (GB/Big5):"}, sent: []string{"gb"}},
		{rule: "CHS-06 Yes|No", allow: ".*", lines: []string{"Do you use BIG5 code? (Yes|No)?"}, sent: []string{"no"}},
		{rule: "CHS-06 y|n", allow: ".*", lines: []string{"Using Big-5 font? [Y|N]:"}, sent: []string{"n"}},
		{rule: "CHS-06 mention", allow: ".*", lines: []string{"This server supports GB and Big5.", "> "}},
		{rule: "CHS-06 mention or", allow: ".*", lines: []string{"We support GB or Big5.", "> ", "GB/Big5: see help encoding", "Your name:"}},
		{rule: "CHS-06 mention prompt", allow: ".*", lines: []string{"There are 5 GB of logs, 2 big5 users. Name:"}},
		{rule: "CHS-04 numbers", allow: ".*", lines: []string{"Version 2.5, up 12:30.", "1. News 2. Rules", "[ENTER = 1]:"}},
		{rule: "CHS-04 no prompt", allow: ".*", lines: []string{"1) GB", "2) UTF-8", "Select your charset at the next screen."}},
		{rule: "CHS-10 passed", allow: ".*", lines: []string{"1) GB", "2) UTF-8", "Welcome.", "News of the day.", "Enjoy your stay.", "Select one:", "[ENTER = 1]:", "> "}},
		{rule: "CHS-10 note", allow: ".*", lines: []string{"1) GB", "2) UTF-8", "Garbled text means a wrong choice.", "------", "Select one:"}, sent: []string{"2"}},
		{rule: "CHS-10 default passed", allow: ".*", lines: []string{"1) GB", "2) UTF-8", "Welcome.", "[ENTER = 1]:"}},
		{rule: "data", allow: ".*", lines: []string{"1) $(/send a) %;/send b", "2) UTF-8 $[send(\"c\")]", "charset $(/send d) %;/send e", "> "}, sent: []string{"2"}},
	} {
		t.Run(c.rule, func(t *testing.T) {
			e, h, now := start(t, "charset.tf")
			h.worlds = []engine.WorldDef{{Name: "w", Type: "tiny"}}
			menuClient(e, c.allow)
			e.Run(c.set, typed)
			e.FireHook(engine.HookEvent{Name: "CONNECT", World: "w", Args: []string{"w"}})
			*now = now.Add(c.after)
			e.RunDue()
			h.shown, h.sent = nil, nil
			for _, l := range c.lines {
				if strings.HasSuffix(l, ":") || strings.HasSuffix(l, "?") || strings.HasSuffix(l, "> ") {
					e.ProcessPrompt("w", l)
				} else {
					e.ProcessLine(engine.Line{World: "w", Text: l})
				}
			}
			e.RunDue()
			same(t, "sent", h.sent, c.sent)
			said := strings.Join(h.shown, "\n")
			if len(c.sent) > 0 && !strings.Contains(said, "% Character set menu: answered "+c.sent[0]+" and set ") {
				t.Errorf("shown: %q", h.shown)
			}
			if len(c.sent) > 0 {
				h.sent = nil
				for _, l := range c.lines {
					e.ProcessLine(engine.Line{World: "w", Text: l})
				}
				same(t, "a second answer", h.sent, nil)
			}
		})
	}
}

// CHS-01: without the client's command, or switched off, nothing is watched.
func TestCharsetMenuOff(t *testing.T) {
	for name, client := range map[string]bool{"no command": false, "off": true} {
		t.Run(name, func(t *testing.T) {
			e, h, _ := start(t, "charset.tf")
			if client {
				menuClient(e, ".*")
				e.Run("/set gtf_charset_menu=off", typed)
			}
			e.FireHook(engine.HookEvent{Name: "CONNECT", World: "w", Args: []string{"w"}})
			for _, l := range []string{"1) UTF-8", "2) GB", "charset?"} {
				e.ProcessLine(engine.Line{World: "w", Text: l})
			}
			same(t, "sent", h.sent, nil)
		})
	}
}

// BAS-12: a file loaded by any means is not loaded again.
func TestRequireOnce(t *testing.T) {
	e, h, _ := start(t)
	if err := os.WriteFile("once.tf", []byte("/test echo(\"ran\")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Run("/load -q once.tf", typed)
	e.Run("/require_once -q once.tf", typed)
	same(t, "runs", h.shown, []string{"ran"})
}

// /ver and /version are the engine's, made from the client's own identity.
func TestVersionIsNotOurs(t *testing.T) {
	e, h, _ := start(t)
	e.Run("/load -q charset.tf", typed)
	h.shown = nil
	e.Run("/list -s -msimple ver%; /list -s -msimple version", typed)
	same(t, "definitions", h.shown, nil)
}

// /ver is a version number vercmp() reads (IO-53, IO-54).
func TestVerCompares(t *testing.T) {
	e, h, _ := start(t)
	for _, c := range []struct{ version, want string }{{"", "2.0 0"}, {"0.4.7-beta.4", "0.4.7-beta.4 -1"}} {
		e.SetIdentity(engine.Identity{Name: "X", Version: c.version})
		other := "2.0 stable 0"
		if c.version != "" {
			other = "0.4.7"
		}
		e.Type("/def -i -q t = /let v=$(/ver)%; /echo -- %v $[vercmp(v, '" + other + "') < 0 ? -1 : vercmp(v, '" + other + "')]")
		h.shown = nil
		e.Type("/t")
		e.RunDue()
		same(t, "vercmp "+c.version, h.shown, []string{c.want})
	}
}
