package lang

// Named keys without bindings. A library binds the few keys it has commands
// for; bind_keynames() lets the sequences of every other named key run a
// key_<name> macro that someone has defined, without a binding for each.

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

const (
	keyNamesOff = iota
	keyNamesAll
	keyNamesClient // function and paging keys only: the host edits its line
)

type namedKey struct {
	name string // as after "key_"
	seq  string // as written in /bind
}

// namedKeys is every sequence of a named key, by the input it stands for.
var namedKeys = sync.OnceValues(func() ([]namedKey, map[string]string) {
	var list []namedKey
	add := func(name string, seqs ...string) {
		for _, s := range seqs {
			list = append(list, namedKey{name, s}, namedKey{"esc_" + name, "^[" + s})
		}
	}
	add("tab", "^I")
	add("shift_tab", "^[[Z")
	add("insert", "^[[2~", "^[[L")
	add("delete", "^[[3~")
	add("home", "^[[1~", "^[OH", "^[[H")
	add("end", "^[[4~", "^[OF", "^[[F")
	add("pgup", "^[[5~")
	add("pgdn", "^[[6~")
	for i, n := range []string{"up", "down", "right", "left", "center"} {
		add(n, fmt.Sprintf("^[[%c", 'A'+i), fmt.Sprintf("^[O%c", 'A'+i))
	}
	for i, n := range strings.Fields("nkpTab nkpEnt nkp* nkp+ nkp, nkp- nkp. nkp/ nkp=") {
		add(n, "^[O"+string("IMjklmnoX"[i]))
	}
	for i := range 10 {
		add(fmt.Sprintf("nkp%d", i), "^[O"+string(rune('p'+i)))
	}
	mods := []struct {
		code int
		name string
	}{{5, "ctrl_"}, {3, "meta_"}, {2, "shift_"}}
	for _, m := range mods {
		for i, n := range []string{"up", "down", "right", "left"} {
			add(m.name+n, fmt.Sprintf("^[[1;%d%c", m.code, 'A'+i))
		}
		for _, k := range []struct {
			name string
			code int
		}{{"insert", 2}, {"delete", 3}, {"pgup", 5}, {"pgdn", 6}} {
			add(m.name+k.name, fmt.Sprintf("^[[%d;%d~", k.code, m.code))
		}
		add(m.name+"home", fmt.Sprintf("^[[1;%d~", m.code), fmt.Sprintf("^[[1;%dH", m.code))
		add(m.name+"end", fmt.Sprintf("^[[4;%d~", m.code), fmt.Sprintf("^[[1;%dF", m.code))
	}
	for i, code := range []int{11, 12, 13, 14, 15, 17, 18, 19, 20, 21, 23, 24, 25, 26, 28, 29, 31, 32, 33, 34} {
		f := i + 1
		name := fmt.Sprintf("f%d", f)
		add(name, fmt.Sprintf("^[[%d~", code))
		if f <= 4 {
			add(name, "^[O"+string("PQRS"[i]))
		}
		if f <= 10 {
			add(name, fmt.Sprintf("^[[%dz", 223+f))
		} else if f <= 12 {
			add(name, fmt.Sprintf("^[[%dz", 181+f))
		}
		for _, m := range mods {
			add(m.name+name, fmt.Sprintf("^[[%d;%d~", code, m.code))
			if f <= 4 {
				add(m.name+name, fmt.Sprintf("^[O%d%c", m.code, "PQRS"[i]))
			}
		}
	}
	by := make(map[string]string, len(list))
	for _, k := range list {
		by[keyBytes(k.seq)] = k.name
	}
	return list, by
})

// setKeyNames is bind_keynames(level, names): 0 none, 1 every named key, 2
// function and paging keys. The names are those the caller has bound itself,
// which stay as they are bound, or unbound.
func (in *Interp) setKeyNames(level int, bound string) {
	in.keyNames = level
	in.keyNamesBound = map[string]bool{}
	for _, n := range strings.Fields(bound) {
		in.keyNamesBound[n] = true
	}
}

// keyNameMacro is the key_ macro that runs for a named key with no binding. A
// Meta key with none of its own runs that of ESC and the key.
func (in *Interp) keyNameMacro(name string) *Macro {
	if in.keyNames == keyNamesOff || in.keyNamesBound[name] {
		return nil
	}
	base := name
	for _, p := range []string{"esc_", "ctrl_", "meta_", "shift_"} {
		base = strings.TrimPrefix(base, p)
	}
	function := len(base) > 1 && base[0] == 'f' && base[1] >= '0' && base[1] <= '9'
	if in.keyNames == keyNamesClient && !function && base != "pgup" && base != "pgdn" {
		return nil
	}
	p := in.principal()
	if m := in.lookup(in.cmds["key_"+strings.ToLower(name)], p); m != nil && !m.disabled {
		return m
	}
	if rest, ok := strings.CutPrefix(name, "meta_"); ok {
		return in.keyNameMacro("esc_" + rest)
	}
	return nil
}

// namedBindings adds to out, for KeyBindings, the named keys that would run a
// macro and have no binding.
func (in *Interp) namedBindings(out []KeyBinding, taken func(keys string) bool) []KeyBinding {
	if in.keyNames == keyNamesOff {
		return out
	}
	list, _ := namedKeys()
	for _, k := range list {
		if m := in.keyNameMacro(k.name); m != nil && !taken(keyBytes(k.seq)) {
			out = append(out, KeyBinding{Key: k.seq, Number: m.Num, Body: "/" + m.Name})
		}
	}
	return slices.Clip(out)
}
