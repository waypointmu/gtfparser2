package lang

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// The status line's field layout (core/15-system-status-limits.md, STAT). The
// engine keeps the layout; the client draws it.

const statusRows = 6

// StatusHost is a Host that draws the status line and wants to hear of
// changes to the layout.
type StatusHost interface{ StatusChanged(row int) }

// StatusField is one field. Name is a quoted literal, @internal, a variable
// name, or "" for padding.
type StatusField struct {
	Name    string
	Literal bool
	Width   int // negative: right-justified
	Attrs   string
}

func (f StatusField) String() string {
	s := f.Name
	if f.Literal {
		s = `"` + strings.ReplaceAll(f.Name, `"`, `\"`) + `"`
	}
	switch {
	case f.Attrs != "":
		w := ""
		if f.Width != 0 {
			w = strconv.Itoa(f.Width)
		}
		return s + ":" + w + ":" + f.Attrs
	case f.Width != 0 || f.padding():
		return s + ":" + strconv.Itoa(f.Width)
	}
	return s
}

func (f StatusField) padding() bool { return f.Name == "" && !f.Literal }

// flexible fields take what is left of the row.
func (f StatusField) flexible() bool { return f.Width == 0 && !f.Literal && f.Name != "" }

// matches reports whether f is the field written as key.
func (f StatusField) matches(key StatusField) bool {
	return !f.padding() && f.Literal == key.Literal && f.Name == key.Name
}

var defaultStatus = []StatusField{
	{Name: "@more", Width: 8, Attrs: "rB"}, {Width: 1}, {Name: "@world"}, {Width: 1},
	{Name: "@read", Width: 6}, {Width: 1}, {Name: "@active", Width: 11}, {Width: 1},
	{Name: "@log", Width: 5}, {Width: 1}, {Name: "@mail", Width: 6}, {Width: 1},
	{Name: "insert", Width: 6}, {Width: 1}, {Name: "kbnum", Width: 4}, {Width: 1}, {Name: "@clock", Width: 5},
}

// StatusFields is the layout of a row, for the client. It is the caller's.
func (in *Interp) StatusFields(row int) []StatusField {
	if row < 0 || row >= statusRows {
		return nil
	}
	return slices.Clone(in.status[row])
}

func formatStatus(fields []StatusField) string {
	s := make([]string, len(fields))
	for i, f := range fields {
		s[i] = f.String()
	}
	return strings.Join(s, " ")
}

func (in *Interp) setStatus(row int, fields []StatusField) {
	in.status[row] = fields
	if row == 0 {
		c := in.varCell("status_fields")
		c.global, c.isSet, c.set = Str(formatStatus(fields)), true, in.site()
	}
	if h, ok := in.Host.(StatusHost); ok {
		h.StatusChanged(row)
	}
}

// statusField reads one field spec; rest is what follows it.
func statusField(s string) (f StatusField, rest string, err error) {
	i := 0
	if i < len(s) && strings.IndexByte("\"'`", s[i]) >= 0 {
		q := s[i]
		var b strings.Builder
		for i++; i < len(s) && s[i] != q; i++ {
			if s[i] == '\\' && i+1 < len(s) && (s[i+1] == q || s[i+1] == '\\') {
				i++
			}
			b.WriteByte(s[i])
		}
		if i >= len(s) {
			return f, "", errors.New("unmatched " + string(q))
		}
		i++
		f.Name, f.Literal = b.String(), true
	} else {
		for i < len(s) && s[i] != ':' && s[i] != ' ' && s[i] != '\t' {
			if c := s[i]; c != '_' && c != '@' && !isDigit(c) && (c|0x20 < 'a' || c|0x20 > 'z') {
				end := i
				for end < len(s) && s[end] != ' ' && s[end] != '\t' {
					end++
				}
				return f, "", errors.New("garbage in status field: " + s[i:end])
			}
			i++
		}
		f.Name = s[:i]
	}
	word, rest, _ := strings.Cut(s[i:], " ")
	rest = strings.TrimLeft(rest, " \t")
	if word == "" {
		return f, rest, nil
	}
	if word[0] != ':' {
		return f, "", errors.New("garbage in status field: " + word)
	}
	width, attrs, _ := strings.Cut(word[1:], ":")
	if width != "" {
		n, err := strconv.Atoi(width)
		if err != nil || n > 10000 || n < -10000 {
			return f, "", errors.New("garbage in status field: " + width)
		}
		f.Width = n
	}
	if attrs != "" {
		if _, ok := parseAttrs(attrs, ""); !ok {
			return f, "", errors.New("invalid display attribute '" + attrs + "'")
		}
		f.Attrs = canonicalAttrs(attrs)
	}
	return f, rest, nil
}

// canonicalAttrs writes a valid attribute list as tf shows it: the letters in
// a fixed order, then the foreground and the background color, the last of
// each winning. tf does not keep f, d, E, W or I.
func canonicalAttrs(attrs string) string {
	const order = "nxgGLAurBbh"
	var has [len(order)]bool
	var fg, bg string
	for i := 0; i < len(attrs); i++ {
		if c := attrs[i]; c == 'C' || c == '@' {
			end := strings.IndexByte(attrs[i:], ',')
			if end < 0 {
				end = len(attrs) - i
			}
			if color := attrs[i+1 : i+end]; strings.HasPrefix(color, "bg") {
				bg = "C" + color
			} else {
				fg = "C" + color
			}
			i += end - 1
		} else if k := strings.IndexByte(order, c); k >= 0 {
			has[k] = true
		}
	}
	var b strings.Builder
	for k, on := range has {
		if on {
			b.WriteByte(order[k])
		}
	}
	if fg != "" && bg != "" {
		fg += ","
	}
	b.WriteString(fg + bg)
	return b.String()
}

type statusOptions struct {
	row, pad           int
	before, skip, wipe bool
	at                 string // -A or -B field
}

func (in *Interp) statusOptions(c *Call, letters string) (o statusOptions, rest string, ok bool) {
	o.pad = 1
	rest = strings.TrimLeft(c.Args, " \t")
	for len(rest) > 1 && rest[0] == '-' {
		word, r, err := cutOption(rest, "ABrs")
		if err != nil {
			c.In.reportOption(strings.ToUpper(c.Name), err)
			return o, "", false
		}
		rest = strings.TrimLeft(r, " \t")
		if word == "--" {
			break
		}
		for i := 1; i < len(word); i++ {
			letter, arg := word[i], word[i+1:]
			if strings.IndexByte(letters, letter) < 0 {
				c.In.reportIn(strings.ToUpper(c.Name)+" -"+string(letter), "invalid option")
				if c.Name == "status_add" {
					c.report("options: -A<string> -B<string> -s<integer> -r<integer> -xc")
				}
				return o, "", false
			}
			switch letter {
			case 'x':
				o.skip = true
				continue
			case 'c':
				o.wipe = true
				continue
			case 'A':
				o.at, o.before = arg, false
			case 'B':
				o.at, o.before = arg, true
			case 'r', 's':
				n, err := strconv.Atoi(arg)
				if err != nil || n < 0 || n > 10000 {
					c.report("invalid numeric argument %q", arg)
					return o, "", false
				}
				if letter == 's' {
					o.pad = n
					break
				}
				if n >= statusRows {
					c.report("row %d is out of range (0..%d)", n, statusRows-1)
					return o, "", false
				}
				o.row = n
			}
			break
		}
	}
	return o, rest, true
}

func (in *Interp) findField(row []StatusField, name string) int {
	key, _, err := statusField(name)
	if err != nil {
		return -1
	}
	return slices.IndexFunc(row, func(f StatusField) bool { return f.matches(key) })
}

func (c *Call) noField(name string, row int) Value {
	where := ""
	if row > 0 {
		where = " in row " + strconv.Itoa(row)
	}
	return c.report("%s: no such field%s", name, where)
}

func flexibleFields(row []StatusField) (n int) {
	for _, f := range row {
		if f.flexible() {
			n++
		}
	}
	return n
}

func (in *Interp) statusAdd(c *Call) Value {
	o, rest, ok := in.statusOptions(c, "ABsrxc")
	if !ok {
		return Int(0)
	}
	var old []StatusField
	if !o.wipe {
		old = in.status[o.row]
	}
	var add []StatusField
	for rest != "" {
		f, r, err := statusField(rest)
		if err != nil {
			return c.report("%s", err)
		}
		rest = r
		if o.skip && slices.ContainsFunc(old, func(g StatusField) bool { return g.matches(f) }) {
			continue
		}
		add = append(add, f)
	}
	at := len(old)
	if o.at != "" {
		if at = in.findField(old, o.at); at < 0 {
			return c.noField(o.at, o.row)
		}
		if !o.before {
			at++
		}
	} else if o.before {
		at = 0
	}
	if len(add) > 0 && len(old) > 0 && o.pad > 0 {
		pad := StatusField{Width: o.pad}
		if o.before {
			add = append(add, pad)
		} else {
			add = append([]StatusField{pad}, add...)
		}
	}
	row := slices.Concat(old[:at], add, old[at:])
	if flexibleFields(row) > 1 {
		return c.report("Only one variable width status field is allowed.")
	}
	in.setStatus(o.row, row)
	return Int(1)
}

func (in *Interp) registerStatus() {
	in.status[0] = slices.Clone(defaultStatus)
	v := in.varCell("status_fields")
	v.global, v.isSet = Str(formatStatus(defaultStatus)), true
	v.def, v.set = in.reg.builtin, in.reg.builtin
	ui := func(name string, fn func(*Call) Value) {
		in.command0(name, func(c *Call) Value {
			if err := in.Policy.Check(c.f.who, "ui:world"); err != nil {
				return c.report("%s", err)
			}
			return fn(c)
		})
	}
	ui("status_add", in.statusAdd)
	ui("status_edit", func(c *Call) Value {
		o, rest, ok := in.statusOptions(c, "r")
		if !ok || rest == "" {
			return Int(0)
		}
		f, _, err := statusField(rest)
		if err != nil {
			return c.report("%s", err)
		}
		row := slices.Clone(in.status[o.row])
		i := slices.IndexFunc(row, func(g StatusField) bool { return g.matches(f) })
		if i < 0 {
			return c.noField(f.Name, o.row)
		}
		row[i] = f
		if flexibleFields(row) > 1 {
			return c.report("Only one variable width status field is allowed.")
		}
		in.setStatus(o.row, row)
		return Int(1)
	})
	ui("status_rm", func(c *Call) Value {
		o, rest, ok := in.statusOptions(c, "r")
		if !ok || rest == "" {
			return Int(0)
		}
		row := slices.Clone(in.status[o.row])
		i := in.findField(row, rest)
		if i < 0 {
			return c.noField(rest, o.row)
		}
		// With the padding before it, else the padding after.
		from, to := i, i+1
		if i > 0 && row[i-1].padding() {
			from--
		} else if to < len(row) && row[to].padding() {
			to++
		}
		in.setStatus(o.row, slices.Delete(row, from, to))
		return Int(1)
	})
	ui("status_clear", func(c *Call) Value {
		if strings.TrimSpace(c.Args) == "" {
			return Int(0)
		}
		o, _, ok := in.statusOptions(c, "r")
		if !ok {
			return Int(0)
		}
		in.setStatus(o.row, nil)
		return Int(1)
	})
	in.RegisterFunction(&Function{Name: "status_fields", Min: 0, Max: 1, Fn: func(_ *Call, a []Value) (Value, error) {
		row := int64(0)
		if len(a) > 0 {
			row = a[0].Int()
		}
		if row < 0 || row >= statusRows {
			return Str(""), nil
		}
		return Str(formatStatus(in.status[row])), nil
	}})
	in.RegisterFunction(&Function{Name: "status_width", Min: 1, Max: 1, Fn: func(_ *Call, a []Value) (Value, error) {
		name := a[0].String()
		for _, row := range in.status {
			for _, f := range row {
				if f.padding() || f.Name != name && formatStatus([]StatusField{{Name: f.Name, Literal: f.Literal}}) != name {
					continue
				}
				if f.Width == 0 && f.Literal {
					return Int(int64(in.Width.String(f.Name))), nil
				}
				if f.flexible() {
					return Int(int64(in.flexWidth(row))), nil
				}
				return Int(int64(max(f.Width, -f.Width))), nil
			}
		}
		in.reportIn("status_width", "%s: no such field", name)
		return Int(0), nil
	}})
}

// flexWidth is what the first field without a width of its own gets on this
// screen: the columns the others leave (STAT-02).
func (in *Interp) flexWidth(row []StatusField) int {
	used := 0
	for _, f := range row {
		switch {
		case f.Width != 0:
			used += max(f.Width, -f.Width)
		case f.Literal:
			used += in.Width.String(f.Name)
		}
	}
	columns, _, _ := in.screenSize()
	return max(columns-used, 0)
}
