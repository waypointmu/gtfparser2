package match

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// A glob is compiled to segments separated by '*'. Every node in a segment
// consumes a number of bytes that depends only on where it starts, and a later
// start never ends earlier. So the earliest place a middle segment fits is
// always the best one, and matching never backtracks more than one segment:
// the cost is at most (text length x pattern length).

type nodeKind uint8

const (
	nLit  nodeKind = iota // literal text, folded to lower case
	nAny                  // ?
	nSet                  // [...]
	nWord                 // {...}
)

type gnode struct {
	kind nodeKind
	lit  string
	wide bool // lit has characters outside ASCII
	ks   bool // lit has 'k' or 's', whose other forms are outside ASCII
	set  *charSet
	alts []*glob // nWord: the alternatives, each matched against the whole word
}

type glob struct {
	segs  [][]gnode // len(segs)-1 is the number of '*' (runs count once)
	never bool      // a pattern that is accepted but cannot match
}

// GlobError is a malformed glob (PAT-8).
type GlobError struct{ Msg string }

func (e *GlobError) Error() string { return "glob error: " + e.Msg }

const (
	errOpenSet   = "unmatched '['"
	errOpenBrace = "unmatched '{'"
	errNested    = "nested '{'"
	errSpace     = "space inside '{...}' can never match"
)

func isSpace(c byte) bool { return c == ' ' || (c >= '\t' && c <= '\r') }

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// checkGlob returns the first fault from the left, or nil.
func checkGlob(p string) error {
	open := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; c {
		case '\\':
			i++
		case '[':
			_, end, ok := parseSet(p, i)
			if !ok {
				return &GlobError{errOpenSet}
			}
			i = end - 1
		case '{':
			if open {
				return &GlobError{errNested}
			}
			if i > 0 && !isSpace(p[i-1]) && !strings.ContainsRune("*?]", rune(p[i-1])) {
				r, _ := utf8.DecodeLastRuneInString(p[:i])
				return &GlobError{"'" + string(r) + "' before '{' can never match"}
			}
			open = true
		case '}':
			// Checked even when no '{' is open.
			open = false
			if i+1 < len(p) && !isSpace(p[i+1]) && !strings.ContainsRune("*?[", rune(p[i+1])) {
				r, _ := utf8.DecodeRuneInString(p[i+1:])
				return &GlobError{"'" + string(r) + "' after '}' can never match"}
			}
		default:
			if open && isSpace(c) {
				return &GlobError{errSpace}
			}
		}
	}
	if open {
		return &GlobError{errOpenBrace}
	}
	return nil
}

func compileGlob(p string) (*glob, error) {
	if err := checkGlob(p); err != nil {
		return nil, err
	}
	g := &glob{}
	g.parse(p)
	return g, nil
}

// parse fills g from p, which has passed checkGlob (or is one alternative of a
// brace group of such a pattern).
func (g *glob) parse(p string) {
	var seg []gnode
	var lit []byte
	flush := func() {
		if len(lit) > 0 {
			text, wide := foldLiteral(lit)
			ks := strings.ContainsAny(text, "ks")
			seg = append(seg, gnode{kind: nLit, lit: text, wide: wide, ks: ks})
			lit = lit[:0]
		}
	}
	starRun := false // a '*' stands among the wildcards just before i
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch c {
		case '*':
			if !starRun || len(seg) > 0 || len(lit) > 0 {
				flush()
				g.segs = append(g.segs, seg)
				seg = nil
			}
			starRun = true
			continue
		case '?':
			flush()
			seg = append(seg, gnode{kind: nAny})
			continue // keeps starRun
		case '\\':
			if i+1 == len(p) {
				// A final backslash is ignored (PAT-21), except that after a
				// '*' the reference then matches nothing.
				if starRun {
					g.never = true
				}
				continue
			}
			i++
			lit = append(lit, p[i])
		case '[':
			flush()
			set, end, _ := parseSet(p, i)
			seg = append(seg, gnode{kind: nSet, set: set})
			i = end - 1
		case '{':
			flush()
			n, end := g.parseWord(p, i)
			seg = append(seg, n)
			i = end
		default:
			lit = append(lit, c)
		}
		starRun = false
	}
	flush()
	g.segs = append(g.segs, seg)
}

// parseWord reads the brace group at p[i] and returns it with the index of its
// closing brace. The group ends at the first '}' that has no backslash, even
// one inside a set; such a pattern is accepted and matches nothing. '|' inside
// a set does not separate alternatives.
func (g *glob) parseWord(p string, i int) (gnode, int) {
	end := i + 1
	for end < len(p) && p[end] != '}' {
		if p[end] == '\\' {
			end++
		}
		end++
	}
	body := p[i+1 : min(end, len(p))]
	n := gnode{kind: nWord}
	start := 0
	alt := func(to int) {
		a := &glob{}
		a.parse(body[start:to])
		n.alts = append(n.alts, a)
	}
	for j := 0; j < len(body); j++ {
		switch body[j] {
		case '\\':
			j++
		case '[':
			_, e, ok := parseSet(body, j)
			if !ok {
				g.never = true
				return n, end
			}
			j = e - 1
		case '|':
			alt(j)
			start = j + 1
		}
	}
	alt(len(body))
	return n, end
}

type runeRange struct{ lo, hi rune }

type charSet struct {
	neg    bool
	ranges []runeRange // ends folded by rangeEnd
}

// Case folding in globs is that of our regexps: two characters are the same if
// they are in one unicode.SimpleFold orbit, in every alphabet (PAT-9; tf folds
// only ASCII outside sets).

// fold returns the character that stands for r's orbit: the lower-case ASCII
// letter if there is one, else the smallest.
func fold(r rune) rune {
	if r < utf8.RuneSelf {
		return rune(lower(byte(r)))
	}
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < utf8.RuneSelf {
			return rune(lower(byte(f)))
		}
		least = min(least, f)
	}
	return least
}

// rangeEnd is the lower case of an end of a set's range, or the end itself
// where lower case is another letter to a regexp (İ).
func rangeEnd(r rune) rune {
	if l := unicode.ToLower(r); fold(l) == fold(r) {
		return l
	}
	return r
}

func (s *charSet) has(r rune) bool {
	for f := r; ; {
		l := rangeEnd(f)
		for _, x := range s.ranges {
			if l >= x.lo && l <= x.hi {
				return !s.neg
			}
		}
		if f = unicode.SimpleFold(f); f == r {
			return s.neg
		}
	}
}

// foldLiteral folds a literal. Bytes that are not UTF-8 are kept.
func foldLiteral(lit []byte) (text string, wide bool) {
	out := make([]byte, 0, len(lit))
	for i := 0; i < len(lit); {
		if c := lit[i]; c < utf8.RuneSelf {
			out = append(out, lower(c))
			i++
			continue
		}
		wide = true
		r, w := utf8.DecodeRune(lit[i:])
		if r == utf8.RuneError && w == 1 {
			out = append(out, lit[i])
		} else {
			f := fold(r)
			wide = wide || f < utf8.RuneSelf // ſ or the Kelvin sign
			out = utf8.AppendRune(out, f)
		}
		i += w
	}
	return string(out), wide
}

// foldPrefix matches the folded literal t at s[i] character by character and
// returns where it ends, or -1.
func foldPrefix(s string, i int, t string) int {
	for j := 0; j < len(t); {
		if i >= len(s) {
			return -1
		}
		a, wa := decode(s, i)
		b, wb := decode(t, j)
		if a != b && fold(a) != b {
			return -1
		}
		i += wa
		j += wb
	}
	return i
}

// parseSet reads the set that opens at p[i] and returns the index after its
// ']'. The first ']' without a backslash closes it, so "[]" is empty.
func parseSet(p string, i int) (*charSet, int, bool) {
	s := &charSet{}
	i++
	if i < len(p) && p[i] == '^' {
		s.neg = true
		i++
	}
	next := func() (rune, bool) {
		if i < len(p) && p[i] == '\\' {
			i++
		}
		if i >= len(p) {
			return 0, false
		}
		r, w := decode(p, i)
		i += w
		return rangeEnd(r), true
	}
	for i < len(p) {
		if p[i] == ']' {
			return s, i + 1, true
		}
		lo, ok := next()
		if !ok {
			break
		}
		hi := lo
		if i+1 < len(p) && p[i] == '-' && p[i+1] != ']' {
			i++
			if hi, ok = next(); !ok {
				break
			}
		}
		s.ranges = append(s.ranges, runeRange{lo, hi})
	}
	return nil, 0, false
}

// decode returns the character at s[i]. A byte that is not valid UTF-8 is one
// character that only '?', '*' and a negated set accept.
func decode(s string, i int) (rune, int) {
	if c := s[i]; c < utf8.RuneSelf {
		return rune(c), 1
	}
	r, w := utf8.DecodeRuneInString(s[i:])
	if r == utf8.RuneError && w == 1 {
		return 0xDC00 + rune(s[i]), 1
	}
	return r, w
}

// at matches seg starting at s[i] and returns where it ends, or -1.
func at(seg []gnode, s string, i int) int {
	for k := range seg {
		n := &seg[k]
		switch n.kind {
		case nLit:
			if n.wide {
				if i = foldPrefix(s, i, n.lit); i < 0 {
					return -1
				}
				continue
			}
			if len(s)-i < len(n.lit) || !equalLower(s[i:i+len(n.lit)], n.lit) {
				if !n.ks {
					return -1
				}
				if i = foldPrefix(s, i, n.lit); i < 0 {
					return -1
				}
				continue
			}
			i += len(n.lit)
		case nAny:
			if i >= len(s) {
				return -1
			}
			_, w := decode(s, i)
			i += w
		case nSet:
			if i >= len(s) {
				return -1
			}
			r, w := decode(s, i)
			if !n.set.has(r) {
				return -1
			}
			i += w
		case nWord:
			// A word is a run of non-blanks that starts the text or follows a
			// blank (PAT-6). It may be empty.
			if i > 0 && !isSpace(s[i-1]) {
				return -1
			}
			j := i
			for j < len(s) && !isSpace(s[j]) {
				j++
			}
			if !anyMatch(n.alts, s[i:j]) {
				return -1
			}
			i = j
		}
	}
	return i
}

func anyMatch(alts []*glob, word string) bool {
	for _, a := range alts {
		if a.match(word) {
			return true
		}
	}
	return false
}

// equalLower compares s, folding its ASCII letters, with the lower-case t of
// the same length.
func equalLower(s, t string) bool {
	for i := 0; i < len(t); i++ {
		if lower(s[i]) != t[i] {
			return false
		}
	}
	return true
}

// skip returns the next position at or after i where seg could start, or -1.
func skip(seg []gnode, s string, i int) int {
	if len(seg) > 0 && seg[0].kind == nLit {
		c := seg[0].lit[0]
		if c >= utf8.RuneSelf {
			return i // its other case may start with another byte
		}
		if c < 'a' || c > 'z' {
			j := strings.IndexByte(s[i:], c)
			if j < 0 {
				return -1
			}
			return i + j
		}
		// The first byte of ſ, or of the Kelvin sign.
		other := c
		switch c {
		case 's':
			other = 0xc5
		case 'k':
			other = 0xe2
		}
		for ; i < len(s); i++ {
			if s[i]|0x20 == c || s[i] == other {
				return i
			}
		}
		return -1
	}
	return i
}

func (g *glob) match(s string) bool {
	if g.never {
		return false
	}
	i := at(g.segs[0], s, 0)
	if i < 0 {
		return false
	}
	last := len(g.segs) - 1
	if last == 0 {
		return i == len(s)
	}
	for k := 1; k <= last; k++ {
		seg := g.segs[k]
		if k == last && len(seg) == 0 {
			return true
		}
		found := false
		for j := i; ; {
			if j = skip(seg, s, j); j < 0 {
				return false
			}
			if e := at(seg, s, j); e >= 0 && (k < last || e == len(s)) {
				i, found = e, true
				break
			}
			if j >= len(s) {
				break
			}
			_, w := decode(s, j)
			j += w
		}
		if !found {
			return false
		}
	}
	return true
}
