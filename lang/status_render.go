package lang

// A status row as text (STAT-01, STAT-02), for an application that does not
// lay the fields out itself.

import (
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser2/v2/attr"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// RenderStatus is row drawn width columns wide, as in.Width measures them.
// value gives the application's own text for an internal field ("@more" and so
// on) and may be nil; without it %status_int_<name> is evaluated, and @world
// and @clock have defaults.
func (in *Interp) RenderStatus(row, width int, value func(name string) (string, bool)) (string, []HistorySpan) {
	fields := in.StatusFields(row)
	if len(fields) == 0 || width <= 0 {
		return "", nil
	}
	in.drawing++
	defer func() { in.drawing-- }()
	pad, _ := utf8.DecodeRuneInString(in.text("status_pad"))
	if pad == utf8.RuneError || pad < ' ' || in.Width.String(string(pad)) != 1 {
		pad = ' '
	}
	texts := make([]string, len(fields))
	attrs := make([]string, len(fields))
	// The attributes of parts of a field's text.
	parts := map[int][]HistorySpan{}
	used, flex := 0, -1
	for i, f := range fields {
		attrs[i] = attr.Merge(in.text("status_attr"), f.Attrs)
		switch {
		case f.padding():
		case f.Literal:
			texts[i] = f.Name
		case strings.HasPrefix(f.Name, "@"):
			texts[i] = in.internalField(f.Name, value)
			attrs[i] = attr.Merge(attrs[i], in.text("status_attr_int_"+f.Name[1:]))
		default:
			if v, ok := in.statusValue("status_var_" + f.Name); ok {
				texts[i], parts[i] = v.String(), v.spans()
			} else {
				texts[i] = in.text(f.Name)
			}
			attrs[i] = attr.Merge(attrs[i], in.text("status_attr_var_"+f.Name))
		}
		// An empty field is not styled, so an indicator that is off shows nothing.
		if texts[i] == "" && !f.padding() {
			attrs[i] = ""
		}
		switch {
		case f.flexible() && flex < 0:
			flex = i
		case f.Width < 0:
			used -= f.Width
		case f.Width > 0:
			used += f.Width
		case f.Literal:
			used += in.Width.String(f.Name)
		}
	}
	var b strings.Builder
	var spans []HistorySpan
	left := width
	for i, f := range fields {
		w := f.Width
		right := w < 0
		switch {
		case right:
			w = -w
		case i == flex:
			w = max(width-used, 0)
		case w == 0 && f.Literal:
			w = in.Width.String(texts[i])
		}
		w = min(w, left)
		if w <= 0 {
			continue
		}
		left -= w
		// A wide character that does not fit is left out, not halved.
		s, n := in.Width.Cut(strings.Map(func(c rune) rune {
			if c < ' ' || c == 0x7f {
				return -1
			}
			return c
		}, texts[i]), w)
		fill := strings.Repeat(string(pad), w-n)
		start := b.Len()
		if right {
			b.WriteString(fill + s)
		} else {
			b.WriteString(s + fill)
		}
		// The field's attributes, and over them those of parts of the text.
		at := start
		if right {
			at += len(fill)
		}
		done := start
		for _, p := range parts[i] {
			from, to := at+min(p.Start, len(s)), at+min(p.End, len(s))
			if from >= to || from < done {
				continue
			}
			if attrs[i] != "" && done < from {
				spans = attr.Add(spans, done, from, attrs[i])
			}
			spans = attr.Add(spans, from, to, attr.Merge(attrs[i], p.Attrs))
			done = to
		}
		if attrs[i] != "" && done < b.Len() {
			spans = attr.Add(spans, done, b.Len(), attrs[i])
		}
	}
	b.WriteString(strings.Repeat(string(pad), left))
	return b.String(), spans
}

func (in *Interp) internalField(name string, value func(string) (string, bool)) string {
	if value != nil {
		if s, ok := value(name); ok {
			return s
		}
	}
	if s, ok := in.statusExpr("status_int_" + name[1:]); ok {
		return s
	}
	switch name {
	case "@world":
		return in.foreground()
	case "@clock":
		format := in.text("clock_format")
		if format == "" {
			format = "%H:%M"
		}
		return formatTime(format, in.Now())
	}
	return ""
}

// statusExpr evaluates the expression a variable holds, with the authority of
// whoever created the variable: drawing must not lend it the application's.
// An expression that fails says so once and then draws nothing.
func (in *Interp) statusExpr(name string) (string, bool) {
	v, ok := in.statusValue(name)
	if !ok {
		return "", false
	}
	return v.String(), true
}

// statusValue is statusExpr with the value's attributes.
func (in *Interp) statusValue(name string) (Value, bool) {
	c := in.lookupVar(name)
	if c == nil || !c.isSet {
		return Value{}, false
	}
	src := c.global.String()
	if src == "" {
		return Value{}, false
	}
	if in.statusFailed[name] == src {
		return Str(""), true
	}
	who := c.owner
	if who == nil {
		who = in.principal()
	}
	warned := in.diagnostics
	var v Value
	p, err := in.expression(src, in.typed())
	if err != nil {
		in.reportIn(name, "%s", err)
	} else {
		old := in.inStatus
		in.inStatus = true
		v = in.evalSync(perm.Call(who, who), p)
		in.inStatus = old
	}
	if in.diagnostics != warned {
		if in.statusFailed == nil {
			in.statusFailed = map[string]string{}
		}
		in.statusFailed[name] = src
		return Str(""), true
	}
	return v, true
}
