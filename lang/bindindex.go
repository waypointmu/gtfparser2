package lang

// The numbered macros with a key binding, indexed so that defining one does not
// look at every macro (or every binding).

import (
	"slices"
	"strings"
)

type bindIndex struct {
	byKeys map[string]macroList // the input a -b stands for
	heads  map[string]macroList // every proper start of that input
	byName map[string]macroList // -B, as written
}

// macroList is a list of macros that needs no allocation for its first, which
// is all that most keys have.
type macroList struct {
	first *Macro
	rest  []*Macro
}

func (l macroList) with(m *Macro) macroList {
	if l.first == nil {
		l.first = m
	} else {
		l.rest = append(l.rest, m)
	}
	return l
}

func (l macroList) without(m *Macro) macroList {
	l.rest = slices.DeleteFunc(l.rest, func(d *Macro) bool { return d == m })
	if l.first == m {
		l.first = nil
		if len(l.rest) > 0 {
			l.first = l.rest[0]
			l.rest = slices.Delete(l.rest, 0, 1)
		}
	}
	return l
}

func (l macroList) has(f func(*Macro) bool) bool {
	return l.first != nil && (f(l.first) || slices.ContainsFunc(l.rest, f))
}

// each calls f for the macros in the order they were added.
func (l macroList) each(f func(*Macro)) {
	if l.first != nil {
		f(l.first)
		for _, m := range l.rest {
			f(m)
		}
	}
}

func (x *bindIndex) add(m *Macro) {
	b, name := m.option('b'), m.option('B')
	if b == "" && name == "" {
		return
	}
	if x.byKeys == nil {
		x.byKeys, x.heads, x.byName = map[string]macroList{}, map[string]macroList{}, map[string]macroList{}
	}
	if name != "" {
		x.byName[name] = x.byName[name].with(m)
	}
	if b == "" {
		return
	}
	k := keyBytes(b)
	x.byKeys[k] = x.byKeys[k].with(m)
	for i := 1; i < len(k); i++ {
		x.heads[k[:i]] = x.heads[k[:i]].with(m)
	}
}

func (x *bindIndex) remove(m *Macro) {
	if name := m.option('B'); name != "" && x.byName != nil {
		x.byName[name] = x.byName[name].without(m)
	}
	if b := m.option('b'); b != "" && x.byKeys != nil {
		k := keyBytes(b)
		x.byKeys[k] = x.byKeys[k].without(m)
		for i := 1; i < len(k); i++ {
			x.heads[k[:i]] = x.heads[k[:i]].without(m)
		}
	}
}

// keyClash looks for bindings that m's would hide or be hidden by: those for
// the same keys, which m replaces, and why m is refused.
func (in *Interp) keyClash(m *Macro) (same []*Macro, refused string) {
	seq := m.option('b')
	if seq == "" {
		return nil, ""
	}
	// The macro that m is about to replace by name does not count.
	counts := func(d *Macro) bool {
		return d.Principal.Jail() == m.Principal.Jail() && (m.Name == "" || !strings.EqualFold(d.Name, m.Name))
	}
	keys := keyBytes(seq)
	for i := 1; i < len(keys); i++ {
		if in.bound.byKeys[keys[:i]].has(counts) {
			return nil, "'" + seq + "' is prefixed by an existing keybinding."
		}
	}
	if in.bound.heads[keys].has(counts) {
		return nil, "'" + seq + "' is a prefix of an existing keybinding."
	}
	in.bound.byKeys[keys].each(func(d *Macro) {
		if counts(d) {
			same = append(same, d)
		}
	})
	return same, ""
}

// bindUnbound binds seq to body unless the keys are taken (bind_unbound()).
func (in *Interp) bindUnbound(c *Call, seq, body string) bool {
	who := c.f.who
	if seq == "" {
		return false
	}
	seen := func(d *Macro) bool { return in.sees(who, d) }
	keys := keyBytes(seq)
	if in.bound.heads[keys].has(seen) {
		return false
	}
	for i := 1; i <= len(keys); i++ {
		if in.bound.byKeys[keys[:i]].has(seen) {
			return false
		}
	}
	m := &Macro{Body: strings.TrimLeft(body, " \t"), Options: []DefOption{{Letter: 'i'}, {'b', seq}}, Site: in.site()}
	m.smap = c.here(m.Body)
	// A refusal of the policy is silent, as it is for /def under /try.
	m.Principal = who.Stored()
	if in.mayDefine(m, who) != nil || in.mayRebind(m, who) != nil {
		return false
	}
	return in.define(m, who)
}
