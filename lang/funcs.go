package lang

import (
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

// The functions the language tests need. The full set is wave 3; each group
// registers its own with RegisterFunction.

const maxString = 16 << 20

// catLong is the length from which strcat keeps its buffer for the next call.
const catLong = 128

// catBuffer makes repeated "s := strcat(s, x)" cost the length of x, not of s.
// Strings are views of the buffer, which is only ever written past the end of
// the longest one, so none of them changes.
type catBuffer struct {
	buf  []byte
	last string // the view of all of buf
}

func (cat *catBuffer) append(head string, tail []Value, limit int) (Value, error) {
	if unsafe.StringData(head) != unsafe.StringData(cat.last) || len(head) != len(cat.last) {
		cat.buf = append(make([]byte, 0, 2*len(head)), head...)
	}
	for _, v := range tail {
		cat.buf = append(cat.buf, v.String()...)
		if len(cat.buf) > limit {
			*cat = catBuffer{}
			return Value{}, tooLong(limit)
		}
	}
	cat.last = unsafe.String(&cat.buf[0], len(cat.buf))
	return Str(cat.last), nil
}

// runeRange clips a character range: negative start counts from the end.
func runeRange(n int, start, length int64, hasLen bool) (int, int) {
	if start < 0 {
		start = max(int64(n)+start, 0)
	}
	start = min(start, int64(n))
	end := int64(n)
	if hasLen {
		if length < 0 {
			end = int64(n) + length
		} else if length < int64(n)-start {
			end = start + length
		}
	}
	end = min(max(end, start), int64(n))
	return int(start), int(end)
}

// caseFirst converts the first n characters (negative: all but the last n).
func caseFirst(a []Value, convert func(rune) rune) Value {
	r := []rune(a[0].String())
	n := len(r)
	if len(a) > 1 {
		if v := int(a[1].Int()); v < 0 {
			n = max(n+v, 0)
		} else {
			n = min(v, n)
		}
	}
	for i := range n {
		r[i] = convert(r[i])
	}
	out := string(r)
	spans := a[0].spans()
	if spans == nil {
		return Str(out)
	}
	if len(out) != len(a[0].s) {
		// A conversion changed a length: place each span by its characters.
		moved := make([]HistorySpan, len(spans))
		for i, sp := range spans {
			from, to := utf8.RuneCountInString(a[0].s[:sp.Start]), utf8.RuneCountInString(a[0].s[:sp.End])
			moved[i] = HistorySpan{Start: len(string(r[:from])), End: len(string(r[:to])), Attrs: sp.Attrs}
		}
		spans = moved
	}
	return styled(out, spans)
}

func (in *Interp) registerFunctions() {
	def := func(name string, minArgs, maxArgs int, fn func(*Call, []Value) (Value, error)) {
		in.RegisterFunction(&Function{Name: name, Min: minArgs, Max: maxArgs, Fn: fn})
	}
	in.registerLibraryFunctions()
	def("echo", 1, 4, func(c *Call, a []Value) (Value, error) {
		c.Out(a[0].String())
		return Int(1), nil
	})
	def("send", 1, 3, func(c *Call, a []Value) (Value, error) {
		return Bool(c.In.send(a[0].String())), nil
	})
	def("strlen", 1, 1, func(c *Call, a []Value) (Value, error) {
		return Int(int64(c.In.texts.info(a[0].String()).chars)), nil
	})
	def("strcat", 0, -1, func(c *Call, a []Value) (Value, error) {
		if anyStyled(a) {
			v := concatStyled(a)
			if limit := c.In.stringLimit(); len(v.s) > limit {
				return Value{}, tooLong(limit)
			}
			return v, nil
		}
		if len(a) > 1 {
			if s := a[0].String(); len(s) >= catLong {
				return c.In.cat.append(s, a[1:], c.In.stringLimit())
			}
		}
		var b strings.Builder
		limit := c.In.stringLimit()
		size := 0
		for _, v := range a {
			if v.kind == KString {
				size += len(v.s)
			}
		}
		b.Grow(min(size, limit))
		for _, v := range a {
			b.WriteString(v.String())
			if b.Len() > limit {
				return Value{}, tooLong(limit)
			}
		}
		return Str(b.String()), nil
	})
	def("substr", 2, 3, func(c *Call, a []Value) (Value, error) {
		var length int64
		if len(a) > 2 {
			length = a[2].Int()
		}
		if a[0].spans() != nil {
			s := a[0].s
			r := []rune(s)
			i, j := runeRange(len(r), a[1].Int(), length, len(a) > 2)
			from := len(string(r[:i]))
			return slice(a[0], from, from+len(string(r[i:j]))), nil
		}
		return Str(c.In.texts.substr(a[0].String(), a[1].Int(), length, len(a) > 2)), nil
	})
	def("strstr", 2, 3, func(c *Call, a []Value) (Value, error) {
		var from int64
		if len(a) > 2 {
			from = a[2].Int()
		}
		return Int(int64(c.In.texts.strstr(a[0].String(), a[1].String(), from))), nil
	})
	def("strrep", 2, 2, func(c *Call, a []Value) (Value, error) {
		s, n := a[0].String(), a[1].Int()
		if n <= 0 || s == "" {
			return Str(""), nil
		}
		if limit := c.In.stringLimit(); n > int64(limit/len(s)) {
			return Value{}, tooLong(limit)
		}
		if one := a[0].spans(); one != nil {
			var b textBuilder
			for range n {
				b.add(s, one)
			}
			return b.value(), nil
		}
		return Str(strings.Repeat(s, int(n))), nil
	})
	def("replace", 3, 3, func(c *Call, a []Value) (Value, error) {
		if a[0].String() == "" {
			return a[2], nil
		}
		old, repl, s := a[0].String(), a[1].String(), a[2].String()
		limit := c.In.stringLimit()
		if grow := len(repl) - len(old); grow > 0 && strings.Count(s, old) > (limit-len(s))/grow {
			return Value{}, tooLong(limit)
		}
		if a[1].spans() != nil || a[2].spans() != nil {
			var b textBuilder
			at := 0
			for {
				i := strings.Index(s[at:], old)
				if i < 0 {
					break
				}
				part := slice(a[2], at, at+i)
				b.add(part.s, part.spans())
				b.add(repl, a[1].spans())
				at += i + len(old)
			}
			part := slice(a[2], at, len(s))
			b.add(part.s, part.spans())
			return b.value(), nil
		}
		return Str(strings.ReplaceAll(s, old, repl)), nil
	})
	def("tolower", 1, 2, func(_ *Call, a []Value) (Value, error) { return caseFirst(a, unicode.ToLower), nil })
	def("toupper", 1, 2, func(_ *Call, a []Value) (Value, error) { return caseFirst(a, unicode.ToUpper), nil })
	def("abs", 1, 1, func(c *Call, a []Value) (Value, error) {
		x := a[0].num()
		if x.float() < 0 {
			return negate(a[0], c.In.sigfigs()), nil
		}
		return numberValue(x, a[0]), nil
	})
	def("mod", 2, 2, func(_ *Call, a []Value) (Value, error) {
		x, y := a[0].Int(), a[1].Int()
		if y == 0 {
			return Value{}, errDivZero
		}
		if y == -1 {
			return Int(0), nil
		}
		return Int(x % y), nil
	})
	// Characters are Unicode, not bytes: char(233) is "é".
	def("char", 1, 1, func(_ *Call, a []Value) (Value, error) {
		if n := a[0].Int(); n > 0 && n <= utf8.MaxRune {
			return Str(string(rune(n))), nil
		}
		return Str(""), nil
	})
	def("trunc", 1, 1, func(_ *Call, a []Value) (Value, error) { return Int(a[0].Int()), nil })
	def("time", 0, 0, func(c *Call, _ []Value) (Value, error) { return atime(c.In.Now().UnixMicro()), nil })

	in.RegisterFunction(&Function{Name: "whatis", Min: 1, Max: 1, Refs: true, Fn: func(_ *Call, a []Value) (Value, error) {
		v := a[0]
		if v.kind != kRef {
			return Str(v.kind.String()), nil
		}
		if c := v.cell(); !c.exists() {
			return Str("id:"), nil
		}
		return Str("id:" + v.cell().slot().kind.String()), nil
	}})

	def("regmatch", 2, 2, func(c *Call, a []Value) (Value, error) {
		in := c.In
		if in.enumOn(in.vCurly) && match.NeedsCurlyWarning(a[0].String()) {
			in.reportIn("regmatch", "%s", match.CurlyWarning)
		}
		m, err := in.matcher(MatchRegexp, a[0].String())
		if err != nil {
			in.reportIn("regmatch", "%s", err)
			in.caps = captures{} // PAT-17
			return Int(0), nil
		}
		text := a[1].String()
		groups, ok := m.Match(text)
		if !ok {
			in.caps = captures{} // PAT-17
			return Int(0), nil
		}
		in.caps = captures{text, groups, a[1].spans()}
		n := 0
		for i := 1; 2*i < len(groups); i++ {
			if groups[2*i] >= 0 {
				n = i
			}
		}
		return Int(int64(n + 1)), nil
	})

	def("eval", 1, 2, func(c *Call, a []Value) (Value, error) {
		// The text runs in the caller's scope; its result is the value.
		text := a[0].String()
		if !c.In.pushText(fEval, text, c.here(text), false, rValue, false) {
			return Int(0), nil
		}
		c.deferred = true
		return Value{}, nil
	})
	def("test", 1, 1, func(c *Call, a []Value) (Value, error) {
		return c.expr(a[0].String(), rValue), nil
	})

}

// charCount is strlen: the characters of s. In text that is not UTF-8 a lead
// byte takes the continuation bytes after it and any other byte is one
// character, as tf counts.
func charCount(s string) int {
	if utf8.ValidString(s) {
		return utf8.RuneCountInString(s)
	}
	n, lead := 0, false
	for i := 0; i < len(s); i++ {
		if c := s[i]; c&0xc0 != 0x80 {
			n, lead = n+1, c >= 0xc0
		} else if !lead {
			n++
		}
	}
	return n
}
