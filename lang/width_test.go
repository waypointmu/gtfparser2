package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/width"
)

type lineHost struct {
	testHost
	line string
	at   int
}

func (h *lineHost) InputLine() (string, int)     { return h.line, h.at }
func (h *lineHost) SetInputLine(s string, p int) { h.line, h.at = s, p }

func TestWideText(t *testing.T) {
	h := &lineHost{}
	in := New(h)
	eval := func(expr string) string {
		v, err := in.EvalExpr(expr)
		if err != nil {
			t.Fatal(expr, err)
		}
		return v.String()
	}
	for expr, want := range map[string]string{
		// Characters are counted as before; columns are what is laid out.
		`strlen("中文")`: "2", `substr("中文字", 1, 1)`: "文", `strwidth("中文a")`: "5",
		`strcat(pad("中", -4), "|", pad("中", 4), "|")`: "中  |  中|",
		`strstr("你好世界", "世界")`:                        "2", `toupper("ab中")`: "AB中",
	} {
		if got := eval(expr); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
	// Editing: punctuation ends a word, a character and its mark go together.
	h.line, h.at = "你好，世界", len("你好，世界")
	in.Type("/dokey wleft")
	if h.line[h.at:] != "世界" {
		t.Errorf("wleft: %q", h.line[h.at:])
	}
	h.line, h.at = "ae\u0301", len("ae\u0301")
	in.Type("/dokey bspc")
	if h.line != "a" {
		t.Errorf("bspc: %q", h.line)
	}
	h.line, h.at = strings.Repeat("中", 8), 0
	in.Type("/set wrapsize=10")
	in.Type("/dokey down")
	if h.at != len(strings.Repeat("中", 5)) {
		t.Errorf("down: %d", h.at/3)
	}
	// An application with other widths.
	in.Width = width.Measure(func(string) int { return 1 })
	if got := eval(`strwidth("中文")`); got != "2" {
		t.Error("host width:", got)
	}
}

func TestChinesePatterns(t *testing.T) {
	h := &testHost{}
	in := New(h)
	in.Type(`/def -F -msubstr -t"金币" s = /set got_s=1`)
	in.Type(`/def -F -mregexp -t"获得(\\d+)个(\\w+?)。" r = /set got_r=%P1:%P2`)
	in.Type(`/def -F -mglob -t"*龙?*" g = /set got_g=1`)
	in.Type(`/def -F -P1Cred -t"(金币)" p`)
	line := "你获得12个金币。"
	r := in.ProcessLine(Line{Text: line})
	if got := in.text("got_r"); got != "12:金币" {
		t.Errorf("regexp: %q", got)
	}
	if len(r.Spans) != 1 || line[r.Spans[0].Start:r.Spans[0].End] != "金币" {
		t.Error("spans:", r.Spans)
	}
	in.ProcessLine(Line{Text: "金币"})
	in.ProcessLine(Line{Text: "一条龙王来了"})
	if in.text("got_g") != "1" {
		t.Error("glob")
	}
}
