package match_test

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

// oracle is a second, plain implementation of globs without sets and brace
// groups: the pattern turned into a Go regexp.
func oracle(p string) (*regexp.Regexp, bool) {
	if !utf8.ValidString(p) || strings.ContainsAny(p, "{}[") {
		return nil, false
	}
	var b strings.Builder
	b.WriteString(`(?s)^`)
	rs := []rune(p)
	star := false // a '*' among the wildcards just before
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch c {
		case '*':
			b.WriteString(".*")
			star = true
			continue
		case '?':
			b.WriteString(".")
			continue
		case '\\':
			if i+1 == len(rs) {
				if star {
					return nil, false
				}
				continue
			}
			i++
			c = rs[i]
		}
		star = false
		if c < 128 && (c|0x20) >= 'a' && (c|0x20) <= 'z' {
			b.WriteString("[" + string(c|0x20) + string(c&^0x20) + "]")
		} else {
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString(`$`)
	re, err := regexp.Compile(b.String())
	return re, err == nil
}

// required checks the contract a trigger index relies on.
func required(t *testing.T, p *match.Pattern, text string, matched bool) {
	t.Helper()
	if l, ok := p.Required(); ok && matched && !l.In(text) {
		t.Errorf("%s %q matches %q without required %q (fold %v)", p.Style(), p, text, l.Text, l.Fold)
	}
}

func FuzzGlob(f *testing.F) {
	for _, s := range [][2]string{{"h*d", "Hello World"}, {"*{a|b?}* [^x-z]", "a bq y"}, {"a*?b\\", "axxb"}, {"{[}]}", "}"}, {"[a-", ""}, {"*é?", "éé\xff"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, text string) {
		if len(pattern) > 200 || len(text) > 2000 {
			return
		}
		p, err := match.Compile(match.Glob, pattern)
		if err != nil {
			if !strings.HasPrefix(err.Error(), "glob error: ") {
				t.Fatal(err)
			}
			return
		}
		got := p.Match(text)
		required(t, p, text, got)
		if re, ok := oracle(pattern); ok && utf8.ValidString(text) {
			if want := re.MatchString(text); got != want {
				t.Errorf("glob %q on %q = %v, want %v", pattern, text, got, want)
			}
		}
	})
}

func FuzzRegexp(f *testing.F) {
	for _, s := range [][2]string{{"a(b+)c", "xxabbbc"}, {"ok\\.?x{2,3}", "OK.xx"}, {"(?i)Ab|c", "ab"}, {"[]a]bc+d*e", "]bccee"}, {"a{,2}z[[:alpha:]]q", "zaq"}, {"k(s)\\x41", "\u212a\u017fA"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, text string) {
		if len(pattern) > 60 || len(text) > 200 {
			return
		}
		p, err := match.Compile(match.Regexp, pattern)
		if err != nil {
			return
		}
		c, ok := p.Find(text)
		if ok != p.Match(text) {
			t.Error("Find and Match differ")
		}
		if ok {
			s, e := c.Span(0)
			if s < 0 || e > len(text) || c.Count() < 1 {
				t.Errorf("span %d %d", s, e)
			}
			_ = c.Left() + c.Group(0) + c.Group(1) + c.Right()
		}
		// An added empty branch that cannot match changes no meaning and turns
		// the prefilter off.
		bare, err := match.Compile(match.Regexp, "(?:"+pattern+")|(?!)")
		if err != nil {
			return
		}
		if _, ok := bare.Required(); ok {
			t.Fatal("oracle is prefiltered")
		}
		required(t, p, text, bare.Match(text))
	})
}
