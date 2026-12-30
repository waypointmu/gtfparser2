package match

import (
	"errors"
	"fmt"

	pcre "github.com/waypointmu/go-pcre"
)

// CurlyWarning is what the reference says, unless %warn_curly_re is off, when
// a regexp contains a '{' that older versions read differently (PAT-13).
const CurlyWarning = "Warning: regexp contains '{', which has a new meaning in version 5.0.  (This warning can be disabled with '/set warn_curly_re=off'.)"

// NeedsCurlyWarning reports whether using the regexp src should print
// CurlyWarning. Like tf it looks only at the first unescaped '{', inside a
// class or not, and warns if a digit or a comma follows it. It applies whether
// or not src compiles, and the warning comes first.
func NeedsCurlyWarning(src string) bool {
	for i := 0; i+1 < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '{':
			c := src[i+1]
			return c == ',' || (c >= '0' && c <= '9')
		}
	}
	return false
}

// RegexpError is a regexp that did not compile.
type RegexpError struct {
	Char int // position in the pattern, counted in bytes from 0, as tf does
	Msg  string
}

func (e *RegexpError) Error() string {
	return fmt.Sprintf("regexp error: character %d: %s", e.Char, e.Msg)
}

func regexpError(src string, err error) error {
	var pe *pcre.Error
	if !errors.As(err, &pe) {
		return &RegexpError{Msg: err.Error()}
	}
	off := min(max(pe.Offset, 0), len(src))
	return &RegexpError{Char: off, Msg: pe.Msg}
}

// Captures holds what a regexp match captured (PAT-14). The strings it returns
// are slices of the matched text: copy one before keeping it beyond the line.
// The zero value is the cleared state, in which everything is empty (PAT-17).
type Captures struct {
	text string
	off  []int
}

// Count is what regmatch() returns: 0 when cleared, else 1 plus the number of
// the highest group that took part (PAT-15).
func (c Captures) Count() int {
	for n := len(c.off)/2 - 1; n >= 0; n-- {
		if c.off[2*n] >= 0 {
			return n + 1
		}
	}
	return 0
}

// Group returns %Pn: 0 is the whole match; a group that is unused or does not
// exist is empty.
func (c Captures) Group(n int) string {
	if n < 0 || n >= len(c.off)/2 || c.off[2*n] < 0 || c.off[2*n+1] < c.off[2*n] {
		return ""
	}
	return c.text[c.off[2*n]:c.off[2*n+1]]
}

// Left returns %PL, the text before the match.
func (c Captures) Left() string {
	if len(c.off) == 0 {
		return ""
	}
	return c.text[:c.off[0]]
}

// Right returns %PR, the text after the match.
func (c Captures) Right() string {
	if len(c.off) == 0 {
		return ""
	}
	return c.text[c.off[1]:]
}

// Span returns the byte offsets of group n, or -1, -1.
func (c Captures) Span(n int) (start, end int) {
	if n < 0 || n >= len(c.off)/2 {
		return -1, -1
	}
	return c.off[2*n], c.off[2*n+1]
}

// Find is Match that also returns the captures. For styles other than regexp
// the captures are always the zero value; see SetsCaptures.
func (p *Pattern) Find(text string) (Captures, bool) { return p.FindFrom(text, 0) }

// FindFrom is Find for a regexp match starting at or after byte offset start,
// used to visit every match on a line. Other styles ignore start.
func (p *Pattern) FindFrom(text string, start int) (Captures, bool) {
	if p.style != Regexp {
		return Captures{}, p.Match(text)
	}
	if p.hasReq && !p.req.In(text) {
		return Captures{}, false
	}
	off := p.re.Match(text, start, false)
	if off == nil {
		return Captures{}, false
	}
	return Captures{text, off}, true
}

// NumCaptures is the number of parenthesised groups of a regexp, else 0.
func (p *Pattern) NumCaptures() int {
	if p.re == nil {
		return 0
	}
	return p.re.NumCaptures()
}
