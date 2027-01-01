//go:build !js

package match_test

// Runs the recorded pattern cases of conformance/ (results taken from tf)
// against this package. There is no script engine yet, so this file has a small
// stand-in that understands only the forms those cases use. It checks lines
// shown, not the final status.

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

type confCase struct {
	id           string
	script, step []string
}

func readLines(t *testing.T, path string) []string {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	for sc := bufio.NewScanner(f); sc.Scan(); {
		out = append(out, sc.Text())
	}
	return out
}

func readCases(t *testing.T, path string) (cases []*confCase) {
	var c *confCase
	section, pending := "", ""
	for _, l := range readLines(t, path) {
		switch {
		case strings.HasPrefix(l, "=== "):
			c = &confCase{id: l[4:]}
			cases, section = append(cases, c), ""
		case strings.HasPrefix(l, "--- "):
			section = l[4:]
		case section == "script":
			if before, ok := strings.CutSuffix(l, `\`); ok && !strings.HasSuffix(before, `\`) {
				pending += before
			} else if l != "" {
				c.script = append(c.script, pending+strings.TrimLeft(l, " \t"))
				pending = ""
			}
		case section == "steps" && l != "":
			c.step = append(c.step, l)
		}
	}
	return
}

func readExpected(t *testing.T, path string) map[string][]string {
	m := map[string][]string{}
	id := ""
	for _, l := range readLines(t, path) {
		if v, ok := strings.CutPrefix(l, "=== "); ok {
			id = v
			m[id] = []string{}
		} else if v, ok := strings.CutPrefix(l, "show|"); ok {
			m[id] = append(m[id], v)
		}
	}
	return m
}

// decided holds the output where this package deliberately differs from tf
// (conformance/allowed.json): globs ignore case in every alphabet.
var decided = map[string][]string{
	"PAT-9.non-ascii-case": {"ÄPFEL =/ äpfel => 1", "äpfel =/ äpfel => 1", "Äpfel =/ ä* => 1",
		"É =/ [é] => 1", "é =/ ? => 1", "ABC =/ abc => 1"},
}

type macro struct {
	name, body string
	pat        *match.Pattern
	pri        int
}

type engine struct {
	t      *testing.T
	macros []*macro
	vars   map[string]string
	caps   match.Captures
	shown  []string
	status int
}

func (e *engine) show(s string) { e.shown = append(e.shown, s) }

// unquote reads a "..." literal at the start of s: \" and \\ lose the
// backslash, any other keeps it.
func unquote(s string) (value, rest string) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '"':
			return b.String(), s[i+1:]
		case s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String(), ""
}

func (e *engine) group(name string) string {
	switch name {
	case "PL":
		return e.caps.Left()
	case "PR":
		return e.caps.Right()
	}
	n, err := strconv.Atoi(name[1:])
	if err != nil {
		e.t.Fatalf("variable {%s}", name)
	}
	return e.caps.Group(n)
}

func (e *engine) compile(style match.Style, src, who string) *match.Pattern {
	if style == match.Regexp && e.vars["warn_curly_re"] != "off" && match.NeedsCurlyWarning(src) {
		e.show("% " + who + match.CurlyWarning)
	}
	p, err := match.Compile(style, src)
	if err != nil {
		e.show("% " + who + err.Error())
	}
	return p
}

// Expressions.
type expr struct {
	e *engine
	s string
}

func (x *expr) eat(tok string) bool {
	x.s = strings.TrimLeft(x.s, " \t")
	if strings.HasPrefix(x.s, tok) {
		x.s = x.s[len(tok):]
		return true
	}
	return false
}

func (x *expr) ident() string {
	x.s = strings.TrimLeft(x.s, " \t")
	i := 0
	for i < len(x.s) && (x.s[i] == '_' || x.s[i]|0x20 >= 'a' && x.s[i]|0x20 <= 'z' || i > 0 && x.s[i] >= '0' && x.s[i] <= '9') {
		i++
	}
	v := x.s[:i]
	x.s = x.s[i:]
	return v
}

func (x *expr) comma(run bool) string {
	v := x.assign(run)
	for x.eat(",") {
		v = x.assign(run)
	}
	return v
}

func (x *expr) assign(run bool) string {
	save := x.s
	if n := x.ident(); n != "" && x.eat(":=") {
		v := x.assign(run)
		if run {
			x.e.vars[n] = v
		}
		return v
	}
	x.s = save
	v := x.compare(run)
	if x.eat("?") {
		yes := v != "0" && v != ""
		a := x.assign(run && yes)
		x.eat(":")
		b := x.assign(run && !yes)
		if yes {
			return a
		}
		return b
	}
	return v
}

func truth(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (x *expr) compare(run bool) string {
	v := x.sum(run)
	for _, op := range []string{"=/", "!/", "=~", "!~"} {
		if x.eat(op) {
			pat := x.sum(run)
			if !run {
				return ""
			}
			switch op {
			case "=~":
				return truth(v == pat)
			case "!~":
				return truth(v != pat)
			}
			p := x.e.compile(match.Glob, pat, "")
			// A bad pattern gives 0 for both operators.
			return truth(p != nil && p.Match(v) == (op == "=/"))
		}
	}
	return v
}

func (x *expr) sum(run bool) string {
	v := x.primary(run)
	for x.eat("+") {
		a, _ := strconv.Atoi(v)
		b, _ := strconv.Atoi(x.primary(run))
		v = strconv.Itoa(a + b)
	}
	return v
}

func (x *expr) primary(run bool) string {
	x.s = strings.TrimLeft(x.s, " \t")
	switch {
	case strings.HasPrefix(x.s, `"`):
		var v string
		v, x.s = unquote(x.s)
		return v
	case x.eat("("):
		v := x.comma(run)
		x.eat(")")
		return v
	case x.eat("{"):
		n := x.ident()
		x.eat("}")
		if !run {
			return ""
		}
		return x.e.group(n)
	}
	i := 0
	for i < len(x.s) && x.s[i] >= '0' && x.s[i] <= '9' {
		i++
	}
	if i > 0 {
		v := x.s[:i]
		x.s = x.s[i:]
		return v
	}
	n := x.ident()
	if n == "" {
		x.e.t.Fatalf("cannot read expression at %q", x.s)
	}
	if !x.eat("(") {
		return x.e.vars[n]
	}
	var args []string
	for !x.eat(")") {
		args = append(args, x.assign(run))
		if !x.eat(",") {
			x.eat(")")
			break
		}
	}
	if !run {
		return ""
	}
	switch n {
	case "strcat":
		return strings.Join(args, "")
	case "char":
		c, _ := strconv.Atoi(args[0])
		return string(rune(c))
	case "echo":
		x.e.show(args[0])
		return "1"
	case "regmatch":
		p := x.e.compile(match.Regexp, args[0], "regmatch: ")
		x.e.caps = match.Captures{}
		if p != nil {
			x.e.caps, _ = p.Find(args[1])
		}
		return strconv.Itoa(x.e.caps.Count())
	}
	x.e.t.Fatalf("function %s", n)
	return ""
}

// substitute expands the few references the cases use in a macro body.
func (e *engine) substitute(s, line string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "$$"):
			b.WriteByte('$')
			i++
		case strings.HasPrefix(s[i:], "%*"):
			b.WriteString(line)
			i++
		case strings.HasPrefix(s[i:], "%1"):
			if w := strings.Fields(line); len(w) > 0 {
				b.WriteString(w[0])
			}
			i++
		case strings.HasPrefix(s[i:], "%?"):
			b.WriteString(strconv.Itoa(e.status))
			i++
		case strings.HasPrefix(s[i:], "%PL"), strings.HasPrefix(s[i:], "%PR"):
			b.WriteString(e.group(s[i+1 : i+3]))
			i += 2
		case strings.HasPrefix(s[i:], "%P"):
			b.WriteString(e.group(s[i+1 : i+3]))
			i += 2
		case s[i] == '%' && i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z':
			b.WriteString(e.vars[s[i+1:i+2]])
			i++
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func (e *engine) command(cmd, line string) {
	name, arg, _ := strings.Cut(strings.TrimLeft(cmd, " "), " ")
	switch name {
	case "/def":
		e.def(arg)
	case "/set":
		k, v, _ := strings.Cut(arg, "=")
		e.vars[k] = v
	case "/test":
		x := &expr{e, arg}
		x.comma(true)
	case "/echo":
		e.show(arg)
	case "/eval":
		e.command(e.substitute(arg, line), line)
	case "/trigger":
		e.status = e.trigger(arg)
	case "/list":
		if slices.ContainsFunc(e.macros, func(m *macro) bool { return m.name == arg }) {
			e.t.Fatalf("/list %s: the macro exists", arg)
		}
		e.status = 0
	default:
		for _, m := range e.macros {
			if "/"+m.name == name {
				e.run(m.body, arg)
				return
			}
		}
		e.t.Fatalf("command %q", cmd)
	}
}

func (e *engine) run(body, line string) {
	for _, st := range strings.Split(body, "%;") {
		st = strings.TrimSpace(st)
		if st != "" {
			e.command(e.substitute(st, line), line)
		}
	}
}

func (e *engine) def(arg string) {
	m := &macro{pri: 1}
	style, _ := match.ParseStyle(e.vars["matching"])
	if e.vars["matching"] == "" {
		style = match.Glob
	}
	trigger, hasTrigger := "", false
	arg = strings.TrimSpace(arg)
	for strings.HasPrefix(arg, "-") {
		opt := arg[1]
		arg = arg[2:]
		var v string
		if strings.HasPrefix(arg, `"`) {
			v, arg = unquote(arg)
		} else {
			v, arg, _ = strings.Cut(arg, " ")
		}
		arg = strings.TrimSpace(arg)
		switch opt {
		case 'm':
			var err error
			if style, err = match.ParseStyle(v); err != nil {
				e.show("% DEF -m: " + err.Error())
				e.status = 0
				return
			}
		case 't':
			trigger, hasTrigger = v, true
		case 'p':
			m.pri, _ = strconv.Atoi(v)
		case 'F':
		default:
			e.t.Fatalf("/def -%c", opt)
		}
	}
	m.name, m.body, _ = strings.Cut(arg, "=")
	m.name, m.body = strings.TrimSpace(m.name), strings.TrimSpace(m.body)
	if hasTrigger {
		if m.pat = e.compile(style, trigger, "DEF -t: "); m.pat == nil {
			e.status = 0
			return
		}
	}
	e.macros = append(e.macros, m)
	e.status = 1
}

// trigger runs every matching macro, highest priority first, newer first at
// equal priority. The cases that have more than one trigger define them all
// with -F.
func (e *engine) trigger(line string) (n int) {
	order := slices.Clone(e.macros)
	slices.Reverse(order)
	slices.SortStableFunc(order, func(a, b *macro) int { return b.pri - a.pri })
	for _, m := range order {
		if m.pat == nil {
			continue
		}
		caps, ok := m.pat.Find(line)
		if !ok {
			continue
		}
		// What the body or its pattern captures does not reach the caller (PAT-16).
		saved := e.caps
		if m.pat.SetsCaptures() {
			e.caps = caps
		}
		e.run(m.body, line)
		e.caps = saved
		n++
	}
	return
}

// messages are compared among themselves, as are other lines (ERR-10).
func split(lines []string) (msg, out string) {
	for _, l := range lines {
		if strings.HasPrefix(l, "% ") {
			msg += l + "\n"
		} else {
			out += l + "\n"
		}
	}
	return
}

func TestConformancePatterns(t *testing.T) {
	const root = "../conformance"
	files, _ := filepath.Glob(root + "/cases/language/07-patterns/*.case")
	if len(files) == 0 {
		t.Skip("no cases")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".case")
		want := readExpected(t, root+"/expected/language/07-patterns/"+name+".expected")
		for _, c := range readCases(t, f) {
			t.Run(c.id, func(t *testing.T) {
				expected, ok := want[c.id]
				if !ok {
					t.Skip("not recorded")
				}
				if d, ok := decided[c.id]; ok {
					expected = d
				}
				e := &engine{t: t, vars: map[string]string{}}
				for _, l := range c.script {
					e.command(l, "")
				}
				for _, s := range c.step {
					kind, text := s[0], s[2:]
					switch {
					case kind == '<':
						e.trigger(text)
						e.show(text)
					case strings.HasPrefix(text, "/"):
						e.command(text, "")
					default:
						t.Fatalf("step %q", s)
					}
				}
				gm, go_ := split(e.shown)
				wm, wo := split(expected)
				if gm != wm || go_ != wo {
					t.Errorf("got:\n%s%swant:\n%s%s", gm, go_, wm, wo)
				}
			})
		}
	}
}
