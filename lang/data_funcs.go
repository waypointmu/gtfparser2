package lang

// The functions for lists, maps, sets and queues. None is a built-in in the
// sense of D-01: a user's macro of the same name is called instead (PROP-00),
// so no existing script changes.

import (
	"errors"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/internal/data"
)

type dataFunc = func(c *Call, a []Value) (Value, error)

type ringMeta struct{ cap int }

// dataFn registers a function that gets values.
func (in *Interp) dataFn(name string, minArgs, maxArgs int, fn dataFunc) {
	in.dataFns[name] = &Function{Name: name, Min: minArgs, Max: maxArgs, Fn: fn}
}

// dataMutator registers a function that changes the variable named by its
// first argument.
func (in *Interp) dataMutator(name string, minArgs, maxArgs int, create, kind Kind, fn func(c *Call, a []Value, s Value, tx *changeTx) (Value, error)) {
	in.dataFns[name] = &Function{Name: name, Min: minArgs, Max: maxArgs, Refs: true, Fn: func(c *Call, a []Value) (Value, error) {
		for i := 1; i < len(a); i++ {
			a[i] = c.In.deref(a[i])
		}
		return c.In.mutate(c, a[0], create, kind, func(v Value, tx *changeTx) (Value, error) {
			return fn(c, a, v, tx)
		})
	}}
}

// onStore registers a function whose first argument is a container of kind k.
func (in *Interp) onStore(name string, minArgs, maxArgs int, k Kind, fn func(c *Call, s *store, a []Value) (Value, error)) {
	in.dataFn(name, minArgs, maxArgs, func(c *Call, a []Value) (Value, error) {
		s, err := want(a[0], k)
		if err != nil {
			return Value{}, err
		}
		return fn(c, s, a)
	})
	// fn gets the storage, never the value of a[0]; one that runs script
	// takes what it needs of the storage first (sorter.stable).
	in.dataFns[name].borrows = true
}

func length(_ *Call, s *store, _ []Value) (Value, error) { return Int(int64(s.Len())), nil }

// values is the list of the elements.
func values(c *Call, s *store, _ []Value) (Value, error) {
	es := make([]entry, 0, s.Len())
	s.All(func(_ int, e *entry) bool { es = append(es, entryOf("", e.Val)); return true })
	return c.In.build(KList, nil, es)
}

func keys(c *Call, s *store, _ []Value) (Value, error) {
	es := make([]entry, 0, s.Len())
	s.All(func(_ int, e *entry) bool { es = append(es, entryOf("", Str(e.Key))); return true })
	return c.In.build(KList, nil, es)
}

func orDefault(a []Value, i int) Value {
	if len(a) > i {
		return a[i]
	}
	return Str("")
}

func (in *Interp) registerData() {
	in.dataFns = map[string]*Function{}
	in.registerLists()
	in.registerMaps()
	in.registerSets()
	in.registerQueues()
	in.registerSorting()
	in.registerTables()
	in.registerPatsets()
	in.registerJSON()
	in.registerQueries()
	// current_lib() is the library the running code was loaded as ("" for
	// none), so a library can tell that it was loaded with -lib.
	in.dataFn("current_lib", 0, 0, func(c *Call, _ []Value) (Value, error) { return Str(c.f.lib), nil })
	// loaded_files() is the files loaded, as a list.
	in.dataFn("loaded_files", 0, 0, func(c *Call, _ []Value) (Value, error) {
		var es []entry
		if !c.f.who.Restricted() { // nor a jailed or untrusted script the host's paths
			for _, p := range c.In.ext.fileOrder {
				es = append(es, entryOf("", Str(p)))
			}
		}
		return c.In.build(KList, nil, es)
	})
}

func (in *Interp) registerLists() {
	in.dataFn("list_new", 0, -1, func(c *Call, a []Value) (Value, error) { return c.In.newList(a) })
	in.onStore("list_len", 1, 1, KList, length)
	in.onStore("list_get", 2, 3, KList, func(_ *Call, s *store, a []Value) (Value, error) {
		if i, ok := position(a[1], s.Len()); ok {
			return s.At(i).Val, nil
		}
		return orDefault(a, 2), nil
	})
	in.dataMutator("list_set", 3, 3, 0, KList, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		i, ok := position(a[1], s.Len())
		if !ok {
			return Value{}, errRange
		}
		e := entryOf("", a[2])
		child := depthOf(e.Val)
		if err := c.In.fits(s.Len(), s.Bytes-int(s.At(i).Size)+int(e.Size), child); err != nil {
			return Value{}, err
		}
		tx.Set(i, e)
		tx.Store().Note(child)
		return Int(1), nil
	})
	in.dataMutator("list_push", 2, -1, KList, KList, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		if err := c.In.push(tx, a[1:]); err != nil {
			return Value{}, err
		}
		return Int(int64(tx.Store().Len())), nil
	})
	in.dataMutator("list_pop", 1, 1, 0, KList, func(_ *Call, _ []Value, _ Value, tx *changeTx) (Value, error) {
		if tx.Store().Len() == 0 {
			return Str(""), nil
		}
		return tx.PopBack().Val, nil
	})
	in.dataMutator("list_insert", 3, 3, 0, KList, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		n := s.Len()
		i := a[1].Int()
		if i < 0 {
			i += int64(n)
		}
		if i < 0 || i > int64(n) {
			return Value{}, errRange
		}
		e := entryOf("", a[2])
		child := depthOf(e.Val)
		if err := c.In.fits(n+1, s.Bytes+int(e.Size), child); err != nil {
			return Value{}, err
		}
		switch int(i) {
		case n:
			tx.PushBack(e)
		case 0:
			tx.PushFront(e)
		default:
			c.In.replace(tx, slices.Insert(s.Entries(), int(i), e))
		}
		tx.Store().Note(child)
		return Int(1), nil
	})
	in.dataMutator("list_del", 2, 3, 0, KList, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		i, ok := position(a[1], s.Len())
		if !ok {
			return Value{}, errRange
		}
		count := int64(1)
		if len(a) > 2 {
			count = a[2].Int()
		}
		if count < 0 {
			return Value{}, errors.New("negative count")
		}
		k := int(min(count, int64(s.Len()-i)))
		switch {
		case k == 0:
		case k == 1 && i == s.Len()-1:
			tx.PopBack()
		case k == 1 && i == 0:
			tx.PopFront()
		default:
			c.In.replace(tx, slices.Delete(s.Entries(), i, i+k))
		}
		return Int(int64(k)), nil
	})
	in.onStore("list_find", 2, 3, KList, func(_ *Call, s *store, a []Value) (Value, error) {
		from := int64(0)
		if len(a) > 2 {
			if from = a[2].Int(); from < 0 {
				from = max(from+int64(s.Len()), 0)
			}
		}
		x, text := a[1], ""
		if !x.isData() {
			text = x.String()
		}
		for i := int(min(from, int64(s.Len()))); i < s.Len(); i++ {
			v := &s.At(i).Val
			if !x.isData() && !v.isData() && v.String() == text || x.isData() && sameValue(*v, x) {
				return Int(int64(i)), nil
			}
		}
		return Int(-1), nil
	})
	in.onStore("list_concat", 2, 2, KList, func(c *Call, s *store, a []Value) (Value, error) {
		es := s.Entries()
		t, err := want(a[1], KList)
		if err != nil {
			return Value{}, err
		}
		return c.In.build(KList, nil, append(es, t.Entries()...))
	})
	in.onStore("list_reverse", 1, 1, KList, func(c *Call, s *store, _ []Value) (Value, error) {
		es := s.Entries()
		slices.Reverse(es)
		return c.In.build(KList, nil, es)
	})
	in.onStore("list_slice", 2, 4, KList, func(c *Call, s *store, a []Value) (Value, error) {
		step := int64(1)
		if len(a) > 3 {
			step = a[3].Int()
		}
		if step == 0 {
			return Value{}, errors.New("step must not be 0")
		}
		n := int64(s.Len())
		// The bounds of a slice running backwards are -1 and n-1.
		low, high := int64(0), n
		if step < 0 {
			low, high = -1, n-1
		}
		bound := func(i int, omitted int64) int64 {
			if len(a) <= i {
				return omitted
			}
			v := a[i].Int()
			if v < 0 {
				v = max(v, -n-1) + n
			}
			return min(max(v, low), high)
		}
		start, end := bound(1, low), bound(2, high)
		if step < 0 {
			start, end = bound(1, high), bound(2, low)
		}
		step = min(max(step, -n-1), n+1)
		var es []entry
		for i := start; step > 0 && i < end || step < 0 && i > end; i += step {
			es = append(es, *s.At(int(i)))
		}
		return c.In.build(KList, nil, es)
	})
	in.onStore("list_join", 2, 2, KList, func(c *Call, s *store, a []Value) (Value, error) {
		var b strings.Builder
		sep := a[1].String()
		var err error
		s.All(func(i int, e *entry) bool {
			if i > 0 {
				b.WriteString(sep)
			}
			b.WriteString(e.Val.String())
			if b.Len() > maxString {
				err = errTooLong
			}
			return err == nil
		})
		return Str(b.String()), err
	})
	in.dataFn("list_split", 2, 2, func(c *Call, a []Value) (Value, error) {
		s, sep := a[0].String(), a[1].String()
		if sep == "" {
			return Value{}, errors.New("empty separator")
		}
		if s == "" {
			return c.In.newList(nil)
		}
		if strings.Count(s, sep) >= c.In.limits().Elements {
			return Value{}, errElements
		}
		return stringList(c.In, strings.Split(s, sep))
	})
}

// push adds values at the back of a list or queue.
func (in *Interp) push(tx *changeTx, vals []Value) error {
	s := tx.Store()
	es := make([]entry, len(vals))
	bytes, child := s.Bytes, 0
	for i, v := range vals {
		es[i] = entryOf("", v)
		bytes += int(es[i].Size)
		child = max(child, depthOf(es[i].Val))
	}
	n := s.Len() + len(es)
	if m, ok := s.Meta.(*ringMeta); ok {
		// What a full ring drops is not counted against the limit: first the
		// oldest there, then the first of the new ones.
		drop := max(n-m.cap, 0)
		n -= drop
		old := min(drop, s.Len())
		for i := range old {
			bytes -= int(s.At(i).Size)
		}
		for i := range drop - old {
			bytes -= int(es[i].Size)
		}
	}
	if err := in.fits(n, bytes, child); err != nil {
		return err
	}
	for _, e := range es {
		if m, ok := tx.Store().Meta.(*ringMeta); ok && tx.Store().Len() >= m.cap {
			tx.PopFront()
		}
		tx.PushBack(e)
	}
	tx.Store().Note(child)
	return nil
}

// replace gives an unkeyed container new entries.
func (in *Interp) replace(tx *changeTx, es []entry) {
	old := tx.Store()
	s := data.From(false, old.Meta, es)
	s.Note(old.Depth)
	tx.Replace(s)
}

func (in *Interp) registerMaps() {
	in.dataFn("map_new", 0, -1, func(c *Call, a []Value) (Value, error) {
		if len(a)%2 != 0 {
			return Value{}, errors.New("a key has no value")
		}
		es := make([]entry, 0, len(a)/2)
		for i := 0; i < len(a); i += 2 {
			es = append(es, entryOf(a[i].String(), a[i+1]))
		}
		return c.In.build(KMap, nil, es)
	})
	in.onStore("map_len", 1, 1, KMap, length)
	in.onStore("map_keys", 1, 1, KMap, keys)
	in.onStore("map_values", 1, 1, KMap, values)
	in.onStore("map_has", 2, 2, KMap, func(_ *Call, s *store, a []Value) (Value, error) {
		return Bool(s.Get(a[1].String()) != nil), nil
	})
	in.onStore("map_get", 2, 3, KMap, func(_ *Call, s *store, a []Value) (Value, error) {
		if e := s.Get(a[1].String()); e != nil {
			return e.Val, nil
		}
		return orDefault(a, 2), nil
	})
	in.dataMutator("map_set", 3, 3, KMap, KMap, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		e := entryOf(a[1].String(), a[2])
		child := depthOf(e.Val)
		n, bytes := s.Len()+1, s.Bytes+int(e.Size)
		if old := s.Get(e.Key); old != nil {
			n, bytes = n-1, bytes-int(old.Size)
		}
		if err := c.In.fits(n, bytes, child); err != nil {
			return Value{}, err
		}
		added := tx.Put(e)
		tx.Store().Note(child)
		return Bool(added), nil
	})
	in.dataMutator("map_del", 2, 2, 0, KMap, func(_ *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		return Bool(tx.Delete(a[1].String())), nil
	})
}

// setEntry is a set's element: its text is its identity (DATA-25).
func setEntry(text string) entry {
	e := entryOf("", Str(text))
	e.Key = text
	return e
}

func (in *Interp) newSet(vals []Value) (Value, error) {
	es := make([]entry, len(vals))
	for i, v := range vals {
		es[i] = setEntry(v.String())
	}
	return in.build(KSet, nil, es)
}

func (in *Interp) registerSets() {
	in.dataFn("set_new", 0, -1, func(c *Call, a []Value) (Value, error) { return c.In.newSet(a) })
	in.onStore("set_from", 1, 1, KList, func(c *Call, s *store, _ []Value) (Value, error) {
		var vals []Value
		s.All(func(_ int, e *entry) bool { vals = append(vals, e.Val); return true })
		return c.In.newSet(vals)
	})
	in.onStore("set_len", 1, 1, KSet, length)
	in.onStore("set_items", 1, 1, KSet, keys)
	in.onStore("set_has", 2, 2, KSet, func(_ *Call, s *store, a []Value) (Value, error) {
		return Bool(s.Get(a[1].String()) != nil), nil
	})
	in.dataMutator("set_add", 2, -1, KSet, KSet, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		var es []entry
		seen := map[string]bool{}
		bytes := s.Bytes
		for _, v := range a[1:] {
			text := v.String()
			if s.Get(text) == nil && !seen[text] {
				seen[text] = true
				es = append(es, setEntry(text))
				bytes += int(es[len(es)-1].Size)
			}
		}
		if err := c.In.fits(s.Len()+len(es), bytes, 0); err != nil {
			return Value{}, err
		}
		for _, e := range es {
			tx.PushBack(e)
		}
		return Int(int64(len(es))), nil
	})
	in.dataMutator("set_del", 2, 2, 0, KSet, func(_ *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		return Bool(tx.Delete(a[1].String())), nil
	})
	combine := func(name string, keepA func(inB bool) bool, addB bool) {
		in.onStore(name, 2, 2, KSet, func(c *Call, x *store, a []Value) (Value, error) {
			y, err := want(a[1], KSet)
			if err != nil {
				return Value{}, err
			}
			var es []entry
			x.All(func(_ int, e *entry) bool {
				if keepA(y.Get(e.Key) != nil) {
					es = append(es, *e)
				}
				return true
			})
			if addB {
				y.All(func(_ int, e *entry) bool {
					if x.Get(e.Key) == nil {
						es = append(es, *e)
					}
					return true
				})
			}
			return c.In.build(KSet, nil, es)
		})
	}
	combine("set_union", func(bool) bool { return true }, true)
	combine("set_inter", func(inB bool) bool { return inB }, false)
	combine("set_diff", func(inB bool) bool { return !inB }, false)
}

func (in *Interp) registerQueues() {
	newQueue := func(c *Call, meta any, vals []Value) (Value, error) {
		es := make([]entry, len(vals))
		for i, v := range vals {
			es[i] = entryOf("", v)
		}
		return c.In.build(KQueue, meta, es)
	}
	in.dataFn("queue_new", 0, -1, func(c *Call, a []Value) (Value, error) { return newQueue(c, nil, a) })
	in.dataFn("ring_new", 1, 1, func(c *Call, a []Value) (Value, error) {
		n := a[0].Int()
		if n < 1 || n > int64(c.In.limits().Elements) {
			return Value{}, errors.New("size out of range")
		}
		return newQueue(c, &ringMeta{int(n)}, nil)
	})
	in.onStore("queue_from", 1, 1, KList, func(c *Call, s *store, _ []Value) (Value, error) {
		return c.In.build(KQueue, nil, s.Entries())
	})
	in.onStore("queue_len", 1, 1, KQueue, length)
	in.onStore("queue_items", 1, 1, KQueue, values)
	in.onStore("queue_peek", 1, 2, KQueue, func(_ *Call, s *store, a []Value) (Value, error) {
		i := Int(0)
		if len(a) > 1 {
			i = a[1]
		}
		if k, ok := position(i, s.Len()); ok {
			return s.At(k).Val, nil
		}
		return Str(""), nil
	})
	in.dataMutator("queue_push", 2, -1, KQueue, KQueue, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		if err := c.In.push(tx, a[1:]); err != nil {
			return Value{}, err
		}
		return Int(int64(tx.Store().Len())), nil
	})
	in.dataMutator("queue_push_front", 2, 2, 0, KQueue, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		e := entryOf("", a[1])
		child := depthOf(e.Val)
		m, full := s.Meta.(*ringMeta)
		full = full && s.Len() >= m.cap
		n, bytes := s.Len()+1, s.Bytes+int(e.Size)
		if full {
			n, bytes = n-1, bytes-int(s.At(s.Len()-1).Size)
		}
		if err := c.In.fits(n, bytes, child); err != nil {
			return Value{}, err
		}
		if full {
			tx.PopBack()
		}
		tx.PushFront(e)
		tx.Store().Note(child)
		return Int(int64(n)), nil
	})
	in.dataMutator("queue_pop", 1, 1, 0, KQueue, func(_ *Call, _ []Value, _ Value, tx *changeTx) (Value, error) {
		if tx.Store().Len() == 0 {
			return Str(""), nil
		}
		return tx.PopFront().Val, nil
	})
	in.dataMutator("queue_pop_back", 1, 1, 0, KQueue, func(_ *Call, _ []Value, _ Value, tx *changeTx) (Value, error) {
		if tx.Store().Len() == 0 {
			return Str(""), nil
		}
		return tx.PopBack().Val, nil
	})
	in.dataFn("data_eq", 2, 2, func(_ *Call, a []Value) (Value, error) { return Bool(sameValue(a[0], a[1])), nil })
}
