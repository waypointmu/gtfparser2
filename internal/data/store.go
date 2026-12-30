// Package data is the storage of the script language's containers (DATA-*).
//
// A Version is one value of a container. Changing a value that others may hold
// (Edit) gives a new Version that takes over the storage; the old one keeps only
// what is needed to take the change back. So a copy costs nothing until it is
// read after the other one has changed. A Version with a single holder is
// changed as it is (EditOwned). Nothing here counts references: which of the two
// applies is the owner's knowledge.
//
// Versions belong to one goroutine.
package data

import "slices"

// Entry is one element. Key is the name in a keyed store (map, set, table,
// pattern set); X is whatever the owner keeps with the element.
type Entry[V any] struct {
	Key  string
	Val  V
	X    any
	Size int32 // the owner's estimate of its bytes, for limits
	dead bool  // deleted from a keyed store; the slot keeps the order
}

// Aux is an index over a store's live entries. It is told of every change and
// is not copied: a copied store starts without any.
type Aux[V any] interface {
	Added(pos int, e *Entry[V])
	Removed(pos int, e *Entry[V])
}

// Store is the content of one Version: a ring of entries in order, and for a
// keyed store the position of each key.
type Store[V any] struct {
	Meta  any // configuration, not changed once set; shared by copies
	Bytes int // sum of the entries' Size
	Depth int // deepest element ever held

	ring    []Entry[V] // length is 0 or a power of two
	head, n int
	keys    map[string]int
	dead    int

	// Index is the owner's index over this storage, built when first wanted.
	Index Aux[V]
}

// NewStore returns an empty store with room for n entries.
func NewStore[V any](keyed bool, n int) *Store[V] {
	s := &Store[V]{}
	if n > 0 {
		s.ring = make([]Entry[V], ringSize(n))
	}
	if keyed {
		s.keys = make(map[string]int, n)
	}
	return s
}

func ringSize(n int) int {
	c := 4
	for c < n {
		c *= 2
	}
	return c
}

// Keyed reports that entries have distinct keys.
func (s *Store[V]) Keyed() bool { return s.keys != nil }

// Len is the number of live entries.
func (s *Store[V]) Len() int { return s.n - s.dead }

// Slots is the number of positions, deleted ones included.
func (s *Store[V]) Slots() int { return s.n }

func (s *Store[V]) slot(i int) *Entry[V] { return &s.ring[(s.head+i)&(len(s.ring)-1)] }

// At returns the entry at position i, or nil if it was deleted. For a list or
// queue every position is live and i is the index.
func (s *Store[V]) At(i int) *Entry[V] {
	if e := s.slot(i); !e.dead {
		return e
	}
	return nil
}

// Find returns the position of key.
func (s *Store[V]) Find(key string) (int, bool) {
	i, ok := s.keys[key]
	return i, ok
}

// Get returns the entry of key, or nil.
func (s *Store[V]) Get(key string) *Entry[V] {
	if i, ok := s.keys[key]; ok {
		return s.slot(i)
	}
	return nil
}

// All calls f for the live entries in order until it returns false.
func (s *Store[V]) All(f func(pos int, e *Entry[V]) bool) {
	for i := 0; i < s.n; i++ {
		if e := s.slot(i); !e.dead && !f(i, e) {
			return
		}
	}
}

// The primitive changes. Each has an inverse among the others.

func (s *Store[V]) added(pos int, e *Entry[V]) {
	s.Bytes += int(e.Size)
	if s.keys != nil {
		s.keys[e.Key] = pos
	}
	if s.Index != nil {
		s.Index.Added(pos, e)
	}
}

func (s *Store[V]) removed(pos int, e *Entry[V]) {
	s.Bytes -= int(e.Size)
	if s.keys != nil {
		delete(s.keys, e.Key)
	}
	if s.Index != nil {
		s.Index.Removed(pos, e)
	}
}

// set replaces the entry at position i and returns the old one.
func (s *Store[V]) set(i int, e Entry[V]) Entry[V] {
	p := s.slot(i)
	old := *p
	if old.dead {
		s.dead--
	} else {
		s.removed(i, p)
	}
	*p = e
	if e.dead {
		s.dead++
	} else {
		s.added(i, p)
	}
	return old
}

func (s *Store[V]) grow() {
	ring := make([]Entry[V], ringSize(s.n+1))
	for i := range s.n {
		ring[i] = *s.slot(i)
	}
	s.ring, s.head = ring, 0
}

func (s *Store[V]) pushBack(e Entry[V]) {
	if s.n == len(s.ring) {
		s.grow()
	}
	s.n++
	p := s.slot(s.n - 1)
	*p = e
	if e.dead {
		s.dead++
	} else {
		s.added(s.n-1, p)
	}
}

func (s *Store[V]) popBack() Entry[V] {
	p := s.slot(s.n - 1)
	old := *p
	if old.dead {
		s.dead--
	} else {
		s.removed(s.n-1, p)
	}
	*p = Entry[V]{}
	s.n--
	return old
}

// pushFront and popFront move every position, so they are for unkeyed stores.
func (s *Store[V]) pushFront(e Entry[V]) {
	if s.n == len(s.ring) {
		s.grow()
	}
	s.head = (s.head - 1) & (len(s.ring) - 1)
	s.n++
	p := s.slot(0)
	*p = e
	s.added(0, p)
}

func (s *Store[V]) popFront() Entry[V] {
	p := s.slot(0)
	old := *p
	s.removed(0, p)
	*p = Entry[V]{}
	s.head = (s.head + 1) & (len(s.ring) - 1)
	s.n--
	return old
}

// Append adds an entry to a store being built. A key already present has its
// entry replaced in place.
func (s *Store[V]) Append(e Entry[V]) {
	if s.keys != nil {
		if i, ok := s.keys[e.Key]; ok {
			s.set(i, e)
			return
		}
	}
	s.pushBack(e)
}

// Entries returns the live entries in order, as a new slice.
func (s *Store[V]) Entries() []Entry[V] {
	out := make([]Entry[V], 0, s.Len())
	s.All(func(_ int, e *Entry[V]) bool { out = append(out, *e); return true })
	return out
}

// From builds a store of the given entries.
func From[V any](keyed bool, meta any, entries []Entry[V]) *Store[V] {
	s := NewStore[V](keyed, len(entries))
	s.Meta = meta
	for _, e := range entries {
		e.dead = false
		s.Append(e)
	}
	return s
}

// Note records an element's depth.
func (s *Store[V]) Note(depth int) { s.Depth = max(s.Depth, depth) }

// Clone copies the content, deleted slots and all, so that positions stay.
func (s *Store[V]) Clone() *Store[V] {
	c := &Store[V]{Meta: s.Meta, Bytes: s.Bytes, Depth: s.Depth, n: s.n, dead: s.dead}
	if len(s.ring) > 0 {
		c.ring = slices.Clone(s.ring)
		c.head = s.head
	}
	if s.keys != nil {
		c.keys = make(map[string]int, len(s.keys))
		for k, v := range s.keys {
			c.keys[k] = v
		}
	}
	return c
}

type change uint8

const (
	chSet       change = iota // put entry at position
	chPushBack                // push entry
	chPopBack                 // drop the last
	chPushFront               // push entry in front
	chPopFront                // drop the first
)

// delta is kept small, as one is made for every change: the entry, which only
// undoing a removal or a replacement needs, is apart.
type delta[V any] struct {
	op  change
	pos int32
	e   *Entry[V]
}

func (s *Store[V]) apply(d *delta[V]) {
	switch d.op {
	case chSet:
		s.set(int(d.pos), *d.e)
	case chPushBack:
		s.pushBack(*d.e)
	case chPopBack:
		s.popBack()
	case chPushFront:
		s.pushFront(*d.e)
	case chPopFront:
		s.popFront()
	}
}

// Version is one value of a container.
type Version[V any] struct {
	s     *Store[V]   // nil once the storage has moved on
	next  *Version[V] // then: the version that took it
	undo  []delta[V]  // and how to get back from next to this one
	one   [1]delta[V] // room for the usual single change
	chain int         // changes recorded on the way to here
	// prev is the version this one took the storage from. While it still
	// leads here, a change in place is recorded in it too.
	prev *Version[V]
}

// New returns a version holding s.
func New[V any](s *Store[V]) *Version[V] { return &Version[V]{s: s} }

// chainSlack bounds what an old version can keep alive: past Len+chainSlack
// recorded changes the next change copies the storage instead.
const chainSlack = 64

// logShare bounds what changes in place add to the version before: past
// chainSlack + Len/logShare records it is given the old storage instead, at one
// copy, and nothing more is recorded.
const logShare = 8

// Read returns the content of v. The result is for reading, and is good until
// the next Edit or EditOwned.
func (v *Version[V]) Read() *Store[V] {
	if v.s != nil {
		return v.s
	}
	var path []*Version[V]
	w := v
	for w.s == nil {
		path = append(path, w)
		w = w.next
	}
	s := w.s.Clone()
	for i := len(path) - 1; i >= 0; i-- {
		undo := path[i].undo
		for k := len(undo) - 1; k >= 0; k-- {
			s.apply(&undo[k])
		}
	}
	v.s, v.next, v.undo, v.one, v.chain, v.prev = s, nil, nil, [1]delta[V]{}, 0, nil
	return s
}

// Tx is a change in progress.
type Tx[V any] struct {
	old, new *Version[V]
	log      *Version[V] // where to record how to go back, if anywhere
	s        *Store[V]
	owned    bool
}

// Edit starts a change that leaves v's value as it is. Nothing happens to v
// until the first operation.
func (v *Version[V]) Edit() Tx[V] { return Tx[V]{old: v, s: v.Read()} }

// EditOwned starts a change by the only holder of v: v takes the new value. It
// is for a Version made by New, or by a change, that nothing else has been given
// since. Versions it was made from keep their values.
func (v *Version[V]) EditOwned() Tx[V] { return Tx[V]{old: v, s: v.Read(), owned: true} }

// Version is the result: v itself if nothing was done, or if it was owned.
func (t *Tx[V]) Version() *Version[V] {
	if t.new == nil {
		return t.old
	}
	return t.new
}

// Store is the content as changed so far.
func (t *Tx[V]) Store() *Store[V] { return t.s }

// before is the version that reads its value from v's storage, if any still does.
func (v *Version[V]) before() *Version[V] {
	if p := v.prev; p != nil && (p.s != nil || p.next != v) {
		v.prev, v.chain = nil, 0
	}
	return v.prev
}

// begin prepares the version to change and reports whether to record how to go
// back.
func (t *Tx[V]) begin() bool {
	if t.new != nil {
		return t.log != nil
	}
	v := t.old
	switch {
	case t.owned:
		t.new = v
		p := v.before()
		if p != nil && (v.chain > t.s.Len()+chainSlack || len(p.undo) > t.s.Len()/logShare+chainSlack) {
			p.next = &Version[V]{s: t.s} // p's side keeps this storage
			t.s = t.s.Clone()
			v.s, v.prev, v.chain, p = t.s, nil, 0, nil
		}
		t.log = p
	case v.chain > t.s.Len()+chainSlack:
		t.s = t.s.Clone() // v keeps the storage it has
		t.new = &Version[V]{s: t.s}
	default:
		t.new = &Version[V]{s: t.s, chain: v.chain, prev: v}
		v.s, v.next, v.undo, v.prev = nil, t.new, v.one[:0], nil
		t.log = v
	}
	return t.log != nil
}

func (t *Tx[V]) record(d delta[V]) {
	t.log.undo = append(t.log.undo, d)
	t.new.chain++
}

// Set replaces the entry at position i.
func (t *Tx[V]) Set(i int, e Entry[V]) {
	rec := t.begin()
	old := t.s.set(i, e)
	if rec {
		kept := old
		t.record(delta[V]{chSet, int32(i), &kept})
	}
}

// PushBack adds at the end.
func (t *Tx[V]) PushBack(e Entry[V]) {
	rec := t.begin()
	t.s.pushBack(e)
	if rec {
		t.record(delta[V]{op: chPopBack})
	}
}

// PopBack removes and returns the last slot.
func (t *Tx[V]) PopBack() Entry[V] {
	rec := t.begin()
	old := t.s.popBack()
	if rec {
		kept := old
		t.record(delta[V]{op: chPushBack, e: &kept})
	}
	return old
}

// PushFront adds in front (unkeyed stores).
func (t *Tx[V]) PushFront(e Entry[V]) {
	rec := t.begin()
	t.s.pushFront(e)
	if rec {
		t.record(delta[V]{op: chPopFront})
	}
}

// PopFront removes and returns the first (unkeyed stores).
func (t *Tx[V]) PopFront() Entry[V] {
	rec := t.begin()
	old := t.s.popFront()
	if rec {
		kept := old
		t.record(delta[V]{op: chPushFront, e: &kept})
	}
	return old
}

// Put adds or replaces the entry of e.Key in a keyed store and reports whether
// the key is new.
func (t *Tx[V]) Put(e Entry[V]) bool {
	if i, ok := t.s.keys[e.Key]; ok {
		t.Set(i, e)
		return false
	}
	t.PushBack(e)
	return true
}

// Delete removes key and reports whether it was there.
func (t *Tx[V]) Delete(key string) bool {
	i, ok := t.s.keys[key]
	if !ok {
		return false
	}
	if i == t.s.n-1 {
		t.PopBack()
		for t.s.n > 0 && t.s.slot(t.s.n-1).dead {
			t.PopBack()
		}
		return true
	}
	t.Set(i, Entry[V]{dead: true})
	if t.s.dead > t.s.Len()+8 {
		t.compact()
	}
	return true
}

// compact drops the deleted slots, on a storage of its own.
func (t *Tx[V]) compact() {
	s := From(true, t.s.Meta, t.s.Entries())
	s.Depth = t.s.Depth
	t.Replace(s)
}

// Replace makes s the content. It is for changes that move most elements:
// nothing is recorded, and the storage given up goes to whoever still reads it.
func (t *Tx[V]) Replace(s *Store[V]) {
	if t.new == nil {
		if t.owned {
			t.new, t.log = t.old, t.old.before()
		} else {
			t.new = &Version[V]{}
		}
	}
	if t.log != nil {
		t.log.next = &Version[V]{s: t.s}
	}
	t.new.s, t.new.prev, t.new.chain = s, nil, 0
	t.s, t.log = s, nil
}

// DropFront removes the oldest entry of an unkeyed store in place. It is for a
// store its owner keeps to itself, such as a capped log: no version records it.
func (s *Store[V]) DropFront() {
	if s.n > 0 {
		s.popFront()
	}
}
