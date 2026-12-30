package lang

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// testHost records echoed lines as they are, sent lines as "> line" and
// diagnostics as "! message" without the file location.
type testHost struct {
	out       []string
	connected bool
}

func (h *testHost) Echo(s string) { h.out = append(h.out, s) }
func (h *testHost) Warn(s string) {
	s = strings.TrimPrefix(s, "% ")
	s = location.ReplaceAllString(s, "")
	h.out = append(h.out, "! "+s)
}
func (h *testHost) Send(_, line string) bool {
	if !h.connected {
		return false
	}
	h.out = append(h.out, "> "+line)
	return true
}

var location = regexp.MustCompile(`^\S*, lines? [0-9-]+: `)

type memFS map[string]string

func (m memFS) ReadFile(p string) ([]byte, error) {
	if s, ok := m[p]; ok {
		return []byte(s), nil
	}
	return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
}

func newTest(files memFS) (*Interp, *testHost) {
	h := &testHost{connected: true}
	in := New(h)
	in.FS = files
	return in, h
}

// runFile loads script and returns what it produced, one item per line.
func runFile(t *testing.T, script string, connected bool) string {
	t.Helper()
	in, h := newTest(memFS{"t.tf": script})
	h.connected = connected
	if err := in.LoadFile("t.tf"); err != nil {
		t.Fatal(err)
	}
	return strings.Join(h.out, "\n")
}

type ruleCase struct {
	id, script, want string
}

func runCases(t *testing.T, cases []ruleCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			if got := runFile(t, c.script, true); got != c.want {
				t.Errorf("script:\n%s\ngot:\n%s\nwant:\n%s", c.script, got, c.want)
			}
		})
	}
}
