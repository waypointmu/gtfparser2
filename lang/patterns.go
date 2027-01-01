package lang

import "github.com/waypointmu/gtfparser2/v2/internal/match"

// matchPatterns is internal/match as the engine's pattern compiler.
type matchPatterns struct{ cache *match.Cache }

var matchStyles = [...]match.Style{
	MatchSimple: match.Simple, MatchGlob: match.Glob, MatchRegexp: match.Regexp, MatchSubstr: match.Substr,
}

func newPatterns() Patterns { return matchPatterns{match.NewCache(512)} }

func (m matchPatterns) Compile(style MatchStyle, pattern string) (Matcher, error) {
	p, err := m.cache.Compile(matchStyles[style], pattern)
	if err != nil {
		return nil, err
	}
	return matchPattern{p}, nil
}

type matchPattern struct{ p *match.Pattern }

// Groups and MatchFrom serve /def -P.
func (m matchPattern) Groups() int { return m.p.NumCaptures() }

func (m matchPattern) MatchFrom(text string, start int) ([]int, bool) {
	c, ok := m.p.FindFrom(text, start)
	if !ok {
		return nil, false
	}
	var groups []int
	for n := range c.Count() {
		s, e := c.Span(n)
		groups = append(groups, s, e)
	}
	return groups, true
}

// Required is the text every match contains, for the trigger index.
func (m matchPattern) Required() (match.Literal, bool) { return m.p.Required() }

// Match returns the byte offsets of the captures of a regexp, two per group.
func (m matchPattern) Match(text string) ([]int, bool) {
	if !m.p.SetsCaptures() {
		return nil, m.p.Match(text)
	}
	c, ok := m.p.Find(text)
	if !ok {
		return nil, false
	}
	var groups []int
	for n := range c.Count() {
		start, end := c.Span(n)
		groups = append(groups, start, end)
	}
	return groups, true
}
