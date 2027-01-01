package lang

// Attributes of parts of a line: /def -P, and what a line arrived with (MAC-20,
// TRG-04).

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser2/v2/attr"
)

// partAttr is one "group attributes" of a -P option.
type partAttr struct {
	group int // a capture group, or partLeft or partRight
	style string
}

const (
	partLeft  = -1 // -PL: the text before a match
	partRight = -2 // -PR: the text after it
)

// partMatcher is a Matcher that can visit every match of a line.
type partMatcher interface {
	// MatchFrom is the group offsets of the first match at or after start.
	MatchFrom(text string, start int) ([]int, bool)
	// Groups is the number of parenthesised groups.
	Groups() int
}

// parsePartial reads "[n]attrs[;[n]attrs...]".
func (in *Interp) parsePartial(arg string) (parts []partAttr, err error) {
	for _, item := range strings.Split(arg, ";") {
		if item == "" {
			continue
		}
		p := partAttr{}
		i := 0
		switch item[0] {
		case 'L':
			p.group, i = partLeft, 1
		case 'R':
			p.group, i = partRight, 1
		default:
			for i < len(item) && isDigit(item[i]) {
				i++
			}
			if i > 0 {
				if p.group, err = strconv.Atoi(item[:i]); err != nil {
					return nil, fmt.Errorf("invalid -P group %q", item[:i])
				}
			}
		}
		a, ok := parseAttrs(item[i:], in.text("hiliteattr"))
		if !ok {
			return nil, fmt.Errorf("invalid display attribute %q", item[i:])
		}
		if p.style = a.style; p.style != "" {
			parts = append(parts, p)
		} else {
			parts = append(parts, partAttr{group: p.group})
		}
	}
	return parts, nil
}

// checkPartial refuses a group the pattern does not have.
func checkPartial(m Matcher, parts []partAttr) error {
	pm, ok := m.(partMatcher)
	if !ok {
		return nil
	}
	for _, p := range parts {
		if n := pm.Groups(); p.group > n {
			return fmt.Errorf("-P%d: trigger has only %d subexpressions", p.group, n)
		}
	}
	return nil
}

// applyParts styles every match of m's pattern on the line.
func (in *Interp) applyParts(p *pass, m *Macro) {
	s := &m.spec
	if len(s.parts) == 0 || s.pattern == nil || !in.enumOn(in.vHilite) {
		return
	}
	pm, every := s.pattern.(partMatcher)
	for from := 0; from <= len(p.text); {
		var off []int
		var ok bool
		if every {
			off, ok = pm.MatchFrom(p.text, from)
		} else {
			off, ok = s.pattern.Match(p.text)
		}
		if !ok || len(off) < 2 {
			return
		}
		for _, part := range s.parts {
			start, end := -1, -1
			switch {
			case part.group == partLeft:
				start, end = 0, off[0]
			case part.group == partRight:
				start, end = off[1], len(p.text)
			case 2*part.group+1 < len(off):
				start, end = off[2*part.group], off[2*part.group+1]
			}
			if start >= 0 && part.style != "" {
				p.spans = attr.Add(p.spans, start, end, part.style)
			}
		}
		if !every {
			return
		}
		// An empty match moves on by one character.
		next := off[1]
		if next <= from || next == off[0] {
			_, n := utf8.DecodeRuneInString(p.text[min(next, len(p.text)):])
			next += max(n, 1)
		}
		from = next
	}
}

// lineSpans copies the spans a line arrived with, cut to its text.
func lineSpans(text string, spans []HistorySpan) []HistorySpan {
	out := slices.Clone(spans)
	out = slices.DeleteFunc(out, func(s HistorySpan) bool { return s.Start < 0 || s.End > len(text) || s.End <= s.Start })
	if len(out) == 0 {
		return nil
	}
	return out
}
