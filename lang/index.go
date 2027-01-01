package lang

import (
	"cmp"
	"slices"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

// The literal index: most triggers have a piece of text every matching line
// must contain (match.Pattern.Required). Each such trigger is filed under a few
// adjacent bytes of that text, those with the fewest triggers so far: four
// bytes where the text is that long, else two. A line is read once, and only
// triggers whose bytes and literal occur are tried. Adding and removing cost the same whatever the number of triggers,
// so one-shot triggers need no rebuild. Triggers with no usable literal are
// tried on every line.

type indexEntry struct {
	m   *Macro
	off int // offset of the filed bytes in the literal
}

const quadBits = 1 << 14

// quadSlot spreads the four bytes of a key over the bits of quadSeen.
func quadSlot(k uint32) uint32 { return k * 2654435761 >> (32 - 14) }

func quadAt(s string, i int) uint32 {
	return uint32(pairAt(s, i))<<16 | uint32(pairAt(s, i+2))
}

type trigIndex struct {
	present [1024]uint64 // bit per pair with a non-empty bucket
	pairs   map[uint16][]indexEntry
	bytes   [256][]indexEntry // one-byte literals
	singles int
	always  []*Macro // sorted
	quads   map[uint32][]indexEntry
	quadN   map[uint32]int32      // keys in quads using each slot of quadSeen
	seen4   [quadBits / 64]uint64 // bit per slot with a non-empty bucket
	count   int
	gen     uint32
}

func foldByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func pairAt(s string, i int) uint16 { return uint16(foldByte(s[i]))<<8 | uint16(foldByte(s[i+1])) }

// before is the order of LTRG-2: priority, then fall-through, then one bound
// to a world (LTRG-10), then newest.
func before(a, b *Macro) bool { return compareMacros(a, b) < 0 }

func compareMacros(a, b *Macro) int {
	if c := cmp.Compare(b.spec.priority, a.spec.priority); c != 0 {
		return c
	}
	if a.spec.fall != b.spec.fall {
		if a.spec.fall {
			return -1
		}
		return 1
	}
	if aw := a.spec.world != ""; aw != (b.spec.world != "") {
		if aw {
			return -1
		}
		return 1
	}
	return cmp.Compare(b.Num, a.Num)
}

func insertSorted(list []*Macro, m *Macro) []*Macro {
	i, _ := slices.BinarySearchFunc(list, m, compareMacros)
	return slices.Insert(list, i, m)
}

func removeSorted(list []*Macro, m *Macro) []*Macro {
	if i, ok := slices.BinarySearchFunc(list, m, compareMacros); ok {
		return slices.Delete(list, i, i+1)
	}
	return list
}

func (x *trigIndex) add(m *Macro) {
	x.count++
	lit := m.spec.literal
	switch n := len(lit.Text); {
	case n == 0:
		x.always = insertSorted(x.always, m)
	case n == 1:
		c := foldByte(lit.Text[0])
		x.bytes[c] = append(x.bytes[c], indexEntry{m, 0})
		x.singles++
	case n >= 4:
		if x.quads == nil {
			x.quads, x.quadN = map[uint32][]indexEntry{}, map[uint32]int32{}
		}
		best, size := 0, -1
		for i := 0; i+3 < n && size != 0; i++ {
			if s := len(x.quads[quadAt(lit.Text, i)]); size < 0 || s < size {
				best, size = i, s
			}
		}
		k := quadAt(lit.Text, best)
		m.spec.quad = k
		if size == 0 {
			slot := quadSlot(k)
			x.quadN[slot]++
			x.seen4[slot>>6] |= 1 << (slot & 63)
		}
		x.quads[k] = append(x.quads[k], indexEntry{m, best})
	default:
		if x.pairs == nil {
			x.pairs = map[uint16][]indexEntry{}
		}
		best, size := 0, -1
		for i := 0; i+1 < n; i++ {
			if s := len(x.pairs[pairAt(lit.Text, i)]); size < 0 || s < size {
				best, size = i, s
			}
		}
		k := pairAt(lit.Text, best)
		m.spec.pair = k
		x.pairs[k] = append(x.pairs[k], indexEntry{m, best})
		x.present[k>>6] |= 1 << (k & 63)
	}
}

func without(list []indexEntry, m *Macro) []indexEntry {
	return slices.DeleteFunc(list, func(e indexEntry) bool { return e.m == m })
}

func (x *trigIndex) remove(m *Macro) {
	x.count--
	lit := m.spec.literal
	switch n := len(lit.Text); {
	case n == 0:
		x.always = removeSorted(x.always, m)
	case n == 1:
		c := foldByte(lit.Text[0])
		x.bytes[c] = without(x.bytes[c], m)
		x.singles--
	case n >= 4:
		k := m.spec.quad
		if rest := without(x.quads[k], m); len(rest) > 0 {
			x.quads[k] = rest
		} else {
			delete(x.quads, k)
			slot := quadSlot(k)
			if x.quadN[slot]--; x.quadN[slot] == 0 {
				delete(x.quadN, slot)
				x.seen4[slot>>6] &^= 1 << (slot & 63)
			}
		}
	default:
		k := m.spec.pair
		if rest := without(x.pairs[k], m); len(rest) > 0 {
			x.pairs[k] = rest
		} else {
			delete(x.pairs, k)
			x.present[k>>6] &^= 1 << (k & 63)
		}
	}
}

// literalAt reports whether the literal is at text[i:].
func literalAt(lit match.Literal, text string, i int) bool {
	if i < 0 || i+len(lit.Text) > len(text) {
		return false
	}
	if !lit.Fold {
		return text[i:i+len(lit.Text)] == lit.Text
	}
	for k := range len(lit.Text) {
		if foldByte(text[i+k]) != lit.Text[k] {
			return false
		}
	}
	return true
}

// candidates appends to dst, in running order, the triggers that may match
// text. It allocates nothing once dst has grown.
func (x *trigIndex) candidates(text string, dst []*Macro) []*Macro {
	if x.count == 0 {
		return dst
	}
	x.gen++
	if x.gen == 0 { // wrapped: forget the old marks
		x.gen = 1
		for _, list := range x.pairs {
			for _, e := range list {
				e.m.spec.seen = 0
			}
		}
		for _, list := range x.quads {
			for _, e := range list {
				e.m.spec.seen = 0
			}
		}
		for _, list := range x.bytes {
			for _, e := range list {
				e.m.spec.seen = 0
			}
		}
	}
	start := len(dst)
	try := func(list []indexEntry, i int) {
		for _, e := range list {
			if e.m.spec.seen != x.gen && literalAt(e.m.spec.literal, text, i-e.off) {
				e.m.spec.seen = x.gen
				dst = append(dst, e.m)
			}
		}
	}
	if len(x.pairs) > 0 && len(text) > 1 {
		k := uint16(foldByte(text[0]))
		for i := 1; i < len(text); i++ {
			k = k<<8 | uint16(foldByte(text[i]))
			if x.present[k>>6]&(1<<(k&63)) != 0 {
				try(x.pairs[k], i-1)
			}
		}
	}
	if len(x.quads) > 0 && len(text) > 3 {
		k := uint32(pairAt(text, 0))<<8 | uint32(foldByte(text[2]))
		for i := 3; i < len(text); i++ {
			k = k<<8 | uint32(foldByte(text[i]))
			if slot := quadSlot(k); x.seen4[slot>>6]&(1<<(slot&63)) != 0 {
				try(x.quads[k], i-3)
			}
		}
	}
	if x.singles > 0 {
		var done [4]uint64
		for i := range len(text) {
			c := foldByte(text[i])
			if done[c>>6]&(1<<(c&63)) == 0 && len(x.bytes[c]) > 0 {
				// A case-sensitive literal may sit at a later occurrence.
				for _, e := range x.bytes[c] {
					if e.m.spec.seen != x.gen && literalAt(e.m.spec.literal, text, i) {
						e.m.spec.seen = x.gen
						dst = append(dst, e.m)
					}
				}
				// A letter may match only at a later, differently cased place.
				if c < 'a' || c > 'z' {
					done[c>>6] |= 1 << (c & 63)
				}
			}
		}
	}
	found := dst[start:]
	if len(found) == 0 {
		return append(dst, x.always...)
	}
	dst = append(dst, x.always...)
	slices.SortFunc(dst[start:], compareMacros)
	return dst
}
