// Package attr works with the engine's attribute strings (as /def -a writes
// them: "B", "u,Cred", "Cbgblue"), with spans of a line that carry them, and
// with ANSI text. An application needs it to draw what the engine gives it.
package attr

import (
	"strconv"
	"strings"
)

// Span gives attributes to the bytes Start to End of a line.
type Span struct {
	Start, End int
	Attrs      string
}

// Color is one of the 256 terminal colours, a true colour, or none.
type Color int32

// NoColor leaves the colour as it is.
const NoColor Color = 0

// trueColour marks a Color that holds red, green and blue (PROP-74).
const trueColour Color = 1 << 24

// Index is the terminal colour 0-255; ok is false for NoColor. A true colour
// is the nearest of the colour cube, for a terminal without them.
func (c Color) Index() (n int, ok bool) {
	if r, g, b, direct := c.RGB(); direct {
		level := func(x uint8) int { return (int(x)*5 + 127) / 255 }
		return 16 + 36*level(r) + 6*level(g) + level(b), true
	}
	return int(c) - 1, c != NoColor
}

// TrueColor is the colour of red, green and blue.
func TrueColor(r, g, b uint8) Color {
	return trueColour | Color(r)<<16 | Color(g)<<8 | Color(b)
}

// RGB gives the parts of a true colour; ok is false for any other.
func (c Color) RGB() (r, g, b uint8, ok bool) {
	return uint8(c >> 16), uint8(c >> 8), uint8(c), c&trueColour != 0
}

// Indexed is the terminal colour n.
func Indexed(n int) Color { return Color(n + 1) }

// Style is the display part of an attribute string.
type Style struct {
	Bold, Dim, Underline, Flash, Reverse, Hilite bool
	Fg, Bg                                       Color
}

var names = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"gray", "brightred", "brightgreen", "brightyellow", "brightblue", "brightmagenta", "brightcyan", "brightwhite"}

// colour reads the name of a C attribute.
func colour(s string) (c Color, background, ok bool) {
	if rest, found := strings.CutPrefix(s, "bg"); found {
		s, background = rest, true
	}
	if d, found := strings.CutPrefix(s, "#"); found {
		n, err := strconv.ParseUint(d, 16, 32)
		if err != nil || len(d) != 6 {
			return 0, background, false
		}
		return trueColour | Color(n), background, true
	}
	for i, n := range names {
		if s == n {
			return Indexed(i), background, true
		}
	}
	if d, found := strings.CutPrefix(s, "rgb"); found && len(d) == 3 {
		n := 0
		for _, r := range d {
			if r < '0' || r > '5' {
				return 0, background, false
			}
			n = n*6 + int(r-'0')
		}
		return Indexed(16 + n), background, true
	}
	if d, found := strings.CutPrefix(s, "gray"); found {
		if n, err := strconv.Atoi(d); err == nil && n >= 0 && n < 24 {
			return Indexed(232 + n), background, true
		}
	}
	return 0, background, false
}

// ColorToken reads the colour attribute at the start of s, which begins with C:
// the bytes it takes, and itself written without a comma. "Cr,g,b" and
// "Cbgr,g,b" are true colours, written back as "C#rrggbb".
func ColorToken(s string) (length int, plain string) {
	at, prefix := 1, "C"
	if strings.HasPrefix(s, "Cbg") {
		at, prefix = 3, "Cbg"
	}
	var parts [3]uint64
	for i := range parts {
		if i > 0 {
			if at >= len(s) || s[at] != ',' {
				break
			}
			at++
		}
		end := at
		for end < len(s) && end-at < 3 && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		n, err := strconv.ParseUint(s[at:end], 10, 8)
		if err != nil {
			break
		}
		parts[i], at = n, end
		if i == 2 && (at == len(s) || s[at] == ',') {
			c := TrueColor(uint8(parts[0]), uint8(parts[1]), uint8(parts[2]))
			return at, prefix + colourName(c)
		}
	}
	length = strings.IndexByte(s, ',')
	if length < 0 {
		length = len(s)
	}
	return length, s[:length]
}

func colourName(c Color) string {
	if r, g, b, direct := c.RGB(); direct {
		const hex = "0123456789abcdef"
		return string([]byte{'#', hex[r>>4], hex[r&15], hex[g>>4], hex[g&15], hex[b>>4], hex[b&15]})
	}
	n, _ := c.Index()
	switch {
	case n < 16:
		return names[n]
	case n < 232:
		n -= 16
		return "rgb" + string([]byte{byte('0' + n/36), byte('0' + n/6%6), byte('0' + n%6)})
	}
	return "gray" + strconv.Itoa(n-232)
}

// Parse reads an attribute string. Letters that do not show (g, G, L, A, b, n)
// are passed over, x clears what came before, and a later colour wins. ok is
// false if something was not understood; the rest still counts.
func Parse(s string) (st Style, ok bool) {
	ok = true
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'x':
			st = Style{}
		case 'B':
			st.Bold = true
		case 'd':
			st.Dim = true
		case 'u':
			st.Underline = true
		case 'f':
			st.Flash = true
		case 'r':
			st.Reverse = true
		case 'h':
			st.Hilite = true
		case 'C':
			end, word := ColorToken(s[i:])
			if c, bg, known := colour(word[1:]); !known {
				ok = false
			} else if bg {
				st.Bg = c
			} else {
				st.Fg = c
			}
			i += end - 1
		case ',', 'n', 'g', 'G', 'L', 'A', 'b', 'E', 'W', 'I':
		default:
			ok = false
		}
	}
	return st, ok
}

// String is the attribute string of the style.
func (s Style) String() string {
	var parts []string
	for _, f := range []struct {
		on     bool
		letter string
	}{{s.Bold, "B"}, {s.Dim, "d"}, {s.Underline, "u"}, {s.Flash, "f"}, {s.Reverse, "r"}, {s.Hilite, "h"}} {
		if f.on {
			parts = append(parts, f.letter)
		}
	}
	if s.Fg != NoColor {
		parts = append(parts, "C"+colourName(s.Fg))
	}
	if s.Bg != NoColor {
		parts = append(parts, "Cbg"+colourName(s.Bg))
	}
	return strings.Join(parts, ",")
}

// Over is s with t laid over it: flags add, and t's colours win.
func (s Style) Over(t Style) Style {
	s.Bold, s.Dim, s.Underline = s.Bold || t.Bold, s.Dim || t.Dim, s.Underline || t.Underline
	s.Flash, s.Reverse, s.Hilite = s.Flash || t.Flash, s.Reverse || t.Reverse, s.Hilite || t.Hilite
	if t.Fg != NoColor {
		s.Fg = t.Fg
	}
	if t.Bg != NoColor {
		s.Bg = t.Bg
	}
	return s
}

// Merge is the attribute string of b laid over a.
func Merge(a, b string) string {
	x, _ := Parse(a)
	y, _ := Parse(b)
	return x.Over(y).String()
}

// Add lays attrs over the bytes start to end of spans, which are in order and
// do not overlap, and returns spans of the same kind.
func Add(spans []Span, start, end int, attrs string) []Span {
	if end <= start {
		return spans
	}
	var out []Span
	at := start // how far the new one has been placed
	put := func(s, e int, a string) {
		if e <= s || a == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].End == s && out[n-1].Attrs == a {
			out[n-1].End = e
			return
		}
		out = append(out, Span{s, e, a})
	}
	for _, sp := range spans {
		if sp.End <= start {
			put(sp.Start, sp.End, sp.Attrs)
			continue
		}
		if sp.Start >= end {
			put(at, end, Merge("", attrs))
			at = end
			put(sp.Start, sp.End, sp.Attrs)
			continue
		}
		put(sp.Start, min(start, sp.End), sp.Attrs)
		put(at, sp.Start, Merge("", attrs))
		put(max(sp.Start, start), min(sp.End, end), Merge(sp.Attrs, attrs))
		at = max(at, min(sp.End, end))
		put(max(end, sp.Start), sp.End, sp.Attrs)
	}
	put(at, end, Merge("", attrs))
	return out
}

// Run is a piece of a line drawn one way.
type Run struct {
	Text  string
	Style Style
}

// Runs cuts a line into pieces: line's attributes over all of it, each span's
// over its part. Spans out of range are cut to the text.
func Runs(text, line string, spans []Span) []Run {
	base, _ := Parse(line)
	var out []Run
	add := func(s string, st Style) {
		if s == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Style == st {
			out[n-1].Text += s
			return
		}
		out = append(out, Run{s, st})
	}
	at := 0
	for _, sp := range spans {
		s, e := max(sp.Start, at), min(sp.End, len(text))
		if e <= s {
			continue
		}
		add(text[at:s], base)
		st, _ := Parse(sp.Attrs)
		add(text[s:e], base.Over(st))
		at = e
	}
	add(text[at:], base)
	return out
}

// sgr is the parameters that draw a style.
func (s Style) sgr() string {
	var p []string
	if s.Bold || s.Hilite {
		p = append(p, "1")
	}
	if s.Dim {
		p = append(p, "2")
	}
	if s.Underline {
		p = append(p, "4")
	}
	if s.Flash {
		p = append(p, "5")
	}
	if s.Reverse {
		p = append(p, "7")
	}
	col := func(c Color, base int) {
		if r, g, b, direct := c.RGB(); direct {
			p = append(p, strconv.Itoa(base+8), "2", strconv.Itoa(int(r)), strconv.Itoa(int(g)), strconv.Itoa(int(b)))
			return
		}
		n, ok := c.Index()
		switch {
		case !ok:
		case n < 8:
			p = append(p, strconv.Itoa(base+n))
		case n < 16:
			p = append(p, strconv.Itoa(base+60+n-8))
		default:
			p = append(p, strconv.Itoa(base+8), "5", strconv.Itoa(n))
		}
	}
	col(s.Fg, 30)
	col(s.Bg, 40)
	return strings.Join(p, ";")
}

// ToANSI is the line with SGR escape sequences.
func ToANSI(text, line string, spans []Span) string {
	var b strings.Builder
	for _, r := range Runs(text, line, spans) {
		if code := r.Style.sgr(); code != "" {
			b.WriteString("\x1b[" + code + "m" + r.Text + "\x1b[0m")
		} else {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

// apply changes the style as one SGR sequence says.
func (s *Style) apply(params string) {
	f := strings.Split(params, ";")
	for i := 0; i < len(f); i++ {
		n, _ := strconv.Atoi(f[i])
		switch {
		case n == 0:
			*s = Style{}
		case n == 1:
			s.Bold = true
		case n == 2:
			s.Dim = true
		case n == 4:
			s.Underline = true
		case n == 5:
			s.Flash = true
		case n == 7:
			s.Reverse = true
		case n == 22:
			s.Bold, s.Dim = false, false
		case n == 24:
			s.Underline = false
		case n == 25:
			s.Flash = false
		case n == 27:
			s.Reverse = false
		case n >= 30 && n <= 37:
			s.Fg = Indexed(n - 30)
		case n >= 90 && n <= 97:
			s.Fg = Indexed(n - 90 + 8)
		case n >= 40 && n <= 47:
			s.Bg = Indexed(n - 40)
		case n >= 100 && n <= 107:
			s.Bg = Indexed(n - 100 + 8)
		case n == 39:
			s.Fg = NoColor
		case n == 49:
			s.Bg = NoColor
		case n == 38 || n == 48:
			c := NoColor
			if i+2 < len(f) && f[i+1] == "5" {
				v, _ := strconv.Atoi(f[i+2])
				c, i = Indexed(v&255), i+2
			} else if i+4 < len(f) && f[i+1] == "2" {
				// A true colour becomes the nearest of the cube.
				v := 0
				for _, x := range f[i+2 : i+5] {
					k, _ := strconv.Atoi(x)
					v = v*6 + (min(max(k, 0), 255)*5+127)/255
				}
				c, i = Indexed(16+v), i+4
			}
			if n == 38 {
				s.Fg = c
			} else {
				s.Bg = c
			}
		}
	}
}

// FromANSI takes escape sequences out of s and gives what SGR ones drew as
// spans. Other sequences and control characters but tab are dropped.
func FromANSI(s string) (string, []Span) {
	var b strings.Builder
	var spans []Span
	var st Style
	from := 0
	end := func() {
		if a := st.String(); a != "" && b.Len() > from {
			spans = append(spans, Span{from, b.Len(), a})
		}
		from = b.Len()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == 0x1b && i+1 < len(s) && s[i+1] == '[':
			j := i + 2
			for j < len(s) && s[j] >= 0x20 && s[j] < 0x40 {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				end()
				st.apply(s[i+2 : j])
			}
			i = j
		case c == 0x1b:
			i++
		case c == '\t' || c >= 0x20 && c != 0x7f:
			b.WriteByte(c)
		}
	}
	end()
	return b.String(), spans
}
