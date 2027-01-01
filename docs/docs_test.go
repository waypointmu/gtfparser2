// Package docs_test runs the examples in the documentation, so that what a
// page shows is what the engine does.
//
// A ```tf block is a script file. It is loaded into a new engine with gtflib.
// A ```session block right after it (or on its own) is a transcript:
//
//	> text      you type it in the view of the world "mud"
//	admin> text the line runs with an administrator's rights
//	<< text     the game sends it
//	>> text     the engine sends it to the game
//	~ 2s        time passes
//	other       a line on the screen
//
// In a table whose last two columns are headed Example and Result, each
// example is an expression and the result is the text it gives (nothing is
// written as (empty)). The rows of a table run in order in one session.
//
// A script with no session must load without saying anything. A ```go run
// block is a complete program; the ```text block after it is what it prints.
package docs_test

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

var only = flag.String("page", "", "run the examples of pages whose name contains this")

type app struct {
	lines []string
}

func (a *app) Output(o engine.Output) {
	if o.Gag || o.Kind == engine.Trace {
		return
	}
	text := o.Text
	if o.Context.Name != "" && o.Context.Name != "mud" {
		text = "(" + o.Context.Name + ") " + text
	}
	a.lines = append(a.lines, strings.Split(text, "\n")...)
}

func (a *app) Send(c engine.Context, line string) error {
	if c.Name != "mud" {
		line = "(" + c.Name + ") " + line
	}
	a.lines = append(a.lines, ">> "+line)
	return nil
}

type session struct {
	*app
	e   *engine.Engine
	mem *vfs.Mem
	now time.Time
}

func newSession(t *testing.T, script string) *session {
	t.Helper()
	lib, err := filepath.Abs("../gtflib")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{app: &app{}, now: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}
	s.mem = vfs.NewMem(map[string]string{"/scripts/example.tf": script})
	files := vfs.Overlay(s.mem, vfs.ReadOnly(vfs.Disk{}))
	s.e, err = engine.Open(engine.Seams{
		Display:   s.app,
		Network:   s.app,
		Files:     files,
		Locations: &engine.Locations{Home: "/home", WorkDir: "/scripts", LibDirs: []string{lib}},
	},
		engine.WithClock(func() time.Time { return s.now }),
		engine.WithRandom(func(int64) int64 { return 0 }),
		// No key bindings: the harness has no keyboard to read.
		engine.WithPlatform(engine.Platform{Kind: "desktop", NoKeyboard: true}))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.e.LoadStartFiles("stdlib.tf"); err != nil {
		t.Fatal(err)
	}
	if err := s.e.DefineWorld(engine.WorldDef{Name: "mud", Type: "tiny", Host: "mud.example.org", Port: "4201"}); err != nil {
		t.Fatal(err)
	}
	s.e.SetFront("mud")
	s.e.Connected("mud")
	for _, l := range s.lines {
		if l != "% Connected to mud." {
			t.Fatalf("start-up said: %q", s.lines)
		}
	}
	s.lines = nil
	return s
}

func (s *session) submit(t *testing.T, w engine.Work) {
	t.Helper()
	if _, err := s.e.Submit(w); err != nil {
		t.Fatal(err)
	}
	for s.e.Pump(engine.Slice{}) == engine.PumpMore {
		if at, ok := s.e.NextDue(); !ok || at.After(s.now) {
			break
		}
	}
}

// pass lets d go by, running what falls due.
func (s *session) pass(t *testing.T, d time.Duration) {
	t.Helper()
	end := s.now.Add(d)
	for range 1000 {
		at, ok := s.e.NextDue()
		if !ok || at.After(end) {
			break
		}
		if at.After(s.now) {
			s.now = at
		}
		s.submit(t, engine.Work{Due: true})
	}
	s.now = end
}

// play runs the input lines of a transcript and returns the transcript that
// results.
func (s *session) play(t *testing.T, script string, transcript []string) []string {
	t.Helper()
	var got []string
	take := func() {
		got = append(got, s.lines...)
		s.lines = nil
	}
	if script != "" {
		s.submit(t, engine.Work{Load: "/scripts/example.tf"})
		var said []string
		for _, l := range s.lines {
			if l != "% Loading commands from /scripts/example.tf." {
				said = append(said, l)
			}
		}
		s.lines = said
		take()
	}
	for _, l := range transcript {
		switch {
		case strings.HasPrefix(l, "> "):
			got = append(got, l)
			s.submit(t, engine.Work{
				Input:  &engine.Input{Text: l[2:], World: "mud"},
				Source: engine.Source{Channel: perm.Typed, Typed: true},
			})
		case strings.HasPrefix(l, "admin> "):
			got = append(got, l)
			s.submit(t, engine.Work{
				Input:  &engine.Input{Text: l[len("admin> "):], World: "mud"},
				Source: engine.Source{Channel: perm.AdminFile},
			})
		case strings.HasPrefix(l, "<< "):
			got = append(got, l)
			s.submit(t, engine.Work{Line: &engine.Line{World: "mud", Text: l[3:]}})
		case strings.HasPrefix(l, "~ "):
			got = append(got, l)
			d, err := time.ParseDuration(l[2:])
			if err != nil {
				t.Fatal(err)
			}
			s.pass(t, d)
		}
		take()
	}
	return got
}

type block struct {
	info string
	line int
	body []string
}

var fence = regexp.MustCompile("^```(.*)$")

func blocks(text string) (out []block) {
	var cur *block
	for i, l := range strings.Split(text, "\n") {
		switch m := fence.FindStringSubmatch(l); {
		case cur == nil && m != nil:
			cur = &block{info: m[1], line: i + 1}
		case cur != nil && l == "```":
			out, cur = append(out, *cur), nil
		case cur != nil:
			cur.body = append(cur.body, l)
		}
	}
	return out
}

func trimmed(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(out, "\n")
}

func TestExamples(t *testing.T) {
	var pages []string
	filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != "." && strings.HasPrefix(d.Name(), "_") {
			return fs.SkipDir
		}
		if err == nil && strings.HasSuffix(path, ".md") && strings.Contains(path, *only) {
			pages = append(pages, path)
		}
		return err
	})
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, tb := range tables(string(data)) {
			t.Run(fmt.Sprintf("%s:%d", page, tb.line), func(t *testing.T) { checkTable(t, tb) })
		}
		bs := blocks(string(data))
		for i := 0; i < len(bs); i++ {
			b := bs[i]
			var next block
			if i+1 < len(bs) {
				next = bs[i+1]
			}
			name := fmt.Sprintf("%s:%d", page, b.line)
			switch b.info {
			case "tf":
				var transcript []string
				if next.info == "session" {
					transcript = next.body
					i++
				}
				t.Run(name, func(t *testing.T) {
					script := strings.Join(b.body, "\n") + "\n"
					s := newSession(t, script)
					got := s.play(t, script, transcript)
					if trimmed(got) != trimmed(transcript) {
						t.Errorf("session differs; the engine gives:\n%s", strings.Join(got, "\n"))
					}
				})
			case "session":
				t.Run(name, func(t *testing.T) {
					got := newSession(t, "").play(t, "", b.body)
					if trimmed(got) != trimmed(b.body) {
						t.Errorf("session differs; the engine gives:\n%s", strings.Join(got, "\n"))
					}
				})
			case "go run":
				if next.info != "text" {
					t.Errorf("%s: a text block with the output must follow", name)
					continue
				}
				i++
				t.Run(name, func(t *testing.T) { goRun(t, b.body, next.body) })
			}
		}
	}
}

type row struct {
	line            int
	example, result string
}

type table struct {
	line int
	rows []row
}

// cells splits a table row; "\|" in a cell is a bar.
func cells(l string) []string {
	l = strings.ReplaceAll(strings.Trim(l, "|"), `\|`, "\x00")
	out := strings.Split(l, "|")
	for i := range out {
		out[i] = strings.ReplaceAll(strings.TrimSpace(out[i]), "\x00", "|")
	}
	return out
}

func tables(text string) (out []table) {
	inside, code := false, false
	for i, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "```") {
			code = !code
		}
		if code || !strings.HasPrefix(l, "|") {
			inside = false
			continue
		}
		c := cells(l)
		n := len(c)
		switch {
		case n >= 2 && c[n-2] == "Example" && c[n-1] == "Result":
			out, inside = append(out, table{line: i + 1}), true
		case !inside || strings.HasPrefix(c[0], "---"):
		case c[n-2] != "":
			tb := &out[len(out)-1]
			tb.rows = append(tb.rows, row{i + 1, strings.Trim(c[n-2], "`"), strings.Trim(c[n-1], "`")})
		}
	}
	return out
}

func checkTable(t *testing.T, tb table) {
	s := newSession(t, "")
	for _, r := range tb.rows {
		s.mem.Put("/scripts/row.tf", `/test echo(strcat("", (`+r.example+`)))`+"\n")
		s.submit(t, engine.Work{Load: "/scripts/row.tf"})
		var said []string
		for _, l := range s.lines {
			if l != "% Loading commands from /scripts/row.tf." {
				said = append(said, l)
			}
		}
		s.lines = nil
		want := r.result
		if want == "(empty)" {
			want = ""
		}
		if got := strings.Join(said, "\n"); got != want {
			t.Errorf("line %d: %s gives %q, the page says %q", r.line, r.example, got, want)
		}
	}
}

// goRun builds a program as part of this module, without writing into it, and
// runs it in an empty directory.
func goRun(t *testing.T, program, want []string) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	src := filepath.Join(tmp, "main.go")
	overlay := filepath.Join(tmp, "overlay.json")
	exe := filepath.Join(tmp, "example")
	if err := os.WriteFile(src, []byte(strings.Join(program, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	virtual := filepath.Join(root, "docs", "_example", "main.go")
	if err := os.WriteFile(overlay, fmt.Appendf(nil, `{"Replace":{%q:%q}}`, virtual, src), 0o644); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-overlay", overlay, "-o", exe, "./docs/_example")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	run := exec.Command(exe)
	run.Dir = t.TempDir()
	run.Env = append(os.Environ(), "GTFLIB="+filepath.Join(root, "gtflib"))
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	got := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if trimmed(got) != trimmed(want) {
		t.Errorf("output differs; the program prints:\n%s", out)
	}
}
