package main

// Case and expected-result file formats. See README.md.

import (
	"bufio"
	"fmt"
	"github.com/waypointmu/gtfparser2/v2/attr"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Step struct {
	Game bool // true: a line from the game; false: a typed line
	Text string
	Peer bool          // the game line comes from the second world, "v"
	Wait time.Duration // if set: no input, time passes so that processes run
}

type Case struct {
	Attrs   bool // colours and attributes of the lines are compared
	ID      string
	File    string // path relative to cases/
	Rules   []string
	Connect bool // connect to the game before the steps even without a game step
	Two     bool // two connected worlds, "w" (in front) and "v"
	CRLF    bool // write the script with CRLF line endings
	Script  string
	Steps   []Step
}

func (c *Case) NeedsGame() bool {
	for _, s := range c.Steps {
		if s.Game {
			return true
		}
	}
	return c.Connect || c.Two
}

type Result struct {
	Shown  []string
	Sent   []string
	Status string
}

// eachLine calls f for every line of a file.
func eachLine(path string, f func(n int, line string) error) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for n := 1; sc.Scan(); n++ {
		if err := f(n, sc.Text()); err != nil {
			return fmt.Errorf("%s:%d: %w", path, n, err)
		}
	}
	return sc.Err()
}

func parseCases(path, rel string) ([]*Case, error) {
	var out []*Case
	var c *Case
	section := ""
	var script []string
	finish := func() {
		if c != nil {
			for len(script) > 0 && script[len(script)-1] == "" {
				script = script[:len(script)-1]
			}
			eol := "\n"
			if c.CRLF {
				eol = "\r\n"
			}
			c.Script = strings.Join(script, eol) + eol
			out = append(out, c)
		}
		c, script, section = nil, nil, ""
	}
	err := eachLine(path, func(_ int, l string) error {
		switch {
		case strings.HasPrefix(l, "=== "):
			finish()
			c = &Case{ID: strings.TrimSpace(l[4:]), File: rel}
		case c == nil:
			if l != "" && !strings.HasPrefix(l, "#") {
				return fmt.Errorf("text before the first case")
			}
		case l == "--- script" || l == "--- steps":
			section = l[4:]
		case section == "":
			switch {
			case strings.HasPrefix(l, "rules:"):
				c.Rules = strings.Fields(l[6:])
			case l == "eol: crlf":
				c.CRLF = true
			case l == "attrs: yes":
				c.Attrs = true
			case l == "connect: yes":
				c.Connect = true
			case l == "worlds: 2":
				c.Two = true
			case l != "":
				return fmt.Errorf("unknown header %q", l)
			}
		case section == "script":
			script = append(script, l)
		case section == "steps":
			switch {
			case l == "":
			case strings.HasPrefix(l, "> "):
				c.Steps = append(c.Steps, Step{Text: l[2:]})
			case strings.HasPrefix(l, "< "):
				c.Steps = append(c.Steps, Step{Game: true, Text: l[2:]})
			case strings.HasPrefix(l, "<v ") && c.Two:
				c.Steps = append(c.Steps, Step{Game: true, Peer: true, Text: l[3:]})
			case strings.HasPrefix(l, "~ "):
				d, err := time.ParseDuration(l[2:])
				if err != nil {
					return err
				}
				c.Steps = append(c.Steps, Step{Wait: d})
			default:
				return fmt.Errorf("a step starts with \"> \", \"< \", \"<v \" or \"~ \"")
			}
		}
		return nil
	})
	finish()
	for _, c := range out {
		if len(c.Rules) == 0 && err == nil {
			err = fmt.Errorf("%s: case %s has no rules: line", path, c.ID)
		}
	}
	return out, err
}

// loadCases reads every *.case file under root/cases.
func loadCases(root string) ([]*Case, error) {
	var files []string
	base := filepath.Join(root, "cases")
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".case") {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var all []*Case
	seen := map[string]bool{}
	for _, f := range files {
		rel, _ := filepath.Rel(base, f)
		cs, err := parseCases(f, rel)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			if seen[c.ID] {
				return nil, fmt.Errorf("duplicate case id %s", c.ID)
			}
			seen[c.ID] = true
		}
		all = append(all, cs...)
	}
	return all, nil
}

func expectedPath(root, rel string) string {
	return filepath.Join(root, "expected", strings.TrimSuffix(rel, ".case")+".expected")
}

func readExpected(path string) (map[string]*Result, error) {
	m := map[string]*Result{}
	var r *Result
	err := eachLine(path, func(_ int, l string) error {
		if strings.HasPrefix(l, "=== ") {
			r = &Result{}
			m[strings.TrimSpace(l[4:])] = r
			return nil
		}
		k, v, ok := strings.Cut(l, "|")
		if !ok || r == nil {
			return fmt.Errorf("bad expected line %q", l)
		}
		switch k {
		case "show":
			r.Shown = append(r.Shown, v)
		case "send":
			r.Sent = append(r.Sent, v)
		case "status":
			r.Status = v
		default:
			return fmt.Errorf("bad expected key %q", k)
		}
		return nil
	})
	return m, err
}

func writeExpected(path string, order []string, m map[string]*Result) error {
	var b strings.Builder
	for _, id := range order {
		r := m[id]
		if r == nil {
			continue
		}
		fmt.Fprintf(&b, "=== %s\n", id)
		for _, l := range r.Shown {
			fmt.Fprintf(&b, "show|%s\n", l)
		}
		for _, l := range r.Sent {
			fmt.Fprintf(&b, "send|%s\n", l)
		}
		fmt.Fprintf(&b, "status|%s\n", r.Status)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// mark writes the attributes of a line with escape sequences as {attrs}text{},
// the same for both sides.
func mark(line string) string {
	if !strings.Contains(line, "\x1b") {
		return line
	}
	text, spans := attr.FromANSI(line)
	var b strings.Builder
	at := 0
	for _, s := range spans {
		b.WriteString(text[at:s.Start] + "{" + s.Attrs + "}" + text[s.Start:s.End] + "{}")
		at = s.End
	}
	return b.String() + text[at:]
}

// plain is a line without them.
func plain(line string) string {
	if !strings.Contains(line, "\x1b") {
		return line
	}
	text, _ := attr.FromANSI(line)
	return text
}
