package lang

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Tests of docs/specification/core/12-keys-input-history-log.md HIST-01..08 by rule ID.

func histEngine() (*Interp, *testHost) {
	in, h := newTest(nil)
	in.Now = func() time.Time { return time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC) }
	return in, h
}

// out runs typed lines and returns what the last one shows.
func typedOut(in *Interp, h *testHost, lines ...string) string {
	for _, l := range lines {
		h.out = nil
		in.Type(l)
	}
	return strings.Join(h.out, "\n")
}

func texts(lines []HistoryLine) []string {
	var s []string
	for _, l := range lines {
		s = append(s, l.Text)
	}
	return s
}

func wantTexts(t *testing.T, what string, got []HistoryLine, want ...string) {
	t.Helper()
	if !slices.Equal(texts(got), want) {
		t.Errorf("%s: got %q, want %q", what, texts(got), want)
	}
}

var (
	localID  = HistoryID{Kind: HistoryLocal}
	globalID = HistoryID{Kind: HistoryGlobal}
	inputID  = HistoryID{Kind: HistoryInput}
)

func TestHIST_01_Buffers(t *testing.T) {
	in, h := histEngine()
	typedOut(in, h, "/echo a", "/echo a", "/echo b")
	wantTexts(t, "input", in.History(inputID), "/echo a", "/echo b") // consecutive input once
	wantTexts(t, "local", in.History(localID), "a", "a", "b")
	in.ProcessLine(Line{World: "w", Text: "from w"})
	in.ProcessLine(Line{World: "x", Text: "from x"})
	wantTexts(t, "global", in.History(globalID), "a", "a", "b", "from w", "from x")
	wantTexts(t, "world", in.History(HistoryID{HistoryWorld, "W"}), "from w")
	wantTexts(t, "local", in.History(localID), "a", "a", "b")
	for i := range 150 {
		in.RecordHistory(localID, HistoryLine{Text: strconv.Itoa(i)})
	}
	l := in.History(localID)
	if len(l) != 100 || l[0].Text != "50" || l[0].Num != 54 || l[99].Num != 153 {
		t.Errorf("local capacity and numbers: %d %q %d %d", len(l), l[0].Text, l[0].Num, l[99].Num)
	}
	if got := typedOut(in, h, "/set histsize=2", "/test 1"); got != "" {
		t.Error(got)
	}
	in.ProcessLine(Line{World: "new", Text: "1"})
	in.ProcessLine(Line{World: "new", Text: "2"})
	in.ProcessLine(Line{World: "new", Text: "3"})
	wantTexts(t, "histsize", in.History(HistoryID{HistoryWorld, "new"}), "2", "3")
}

func TestHIST_02_EditHistory(t *testing.T) {
	in, h := histEngine()
	typedOut(in, h, "say x", "say x", "/recordline -i y")
	if got := in.EditHistory(); !slices.Equal(got, []string{"say x", "/recordline -i y"}) {
		t.Errorf("edit history: %q", got)
	}
	wantTexts(t, "input", in.History(inputID), "say x", "/recordline -i y", "y")
	in.SetSecretInput(true)
	typedOut(in, h, "hunter2")
	in.SetSecretInput(false)
	for _, l := range in.History(inputID) {
		if l.Text == "hunter2" {
			t.Error("secret input recorded")
		}
	}
	// Input that nobody typed is not input history.
	in.Exec("/echo remote")
	wantTexts(t, "input", in.History(inputID), "say x", "/recordline -i y", "y")
}

func TestHIST_03_Selectors(t *testing.T) {
	in, h := histEngine()
	for _, c := range [][2]string{
		{"/recall -l -g 1", "! RECALL -g: only one of the -ligw options may be used."},
		{"/recall -z 1", "! RECALL -z: invalid option\n! RECALL: " + recallOptions},
	} {
		if got := typedOut(in, h, c[0]); got != c[1] {
			t.Errorf("%s: %q", c[0], got)
		}
	}
	in.ProcessLine(Line{World: "w", Text: "in w"})
	typedOut(in, h, "/echo loc")
	in.SetFront("w")
	if got := typedOut(in, h, "/recall -q 1"); got != "in w" {
		t.Errorf("current world: %q", got)
	}
}

func TestHIST_04_Recordline(t *testing.T) {
	in, h := histEngine()
	if got := typedOut(in, h, "/recordline -l abc", "/recall -q -l 1"); got != "abc" {
		t.Errorf("%q", got)
	}
	typedOut(in, h, "/recordline -t1000000000.5 -g timed")
	g := in.History(globalID)
	if last := g[len(g)-1]; last.Text != "timed" || last.Time.Unix() != 1000000000 {
		t.Errorf("time: %v", last)
	}
	typedOut(in, h, "/recordline -l -p x @{B}bold@{n} @@ y")
	l := in.History(localID)
	last := l[len(l)-1]
	if last.Text != "x bold @ y" || !slices.Equal(last.Spans, []HistorySpan{{Start: 2, End: 6, Attrs: "B"}}) {
		t.Errorf("markup: %q %v", last.Text, last.Spans)
	}
	n := len(in.History(localID))
	if got := typedOut(in, h, "/test echo(strcat(recordline, 1))", "/recordline -l -aG hidden"); got != "" || len(in.History(localID)) != n+1 {
		t.Errorf("-aG: %q %d", got, len(in.History(localID))-n)
	}
	if got := typedOut(in, h, "/recordline -a@ x"); !strings.Contains(got, "invalid display attribute") {
		t.Error(got)
	}
}

func TestHIST_05_Recall(t *testing.T) {
	in, h := histEngine()
	for _, s := range []string{"a1", "a2", "b3", "a4", "b5"} {
		in.RecordHistory(localID, HistoryLine{Text: s})
	}
	in.RecordHistory(localID, HistoryLine{Text: "gagged", Attrs: "g"})
	for _, c := range [][2]string{
		{"-q -l 3 a*", "a4"},
		{"-q -l -ag 2", "b5\ngagged"},
		{"-q -l -v 9 a*", "b3\nb5"},
		{"-q -l -t # 2", "5: [05:06] b5"},
		{"-q -l -t%Y 2", "2026 b5"},
		{"-q -l -t\"<%H> \" 2", "<05>  b5"},
		{"-q -l -mregexp 9 a[12]", "a1\na2"},
		{"-q -l -msimple 9 a4", "a4"},
		{"-q -l -A1 -v 9 [ab][235]", "a1\na2\n--\na4\nb5"},
	} {
		h.out = nil
		in.Type("/recall " + c[0])
		got := strings.Join(h.out, "\n")
		// Quiet output is recorded again: take it back out.
		in.hist.local, in.hist.global = newHistBuf(localCapacity), newHistBuf(globalCapacity)
		for _, s := range []string{"a1", "a2", "b3", "a4", "b5"} {
			in.RecordHistory(localID, HistoryLine{Text: s})
		}
		in.RecordHistory(localID, HistoryLine{Text: "gagged", Attrs: "g"})
		if c[0] == "-q -l -A1 -v 9 [ab][235]" {
			continue
		}
		if got != c[1] {
			t.Errorf("/recall %s:\ngot  %q\nwant %q", c[0], got, c[1])
		}
	}
	if got := typedOut(in, h, "/test echo(recall(\"-l 1 a*\"))"); got != "================ Recall start ================\n================= Recall end =================\n0" {
		t.Errorf("function: %q", got)
	}
}

func TestHIST_05_Context(t *testing.T) {
	in, h := histEngine()
	for _, s := range []string{"x", "hit", "y", "z", "w", "hit", "v"} {
		in.RecordHistory(localID, HistoryLine{Text: s})
	}
	if got := typedOut(in, h, "/recall -q -l -C1 99 hit"); got != "x\nhit\ny\n--\nw\nhit\nv" {
		t.Errorf("%q", got)
	}
}

func TestHIST_06_Ranges(t *testing.T) {
	for _, c := range [][2]string{
		{"2", "a4,5"}, {"/2 a*", "a2,a4"}, {"2-3", "a2,3"}, {"4-", "a4,5"}, {"- -2", "a4"}, {"- -0", ""},
		{"0", ""}, {"0-2", "1,a2"}, {"3-1", ""},
	} {
		in, _ := histEngine()
		for _, s := range []string{"1", "a2", "3", "a4", "5"} {
			in.RecordHistory(localID, HistoryLine{Text: s})
		}
		call := &Call{In: in, f: &frame{who: in.principal()}}
		_, found, _, err := in.recallLines(call, "-l "+c[0])
		if err != nil {
			t.Fatalf("%s: %v", c[0], err)
		}
		var got []string
		for _, r := range found {
			got = append(got, r.line.Text)
		}
		if s := strings.Join(got, ","); s != c[1] {
			t.Errorf("range %s: got %q want %q", c[0], s, c[1])
		}
	}
	in, h := histEngine()
	now := in.Now()
	in.RecordHistory(localID, HistoryLine{Text: "old", Time: now.Add(-time.Hour)})
	in.RecordHistory(localID, HistoryLine{Text: "new", Time: now.Add(-time.Minute)})
	for _, c := range [][2]string{
		{"/recall -q -l 0:05", "new"},
		{"/recall -q -l 4:00-4:30", "old"},
		{"/recall -l", "! RECALL: missing arguments"},
		{"/recall -l x", "! RECALL: extra characters after recall range: x"},
		{"/recall -l /0:10", "! RECALL: extra characters after recall range: :10"},
		{"/recall -l 1-2x", "! RECALL: extra characters after recall range: x"},
		{"/recall -l 99999999999999999999", "! RECALL: integer value too large"},
	} {
		in.hist.local = newHistBuf(localCapacity)
		in.RecordHistory(localID, HistoryLine{Text: "old", Time: now.Add(-time.Hour)})
		in.RecordHistory(localID, HistoryLine{Text: "new", Time: now.Add(-time.Minute)})
		if got := typedOut(in, h, c[0]); got != c[1] {
			t.Errorf("%s: %q want %q", c[0], got, c[1])
		}
	}
}

func TestHIST_07_Frame(t *testing.T) {
	in, h := histEngine()
	if got := typedOut(in, h, "/recall -l 5"); got != "" {
		t.Errorf("empty history: %q", got)
	}
	typedOut(in, h, "/echo z")
	want := "================ Recall start ================\nz\n================= Recall end ================="
	for range 2 { // framed output is not recorded again
		if got := typedOut(in, h, "/recall -l 1"); got != want {
			t.Errorf("%q", got)
		}
	}
	// Captured output has no frame, in $(...) and /quote #.
	if got := typedOut(in, h, "/quote -S /echo q: #1"); !strings.HasSuffix(got, "q: z") {
		t.Errorf("quote: %q", got)
	}
	if got := runFile(t, "/echo k\n/def f = /set v=$(/recall -l 1)%; /echo <%v>\n/f", true); got != "k\n<k>" {
		t.Errorf("capture: %q", got)
	}
}

func TestHIST_08_Histsize(t *testing.T) {
	in, h := histEngine()
	for _, c := range [][2]string{
		{"/histsize", "% global history capacity is 1000 lines."},
		{"/histsize -i", "% input history capacity is 100 lines."},
		{"/histsize -l 5", "% local history capacity changed to 5 lines."},
		{"/histsize -l 0", ""},
		{"/histsize -l abc", "! HISTSIZE: invalid or missing numeric argument"},
		{"/histsize -z", "! HISTSIZE -z: invalid option\n! HISTSIZE: options: -lgi -w<string>"},
		{"/histsize -wfoo 7", "% world history capacity changed to 7 lines."},
	} {
		if got := typedOut(in, h, c[0]); got != c[1] {
			t.Errorf("%s: %q", c[0], got)
		}
	}
	for i := range 9 {
		in.RecordHistory(localID, HistoryLine{Text: strconv.Itoa(i)})
	}
	typedOut(in, h, "/histsize -l 2")
	l := in.History(localID)
	if len(l) != 2 || l[1].Text != "% local history capacity changed to 2 lines." {
		t.Errorf("shrink keeps the newest: %q", texts(l))
	}
	if got := typedOut(in, h, "/test echo(recall(\"-q -l 0\"))"); got != "0" {
		t.Error(got)
	}
}

// appHost is a host with a history of its own that draws attributes.
type appHost struct {
	testHost
	own      []HistoryLine
	recorded []HistoryRecord
	shown    []HistoryLine
}

func (h *appHost) History(id HistoryID) ([]HistoryLine, bool) {
	return h.own, id.Kind == HistoryWorld
}
func (h *appHost) Recorded(r HistoryRecord) { h.recorded = append(h.recorded, r) }
func (h *appHost) EchoRecalled(prefix string, l HistoryLine) {
	h.shown = append(h.shown, l)
	h.Echo(prefix + l.Text)
}

func TestHistorySeam(t *testing.T) {
	type handle struct{ n int }
	styled := &handle{1}
	h := &appHost{own: []HistoryLine{{Text: "app line", Attrs: "Cred", Spans: []HistorySpan{{Start: 0, End: 3, Attrs: "B"}}, Styled: styled}}}
	in := New(h)
	in.SetFront("w")
	in.Type("/recall -q # 1")
	if got := strings.Join(h.out, "\n"); got != "1: app line" {
		t.Errorf("supplied history: %q", got)
	}
	if len(h.shown) != 1 || h.shown[0].Styled != styled || h.shown[0].Attrs != "Cred" || len(h.shown[0].Spans) != 1 {
		t.Errorf("attributes through the seam: %+v", h.shown)
	}
	// A quiet recall is output again, with its colours.
	last := h.recorded[len(h.recorded)-1]
	if last.Line.Text != "1: app line" || last.Line.Attrs != "Cred" || !slices.Equal(last.Line.Spans, []HistorySpan{{Start: 3, End: 6, Attrs: "B"}}) {
		t.Errorf("recorded again: %+v", last.Line)
	}
	// What the host does not supply is the engine's.
	h.out = nil
	in.Type("/recall -q -i 1")
	if got := strings.Join(h.out, "\n"); got != "/recall -q -i 1" {
		t.Errorf("own buffer: %q", got)
	}
	h.recorded = nil
	in.ProcessLine(Line{World: "w", Text: "red", Attrs: "Cred", Styled: styled})
	in.FireHook(HookEvent{Name: "CONNECT", Args: []string{"w"}, World: "w", Message: "up", HasMsg: true})
	if len(h.recorded) != 2 || h.recorded[0].Origin != FromWorld || h.recorded[0].Line.Styled != styled ||
		h.recorded[0].Line.Attrs != "Cred" || h.recorded[0].World != "w" || h.recorded[1].Line.Text != "up" {
		t.Errorf("received: %+v", h.recorded)
	}
}

func TestHistoryTriggers(t *testing.T) {
	in, _ := histEngine()
	in.Run("/def -t\"gg\" -ag t1")
	in.Run("/def -t\"nn\" -aG t2")
	in.Run("/def -t\"ss\" -aCred t3")
	in.Run("/def -t\"sub\" t4 = /test substitute(\"SUB\")")
	for _, s := range []string{"gg", "nn", "ss", "sub"} {
		in.ProcessLine(Line{World: "w", Text: s, Styled: 1})
	}
	got := in.History(HistoryID{HistoryWorld, "w"})
	wantTexts(t, "world", got, "gg", "ss", "SUB")
	if len(got) == 3 && (got[0].Attrs != "g" || got[1].Attrs != "Cred" || got[2].Styled != nil) {
		t.Errorf("%+v", got)
	}
}

func TestHistoryPermissions(t *testing.T) {
	in, h := histEngine()
	in.ProcessLine(Line{World: "w", Text: "secret w"})
	in.ProcessLine(Line{World: "x", Text: "secret x"})
	in.SetFront("w")
	user := in.Policy.Enter(perm.Source{Channel: perm.Typed, Typed: true})
	jailed, _, err := in.Policy.NewJail(user, user, perm.JailSpec{World: "w"})
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range []*perm.Principal{jailed, in.server()} {
		for _, script := range []string{"/recall -i 9", "/recall -g 9", "/recall -wx 9", "/recordline -wx forged",
			"/recordline -i forged", "/histsize -g 1", "/quote -S /echo #-g 9"} {
			h.out = nil
			in.entry(who, func() { in.pushText(fLine, script, in.typed(), false, rCmd, true) })
			if s := strings.Join(h.out, "\n"); strings.Contains(s, "secret") || !strings.Contains(s, "!") {
				t.Errorf("%s: %q", script, s)
			}
		}
	}
	for _, l := range in.History(HistoryID{HistoryWorld, "x"}) {
		if l.Text == "forged" {
			t.Error("forged")
		}
	}
}

func BenchmarkHistoryLine(b *testing.B) {
	in, _ := histEngine()
	for b.Loop() {
		in.ProcessLine(Line{World: "w", Text: "a line no trigger matches"})
	}
}

func TestHIST_01_EchoAndFakeRecvOnce(t *testing.T) {
	in, h := histEngine()
	in.SetFront("w")
	typedOut(in, h, "/echo -e oops", `/test fake_recv("got")`)
	wantTexts(t, "local", in.History(localID), "oops")
	wantTexts(t, "global", in.History(globalID), "oops", "got")
}
