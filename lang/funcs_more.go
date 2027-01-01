package lang

// Strings, math and introspection (core/17-functions-general.md).

import (
	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/width"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// byteDiff is strcmp: the difference of the first differing bytes, the end of
// a string counting as 0.
func byteDiff(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	x, y := 0, 0
	if i < len(a) {
		x = int(a[i])
	}
	if i < len(b) {
		y = int(b[i])
	}
	return x - y
}

func pad(a []Value, limit int, measure width.Measure) (Value, error) {
	var b textBuilder
	for i := 0; i < len(a); i += 2 {
		s := a[i].String()
		w := int64(0)
		if i+1 < len(a) {
			w = a[i+1].Int()
		}
		right := w > 0
		if w < 0 {
			w = -w
		}
		n := int64(measure.String(s))
		// Negative again means w was the least integer.
		if w < 0 || w > int64(limit) || int64(b.Len())+max(w, n) > int64(limit) {
			return Value{}, tooLong(limit)
		}
		fill := strings.Repeat(" ", int(max(w-n, 0)))
		if right {
			b.WriteString(fill)
			b.add(s, a[i].spans())
		} else {
			b.add(s, a[i].spans())
			b.WriteString(fill)
		}
		if b.Len() > limit {
			return Value{}, tooLong(limit)
		}
	}
	return b.value(), nil
}

// override is the macro that takes the place of a function tf does not have,
// or nil. Code of a library (/load -lib) keeps the built-in unless the macro
// is that library's own or of a higher lane, so that a user's /def does not
// change what the library's commands do.
func (in *Interp) override(c *CmdCell, f *frame) *Macro {
	m := in.lookup(c, f.who)
	if m == nil || f.lib == "" {
		return m
	}
	rank := f.who.SelfRank()
	for i := len(c.defs) - 1; i >= 0; i-- {
		d := c.defs[i]
		if (d.lib == f.lib || d.Principal.SelfRank() > rank) &&
			perm.Resolves(f.who, d.Principal.SelfRank()) &&
			(d.Principal.Jail() == nil && !f.who.Jailed() || in.jailSees(c, f.who, d)) &&
			(!in.Policy.HasPrivate() || !in.hidden(f.who, d)) {
			return d
		}
	}
	return nil
}

// userFunction lets a user macro of the name win over a function tf does not
// have (FN-C02).
func (in *Interp) userFunction(c *Call, name string, a []Value) bool {
	m := in.override(in.cmds[name], c.f)
	if m == nil {
		return false
	}
	args := in.newParams()
	args.join(m.Name, a)
	in.callMacro(m, args, rValue, true, false)
	c.deferred = true
	return true
}

func (in *Interp) registerStringFuncs() {
	in.def("strchr", 2, 3, func(_ *Call, a []Value) (Value, error) {
		r, set := []rune(a[0].String()), a[1].String()
		from := int64(0)
		if len(a) > 2 {
			from = a[2].Int()
		}
		if from < 0 {
			from = max(from+int64(len(r)), 0)
		}
		for i := min(from, int64(len(r))); i < int64(len(r)); i++ {
			if strings.ContainsRune(set, r[i]) {
				return Int(i), nil
			}
		}
		return Int(-1), nil
	})
	in.def("strrchr", 2, 3, func(_ *Call, a []Value) (Value, error) {
		r, set := []rune(a[0].String()), a[1].String()
		last := int64(len(r) - 1)
		if len(a) > 2 {
			v := a[2].Int()
			if v < 0 {
				v = max(v+int64(len(r)), 0)
			}
			last = min(v, last)
		}
		for i := last; i >= 0; i-- {
			if strings.ContainsRune(set, r[i]) {
				return Int(i), nil
			}
		}
		return Int(-1), nil
	})
	in.def("strcmp", 2, 2, func(_ *Call, a []Value) (Value, error) {
		return Int(int64(byteDiff(a[0].String(), a[1].String()))), nil
	})
	in.def("strncmp", 3, 3, func(_ *Call, a []Value) (Value, error) {
		x, y := a[0].String(), a[1].String()
		if n := a[2].Int(); n >= 0 {
			x, y = x[:min(int64(len(x)), n)], y[:min(int64(len(y)), n)]
		}
		return Int(int64(byteDiff(x, y))), nil
	})
	in.def("pad", 1, -1, func(c *Call, a []Value) (Value, error) { return pad(a, c.In.stringLimit(), c.In.Width) })
	// strwidth() is what strlen() is not: the columns text takes on screen.
	in.def("strwidth", 1, 1, func(c *Call, a []Value) (Value, error) {
		if in.userFunction(c, "strwidth", a) {
			return Value{}, nil
		}
		return Int(int64(in.Width.String(a[0].String()))), nil
	})
	in.def("ascii", 1, 1, func(_ *Call, a []Value) (Value, error) {
		s := a[0].String()
		if s == "" {
			return Int(0), nil
		}
		r, w := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && w == 1 {
			return Int(int64(s[0])), nil // a byte that is no character
		}
		return Int(int64(r)), nil
	})
	// log() is not defined: in tf, log(x) reaches the /log command.
	in.def("rand", 0, 2, func(_ *Call, a []Value) (Value, error) {
		switch len(a) {
		case 0:
			return Int(in.randN(math.MaxInt64)), nil
		case 1:
			if n := a[0].Int(); n > 0 {
				return Int(in.randN(n)), nil
			}
			return Int(0), nil
		}
		lo, hi := a[0].Int(), a[1].Int()
		if hi <= lo {
			return Int(lo), nil
		}
		span := uint64(hi) - uint64(lo) + 1
		if span == 0 || span > math.MaxInt64 {
			return Int(int64(rand.Uint64())), nil
		}
		return Int(lo + in.randN(int64(span))), nil
	})
	in.gated("env.read", Int(0), "getpid", 0, 0, func(*Call, []Value) (Value, error) {
		return Int(int64(os.Getpid())), nil
	})
	in.gated("env.read", Str(""), "gethostname", 0, 0, func(*Call, []Value) (Value, error) {
		h, err := os.Hostname()
		if err != nil {
			return Str(""), nil
		}
		return Str(h), nil
	})
	in.def("macro_origin", 1, 1, func(c *Call, a []Value) (Value, error) {
		if in.userFunction(c, "macro_origin", a) {
			return Value{}, nil
		}
		name := a[0].String()
		var m *Macro
		if num, ok := strings.CutPrefix(name, "#"); ok {
			n, _ := strconv.Atoi(num)
			m = in.numbered[n]
		} else {
			m = in.lookup(in.cmds[strings.ToLower(name)], c.f.who)
		}
		if m == nil || !in.visible(c.f.who, m) {
			return Int(0), nil
		}
		return Str(m.Principal.Origin()), nil
	})
	in.def("current_origin", 0, 0, func(c *Call, a []Value) (Value, error) {
		if in.userFunction(c, "current_origin", a) {
			return Value{}, nil
		}
		return Str(c.f.who.Origin()), nil
	})
}
