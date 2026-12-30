package lang

// Record tables (DATA-40 to DATA-42): a map per record, keyed by one field,
// with optional indexes on others.

import (
	"errors"
	"slices"
	"sort"
	"strings"
)

type tableMeta struct {
	key     string
	indexed []string
}

// tableIndex is the indexes of one table storage.
type tableIndex struct{ fields map[string]*fieldIndex }

type fieldIndex struct {
	post map[string][]int // field text -> positions, ascending
	// The distinct texts in order, as text and as numbers; built when first
	// wanted by table_range.
	sorted   [2][]string
	hasOrder [2]bool
}

// rangeOrder compares field texts: as numbers (only numbers are listed) or as
// text.
func rangeOrder(numeric bool) func(a, b string) int {
	if !numeric {
		return strings.Compare
	}
	return func(a, b string) int {
		x, y := parseNumber(a), parseNumber(b)
		if c := compareNumbers(x, y); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	}
}

func (f *fieldIndex) order(numeric bool) []string {
	m := 0
	if numeric {
		m = 1
	}
	if !f.hasOrder[m] {
		f.sorted[m] = f.sorted[m][:0]
		for k := range f.post {
			if _, ok := wholeNumber(Str(k)); ok || !numeric {
				f.sorted[m] = append(f.sorted[m], k)
			}
		}
		slices.SortFunc(f.sorted[m], rangeOrder(numeric))
		f.hasOrder[m] = true
	}
	return f.sorted[m]
}

// distinct keeps the sorted lists when a text appears or disappears.
func (f *fieldIndex) distinct(k string, add bool) {
	for m, numeric := range [2]bool{false, true} {
		if !f.hasOrder[m] {
			continue
		}
		if _, ok := wholeNumber(Str(k)); numeric && !ok {
			continue
		}
		i, found := slices.BinarySearchFunc(f.sorted[m], k, rangeOrder(numeric))
		switch {
		case add && !found:
			f.sorted[m] = slices.Insert(f.sorted[m], i, k)
		case !add && found:
			f.sorted[m] = slices.Delete(f.sorted[m], i, i+1)
		}
	}
}

func fieldText(rec Value, field string) (string, bool) {
	e := rec.obj().Read().Get(field)
	if e == nil {
		return "", false
	}
	return e.Val.String(), true
}

func (f *fieldIndex) add(field string, pos int, e *entry) {
	k, ok := fieldText(e.Val, field)
	if !ok {
		return
	}
	list, had := f.post[k]
	if n := len(list); n == 0 || list[n-1] < pos {
		f.post[k] = append(list, pos)
	} else {
		i, _ := slices.BinarySearch(list, pos)
		f.post[k] = slices.Insert(list, i, pos)
	}
	if !had {
		f.distinct(k, true)
	}
}

func (x *tableIndex) Added(pos int, e *entry) {
	for name, f := range x.fields {
		f.add(name, pos, e)
	}
}

func (x *tableIndex) Removed(pos int, e *entry) {
	for name, f := range x.fields {
		k, ok := fieldText(e.Val, name)
		if !ok {
			continue
		}
		list := f.post[k]
		if i, found := slices.BinarySearch(list, pos); found {
			list = slices.Delete(list, i, i+1)
		}
		if len(list) == 0 {
			delete(f.post, k)
			f.distinct(k, false)
		} else {
			f.post[k] = list
		}
	}
}

// indexOf returns the index on field, building it if the table has one
// declared; nil means a scan. An index changes speed only (DATA-42).
func indexOf(s *store, field string) *fieldIndex {
	meta := s.Meta.(*tableMeta)
	if !slices.Contains(meta.indexed, field) {
		return nil
	}
	x, _ := s.Index.(*tableIndex)
	if x == nil {
		x = &tableIndex{map[string]*fieldIndex{}}
		s.Index = x
	}
	f := x.fields[field]
	if f == nil {
		f = &fieldIndex{post: map[string][]int{}}
		s.All(func(pos int, e *entry) bool { f.add(field, pos, e); return true })
		x.fields[field] = f
	}
	return f
}

// record checks a row of a table keyed by field and makes its element.
func record(v Value, field string) (entry, error) {
	if v.kind != KMap {
		return entry{}, errors.New("a record is not a map")
	}
	k, ok := fieldText(v, field)
	if !ok {
		return entry{}, errors.New("a record has no " + field)
	}
	e := entryOf("", v)
	e.Key = k
	return e, nil
}

func fieldNames(v Value) ([]string, error) {
	l, err := want(v, KList)
	if err != nil {
		return nil, err
	}
	var out []string
	l.All(func(_ int, e *entry) bool { out = append(out, e.Val.String()); return true })
	return out, nil
}

func (in *Interp) rows(s *store, positions []int) (Value, error) {
	es := make([]entry, len(positions))
	for i, p := range positions {
		es[i] = entryOf("", s.At(p).Val)
	}
	return in.build(KList, nil, es)
}

func (in *Interp) registerTables() {
	in.dataFn("table_new", 1, 2, func(c *Call, a []Value) (Value, error) {
		m := &tableMeta{key: a[0].String()}
		if m.key == "" {
			return Value{}, errors.New("no key field")
		}
		if len(a) > 1 {
			var err error
			if m.indexed, err = fieldNames(a[1]); err != nil {
				return Value{}, err
			}
		}
		return c.In.build(KTable, m, nil)
	})
	in.dataFn("table_from", 2, 2, func(c *Call, a []Value) (Value, error) {
		m := &tableMeta{key: a[0].String()}
		l, err := want(a[1], KList)
		if err != nil {
			return Value{}, err
		}
		es := make([]entry, 0, l.Len())
		for i := range l.Len() {
			e, err := record(l.At(i).Val, m.key)
			if err != nil {
				return Value{}, err
			}
			es = append(es, e)
		}
		return c.In.build(KTable, m, es)
	})
	in.onStore("table_len", 1, 1, KTable, length)
	in.onStore("table_keys", 1, 1, KTable, keys)
	in.onStore("table_rows", 1, 1, KTable, values)
	in.onStore("table_get", 2, 2, KTable, func(_ *Call, s *store, a []Value) (Value, error) {
		if e := s.Get(a[1].String()); e != nil {
			return e.Val, nil
		}
		return Str(""), nil
	})
	in.dataMutator("table_put", 2, 2, 0, KTable, func(c *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		e, err := record(a[1], s.Meta.(*tableMeta).key)
		if err != nil {
			return Value{}, err
		}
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
	in.dataMutator("table_del", 2, 2, 0, KTable, func(_ *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		return Bool(tx.Delete(a[1].String())), nil
	})
	in.dataMutator("table_index", 2, 2, 0, KTable, func(_ *Call, a []Value, _ Value, tx *changeTx) (Value, error) {
		s := tx.Store()
		m := s.Meta.(*tableMeta)
		if name := a[1].String(); !slices.Contains(m.indexed, name) {
			// Copies that share the storage may gain the index too: it never
			// changes what they answer.
			s.Meta = &tableMeta{m.key, append(slices.Clip(m.indexed), name)}
		}
		return Int(1), nil
	})
	in.onStore("table_find", 3, 3, KTable, func(c *Call, s *store, a []Value) (Value, error) {
		field, want := a[1].String(), a[2].String()
		if f := indexOf(s, field); f != nil {
			return c.In.rows(s, f.post[want])
		}
		var at []int
		s.All(func(pos int, e *entry) bool {
			if k, ok := fieldText(e.Val, field); ok && k == want {
				at = append(at, pos)
			}
			return true
		})
		return c.In.rows(s, at)
	})
	in.onStore("table_range", 4, 5, KTable, func(c *Call, s *store, a []Value) (Value, error) {
		o, err := parseOrder(how(a, 4))
		if err != nil {
			return Value{}, err
		}
		if o.by != "" || o.key != "" || o.icase || o.desc {
			return Value{}, errors.New(`only "num" applies`)
		}
		field, lo, hi := a[1].String(), a[2].String(), a[3].String()
		if o.num {
			for _, v := range []Value{a[2], a[3]} {
				if _, ok := wholeNumber(v); !ok {
					return Value{}, errors.New("a bound is not a number")
				}
			}
		}
		// The order of values; equal ones are in insertion order.
		value := strings.Compare
		if o.num {
			value = func(x, y string) int { return compareNumbers(parseNumber(x), parseNumber(y)) }
		}
		var at []int
		if f := indexOf(s, field); f != nil {
			list := f.order(o.num)
			i := sort.Search(len(list), func(i int) bool { return value(list[i], lo) >= 0 })
			for i < len(list) && value(list[i], hi) <= 0 {
				from := len(at)
				j := i
				for ; j < len(list) && value(list[j], list[i]) == 0; j++ {
					at = append(at, f.post[list[j]]...)
				}
				if j > i+1 {
					slices.Sort(at[from:])
				}
				i = j
			}
			return c.In.rows(s, at)
		}
		var texts []string
		s.All(func(pos int, e *entry) bool {
			k, ok := fieldText(e.Val, field)
			if ok && o.num {
				_, ok = wholeNumber(Str(k))
			}
			if ok && value(k, lo) >= 0 && value(k, hi) <= 0 {
				at, texts = append(at, pos), append(texts, k)
			}
			return true
		})
		index := make([]int, len(at))
		for i := range index {
			index[i] = i
		}
		slices.SortStableFunc(index, func(x, y int) int { return value(texts[x], texts[y]) })
		out := make([]int, len(at))
		for i, k := range index {
			out[i] = at[k]
		}
		return c.In.rows(s, out)
	})
}
