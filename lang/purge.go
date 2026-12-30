package lang

import (
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// selection reads the criteria of /purge (MAC-32): /def's options and
// [name] [= body]. A macro must meet all of them.
func (in *Interp) selection(args string) (func(*Macro) bool, string) {
	want, bad := parseDef(args)
	if want == nil {
		return nil, "invalid option " + bad[:1]
	}
	style := MatchGlob
	if in.vMatching.isSet {
		style = MatchStyle(in.vMatching.global.n)
	}
	if m := want.option('m'); m != "" {
		st, ok := in.matchStyle(m)
		if !ok {
			return nil, "invalid matching style " + m
		}
		style = st
	}
	var tests []func(*Macro) bool
	var failed string
	// pattern tests that a macro's text exists and matches.
	// label names the option in the error, "" for the name and the body.
	pattern := func(label, source string, text func(*Macro) (string, bool)) {
		var match Matcher
		if source != "" {
			m, err := in.matcher(style, source)
			if err != nil {
				failed = err.Error()
				if label != "" {
					failed = "-" + label + ": " + failed
				}
				return
			}
			match = m
		}
		tests = append(tests, func(m *Macro) bool {
			s, ok := text(m)
			if !ok {
				return false
			}
			if match == nil {
				return true
			}
			_, ok = match.Match(s)
			return ok
		})
	}
	has := func(m *Macro, letter byte) bool {
		return slices.ContainsFunc(m.Options, func(o DefOption) bool { return o.Letter == letter })
	}
	invisible := byte(0)
	for _, o := range want.Options {
		letter, arg := o.Letter, o.Arg
		switch letter {
		case 'i', 'I':
			invisible = letter
		case 'p', 'c', 'n':
			n, err := strconv.Atoi(arg)
			if err != nil {
				return nil, "invalid or missing numeric argument"
			}
			tests = append(tests, func(m *Macro) bool {
				switch letter {
				case 'p':
					return m.spec.priority == n
				case 'c':
					return m.spec.chance == n
				}
				return m.spec.shots == n
			})
		case 'F':
			tests = append(tests, func(m *Macro) bool { return m.spec.fall })
		case 'a':
			a, ok := parseAttrs(arg, "")
			if !ok {
				return nil, "invalid display attribute " + arg
			}
			tests = append(tests, func(m *Macro) bool {
				x := m.spec.attrs
				if a.empty() {
					return x.empty()
				}
				return a.gag && x.gag || a.bell && x.bell || a.nolog && x.nolog || a.nohistory && x.nohistory ||
					a.noactivity && x.noactivity || a.style != "" && x.style != "" && strings.ContainsAny(x.style, a.style)
			})
		case 'w':
			tests = append(tests, func(m *Macro) bool {
				switch arg {
				case "", "+":
					return m.spec.world != ""
				case "-":
					return m.spec.world == ""
				}
				return strings.EqualFold(m.spec.world, arg)
			})
		case 't', 'T', 'b', 'B', 'E':
			// A pattern is tried on the empty text of a macro without the
			// option, except for -E.
			pattern(string(letter), arg, func(m *Macro) (string, bool) {
				return m.option(letter), has(m, letter) || arg != "" && letter != 'E'
			})
		case 'h':
			if arg == "0" {
				tests = append(tests, func(m *Macro) bool { return m.spec.events == 0 })
				continue
			}
			names, rest, _ := strings.Cut(arg, " ")
			if name, ok := cutEvent(names); ok {
				tests = append(tests, func(m *Macro) bool { return strings.EqualFold(m.spec.user, name) })
				continue
			}
			mask, err := in.eventMask(names)
			if err != nil {
				return nil, err.Error()
			}
			tests = append(tests, func(m *Macro) bool { return m.spec.events&mask != 0 })
			if rest = strings.TrimLeft(rest, " \t"); rest != "" {
				pattern("h", rest, func(m *Macro) (string, bool) {
					_, p, _ := strings.Cut(m.option('h'), " ")
					return p, true
				})
			}
		}
	}
	if num, ok := strings.CutPrefix(want.Name, "#"); ok {
		n, err := strconv.Atoi(num)
		if err != nil {
			return nil, "invalid or missing numeric argument"
		}
		tests = append(tests, func(m *Macro) bool { return m.Num == n })
	} else if want.Name != "" {
		pattern("", want.Name, func(m *Macro) (string, bool) { return m.Name, m.Name != "" })
	}
	if want.Body != "" {
		pattern("", want.Body, func(m *Macro) (string, bool) { return m.Body, true })
	}
	if failed != "" {
		return nil, failed
	}
	return func(m *Macro) bool {
		hidden := has(m, 'i')
		if hidden && invisible == 0 || !hidden && invisible == 'I' {
			return false
		}
		for _, t := range tests {
			if !t(m) {
				return false
			}
		}
		return true
	}, ""
}

// pool is the macros that could meet the criteria, in no order: a number or a
// name without wildcards is looked up, so ismacro and /list #n do not read
// every macro.
func (in *Interp) pool(args string) iter.Seq[*Macro] {
	want, _ := parseDef(args)
	if num, ok := strings.CutPrefix(want.Name, "#"); ok {
		n, _ := strconv.Atoi(num)
		return func(yield func(*Macro) bool) {
			if m := in.numbered[n]; m != nil {
				yield(m)
			}
		}
	}
	style := MatchGlob
	if in.vMatching.isSet {
		style = MatchStyle(in.vMatching.global.n)
	}
	if st, ok := in.matchStyle(want.option('m')); ok {
		style = st
	}
	// An exact trigger text is found in macro_query's index.
	if text := want.option('t'); text != "" && style == MatchSimple {
		return slices.Values(slices.Clone(in.triggered(text)))
	}
	// Only ASCII names are sure to fold as the index does.
	exact := want.Name != "" && (style == MatchSimple || style == MatchGlob && !strings.ContainsAny(want.Name, `*?[{\`))
	for i := 0; exact && i < len(want.Name); i++ {
		exact = want.Name[i] < 0x80
	}
	if !exact {
		return maps.Values(in.numbered)
	}
	return func(yield func(*Macro) bool) {
		if c := in.cmds[strings.ToLower(want.Name)]; c != nil {
			for _, m := range c.defs {
				if !yield(m) {
					return
				}
			}
		}
	}
}

// purge removes the selected macros the caller may change (CAP-R5) and
// returns how many.
func (in *Interp) purge(c *Call) Value {
	if err := in.Policy.Check(c.f.who, "define"); err != nil {
		return c.report("%s", err)
	}
	selected, bad := in.selection(c.Args)
	if selected == nil {
		if strings.HasPrefix(bad, "-") {
			return c.badSelection(bad)
		}
		return c.report("%s", bad)
	}
	who := c.f.who
	var doomed []*Macro
	for m := range in.pool(c.Args) {
		if in.sees(who, m) && selected(m) && in.Policy.CheckModify(who, m.def()) == nil {
			doomed = append(doomed, m)
		}
	}
	for _, m := range doomed {
		in.remove(m)
	}
	return Int(int64(len(doomed)))
}

// badSelection reports why /list, /save or /purge could not read its selection.
// A pattern error names the option: "LIST -t: ...".
func (c *Call) badSelection(bad string) Value {
	if len(bad) > 4 && bad[0] == '-' && bad[2:4] == ": " {
		c.In.reportIn(strings.ToUpper(c.Name)+" "+bad[:2], "%s", bad[4:])
		return Int(0)
	}
	return c.err("%s", bad)
}
