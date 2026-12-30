// Package width is how many terminal columns text takes: East Asian wide and
// full-width characters and emoji two, combining marks none. Everything that
// lays text out uses it, so that an application that draws differently can
// replace it in one place.
//
// It is about columns only. Script's strlen() and substr() count characters.
package width

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// wide is East_Asian_Width W and F, with the emoji shown as pictures.
var wide = [][2]rune{
	{0x1100, 0x115F}, {0x231A, 0x231B}, {0x2329, 0x232A}, {0x23E9, 0x23EC}, {0x23F0, 0x23F0}, {0x23F3, 0x23F3},
	{0x25FD, 0x25FE}, {0x2614, 0x2615}, {0x2648, 0x2653}, {0x267F, 0x267F}, {0x2693, 0x2693}, {0x26A1, 0x26A1},
	{0x26AA, 0x26AB}, {0x26BD, 0x26BE}, {0x26C4, 0x26C5}, {0x26CE, 0x26CE}, {0x26D4, 0x26D4}, {0x26EA, 0x26EA},
	{0x26F2, 0x26F3}, {0x26F5, 0x26F5}, {0x26FA, 0x26FA}, {0x26FD, 0x26FD}, {0x2705, 0x2705}, {0x270A, 0x270B},
	{0x2728, 0x2728}, {0x274C, 0x274C}, {0x274E, 0x274E}, {0x2753, 0x2755}, {0x2757, 0x2757}, {0x2795, 0x2797},
	{0x27B0, 0x27B0}, {0x27BF, 0x27BF}, {0x2B1B, 0x2B1C}, {0x2B50, 0x2B50}, {0x2B55, 0x2B55}, {0x2E80, 0x303E},
	{0x3041, 0x33FF}, {0x3400, 0x4DBF}, {0x4E00, 0x9FFF}, {0xA000, 0xA4CF}, {0xA960, 0xA97F}, {0xAC00, 0xD7A3},
	{0xF900, 0xFAFF}, {0xFE10, 0xFE19}, {0xFE30, 0xFE6F}, {0xFF00, 0xFF60}, {0xFFE0, 0xFFE6}, {0x16FE0, 0x16FFF},
	{0x17000, 0x18CFF}, {0x1AFF0, 0x1B2FF}, {0x1F004, 0x1F004}, {0x1F0CF, 0x1F0CF}, {0x1F18E, 0x1F18E},
	{0x1F191, 0x1F19A}, {0x1F1E6, 0x1F1FF}, {0x1F200, 0x1F2FF}, {0x1F300, 0x1F320}, {0x1F32D, 0x1F335},
	{0x1F337, 0x1F37C}, {0x1F37E, 0x1F393}, {0x1F3A0, 0x1F3CA}, {0x1F3CF, 0x1F3D3}, {0x1F3E0, 0x1F3F0},
	{0x1F3F4, 0x1F3F4}, {0x1F3F8, 0x1F43E}, {0x1F440, 0x1F440}, {0x1F442, 0x1F4FC}, {0x1F4FF, 0x1F53D},
	{0x1F54B, 0x1F54E}, {0x1F550, 0x1F567}, {0x1F57A, 0x1F57A}, {0x1F595, 0x1F596}, {0x1F5A4, 0x1F5A4},
	{0x1F5FB, 0x1F64F}, {0x1F680, 0x1F6C5}, {0x1F6CC, 0x1F6CC}, {0x1F6D0, 0x1F6D2}, {0x1F6D5, 0x1F6DF},
	{0x1F6EB, 0x1F6EC}, {0x1F6F4, 0x1F6FC}, {0x1F7E0, 0x1F7F0}, {0x1F90C, 0x1F93A}, {0x1F93C, 0x1F945},
	{0x1F947, 0x1F9FF}, {0x1FA70, 0x1FAF8}, {0x20000, 0x2FFFD}, {0x30000, 0x3FFFD},
}

const (
	joiner   = 0x200D // zero width joiner
	pictured = 0xFE0F // the selector for the picture form
)

// Rune is the columns of one character on its own.
func Rune(r rune) int {
	switch {
	case r < 0x20 || r >= 0x7F && r < 0xA0:
		return 0
	case r < 0x300:
		return 1
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf), r >= 0x1160 && r <= 0x11FF:
		return 0
	}
	i := sort.Search(len(wide), func(i int) bool { return wide[i][1] >= r })
	if i < len(wide) && r >= wide[i][0] {
		return 2
	}
	return 1
}

func regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// Next describes the first character of s as a reader sees it, a character with
// its marks, or an emoji of several: its length in bytes and its columns.
func Next(s string) (size, columns int) {
	if s == "" {
		return 0, 0
	}
	first, size := utf8.DecodeRuneInString(s)
	columns = Rune(first)
	if first < 0x20 {
		return size, columns
	}
	paired := false
	for size < len(s) {
		r, n := utf8.DecodeRuneInString(s[size:])
		switch {
		case r < 0x300:
			return size, columns
		case r == joiner:
			size += n
			if next, m := utf8.DecodeRuneInString(s[size:]); next >= 0x2000 {
				size += m
			}
			continue
		case r == pictured:
			if first >= 0x2000 {
				columns = 2
			}
		case r >= 0x1F3FB && r <= 0x1F3FF && columns == 2: // skin tone
		case regional(first) && regional(r) && !paired:
			paired = true
		case unicode.Is(unicode.Mc, r):
			columns += Rune(r)
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf), r >= 0x1160 && r <= 0x11FF:
		default:
			return size, columns
		}
		size += n
	}
	return size, columns
}

// Prev is the length in bytes of the last such character of s.
func Prev(s string) int {
	// Plain text needs no walk from the start.
	if n := len(s); n == 0 {
		return 0
	} else if s[n-1] < utf8.RuneSelf {
		return 1
	}
	last := 0
	for i := 0; i < len(s); i += last {
		last, _ = Next(s[i:])
	}
	return last
}

// Measure gives the columns of one character as Next cuts them. The nil
// Measure is this package's own; an application that draws with other widths
// gives its own.
type Measure func(character string) int

// Next is Next with m's columns.
func (m Measure) Next(s string) (size, columns int) {
	size, columns = Next(s)
	if m != nil && size > 0 {
		columns = max(m(s[:size]), 0)
	}
	return size, columns
}

// String is the columns of s.
func (m Measure) String(s string) (columns int) {
	for i := 0; i < len(s); {
		n, w := m.Next(s[i:])
		i, columns = i+n, columns+w
	}
	return columns
}

// Cut is the longest start of s that fits in limit columns, and what it takes.
// A character is never split.
func (m Measure) Cut(s string, limit int) (head string, columns int) {
	i := 0
	for i < len(s) {
		n, w := m.Next(s[i:])
		if columns+w > limit {
			break
		}
		i, columns = i+n, columns+w
	}
	return s[:i], columns
}

// Pad fills s with spaces to at least w columns, on the right, or on the left
// when w is positive: the sense of pad() and of -w in "%-*s".
func (m Measure) Pad(s string, w int) string {
	n := m.String(s)
	switch {
	case w >= 0 && w > n:
		return strings.Repeat(" ", w-n) + s
	case w < 0 && -w > n:
		return s + strings.Repeat(" ", -w-n)
	}
	return s
}

// String is the columns of s.
func String(s string) int { return Measure(nil).String(s) }
