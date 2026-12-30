package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"unicode/utf8"
)

// lit writes s as a script expression. Control characters are built with
// char(); every other byte, valid UTF-8 or not, is written as it is.
func lit(s string) string {
	var parts []string
	var b []byte
	flush := func() {
		if len(b) > 0 {
			parts = append(parts, `"`+string(b)+`"`)
			b = b[:0]
		}
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c < 32 || c == 127:
			flush()
			parts = append(parts, fmt.Sprintf("char(%d)", c))
		case c == '"' || c == '\\':
			b = append(b, '\\', c)
		default:
			b = append(b, c)
		}
	}
	flush()
	switch len(parts) {
	case 0:
		return `""`
	case 1:
		return parts[0]
	}
	return "strcat(" + strings.Join(parts, ",") + ")"
}

// Pair kinds: the expression for a pattern and a text.
func globCase(kind, p, t string) Case {
	return Case{kind, []string{fmt.Sprintf(`/test echo(strcat("g=", (%[2]s) =/ (%[1]s), (%[2]s) !/ (%[1]s), (%[2]s) =~ (%[1]s), (%[2]s) !~ (%[1]s)))`, lit(p), lit(t))}}
}

// reCase prints the count, the groups and the sides. Where the text is not
// valid UTF-8 only the lengths are printed: the adapters' JSON would hide the
// bytes anyway.
func reCase(kind, p, t string) Case {
	show := func(v string) string { return "{" + v + "}" }
	if !utf8.ValidString(t) {
		show = func(v string) string { return "strlen({" + v + "})" }
	}
	f := []string{fmt.Sprintf("regmatch(%s,%s)", lit(p), lit(t))}
	for _, v := range []string{"P0", "P1", "P2", "P3", "PL", "PR"} {
		f = append(f, `"~"`, show(v))
	}
	return Case{kind, []string{`/test regmatch("z","a")`, "/test echo(strcat(" + strings.Join(f, ", ") + "))"}}
}

type generator struct {
	name string
	gen  func(seed uint64, scale float64) []Case
}

type R struct{ *rand.Rand }

func newR(seed uint64, k uint64) R { return R{rand.New(rand.NewPCG(seed, k))} }

func (r R) pick(a []string) string { return a[r.IntN(len(a))] }

func (r R) join(a []string, lo, hi int) string {
	var b strings.Builder
	for range lo + r.IntN(hi-lo+1) {
		b.WriteString(r.pick(a))
	}
	return b.String()
}

func (r R) chance(p int) bool { return r.IntN(100) < p }

// mutate changes a string a little.
func (r R) mutate(s string, atoms []string) string {
	rs := []string{}
	for i := 0; i < len(s); {
		_, w := utf8.DecodeRuneInString(s[i:])
		rs = append(rs, s[i:i+w])
		i += w
	}
	for range 1 + r.IntN(2) {
		i := r.IntN(len(rs) + 1)
		switch k := r.IntN(4); {
		case k == 0 && i < len(rs):
			rs = append(rs[:i], rs[i+1:]...)
		case k == 1 && i < len(rs):
			rs[i] = r.pick(atoms)
		case k == 2 && i < len(rs):
			rs[i] = swapCase(rs[i])
		default:
			rs = append(rs[:i], append([]string{r.pick(atoms)}, rs[i:]...)...)
		}
	}
	return strings.Join(rs, "")
}

func swapCase(s string) string {
	if u := strings.ToUpper(s); u != s {
		return u
	}
	return strings.ToLower(s)
}

var textAtoms = []string{"a", "a", "b", "A", "B", "c", "x", " ", " ", "|", "}", "{", "]", "[", "-", "^", `\`, "*", "?", "\t", "\n", ",", "."}

// exhaustive glob: every pattern of up to three symbols on fixed texts.
func genGlobAll(seed uint64, scale float64) (out []Case) {
	sym := []string{"a", "B", "*", "?", "[", "]", "^", "-", "{", "}", "|", `\`, " "}
	pats := []string{""}
	last := []string{""}
	for range 3 {
		var next []string
		for _, p := range last {
			for _, s := range sym {
				next = append(next, p+s)
			}
		}
		pats = append(pats, next...)
		last = next
	}
	texts := []string{"", "a", "b", "ab", "A b", "-", "]", "^", `\`, "a b", "[a]", "{a}", "|"}
	r := newR(seed, 1)
	for _, p := range pats {
		for _, i := range r.Perm(len(texts))[:9] {
			out = append(out, globCase("glob-all", p, texts[i]))
		}
	}
	return
}

func genGlobRandom(seed uint64, scale float64) (out []Case) {
	atoms := []string{"a", "a", "b", "A", " ", " ", "*", "*", "?", "{", "}", "|", "[", "]", "^", "-", `\`, "{a|b}", "{*}", "[a-b]", "[^a]", "\t", "\n", ",", "z", "Z", "_", "0", "9"}
	r := newR(seed, 2)
	for range int(15000 * scale) {
		out = append(out, globCase("glob-random", r.join(atoms, 0, 9), r.join(textAtoms, 0, 7)))
	}
	return
}

// structured globs with a text that was made to match, then perhaps changed.
type globGen struct {
	r     R
	chars []string
}

func (g globGen) word() string { return g.r.join(g.chars, 1, 3) }

func (g globGen) set() (string, string) {
	r := g.r
	var b strings.Builder
	b.WriteString("[")
	neg := r.chance(30)
	if neg {
		b.WriteString("^")
	}
	var members []string
	for range r.IntN(4) {
		c := r.pick(g.chars)
		if r.chance(35) {
			d := r.pick(g.chars)
			b.WriteString(c + "-" + d)
			members = append(members, c, d)
		} else {
			if r.chance(20) {
				b.WriteString(r.pick([]string{`\]`, `\\`, `\-`, `\^`, "-", "^", "[", "{", "}", "|", " "}))
			}
			b.WriteString(c)
			members = append(members, c)
		}
	}
	b.WriteString("]")
	t := r.pick(g.chars)
	if len(members) > 0 && !neg {
		t = r.pick(members)
	}
	if r.chance(20) {
		t = swapCase(t)
	}
	return b.String(), t
}

// piece returns pattern and text for one element without blanks.
func (g globGen) piece(inBrace bool) (string, string) {
	r := g.r
	switch r.IntN(9) {
	case 0:
		return "*", r.join(g.chars, 0, 3)
	case 1:
		return "?", r.pick(g.chars)
	case 2:
		return g.set()
	case 3:
		c := r.pick([]string{"*", "?", "[", "]", "{", "}", `\`, "|", "a", "A", "é"})
		if inBrace && c == "}" { // ends the group early
			c = "*"
		}
		return `\` + c, c
	default:
		w := g.word()
		t := w
		if r.chance(25) {
			t = swapCase(w)
		}
		return w, t
	}
}

func (g globGen) brace() (string, string) {
	r := g.r
	var alts, texts []string
	for range 1 + r.IntN(3) {
		var p, t string
		for range r.IntN(3) {
			a, b := g.piece(true)
			p, t = p+a, t+b
		}
		alts, texts = append(alts, p), append(texts, t)
	}
	return "{" + strings.Join(alts, "|") + "}", r.pick(texts)
}

func (g globGen) pattern() (string, string) {
	r := g.r
	var p, t string
	for i := range 1 + r.IntN(4) {
		if i > 0 && r.chance(45) {
			s := r.pick([]string{" ", " ", "\t", "  ", "*", "?"})
			switch s {
			case "*":
				p, t = p+s, t+r.pick([]string{"", " ", "x ", " x", "\t"})
			case "?":
				p, t = p+s, t+r.pick([]string{" ", "\t", "\n", "x"})
			default:
				w := s
				if r.chance(15) {
					w = r.pick([]string{"\t", "\n", "\r", "\v", "\f", " ", "  "})
				}
				p, t = p+s, t+w
			}
		}
		var a, b string
		if r.chance(30) {
			a, b = g.brace()
			switch r.IntN(8) { // neighbours of braces
			case 0:
				a, b = "*"+a, r.pick([]string{"", " ", "q "})+b
			case 1:
				a, b = a+"*", b+r.pick([]string{"", " ", " q"})
			case 2:
				a, b = "?"+a, " "+b
			case 3:
				a, b = a+"?", b+" "
			case 4:
				c, d := g.set()
				a, b = c+a, d+b
			case 5:
				c, d := g.set()
				a, b = a+c, b+d
			}
		} else {
			a, b = g.piece(false)
		}
		p, t = p+a, t+b
	}
	return p, t
}

func (g globGen) cases(kind string, n int) (out []Case) {
	r := g.r
	for len(out) < n {
		p, t := g.pattern()
		switch {
		case r.chance(30):
			t = r.mutate(t, append(textAtoms, g.chars...))
		case r.chance(8):
			p = r.mutate(p, []string{"{", "}", "[", "]", `\`, "*", "?", "|", " ", "-", "^", "a"})
		}
		out = append(out, globCase(kind, p, t))
	}
	return
}

func genGlobStructured(seed uint64, scale float64) []Case {
	g := globGen{newR(seed, 3), []string{"a", "b", "c", "A", "Z", "z", "_", "0", "9", "@", "`", ".", ",", "-", "k", "s", "~"}}
	return g.cases("glob-struct", int(20000*scale))
}

var uni = []string{"a", "A", "é", "É", "ǅ", "ǆ", "Ǆ", "ß", "ẞ", "σ", "Σ", "ς", "k", "K", "\u212a", "s", "S", "ſ", "i", "I", "İ", "ı", "µ", "Μ", "μ", "ÿ", "Ÿ", "д", "Д", "中", "😀", "\u00a0", "\u2003", "\u00e0", "e\u0301", "ǈ", "ᾼ", "ᾳ"}
var bad = []string{"\xff", "\xc3", "\xa9", "\x80", "\xc3\xa9", "\xe4\xb8", "\xc0\xaf", "\xed\xa0\x80", "a", "é", "\xfe"}

func genGlobUnicode(seed uint64, scale float64) []Case {
	out := globGen{newR(seed, 4), uni}.cases("glob-uni", int(10000*scale))
	// Case folding of every pair, as a literal, in a set, a range and a word.
	for _, a := range uni {
		for _, b := range uni {
			for _, p := range []string{a, "[" + a + "]", "[^" + a + "]", "{" + a + "}", "*" + a, a + "*", "[" + a + "-" + a + "]"} {
				out = append(out, globCase("glob-fold", p, b))
			}
		}
	}
	return out
}

func genGlobInvalid(seed uint64, scale float64) (out []Case) {
	out = globGen{newR(seed, 5), bad}.cases("glob-badutf8", int(4000*scale))
	r := newR(seed, 6)
	atoms := append([]string{"*", "?", "[", "]", "^", "-", "{", "}", "|", `\`, " "}, bad...)
	for range int(4000 * scale) {
		out = append(out, globCase("glob-badutf8", r.join(atoms, 1, 5), r.join(append([]string{" "}, bad...), 0, 4)))
	}
	return
}

func genReRandom(seed uint64, scale float64) (out []Case) {
	atoms := []string{"a", "a", "b", "A", "k", ".", "*", "+", "?", "|", "(", ")", "[", "]", "^", "$", "-", `\`, "d", "w", "s", "b", "{", "}", "2", ",", "(?:", "(?i)", "(?-i)", " ", "é", ":", "=", "!", "<", "1"}
	text := []string{"a", "a", "b", "A", "K", "k", " ", "2", "-", "é", "É", ".", "x", "{", "}", ",", "\n", "\t", "1"}
	r := newR(seed, 7)
	for range int(15000 * scale) {
		out = append(out, reCase("re-random", r.join(atoms, 0, 9), r.join(text, 0, 7)))
	}
	return
}

type reGen struct {
	r     R
	chars []string
	grp   int
}

func (g *reGen) atom(depth int) (string, string) {
	r := g.r
	switch k := r.IntN(20); {
	case k == 0:
		return ".", r.pick(g.chars)
	case k == 1:
		c := r.pick([]string{`\d`, `\w`, `\s`, `\D`, `\W`, `\S`, `\b`, `\B`, `\h`, `\R`, `\X`})
		return c, r.pick(append([]string{"1", " ", "a", "\n", "é"}, g.chars...))
	case k == 2:
		a, b := r.pick(g.chars), r.pick(g.chars)
		n := r.pick([]string{"", "^"})
		m := r.pick([]string{a, a + b, a + "-" + b, `\d` + a, "[:alpha:]", "[:upper:]", "[:lower:]", "[:digit:]", "[:space:]", "[:punct:]", "[:word:]", `\]` + a, "]" + a, a + "-", `\w` + b})
		return "[" + n + m + "]", r.pick([]string{a, b, "1", " ", swapCase(a), "]", "."})
	case k == 3 && depth < 3:
		p, t := g.alt(depth + 1)
		g.grp++
		return "(" + p + ")", t
	case k == 4 && depth < 3:
		p, t := g.alt(depth + 1)
		return r.pick([]string{"(?:", "(?i:", "(?-i:", "(?>", "(?|"}) + p + ")", t
	case k == 5 && depth < 3:
		p, t := g.alt(depth + 1)
		g.grp++
		return fmt.Sprintf("(?<n%d>%s)", r.IntN(1000), p), t
	case k == 6 && g.grp > 0:
		return fmt.Sprintf(`\%d`, 1+r.IntN(g.grp)), r.pick(g.chars)
	case k == 7:
		return r.pick([]string{"^", "$", `\A`, `\z`, `\Z`, `\G`, `\K`}), ""
	case k == 8 && depth < 3:
		p, t := g.alt(depth + 1)
		o := r.pick([]string{"(?=", "(?!", "(?<=", "(?<!"})
		return o + p + ")", r.pick([]string{t, ""})
	case k == 9:
		c := r.pick([]string{".", "*", "+", "?", "(", ")", "[", "]", "{", "}", "^", "$", "|", `\`, "-", "A", "Q"})
		if c == "A" || c == "Q" {
			return `\Q.` + c + `\E`, "." + c
		}
		return `\` + c, c
	case k == 10:
		return r.pick([]string{"(?i)", "(?-i)", "(?s)", "(?-s)", "(?m)", "(?x)", "(?U)", "(*UTF8)", "(?#c)", "(*FAIL)", "(*ACCEPT)", "{", "}", "]", "a{", "{a}"}), ""
	default:
		c := r.pick(g.chars)
		t := c
		if r.chance(25) {
			t = swapCase(c)
		}
		return c, t
	}
}

func (g *reGen) seq(depth int) (string, string) {
	r := g.r
	var p, t string
	for range 1 + r.IntN(4) {
		a, b := g.atom(depth)
		if r.chance(25) {
			q := r.pick([]string{"*", "+", "?", "*?", "+?", "??", "*+", "++", "{2}", "{1,}", "{,2}", "{0,2}", "{2,3}?", "{ 2 }", "{0}"})
			a += q
			b = strings.Repeat(b, []int{0, 1, 2, 3}[r.IntN(4)])
		}
		p, t = p+a, t+b
	}
	return p, t
}

func (g *reGen) alt(depth int) (string, string) {
	p, t := g.seq(depth)
	for g.r.chance(20) {
		q, u := g.seq(depth)
		p += "|" + q
		if g.r.chance(50) {
			t = u
		}
	}
	return p, t
}

func (g *reGen) cases(kind string, n int) (out []Case) {
	r := g.r
	for len(out) < n {
		g.grp = 0
		p, t := g.alt(0)
		around := []string{"", "", "x", " ", "ab ", "\n", "é"}
		t = r.pick(around) + t + r.pick(around)
		if r.chance(25) {
			t = r.mutate(t, append([]string{" ", "1", "\n"}, g.chars...))
		}
		out = append(out, reCase(kind, p, t))
	}
	return
}

func genReStructured(seed uint64, scale float64) []Case {
	g := &reGen{r: newR(seed, 8), chars: []string{"a", "b", "c", "a", "b", "A", "k", "s", "x", " ", "1", "-", "_", ",", "Z"}}
	return g.cases("re-struct", int(25000*scale))
}

func genReUnicode(seed uint64, scale float64) []Case {
	g := &reGen{r: newR(seed, 9), chars: uni}
	out := g.cases("re-uni", int(8000*scale))
	for _, a := range uni {
		for _, b := range uni {
			for _, p := range []string{a, "[" + a + "]", "^" + a + "$", `\b` + a, `\w` + a} {
				out = append(out, reCase("re-fold", p, b))
			}
		}
	}
	return out
}

func genReInvalid(seed uint64, scale float64) (out []Case) {
	g := &reGen{r: newR(seed, 10), chars: bad}
	out = g.cases("re-badutf8", int(3000*scale))
	r := newR(seed, 11)
	for range int(3000 * scale) {
		p := r.pick([]string{".", "a", "a.", ".a", `\w+`, "[^a]", "[é]", "é", "a|.", "^.$", "(.)(.)", `\S*`, `.\b`, "x?", "(?i)é", "A"})
		out = append(out, reCase("re-badutf8", p, r.join(append([]string{" ", "x"}, bad...), 0, 5)))
	}
	return
}

// --- styles through definitions ---

var styles = []string{"simple", "glob", "regexp", "substr"}

// stylePair returns a pattern and a text suited to a style, both printable and
// without blanks at the ends, so that a command line keeps them.
func stylePair(r R, style string) (string, string) {
	chars := []string{"a", "b", "c", "A", "B", "é", "É", "x", "1"}
	var p, t string
	switch style {
	case "glob":
		p, t = globGen{r, chars}.pattern()
	case "regexp":
		g := &reGen{r: r, chars: chars}
		p, t = g.alt(0)
	default:
		p = r.join(append(chars, " ", "*", "?", "[", "]", "{", "}", ".", "(", `\`), 0, 4)
		t = p
		if r.chance(40) {
			t = r.join(chars, 0, 2) + t + r.join(chars, 0, 2)
		}
	}
	if r.chance(30) {
		t = r.mutate(t, chars)
	}
	if r.chance(20) {
		t = swapCase(t)
	}
	flat := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ", "\v", " ", "\f", " ")
	return flat.Replace(p), strings.TrimSpace(flat.Replace(t))
}

func quoted(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

const showBody = `/test echo(strcat("hit[", {*}, "][", {P0}, "][", {P1}, "][", {PL}, "][", {PR}, "]"))`

func genTrigger(seed uint64, scale float64) (out []Case) {
	r := newR(seed, 12)
	for i := range int(6000 * scale) {
		st := styles[i%4]
		p, t := stylePair(r, st)
		how := "-m" + st
		var pre, post []string
		if i%3 == 0 { // style taken from %matching at definition time
			how, pre = "", []string{"/set matching=" + st}
			post = []string{"/set matching=" + r.pick(styles), "/set matching=glob"}
			if r.chance(50) {
				post = []string{"/set matching=glob"}
			}
		}
		body := append(pre, fmt.Sprintf("/def %s -t%s zz = %s", how, quoted(p), showBody))
		body = append(body, post...)
		body = append(body,
			"/test T := "+lit(t),
			`/test regmatch("(q)q", "qq")`,
			"/def xt = /trigger %{T}%; /test echo(strcat(\"st=\", $[1*{?}], \" after[\", {P0}, \"]\"))",
			"/xt", "/undef xt", "/undef zz")
		out = append(out, Case{"trigger", body})
	}
	return
}

func genHook(seed uint64, scale float64) (out []Case) {
	r := newR(seed, 13)
	for i := range int(4000 * scale) {
		st := styles[i%4]
		p, t := stylePair(r, st)
		out = append(out, Case{"hook", []string{
			fmt.Sprintf("/def -m%s -h%s zz = %s", st, quoted("BGTEXT "+p), showBody),
			"/test T := " + lit(t),
			`/test regmatch("(q)q", "qq")`,
			"/def xt = /trigger -hBGTEXT %{T}",
			"/xt", "/undef xt", "/undef zz"}})
	}
	return
}

// /list, /purge and /listvar filters.
func genList(seed uint64, scale float64) (out []Case) {
	r := newR(seed, 14)
	names := []string{"qfoo", "qFoo", "qfob", "qbar", "qa1", "qa2", "qé", "qx_y", "q.z"}
	bodies := []string{"one", "two words", "One", "a*b", "[x]", ""}
	trigs := []string{"hello *", "Hello there", "a.c", "{x|y} z"}
	pattern := func(st string, pool []string) string {
		w := r.pick(pool)
		switch {
		case st == "glob":
			switch r.IntN(6) {
			case 0:
				return w
			case 1:
				return "q*"
			case 2:
				return "*" + w[len(w)/2:]
			case 3:
				return r.pick([]string{"qfo?", "qf[aeiou]o", "qa[0-9]", "q{foo|bar}", "Q*", "*o*", "q[^f]*", "*é", "q?", `q\.z`, "q[", "q{", "{*}", "*", "two *", "{two} *"})
			}
			return r.mutate(w, []string{"*", "?", "[", "]", "{", "}", "a", "o"})
		case st == "regexp":
			return r.pick([]string{w, "^q", "o+$", "fo.", "[Ff]oo", "Foo", "foo", "a(1|2)", "é", "^$", "(", ".", "q\\.z", "two w", "^one$", "One"})
		}
		if r.chance(50) {
			return w
		}
		i := r.IntN(len(w))
		return w[i:]
	}
	define := func() (def []string, undo []string) {
		for _, n := range names {
			b := r.pick(bodies)
			t := ""
			if r.chance(30) {
				t = "-t" + quoted(r.pick(trigs)) + " "
			}
			def = append(def, fmt.Sprintf("/def %s%s = %s", t, n, b))
			undo = append(undo, "/undef "+n)
		}
		return
	}
	for i := range int(3000 * scale) {
		st := styles[i%4]
		def, undo := define()
		var cmd []string
		switch i / 4 % 6 {
		case 0:
			cmd = []string{fmt.Sprintf("/list -s -m%s %s", st, pattern(st, names))}
		case 1:
			cmd = []string{fmt.Sprintf("/list -m%s %s = %s", st, pattern(st, names), pattern(st, bodies[:5]))}
		case 2:
			cmd = []string{fmt.Sprintf("/list -s -m%s * = %s", st, pattern(st, bodies[:5]))}
		case 3:
			cmd = []string{fmt.Sprintf("/list -m%s -t%s", st, quoted(pattern(st, trigs)))}
		case 4:
			cmd = []string{fmt.Sprintf("/purge -m%s %s", st, pattern(st, names)), "/list -s"}
		case 5:
			cmd = nil
			undo = nil
			def = []string{"/set qqv=Hello", "/set qqw=two words", "/set qqX=a*b",
				fmt.Sprintf("/listvar -m%s %s", st, pattern(st, []string{"qqv", "qqw", "qqX", "qq"})),
				fmt.Sprintf("/listvar -m%s -s qq* %s", st, pattern(st, []string{"Hello", "two words", "a*b"}))}
		}
		body := append(append(def, cmd...), undo...)
		out = append(out, Case{"list-" + []string{"name", "namebody", "body", "trig", "purge", "var"}[i/4%6], body})
	}
	return
}

// Priority and fall-through where matching decides what runs. At most one
// non-fall-through macro per priority, so the choice is not random.
func genOrder(seed uint64, scale float64) (out []Case) {
	r := newR(seed, 15)
	pats := map[string][]string{
		"glob":   {"*", "a*", "*b", "a?c", "{a|x} *", "[a-m]*", "abc", "*z*", "A*"},
		"regexp": {"a", "^a", "b$", "a.c", "(a)(b)", "z", "A", "^x (.*)$", "."},
		"simple": {"abc", "ab", "a c", "x y", "Abc"},
		"substr": {"a", "ab", "c", "x y", "z", "A"},
	}
	texts := []string{"abc", "ABC", "a c", "x y", "ab", "xzb", "Abc", "a b c"}
	for range int(2000 * scale) {
		var body, undo []string
		body = append(body, `/test regmatch("(q)q", "qq")`)
		used := map[int]bool{}
		for j := range 2 + r.IntN(6) {
			st := r.pick(styles)
			pri := r.IntN(4)
			fall := "-F "
			if !used[pri] && r.chance(50) {
				fall, used[pri] = "", true
			}
			name := fmt.Sprintf("o%d", j)
			body = append(body, fmt.Sprintf(`/def -p%d %s-m%s -t%s %s = /test echo(strcat("%s ", {*}, " [", {P0}, "]"))`, pri, fall, st, quoted(r.pick(pats[st])), name, name))
			undo = append(undo, "/undef "+name)
		}
		body = append(body, "/def xt = /trigger "+r.pick(texts)+`%; /test echo(strcat("st=", $[1*{?}]))`, "/xt", "/undef xt")
		out = append(out, Case{"order", append(body, undo...)})
	}
	return
}

// Long strings, and -m values.
func genLong(seed uint64, scale float64) (out []Case) {
	for _, n := range []int{255, 256, 1023, 1024, 4095, 4096, 16384, 65535, 65536, 200000} {
		s := fmt.Sprintf("strrep(\"a\", %d)", n)
		sb := fmt.Sprintf("strcat(strrep(\"a\", %d), \" b\")", n)
		for _, p := range []string{"a*", "*a", "*b", "*a*a*", "a*b", "{*} b", "*[a-z]", "?*?", "*{b}", strings.Repeat("?", 100) + "*"} {
			for _, t := range []string{s, sb} {
				out = append(out, Case{"long", []string{fmt.Sprintf(`/test echo(strcat("g=", (%s) =/ "%s"))`, t, p)}})
			}
		}
		for _, p := range []string{"a+", "a*$", "^a{2,}b", "(a)*", "(a|b)+$", "b$", "(a+)\\\\1", ".*b", "^(.*) (.*)$"} {
			out = append(out, Case{"long", []string{fmt.Sprintf(`/test echo(strcat(regmatch("%s", %s), "~", strlen({P0}), "~", strlen({P1}), "~", strlen({PL}), "~", strlen({PR})))`, p, sb)}})
		}
	}
	for _, n := range []int{100, 1000, 5000} {
		for _, p := range []string{strings.Repeat("a", n), "*" + strings.Repeat("a", n) + "*", strings.Repeat("*a", n), "[" + strings.Repeat("a", n) + "]*", "{" + strings.Repeat("b|", n) + "a}"} {
			out = append(out, Case{"long", []string{fmt.Sprintf(`/test echo(strcat("g=", strrep("a", %d) =/ %s))`, n, lit(p))}})
		}
		for _, p := range []string{strings.Repeat("a", n), strings.Repeat("a?", n), strings.Repeat("(a)", min(n, 1000)), strings.Repeat("b|", n) + "a", strings.Repeat("(", n) + "a" + strings.Repeat(")", n)} {
			out = append(out, Case{"long", []string{fmt.Sprintf(`/test echo(strcat(regmatch(%s, strrep("a", %d)), "~", strlen({P0})))`, lit(p), n)}})
		}
	}
	for _, m := range []string{"simple", "glob", "regexp", "substr", "GLOB", "Regexp", "0", "1", "2", "3", "01", "4", "-1", "+1", "reg", "s", "bogus", ""} {
		out = append(out, Case{"m-value", []string{fmt.Sprintf(`/def -m%s -t"a*" zz = %s`, m, showBody), "/trigger aa", "/trigger a*", "/undef zz"}})
		out = append(out, Case{"m-value", []string{"/set matching=" + m, `/def -t"a*" zz = ` + showBody, "/trigger aa", "/trigger a*", "/undef zz", "/set matching=glob"}})
	}
	return
}

var generators = []generator{
	{"globall", genGlobAll},
	{"globrandom", genGlobRandom},
	{"globstruct", genGlobStructured},
	{"globuni", genGlobUnicode},
	{"globbad", genGlobInvalid},
	{"rerandom", genReRandom},
	{"restruct", genReStructured},
	{"reuni", genReUnicode},
	{"rebad", genReInvalid},
	{"trigger", genTrigger},
	{"hook", genHook},
	{"list", genList},
	{"order", genOrder},
	{"long", genLong},
}
