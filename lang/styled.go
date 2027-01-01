package lang

// Display attributes carried by text values (D-08). A string value may hold
// spans beside its text; they travel with it through variables, parameters,
// captures, pipes and the string functions, and reach the screen. A string
// without attributes has none and costs nothing.

import (
	"strings"
	"unsafe"

	"github.com/waypointmu/gtfparser2/v2/attr"
)

// styling is the attributes of one string value. It is not changed once made.
type styling struct{ spans []HistorySpan }

// styled returns a string value with attributes, which the value keeps: spans
// are in order, do not overlap and lie inside s.
func styled(s string, spans []HistorySpan) Value {
	if len(spans) == 0 {
		return Str(s)
	}
	return Value{kind: KString, s: s, ref: unsafe.Pointer(&styling{spans})}
}

// spans are the attributes of a string value, nil for none.
func (v Value) spans() []HistorySpan {
	if v.kind != KString || v.ref == nil {
		return nil
	}
	return (*styling)(v.ref).spans
}

// Spans are the attributes of parts of the value's text, nil for none. They
// must not be changed.
func (v Value) Spans() []HistorySpan { return v.spans() }

// Styled returns a string value with attributes, as attr.FromANSI gives them.
func Styled(s string, spans []HistorySpan) Value { return styled(s, lineSpans(s, spans)) }

// asText is the value as a string, keeping its attributes.
func asText(v Value) Value {
	if v.kind == KString {
		return v
	}
	return Str(v.String())
}

// cutSpans are the attributes of the bytes from to to, counted from from.
func cutSpans(spans []HistorySpan, from, to int) []HistorySpan {
	var out []HistorySpan
	for _, s := range spans {
		a, b := max(s.Start, from), min(s.End, to)
		if a < b {
			out = append(out, HistorySpan{Start: a - from, End: b - from, Attrs: s.Attrs})
		}
	}
	return out
}

// addSpans appends spans that start at byte at, joining neighbours that match.
func addSpans(dst, spans []HistorySpan, at int) []HistorySpan {
	for _, s := range spans {
		s.Start, s.End = s.Start+at, s.End+at
		if n := len(dst); n > 0 && dst[n-1].End == s.Start && dst[n-1].Attrs == s.Attrs {
			dst[n-1].End = s.End
			continue
		}
		dst = append(dst, s)
	}
	return dst
}

// slice is the bytes from to to of a string value.
func slice(v Value, from, to int) Value {
	s := v.String()
	return styled(s[from:to], cutSpans(v.spans(), from, to))
}

// textBuilder joins values, keeping their attributes.
type textBuilder struct {
	strings.Builder
	spans []HistorySpan
}

func (b *textBuilder) add(s string, spans []HistorySpan) {
	if len(spans) > 0 {
		b.spans = addSpans(b.spans, spans, b.Len())
	}
	b.WriteString(s)
}

func (b *textBuilder) value() Value { return styled(b.String(), b.spans) }

// anyStyled reports a value among vs that has attributes.
func anyStyled(vs []Value) bool {
	for i := range vs {
		if vs[i].kind == KString && vs[i].ref != nil {
			return true
		}
	}
	return false
}

// concatStyled joins values of which some have attributes.
func concatStyled(vs []Value) Value {
	var b textBuilder
	for i := range vs {
		b.add(vs[i].String(), vs[i].spans())
	}
	return b.value()
}

// overLine lays spans over a whole line's attributes, which show where no
// span has its own.
func overLine(text, line string, spans []HistorySpan) []HistorySpan {
	if line == "" {
		return spans
	}
	out := attr.Add(nil, 0, len(text), line)
	for _, s := range spans {
		out = attr.Add(out, s.Start, s.End, s.Attrs)
	}
	return out
}

// mergeColours gives spans the colours of attrs where they have none.
func mergeColours(attrs string, spans []HistorySpan) []HistorySpan {
	st, _ := attr.Parse(attrs)
	colours := attr.Style{Fg: st.Fg, Bg: st.Bg}
	if colours == (attr.Style{}) {
		return spans
	}
	out := make([]HistorySpan, len(spans))
	for i, s := range spans {
		own, _ := attr.Parse(s.Attrs)
		s.Attrs = colours.Over(own).String()
		out[i] = s
	}
	return out
}

// underline fills the bytes that no span covers with attrs.
func underline(text, attrs string, spans []HistorySpan) []HistorySpan {
	base := attr.Merge("", attrs)
	if base == "" {
		return spans
	}
	var out []HistorySpan
	at := 0
	for _, s := range spans {
		if s.Start > at {
			out = addSpans(out, []HistorySpan{{Start: at, End: s.Start, Attrs: base}}, 0)
		}
		out = addSpans(out, []HistorySpan{s}, 0)
		at = s.End
	}
	if at < len(text) {
		out = addSpans(out, []HistorySpan{{Start: at, End: len(text), Attrs: base}}, 0)
	}
	return out
}

// attrLetters are the attribute flags in the order encode_attr writes them,
// with the weight strcmpattr gives each.
var attrLetters = [...]struct {
	letter byte
	weight int
	on     func(*attr.Style) bool
}{
	{'u', 1, func(s *attr.Style) bool { return s.Underline }},
	{'r', 2, func(s *attr.Style) bool { return s.Reverse }},
	{'B', 4, func(s *attr.Style) bool { return s.Bold }},
	{'h', 8, func(s *attr.Style) bool { return s.Hilite }},
	{'f', 16, func(s *attr.Style) bool { return s.Flash }},
	{'d', 32, func(s *attr.Style) bool { return s.Dim }},
}

// encodeAttr writes text with @{...} codes (FN-encode_attr); "@" is "@@". A
// code that drops a flag starts with "n".
func encodeAttr(text string, spans []HistorySpan) string {
	var b strings.Builder
	at, had := 0, ""
	plain := func(to int) {
		if at >= to {
			return
		}
		if had != "" {
			b.WriteString("@{n}")
			had = ""
		}
		b.WriteString(strings.ReplaceAll(text[at:to], "@", "@@"))
		at = to
	}
	for _, sp := range spans {
		plain(sp.Start)
		st, _ := attr.Parse(sp.Attrs)
		var letters []byte
		for _, f := range attrLetters {
			if f.on(&st) {
				letters = append(letters, f.letter)
			}
		}
		colours := (attr.Style{Fg: st.Fg, Bg: st.Bg}).String()
		code := string(letters) + colours
		if code == "" {
			continue
		}
		if code != had {
			old := had
			for i := range old {
				if old[i] == 'C' {
					break
				}
				// Only a lost underline or reverse is turned off by name.
				if (old[i] == 'u' || old[i] == 'r') && !strings.Contains(string(letters), old[i:i+1]) {
					code = "n" + code
					break
				}
			}
			b.WriteString("@{" + code + "}")
			had = strings.TrimPrefix(code, "n")
		}
		b.WriteString(strings.ReplaceAll(text[sp.Start:sp.End], "@", "@@"))
		at = sp.End
	}
	plain(len(text))
	if had != "" {
		b.WriteString("@{n}")
	}
	return b.String()
}

// attrWeight is the number strcmpattr compares for an attribute string.
func attrWeight(s string) int {
	if s == "" {
		return 0
	}
	st, _ := attr.Parse(s)
	n := 0
	for _, f := range attrLetters {
		if f.on(&st) {
			n += f.weight
		}
	}
	if i, ok := st.Fg.Index(); ok {
		n += 0x80 + 0x100*i
	}
	if i, ok := st.Bg.Index(); ok {
		n += 0x20000 + 0x40000*i
	}
	return n
}

// attrDiff is strcmpattr: the difference of the text, else of the attributes
// of the first character that differs in them.
func attrDiff(a, b Value) int {
	x, y := a.String(), b.String()
	xs, ys := a.spans(), b.spans()
	if d := byteDiff(x, y); d != 0 || xs == nil && ys == nil {
		return d
	}
	at := func(spans *[]HistorySpan, i int) int {
		for len(*spans) > 0 && (*spans)[0].End <= i {
			*spans = (*spans)[1:]
		}
		if len(*spans) > 0 && (*spans)[0].Start <= i {
			return attrWeight((*spans)[0].Attrs)
		}
		return 0
	}
	for i := range len(x) {
		if d := at(&xs, i) - at(&ys, i); d != 0 {
			return d
		}
	}
	return 0
}
