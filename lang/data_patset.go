package lang

// Pattern sets (DATA-50 to DATA-53). Matching is by package match, through the
// engine's Patterns; an index over the literal each pattern requires keeps the
// number tried small.

import (
	"slices"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

type patMeta struct{ style MatchStyle }

type patEntry struct {
	style MatchStyle
	m     Matcher
	lit   match.Literal
}

func styleName(s MatchStyle) string { return matchStyles[s].String() }

// patIndex files each pattern under 4, 2 or 1 bytes of its literal, the
// longest it has, choosing the bytes with the fewest patterns so far. Patterns
// with no literal are tried on every text.
type patIndex struct {
	grams   map[uint64][]int // gram -> positions
	present [1024]uint64     // bit per hashed gram with a pattern
	widths  [5]int           // patterns filed under each width
	always  []int
	filed   map[int]uint64 // position -> gram
}

// gram packs n folded bytes of s from i, with n above them.
func gram(s string, i, n int) uint64 {
	g := uint64(n)
	for _, c := range []byte(s[i : i+n]) {
		g = g<<8 | uint64(foldByte(c))
	}
	return g
}

func gramBit(g uint64) uint64 { return g * 0x9E3779B97F4A7C15 >> 48 }

func (x *patIndex) Added(pos int, e *entry) {
	lit := e.X.(*patEntry).lit.Text
	n := 0
	switch {
	case len(lit) >= 4:
		n = 4
	case len(lit) >= 2:
		n = 2
	case len(lit) == 1:
		n = 1
	default:
		x.always = insertPosition(x.always, pos)
		return
	}
	var best uint64
	size := -1
	for i := 0; i+n <= len(lit) && size != 0; i++ {
		g := gram(lit, i, n)
		if k := len(x.grams[g]); size < 0 || k < size {
			best, size = g, k
		}
	}
	x.grams[best] = append(x.grams[best], pos)
	x.filed[pos] = best
	x.widths[n]++
	b := gramBit(best)
	x.present[b>>6] |= 1 << (b & 63)
}

func insertPosition(list []int, pos int) []int {
	i, _ := slices.BinarySearch(list, pos)
	return slices.Insert(list, i, pos)
}

func (x *patIndex) Removed(pos int, _ *entry) {
	g, ok := x.filed[pos]
	if !ok {
		if i, found := slices.BinarySearch(x.always, pos); found {
			x.always = slices.Delete(x.always, i, i+1)
		}
		return
	}
	delete(x.filed, pos)
	x.widths[g>>(8*widthOf(g))]--
	if rest := slices.DeleteFunc(x.grams[g], func(p int) bool { return p == pos }); len(rest) > 0 {
		x.grams[g] = rest
	} else {
		delete(x.grams, g) // the bit stays: it only costs a lookup
	}
}

func widthOf(g uint64) int {
	switch {
	case g >= 4<<32:
		return 4
	case g >= 2<<16:
		return 2
	}
	return 1
}

func patternIndex(s *store) *patIndex {
	if x, ok := s.Index.(*patIndex); ok {
		return x
	}
	x := &patIndex{grams: map[uint64][]int{}, filed: map[int]uint64{}}
	s.All(func(pos int, e *entry) bool { x.Added(pos, e); return true })
	s.Index = x
	return x
}

// candidates are the positions of the patterns that may match, in order.
func (x *patIndex) candidates(text string) []int {
	at := slices.Clone(x.always)
	found := false
	for _, n := range [...]int{4, 2, 1} {
		if x.widths[n] == 0 {
			continue
		}
		for i := 0; i+n <= len(text); i++ {
			g := gram(text, i, n)
			if b := gramBit(g); x.present[b>>6]&(1<<(b&63)) != 0 {
				if list := x.grams[g]; len(list) > 0 {
					at = append(at, list...)
					found = true
				}
			}
		}
	}
	if found {
		slices.Sort(at)
		at = slices.Compact(at)
	}
	return at
}

// matching calls yield for each pattern of s that matches text, in the order
// added, until it returns false.
func matching(s *store, text string, yield func(e *entry, groups []int) bool) {
	for _, pos := range patternIndex(s).candidates(text) {
		e := s.At(pos)
		p := e.X.(*patEntry)
		if p.lit.Text != "" && !p.lit.In(text) {
			continue
		}
		if groups, ok := p.m.Match(text); ok && !yield(e, groups) {
			return
		}
	}
}

func parseStyleArg(v Value) (MatchStyle, error) {
	s, err := match.ParseStyle(v.String())
	if err != nil {
		return 0, err
	}
	for i, x := range matchStyles {
		if x == s {
			return MatchStyle(i), nil
		}
	}
	return MatchGlob, nil
}

// patternOf makes the element of one pattern.
func (in *Interp) patternOf(id string, style MatchStyle, src string) (entry, error) {
	m, err := in.matcher(style, src)
	if err != nil {
		return entry{}, err
	}
	p := &patEntry{style: style, m: m}
	if r, ok := m.(interface{ Required() (match.Literal, bool) }); ok {
		p.lit, _ = r.Required()
	}
	e := entryOf("", Str(src))
	e.Key, e.X = id, p
	e.Size += int32(textSize(id) + 10)
	return e, nil
}

func (in *Interp) registerPatsets() {
	in.dataFn("patset_new", 0, 1, func(c *Call, a []Value) (Value, error) {
		m := &patMeta{MatchGlob}
		if len(a) > 0 {
			var err error
			if m.style, err = parseStyleArg(a[0]); err != nil {
				return Value{}, err
			}
		}
		return c.In.build(KPatset, m, nil)
	})
	in.onStore("patset_len", 1, 1, KPatset, length)
	in.dataMutator("patset_add", 3, 4, 0, KPatset, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		style := s.Meta.(*patMeta).style
		if len(a) > 3 {
			var err error
			if style, err = parseStyleArg(a[3]); err != nil {
				return Value{}, err
			}
		}
		id := a[1].String()
		e, err := c.In.patternOf(id, style, a[2].String())
		if err != nil {
			c.In.report("", "%s", err) // warns as =/ does
			return Int(0), nil
		}
		n, bytes := s.Len()+1, s.Bytes+int(e.Size)
		if old := s.Get(id); old != nil {
			n, bytes = n-1, bytes-int(old.Size)
		}
		if err := c.In.fits(n, bytes, 1); err != nil {
			return Value{}, err
		}
		tx.Put(e)
		tx.Store().Note(1)
		return Int(1), nil
	})
	in.dataMutator("patset_del", 2, 2, 0, KPatset, func(_ *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		return Bool(tx.Delete(a[1].String())), nil
	})
	in.onStore("patset_match", 2, 2, KPatset, func(c *Call, s *store, a []Value) (Value, error) {
		var ids []string
		matching(s, a[1].String(), func(e *entry, _ []int) bool { ids = append(ids, e.Key); return true })
		return stringList(c.In, ids)
	})
	in.onStore("patset_first", 2, 2, KPatset, func(c *Call, s *store, a []Value) (Value, error) {
		id, text := "", a[1].String()
		matching(s, text, func(e *entry, groups []int) bool {
			id = e.Key
			if e.X.(*patEntry).style == MatchRegexp {
				c.In.caps = captures{text, groups, a[1].spans()}
			}
			return false
		})
		return Str(id), nil
	})
}
