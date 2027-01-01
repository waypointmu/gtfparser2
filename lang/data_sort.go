package lang

// Sorting and searching ordered lists (DATA-12 to DATA-16).

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type order struct {
	num, icase, desc bool
	key, by          string
}

func parseOrder(how string) (o order, err error) {
	for _, w := range strings.Fields(how) {
		switch {
		case w == "num":
			o.num = true
		case w == "icase":
			o.icase = true
		case w == "desc":
			o.desc = true
		case strings.HasPrefix(w, "key=") && len(w) > 4:
			o.key = w[4:]
		case strings.HasPrefix(w, "by=") && len(w) > 3:
			o.by = w[3:]
		default:
			return o, fmt.Errorf("unknown order %q", w)
		}
	}
	return o, nil
}

// sortKey is an element made ready to compare.
type sortKey struct {
	text  string
	n     number
	isNum bool
	v     Value
}

// wholeNumber is the value as a number, if all of its text is one.
func wholeNumber(v Value) (number, bool) {
	switch v.kind {
	case KInt, KDecimal, KATime, KFloat:
		return v.num(), true
	case KString, KEnum:
		s := strings.Trim(v.s, " \t")
		if s != "" && (s[0] == '-' || s[0] == '+') {
			s = s[1:]
		}
		if _, n := scanNumber(s); n == 0 || n != len(s) {
			return number{}, false
		}
		x := parseNumber(v.s)
		return x, !(x.kind == KFloat && math.IsNaN(x.f))
	}
	return number{}, false
}

func (o *order) prepare(v Value) sortKey {
	k := sortKey{v: v}
	switch {
	case o.by != "":
	case o.num:
		k.n, k.isNum = wholeNumber(v)
	default:
		k.text = v.String()
		if o.icase {
			k.text = strings.Map(unicode.ToLower, k.text)
		}
	}
	return k
}

// element is the part of a list element that is compared (key=).
func (o *order) element(v Value) Value {
	if o.key == "" {
		return v
	}
	switch v.kind {
	case KMap:
		if e := v.obj().Read().Get(o.key); e != nil {
			return e.Val
		}
	case KList:
		s := v.obj().Read()
		if i, ok := position(Str(o.key), s.Len()); ok {
			return s.At(i).Val
		}
	}
	return Str("")
}

func compareNumbers(x, y number) int {
	if x.kind != KFloat && y.kind != KFloat {
		if c := cmp.Compare(x.n, y.n); c != 0 {
			return c
		}
		return cmp.Compare(x.frac, y.frac)
	}
	return cmp.Compare(x.float(), y.float())
}

// sorter compares under one order. With by= it calls a macro, which may fail.
type sorter struct {
	order
	in     *Interp
	who    *perm.Principal
	m      *Macro
	failed bool
}

func (in *Interp) newSorter(c *Call, how string) (*sorter, error) {
	o, err := parseOrder(how)
	if err != nil {
		return nil, err
	}
	s := &sorter{order: o, in: in, who: c.f.who}
	if o.by != "" {
		s.m = in.lookup(in.cmds[strings.ToLower(o.by)], s.who)
		if s.m == nil {
			return nil, fmt.Errorf("no such macro: %s", o.by)
		}
		if err := in.Policy.CheckCall(s.who, s.m.def()); err != nil {
			return nil, err
		}
		if _, err := in.macroProto(s.m); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *sorter) compare(a, b *sortKey) int {
	c := 0
	switch {
	case s.by != "":
		c = s.call(a.v, b.v)
	case s.num:
		// Non-numbers go last, in either direction.
		switch {
		case !a.isNum && !b.isNum:
			return 0
		case !a.isNum:
			return 1
		case !b.isNum:
			return -1
		}
		c = compareNumbers(a.n, b.n)
	default:
		c = strings.Compare(a.text, b.text)
	}
	if s.desc {
		return -c
	}
	return c
}

// call runs the comparator macro, at the caller's authority (DATA-81).
func (s *sorter) call(a, b Value) int {
	if s.failed {
		return 0
	}
	in := s.in
	before := in.ending
	in.ending = EndNormal
	v := in.entry(s.who, func() {
		f := in.newFrame(fLine, rCmd)
		f.p, f.isFunc, f.args, f.who = in.empty(), true, &argList{}, s.who
		in.enter(f, true)
		params := in.newParams()
		params.join(s.m.Name, []Value{a, b})
		in.callMacro(s.m, params, rReturn, true, false)
	})
	s.failed = in.ending != EndNormal || in.interrupted.Load()
	in.ending = max(before, in.ending)
	return cmp.Compare(v.Float(), 0)
}

var errComparator = errors.New("comparator failed")

// stable is l as it stays while comparators run: a by= macro may change the
// variable that holds it.
func (s *sorter) stable(l *store) *store {
	if s.by != "" {
		return l.Clone()
	}
	return l
}

// keyAt is element i of an ordered list, ready to compare.
func (s *sorter) keyAt(l *store, i int) sortKey { return s.prepare(s.element(l.At(i).Val)) }

// bound is the first position whose element compares at least min with x.
func (s *sorter) bound(l *store, x *sortKey, min int) int {
	lo, hi := 0, l.Len()
	for lo < hi && !s.failed {
		mid := int(uint(lo+hi) >> 1)
		if k := s.keyAt(l, mid); s.compare(&k, x) >= min {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return lo
}

// how is the optional order argument.
func how(a []Value, i int) string {
	if len(a) > i {
		return a[i].String()
	}
	return ""
}

// mergeSort is stable, and calls compare close to as seldom as possible, which
// matters when it is a macro. Whatever compare answers, the result is a
// permutation. buf is as long as a.
func mergeSort(a, buf []int, compare func(x, y int) int) {
	if len(a) < 2 {
		return
	}
	m := len(a) / 2
	mergeSort(a[:m], buf, compare)
	mergeSort(a[m:], buf, compare)
	if compare(a[m-1], a[m]) <= 0 {
		return
	}
	left := buf[:m]
	copy(left, a)
	i, j, k := 0, m, 0
	for ; i < m && j < len(a); k++ {
		if compare(left[i], a[j]) <= 0 {
			a[k], i = left[i], i+1
		} else {
			a[k], j = a[j], j+1
		}
	}
	copy(a[k:], left[i:])
}

func (in *Interp) registerSorting() {
	in.onStore("list_sort", 1, 2, KList, func(c *Call, l *store, a []Value) (Value, error) {
		s, err := c.In.newSorter(c, how(a, 1))
		if err != nil {
			return Value{}, err
		}
		es := l.Entries()
		keys := make([]sortKey, len(es))
		index := make([]int, len(es))
		for i := range es {
			keys[i], index[i] = s.prepare(s.element(es[i].Val)), i
		}
		mergeSort(index, make([]int, len(index)), func(x, y int) int { return s.compare(&keys[x], &keys[y]) })
		if s.failed {
			return Value{}, errComparator
		}
		out := make([]entry, len(es))
		for i, k := range index {
			out[i] = es[k]
		}
		return c.In.build(KList, nil, out)
	})
	in.onStore("list_bsearch", 2, 3, KList, func(c *Call, l *store, a []Value) (Value, error) {
		s, err := c.In.newSorter(c, how(a, 2))
		if err != nil {
			return Value{}, err
		}
		l = s.stable(l)
		x := s.prepare(a[1])
		i := s.bound(l, &x, 0)
		found := false
		if i < l.Len() {
			k := s.keyAt(l, i)
			found = s.compare(&k, &x) == 0
		}
		if s.failed {
			return Value{}, errComparator
		}
		if found {
			return Int(int64(i)), nil
		}
		return Int(int64(-i - 1)), nil
	})
	in.onStore("list_range", 3, 4, KList, func(c *Call, l *store, a []Value) (Value, error) {
		s, err := c.In.newSorter(c, how(a, 3))
		if err != nil {
			return Value{}, err
		}
		l = s.stable(l)
		first, last := s.prepare(a[1]), s.prepare(a[2])
		if s.desc {
			first, last = last, first
		}
		i := s.bound(l, &first, 0)
		j := s.bound(l, &last, 1)
		if s.failed {
			return Value{}, errComparator
		}
		var es []entry
		for ; i < j; i++ {
			es = append(es, *l.At(i))
		}
		return c.In.build(KList, nil, es)
	})
	// Blocks are compared as numbers when the value and the bounds looked at
	// are numbers, and as text otherwise or under icase.
	in.onStore("list_block", 2, 3, KList, func(c *Call, l *store, a []Value) (Value, error) {
		o, err := parseOrder(how(a, 2))
		if err != nil {
			return Value{}, err
		}
		if o.by != "" || o.key != "" || o.desc {
			return Value{}, errors.New("only num and icase apply")
		}
		x := a[1]
		xn, xIsNum := wholeNumber(x)
		compare := func(bound Value) int { // x against bound
			if !o.icase && xIsNum {
				if n, ok := wholeNumber(bound); ok {
					return compareNumbers(xn, n)
				}
			}
			p, q := x.String(), bound.String()
			if o.icase {
				p, q = strings.Map(unicode.ToLower, p), strings.Map(unicode.ToLower, q)
			}
			return strings.Compare(p, q)
		}
		block := func(i, part int) (Value, bool) {
			v := l.At(i).Val
			if v.kind != KList {
				return Value{}, false
			}
			b := v.obj().Read()
			if b.Len() < 2 {
				return Value{}, false
			}
			return b.At(part).Val, true
		}
		lo, hi := 0, l.Len() // the first block that starts above x
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			start, ok := block(mid, 0)
			if !ok {
				return Value{}, errors.New("an element is not a block")
			}
			if compare(start) < 0 {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		if lo > 0 {
			end, ok := block(lo-1, 1)
			if !ok {
				return Value{}, errors.New("an element is not a block")
			}
			if compare(end) <= 0 {
				return Int(int64(lo - 1)), nil
			}
		}
		return Int(-1), nil
	})
}
