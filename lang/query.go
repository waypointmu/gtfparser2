package lang

import (
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Queries that answer with values, so that a script need not read the output
// of a command (PROP-70..73). Like the data functions they give way to a user
// macro of the name.

// ListFS is an FS that can list a directory, for dir_list(). The name of a
// directory in the list ends in "/".
type ListFS interface {
	ReadDir(path string) ([]string, error)
}

// fileFailed gives a file function's error to the /try around it, silently,
// and says it where there is none.
func (in *Interp) fileFailed(name, reason string) {
	if in.newThrown("file", name+": "+reason) {
		in.nextCheck = in.count
		return
	}
	in.reportIn(name, "%s", reason)
}

func (in *Interp) registerQueries() {
	in.dataFn("words", 1, 1, func(c *Call, a []Value) (Value, error) {
		return stringList(c.In, strings.FieldsFunc(a[0].String(), func(r rune) bool { return r == ' ' || r == '\t' }))
	})
	// shell_quote(s) is s as one word of a POSIX shell.
	in.dataFn("shell_quote", 1, 1, func(_ *Call, a []Value) (Value, error) {
		return Str("'" + strings.ReplaceAll(a[0].String(), "'", `'\''`) + "'"), nil
	})
	// range(a, b) lists a to b, both included; none if b < a.
	in.dataFn("range", 2, 2, func(c *Call, a []Value) (Value, error) {
		from, to := a[0].Int(), a[1].Int()
		if to < from {
			return c.In.build(KList, nil, nil)
		}
		if uint64(to-from) >= uint64(c.In.limits().Elements) {
			return Value{}, errElements
		}
		es := make([]entry, to-from+1)
		for i := range es {
			es[i] = entryOf("", Int(from+int64(i)))
		}
		return c.In.build(KList, nil, es)
	})
	// file_lines(path) lists a file's lines; "" if it cannot be read.
	in.dataFn("file_lines", 1, 1, func(c *Call, a []Value) (Value, error) {
		name := a[0].String()
		p, err := c.In.filePath(c.f.who, name, "fs:read")
		var data []byte
		if err == nil {
			c.In.flushWrites()
			if data, err = c.In.FS.ReadFile(p); err != nil {
				err = fileError(name, err)
			}
		}
		if err != nil {
			c.In.fileFailed("file_lines", err.Error())
			return Str(""), nil
		}
		return stringList(c.In, splitLines(string(data)))
	})
	// file_write(path, list[, "w"|"a"]) writes one line for each element.
	in.dataFn("file_write", 2, 3, func(c *Call, a []Value) (Value, error) {
		s, err := want(a[1], KList)
		if err != nil {
			return Value{}, err
		}
		mode := "w"
		if len(a) > 2 {
			mode = a[2].String()
		}
		if mode != "w" && mode != "a" {
			c.In.reportIn("file_write", "invalid mode '%s'", mode)
			return Int(0), nil
		}
		var b strings.Builder
		s.All(func(_ int, e *entry) bool {
			b.WriteString(strings.ReplaceAll(e.Val.String(), "\n", " "))
			b.WriteByte('\n')
			return true
		})
		w, err := c.In.openWrite(c.f.who, a[0].String(), mode == "a")
		if err == nil {
			_, err = io.WriteString(w, b.String())
			if cerr := w.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			c.In.reportIn("file_write", "%s", err)
			return Int(0), nil
		}
		return Int(1), nil
	})
	in.dataFn("dir_list", 1, 1, func(c *Call, a []Value) (Value, error) {
		name := a[0].String()
		p, err := c.In.filePath(c.f.who, name, "fs:read")
		var names []string
		if err == nil {
			if d, ok := c.In.FS.(ListFS); !ok {
				c.In.fileFailed("dir_list", "not supported by this client")
				return Str(""), nil
			} else if names, err = d.ReadDir(p); err != nil {
				err = fileError(name, err)
			}
		}
		if err != nil {
			c.In.fileFailed("dir_list", err.Error())
			return Str(""), nil
		}
		slices.Sort(names)
		return stringList(c.In, names)
	})
	// var_exists(name) is whether the variable is set, as the caller sees it.
	in.dataFn("var_exists", 1, 1, func(c *Call, a []Value) (Value, error) {
		cell := c.In.lookupVar(a[0].String())
		return Bool(cell != nil && c.In.varThere(c.f.who, cell)), nil
	})
	in.dataFn("names", 1, 2, func(c *Call, a []Value) (Value, error) {
		kind, prefix := a[0].String(), ""
		if len(a) > 1 {
			prefix = a[1].String()
		}
		names, ok := c.In.names(c, kind)
		if !ok {
			c.In.reportIn("names", "unknown kind '%s'", kind)
			return Str(""), nil
		}
		names = slices.DeleteFunc(names, func(n string) bool { return !strings.HasPrefix(n, prefix) })
		slices.Sort(names)
		return stringList(c.In, slices.Compact(names))
	})
	// bind_unbound(keys, command) is /def -i -b'keys' = command where the keys
	// are free: 0, and nothing said, where a binding the caller can see is for
	// the same input, begins it or is begun by it, or where it may not bind.
	// A library binds its defaults with it, hundreds of them.
	in.dataFn("bind_unbound", 2, 2, func(c *Call, a []Value) (Value, error) {
		return Bool(c.In.bindUnbound(c, a[0].String(), a[1].String())), nil
	})
	// bind_keynames(level, names) lets the named keys without a binding run a
	// key_<name> macro (keynames.go).
	in.dataFn("bind_keynames", 1, 2, func(c *Call, a []Value) (Value, error) {
		if err := c.In.Policy.Check(c.f.who, "bind"); err != nil {
			c.In.reportIn("bind_keynames", "%s", err)
			return Int(0), nil
		}
		c.In.setKeyNames(int(a[0].Int()), arg(a, 1))
		return Int(1), nil
	})
	// macro_query(filter) describes the macros that meet every key of the map;
	// values are compared as they are, not as patterns.
	in.dataFn("macro_query", 0, 1, func(c *Call, a []Value) (Value, error) {
		var filter *store
		if len(a) > 0 {
			s, err := want(a[0], KMap)
			if err != nil {
				return Value{}, err
			}
			filter = s
		}
		var ms []*Macro
		for _, m := range c.In.queried(filter) {
			if c.In.sees(c.f.who, m) {
				ms = append(ms, m)
			}
		}
		slices.SortFunc(ms, func(a, b *Macro) int { return a.Num - b.Num })
		var out []entry
	next:
		for _, m := range ms {
			fields := c.In.describe(m)
			if filter != nil {
				bad := ""
				differs := false
				filter.All(func(_ int, e *entry) bool {
					i := slices.IndexFunc(fields, func(f field) bool { return f.key == e.Key })
					if i < 0 {
						bad = e.Key
						return false
					}
					differs = differs || fields[i].val.String() != e.Val.String()
					return true
				})
				if bad != "" {
					c.In.reportIn("macro_query", "unknown key '%s'", bad)
					return Str(""), nil
				}
				if differs {
					continue next
				}
			}
			es := make([]entry, len(fields))
			for i, f := range fields {
				es[i] = entryOf(f.key, f.val)
			}
			v, err := c.In.build(KMap, nil, es)
			if err != nil {
				return Value{}, err
			}
			out = append(out, entryOf("", v))
		}
		return c.In.build(KList, nil, out)
	})
	// macro_select(criteria) is the set of numbers of the macros that
	// /list with the same arguments lists. It does not write them out first.
	in.dataFn("macro_select", 0, 1, func(c *Call, a []Value) (Value, error) {
		spec := ""
		if len(a) > 0 {
			spec = strings.TrimLeft(a[0].String(), " \t")
		}
		ms, ok := c.In.selected(c, spec)
		if !ok {
			return Str(""), nil
		}
		es := make([]entry, len(ms))
		for i, m := range ms {
			es[i] = setEntry(strconv.Itoa(m.Num))
		}
		return c.In.build(KSet, nil, es)
	})
	// macro_lines(numbers[, numbered]) is the /def command of each macro in a
	// set or list of numbers, oldest first; numbered, each line is the whole
	// line of /list -i, with "% <number>: " before it.
	in.dataFn("macro_lines", 1, 2, func(c *Call, a []Value) (Value, error) {
		var ids []int
		switch a[0].kind {
		case KSet:
			a[0].obj().Read().All(func(_ int, e *entry) bool {
				n, _ := strconv.Atoi(e.Key)
				ids = append(ids, n)
				return true
			})
		case KList:
			a[0].obj().Read().All(func(_ int, e *entry) bool {
				ids = append(ids, int(e.Val.Int()))
				return true
			})
		default:
			if _, err := want(a[0], KSet); err != nil {
				return Value{}, err
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		es := make([]entry, 0, len(ids))
		for _, id := range ids {
			if m := c.In.numbered[id]; m != nil && c.In.sees(c.f.who, m) {
				line := c.In.definition(m)
				if len(a) > 1 && a[1].Bool() {
					line = "% " + strconv.Itoa(id) + ": " + line
				}
				es = append(es, entryOf("", Str(line)))
			}
		}
		return c.In.build(KList, nil, es)
	})
	// macro_delete(ids) removes macros by the id of macro_query, one, or a set
	// or list,
	// and returns how many.
	in.dataFn("macro_delete", 1, 1, func(c *Call, a []Value) (Value, error) {
		who := c.f.who
		if err := c.In.Policy.Check(who, "define"); err != nil {
			c.In.reportIn("macro_delete", "%s", err)
			return Int(0), nil
		}
		var ids []int
		if a[0].kind == KList {
			a[0].obj().Read().All(func(_ int, e *entry) bool {
				ids = append(ids, int(e.Val.Int()))
				return true
			})
		} else if a[0].kind == KSet {
			a[0].obj().Read().All(func(_ int, e *entry) bool {
				n, _ := strconv.Atoi(e.Key)
				ids = append(ids, n)
				return true
			})
		} else if n, err := strconv.Atoi(a[0].String()); err == nil {
			ids = []int{n}
		}
		n := 0
		for _, id := range ids {
			if m := c.In.numbered[id]; m != nil && c.In.sees(who, m) && c.In.Policy.CheckModify(who, m.def()) == nil {
				c.In.remove(m)
				n++
			}
		}
		return Int(int64(n)), nil
	})
}

func (in *Interp) varThere(who *perm.Principal, c *VarCell) bool {
	return c.exists() && ((c.hidden == 0 && !who.Jailed() && !c.isRef()) || in.mayRead(who, c))
}

type field struct {
	key string
	val Value
}

// describe is what macro_query says of a macro.
func (in *Interp) describe(m *Macro) []field {
	bind := m.option('b')
	if bind == "" {
		bind = m.option('B')
	}
	return []field{
		{"id", Int(int64(m.Num))},
		{"name", Str(m.Name)},
		{"body", Str(m.Body)},
		{"trigger", Str(m.option('t'))},
		{"hook", Str(m.option('h'))},
		{"bind", Str(bind)},
		{"attrs", Str(m.option('a'))},
		{"invisible", Bool(m.has('i') || m.has('I'))},
		{"enabled", Bool(!m.disabled)},
		{"world", Str(m.spec.world)},
		{"priority", Int(int64(m.spec.priority))},
		{"lane", Str(in.Policy.LaneName(m.Principal))},
		{"source", Str(in.Location(m.Site).File)},
		{"line", Str(in.definition(m))},
	}
}

// triggered is the macros whose trigger text is exactly this.
func (in *Interp) triggered(text string) []*Macro {
	if in.app.byTrigger == nil {
		in.app.byTrigger = map[string][]*Macro{}
		for _, m := range in.numbered {
			in.indexTrigger(m, false)
		}
	}
	return in.app.byTrigger[text]
}

// queried is the macros a macro_query() filter can match, found by id,
// name or trigger text where it has one of those, and otherwise all of them.
func (in *Interp) queried(filter *store) []*Macro {
	var id, name, trigger string
	if filter != nil {
		filter.All(func(_ int, e *entry) bool {
			switch e.Key {
			case "id":
				id = e.Val.String()
			case "name":
				name = e.Val.String()
			case "trigger":
				trigger = e.Val.String()
			}
			return true
		})
	}
	switch {
	case id != "":
		n, _ := strconv.Atoi(id)
		if m := in.numbered[n]; m != nil {
			return []*Macro{m}
		}
		return nil
	case name != "":
		if c := in.cmds[strings.ToLower(name)]; c != nil {
			return c.defs
		}
		return nil
	case trigger != "":
		return in.triggered(trigger)
	}
	all := make([]*Macro, 0, len(in.numbered))
	for _, m := range in.numbered {
		all = append(all, m)
	}
	return all
}

// indexTrigger keeps byTrigger, once a query has made it.
func (in *Interp) indexTrigger(m *Macro, removed bool) {
	if in.app.byTrigger == nil {
		return
	}
	t := m.option('t')
	if t == "" {
		return
	}
	list := in.app.byTrigger[t]
	i := slices.Index(list, m)
	switch {
	case removed && i >= 0:
		list = slices.Delete(slices.Clone(list), i, i+1)
	case !removed && i < 0:
		list = append(list, m)
	}
	if len(list) == 0 {
		delete(in.app.byTrigger, t)
	} else {
		in.app.byTrigger[t] = list
	}
}

// names lists what the caller can see of one kind.
func (in *Interp) names(c *Call, kind string) (out []string, ok bool) {
	who := c.f.who
	// Other worlds are listed only with worlds:read, and never to a jail.
	var others, asked bool
	world := func(name string) bool {
		if name == "" || in.Policy.CheckWorld(who, name) != nil {
			return false
		}
		if strings.EqualFold(name, in.Here()) {
			return true
		}
		if !asked {
			asked, others = true, !who.Jailed() && in.Policy.Check(who, "worlds:read") == nil
		}
		return others
	}
	switch kind {
	case "macro":
		for _, m := range in.numbered {
			if m.Name != "" && in.sees(who, m) {
				out = append(out, m.Name)
			}
		}
	case "variable":
		in.allColors()
		for name, cell := range in.vars {
			if in.varThere(who, cell) {
				out = append(out, name)
			}
		}
	case "world":
		for _, w := range in.worldList() {
			if world(w.Name) {
				out = append(out, w.Name)
			}
		}
	case "socket":
		for _, s := range in.sockets() {
			if world(s.World) {
				out = append(out, s.World)
			}
		}
	case "command":
		for name, cell := range in.cmds {
			if cell.builtin == nil {
				continue
			}
			if lv, _ := in.Policy.Level(who.SelfRank(), perm.Def{Name: name, Core: true}); lv != perm.Private {
				out = append(out, name)
			}
		}
	case "function":
		for _, fns := range []map[string]*Function{in.funcs, in.dataFns} {
			for name := range fns {
				out = append(out, name)
			}
		}
	case "inputword":
		id := HistoryID{Kind: HistoryInput}
		if err := in.mayRecall(c, id); err != nil {
			in.reportIn("names", "%s", err)
			break
		}
		for _, l := range in.History(id) {
			out = append(out, strings.Fields(l.Text)...)
		}
	default:
		return nil, false
	}
	return out, true
}
