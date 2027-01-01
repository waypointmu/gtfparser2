package match_test

import (
	"errors"
	"strings"
	"testing"
	"unicode"

	pcre "github.com/waypointmu/go-pcre"
	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

type row struct {
	pattern, text string
	want          bool
}

func check(t *testing.T, style match.Style, rows []row) {
	t.Helper()
	for _, r := range rows {
		p, err := match.Compile(style, r.pattern)
		if err != nil {
			t.Errorf("%s %q: %v", style, r.pattern, err)
			continue
		}
		if got := p.Match(r.text); got != r.want {
			t.Errorf("%s %q on %q = %v, want %v", style, r.pattern, r.text, got, r.want)
		}
	}
}

func TestPAT1_Styles(t *testing.T) {
	for v, want := range map[string]match.Style{
		"simple": match.Simple, "Glob": match.Glob, "REGEXP": match.Regexp, "substr": match.Substr,
		"0": match.Simple, "1": match.Glob, "2": match.Regexp, "3": match.Substr, "01": match.Glob,
	} {
		if got, err := match.ParseStyle(v); err != nil || got != want {
			t.Errorf("ParseStyle(%q) = %v, %v", v, got, err)
		}
	}
}

func TestPAT2_Case(t *testing.T) {
	check(t, match.Simple, []row{{"Hi There", "Hi There", true}, {"Hi There", "hi there", false}, {"Hi There", "say Hi There", false}})
	check(t, match.Substr, []row{{"Hi", "say Hi There", true}, {"Hi", "hi there", false}, {`a\*`, `a*`, false}, {`a\*`, `a\*`, true}})
	check(t, match.Glob, []row{{"hi*", "Hi There", true}, {"hi*", "say Hi There", false}})
	check(t, match.Regexp, []row{{"^hi", "Hi There", true}, {"abc", "xABCx", true}, {"Abc", "abc", false}})
}

func TestPAT3_Errors(t *testing.T) {
	for _, v := range []string{"", "bogus", "reg", "g", "4", "-1", "+1", "1x", "99999999999999999999"} {
		_, err := match.ParseStyle(v)
		var se *match.StyleError
		if !errors.As(err, &se) {
			t.Errorf("ParseStyle(%q): %v", v, err)
			continue
		}
		if want := `Invalid -m value "` + v + `".  Valid values are: simple (0), glob (1), regexp (2), substr (3)`; err.Error() != want {
			t.Errorf("message %q", err)
		}
	}
	for style, src := range map[match.Style]string{match.Glob: "[ab", match.Regexp: "(ab"} {
		if p, err := match.Compile(style, src); err == nil || p != nil {
			t.Errorf("%s %q compiled", style, src)
		}
	}
}

func TestPAT4_Glob(t *testing.T) {
	check(t, match.Glob, []row{
		{"h*d", "Hello World", true}, {"h?llo", "hallo", true}, {"a[b]c", "ABC", true}, {`a\*b`, "a*b", true},
		{`a\*b`, "axb", false}, {"a[-]b", "a-b", true}, {"[^a-c]*", "Bob", false}, {"ab", "xab", false},
		{"a*a", "a", false}, {"*?*", "", false}, {"a*b*c", "aXbYcZ", false}, {"**a**", "xxaxx", true},
		// Set corners, recorded from tf.
		{"[]", "x", false}, {"[]a]", "a", false}, {"[^]", "x", true}, {"[^]]", "x", false},
		{"[a-]", "-", true}, {"[-a]", "-", true}, {`[\]]`, "]", true}, {"[z-a]", "z", false},
		{"[A-z]", "_", false}, {"[a-Z]", "m", true}, {"[Z-a]", "b", false}, {"[@-B]", "a", true},
		{`[a\-c]`, "b", false}, {`[a\-c]`, "-", true}, {"[a-c-e]", "d", false}, {"[a-c-e]", "e", true},
		{"[--a]", "0", true}, {"[a--]", "0", false}, {"[a-]b]", "-b]", true}, {"[!a]", "b", false},
	})
}

func TestPAT5_Braces(t *testing.T) {
	check(t, match.Glob, []row{
		{"{hi|yo} *", "yo there", true}, {"{hi|yo} *", "yoyo there", false},
		{"{h?llo}", "hello", true}, {"{[ab]c}", "bc", true}, {"{a*}", "abc", true}, {"{a*}", "a c", false},
		{`{a\|b}`, "a|b", true}, {`{a\|b}`, "a", false}, {`{a\}}`, "a}", true}, {"{a[|b]c}", "a|c", true},
		{"{}", "", true}, {"{a|}", "", true}, {"*{}*", "a b", false}, {"*{}*", "a  b", true},
		// A '}' inside a set ends the group early: accepted, never matches.
		{"{x|[}]}", "x", false}, {"{[}]}", "}", false}, {`{[\}]}`, "}", true},
	})
}

func TestPAT6_WordBoundary(t *testing.T) {
	check(t, match.Glob, []row{
		{"{foo} *", "foo, x", false}, {"*{foo}*", "x foo y", true}, {"*{foo}*", "xfoo y", false},
		{"x?{foo}", "x.foo", false}, {"x?{foo}", "x\tfoo", true}, {"x {foo}", "x\tfoo", false},
		{"*{foo}", "x\tfoo", true}, {"*{foo}", "x\nfoo", true}, {"{foo}*", "foo\tbar", true},
		{"{foo}", "foo\t", false}, {"{foo}*", "foo\u00a0bar", false}, {"[x ]{a}", "xa", false},
		{"{foo} *", "foo\tx", false}, {`a\*{b}`, "a*b", false}, {"a]{b}", "a]b", false},
	})
}

func TestPAT7_OneWord(t *testing.T) {
	check(t, match.Glob, []row{{"{*}", "one", true}, {"{*}", "one two", false}, {"{*}", "a\tb", false}, {"{*}", "", true}, {"{*}", " ", false}, {"{*}*{*}", "ab", false}})
}

func TestPAT8_Malformed(t *testing.T) {
	for src, want := range map[string]string{
		"x{a}": "'x' before '{' can never match", "{a}x": "'x' after '}' can never match",
		"{a b}": "space inside '{...}' can never match", "{a\tb}": "space inside '{...}' can never match",
		"[ab": "unmatched '['", "{ab": "unmatched '{'", "{a{b}}": "nested '{'",
		"{a}{b}": "'{' after '}' can never match", "a}b": "'b' after '}' can never match",
		`{a}\*`: `'\' after '}' can never match`, `\[{b}`: "'[' before '{' can never match",
		"{a[b}c]": "unmatched '{'", "{[ab}": "unmatched '['", `{a\`: "unmatched '{'", `[a\`: "unmatched '['",
		"é{a}": "'é' before '{' can never match", "{a}é": "'é' after '}' can never match",
	} {
		_, err := match.Compile(match.Glob, src)
		if err == nil || err.Error() != "glob error: "+want {
			t.Errorf("%q: %v, want %s", src, err, want)
		}
	}
	for _, ok := range []string{"a}", "}", "{a}*", "{a}?", "{a}[b]", "]{a}", "?{a}", `a\ {c}`, `a\*{b}`, "{a} }", "{a[ ]}"} {
		if _, err := match.Compile(match.Glob, ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

// Deliberate difference from tf: globs ignore case in every alphabet; tf folds only ASCII
// outside sets.
func TestPAT9_CaseInAllAlphabets(t *testing.T) {
	check(t, match.Glob, []row{{"abc", "ABC", true}, {"äpfel", "ÄPFEL", true}, {"É", "é", true}, {"{ä}", "Ä", true},
		{"*москва*", "в МОСКВЕ", false}, {"*москва*", "это МОСКВА!", true}, {"*René*", "RENÉ", true},
		{"a*ÉB", "Axxéb", true}, {"σ", "Σ", true}, {"é", "e", false},
		{"[é]", "É", true}, {"[É]", "é", true}, {"[^é]", "É", false}, {"[À-Ö]", "é", true},
		{"[σ]", "Σ", true}, {"[σ]", "ς", true}, {"[k]", "\u212a", true}, {"[ǅ]", "ǆ", true},
		{"ᾳ", "ᾼ", true}, {"[ᾼ]", "ᾳ", true}, {"ǅ", "Ǆ", true}, {"i", "İ", false}, {"[İ]", "i", false}, {"i", "ı", false},
		{"s", "ſ", true}, {"*s*", "aſb", true}, {"*k", "a\u212a", true}, {"*sword*", "SWORD", true}, {"µ", "Μ", true}})
}

func TestPAT10_PCRE(t *testing.T) {
	check(t, match.Regexp, []row{{"x(?=y)", "xy", true}, {`(a)\1`, "aa", true}, {"[[:digit:]]+", "ab1", true}, {`\bfoo\b`, "afoob", false}})
}

func TestPAT12_SmartCase(t *testing.T) {
	check(t, match.Regexp, []row{
		{"abc", "ABC", true}, {"Abc", "abc", false}, {"(?-i)abc", "ABC", false}, {"(?i)Abc", "abc", true},
		{`a\Bc`, "ac", true}, {`\Sbc`, "ABC", true}, {"é", "É", true}, {"straße", "STRASSE", false},
		{"ok", "OK", true}, {"ok", "O\u212a", true}, {"is", "I\u017f", true},
	})
}

func TestPAT13_CompileError(t *testing.T) {
	_, err := match.Compile(match.Regexp, "(ab")
	var re *match.RegexpError
	if !errors.As(err, &re) || !strings.HasPrefix(err.Error(), "regexp error: character 3: ") {
		t.Fatalf("%v", err)
	}
	for src, want := range map[string]bool{"a{2}": true, "a{,3}": true, "[{1]": true, `a\\{2}`: true, "x{a": false, `a\{2}`: false, "a(b)": false} {
		if match.NeedsCurlyWarning(src) != want {
			t.Errorf("%q: warning %v", src, !want)
		}
	}
}

// Only the first unescaped '{' decides (recorded from tf, MQ-11).
func TestPAT13_CurlyWarningFirstBraceOnly(t *testing.T) {
	for src, want := range map[string]bool{
		"x{a}{2}": false, "x{ab{2}": false, "a{b}c{,3}": false, "{{2": false, "x{{2": false,
		"[{]a{2}": false, "{a}{b}{3}": false, `\Q{\E{2}`: false, `a\\{b{2}`: false,
		"{2}x{a": true, "a{2}{b}": true, "x{1}y{a}": true, "x{,": true,
		`a\{b{2}`: true, `a\{{2}`: true, `[\{]{2}`: true, `\x{41}`: true, `a\\{2}`: true,
		`a\\\{2}`: false, "{": false, "": false,
	} {
		if match.NeedsCurlyWarning(src) != want {
			t.Errorf("%q: want %v", src, want)
		}
	}
}

func find(t *testing.T, pattern, text string) (match.Captures, bool) {
	t.Helper()
	p, err := match.Compile(match.Regexp, pattern)
	if err != nil {
		t.Fatal(err)
	}
	return p.Find(text)
}

func TestPAT14_Captures(t *testing.T) {
	c, _ := find(t, "a(b+)c", "xxabbbcyy")
	got := []string{c.Group(0), c.Group(1), c.Group(2), c.Group(-1), c.Group(1 << 30), c.Left(), c.Right()}
	want := []string{"abbbc", "bbb", "", "", "", "xx", "yy"}
	if strings.Join(got, ",") != strings.Join(want, ",") || c.Count() != 2 {
		t.Fatalf("%q %d", got, c.Count())
	}
}

func TestPAT15_Count(t *testing.T) {
	for _, r := range []struct {
		p, s string
		n    int
	}{{"z", "abc", 0}, {"b", "abc", 1}, {"(a)(b)", "ab", 3}, {"(a)(z)?", "ab", 2}, {"(z)?(a)", "a", 3}, {"(a)|(b)", "b", 3}, {"(a)|(b)|c", "c", 1}, {`(?<name>\w+) (x)?(y)`, "hi y", 4}} {
		if c, _ := find(t, r.p, r.s); c.Count() != r.n {
			t.Errorf("%q %q: %d, want %d", r.p, r.s, c.Count(), r.n)
		}
	}
}

func TestPAT17_FailedMatchIsCleared(t *testing.T) {
	c, ok := find(t, "(z)", "a")
	if ok || c.Count() != 0 || c.Group(0) != "" || c.Left() != "" || c.Right() != "" {
		t.Fatalf("%v %v", ok, c)
	}
}

func TestPAT18_AlwaysEnds(t *testing.T) {
	for _, src := range []string{"^(a|aa)+$", "(a+)+b"} {
		if _, ok := find(t, src, strings.Repeat("a", 100)+"!"); ok {
			t.Errorf("%q matched", src)
		}
	}
	// The inputs the spec names.
	long := strings.Repeat("a", 5000)
	for _, text := range []string{long, long + "!b"} {
		if _, ok := find(t, "(a+)+b$", text+"!"); ok {
			t.Error("matched")
		}
		if _, ok := find(t, "(a+)+b", text); ok {
			t.Error("(a+)+b matched")
		}
	}
}

func TestPAT19_Newline(t *testing.T) {
	check(t, match.Glob, []row{{"a?c", "a\nc", true}, {"a*c", "a\nc", true}})
	check(t, match.Regexp, []row{{"a.c", "a\nc", true}, {"^c", "a\nc", false}, {"c$", "c\n", false}})
}

func TestPAT20_Characters(t *testing.T) {
	check(t, match.Glob, []row{{"?", "é", true}, {"??", "é", false}, {"[é]", "é", true}, {"[^é]", "é", false},
		{"[à-ö]", "é", true}, {"[🙂]", "🙂", true}, {"?", "\xff", true}, {"*??", "é", false}, {"[^a]", "\xff", true}, {"[ÿ]", "\xff", false}})
}

// Two places where tf is wrong and this package is deliberately not like it.
func TestPAT20_ReferenceDefectsNotCopied(t *testing.T) {
	check(t, match.Glob, []row{
		{"*é", "é", true}, {"*é*", "xéx", true}, {"a*é*b", "aéb", true},
		{"[^a]", "", false}, {"a[^b]", "a", false}, {"{a}[^b]", "a", false},
	})
}

func TestPAT21_TrailingBackslash(t *testing.T) {
	check(t, match.Glob, []row{
		{`a\`, "a", true}, {`a\`, `a\`, false}, {`a\\`, `a\`, true}, {`\`, "", true}, {`?\`, "x", true}, {`*a\`, "xa", true},
		{`*\`, "", false}, {`*\`, `a\`, false}, {`a*\`, "a", false}, {`**\`, "a", false}, {`*?\`, "a", false}, {`?*\`, "x", false},
	})
	if _, err := match.Compile(match.Regexp, `a\`); err == nil {
		t.Error(`regexp a\ compiled`)
	}
}

func TestPAT22_Empty(t *testing.T) {
	check(t, match.Glob, []row{{"", "", true}, {"", "x", false}, {"*", "", true}})
	c, ok := find(t, "", "abc")
	if !ok || c.Group(0) != "" || c.Left() != "" || c.Right() != "abc" {
		t.Fatalf("%v %v", ok, c)
	}
}

func TestPAT23_OnlyRegexpCaptures(t *testing.T) {
	for _, s := range []match.Style{match.Simple, match.Glob, match.Substr, match.Regexp} {
		p, err := match.Compile(s, "a")
		if err != nil {
			t.Fatal(err)
		}
		c, ok := p.Find("a")
		if !ok || p.SetsCaptures() != (s == match.Regexp) || (c.Count() != 0) != p.SetsCaptures() {
			t.Errorf("%s: %v %d", s, ok, c.Count())
		}
	}
}

func TestCache(t *testing.T) {
	c := match.NewCache(2)
	a, _ := c.Compile(match.Glob, "a*")
	if b, _ := c.Compile(match.Glob, "a*"); a != b {
		t.Error("compiled twice")
	}
	if r, _ := c.Compile(match.Regexp, "a*"); r == a {
		t.Error("style ignored")
	}
	_, e1 := c.Compile(match.Glob, "[")
	_, e2 := c.Compile(match.Glob, "[")
	if e1 == nil || e1 != e2 {
		t.Errorf("errors: %v %v", e1, e2)
	}
}

func TestNoAllocs(t *testing.T) {
	line := "Bob tells you 'the quick brown fox'"
	for _, c := range []struct {
		s   match.Style
		src string
	}{{match.Simple, "abc"}, {match.Substr, "fox"}, {match.Glob, "* tells you '*'"}, {match.Glob, "*{quick|slow}*fox*"}, {match.Regexp, `zebra (\d+)`}} {
		p, err := match.Compile(c.s, c.src)
		if err != nil {
			t.Fatal(err)
		}
		if n := testing.AllocsPerRun(100, func() { p.Match(line) }); n != 0 {
			t.Errorf("%s %q: %v allocs", c.s, c.src, n)
		}
	}
}

// A pattern that could backtrack exponentially must stay cheap as a glob.
func TestGlobNoBlowUp(t *testing.T) {
	check(t, match.Glob, []row{{strings.Repeat("*a", 30) + "*b", strings.Repeat("a", 5000), false}})
}

// A glob and a case-blind regexp agree on which characters are one letter.
func TestPAT9_AgreesWithRegexp(t *testing.T) {
	var letters []rune
	for r := rune('A'); r <= unicode.MaxRune; r++ {
		if unicode.SimpleFold(r) != r || unicode.ToLower(r) != r || unicode.ToUpper(r) != r {
			letters = append(letters, r)
		}
	}
	for _, p := range letters {
		lit, err := match.Compile(match.Glob, string(p))
		set, err2 := match.Compile(match.Glob, "*["+string(p)+"]")
		re, err3 := pcre.Compile("^"+string(p)+"$", pcre.Options{Caseless: true, UTF: true, UCP: true})
		if err != nil || err2 != nil || err3 != nil {
			t.Fatal(p, err, err2, err3)
		}
		// Every character that could be taken for p.
		near := []rune{p, unicode.ToLower(p), unicode.ToUpper(p), unicode.ToTitle(p)}
		for f := unicode.SimpleFold(p); f != p; f = unicode.SimpleFold(f) {
			near = append(near, f)
		}
		for _, q := range near {
			text := string(q)
			want := re.Match(text, 0, false) != nil
			if lit.Match(text) != want || set.Match(text) != want {
				t.Errorf("%U on %U: literal %v, set %v, regexp %v", p, q, lit.Match(text), set.Match(text), want)
			}
		}
	}
}
