package lang

// Containers as values (docs/specification/core/20-data-structures.md). The storage is
// package data; a Value of a container kind holds one version of it.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/waypointmu/gtfparser2/v2/internal/data"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// The container kinds. They follow kRef so that "a constant of compiled code"
// stays "below kRef".
const (
	KList Kind = kRef + 1 + iota
	KMap
	KSet
	KQueue // a queue or a ring
	KTable
	KPatset
)

type (
	version  = data.Version[Value]
	store    = data.Store[Value]
	entry    = data.Entry[Value]
	changeTx = data.Tx[Value]
)

// DataLimits bounds one container value (DATA-82). A host may lower them; zero
// means the default.
type DataLimits struct{ Bytes, Elements, Depth int }

const (
	maxElements  = 1000000
	maxDataDepth = 64
)

func (in *Interp) limits() DataLimits {
	l := in.DataLimits
	lower := func(v, most int) int {
		if v <= 0 || v > most {
			return most
		}
		return v
	}
	return DataLimits{lower(l.Bytes, maxString), lower(l.Elements, maxElements), lower(l.Depth, maxDataDepth)}
}

var (
	errBytes    = errors.New("value too large")
	errElements = errors.New("too many elements")
	errDepth    = errors.New("nested too deeply")
)

// fits checks the content a container would have. child is the depth of the
// deepest element added.
func (in *Interp) fits(elements, bytes, child int) error {
	l := in.limits()
	switch {
	case elements > l.Elements:
		return errElements
	case bytes+2 > l.Bytes:
		return errBytes
	case child+1 > l.Depth:
		return errDepth
	}
	return nil
}

// depthOf is 0 for a scalar and 1 for a container of scalars.
func depthOf(v Value) int {
	if !v.isData() {
		return 0
	}
	return v.obj().Read().Depth + 1
}

// textSize is the length of s as a JSON string.
func textSize(s string) int {
	n := len(s) + 2
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\' || c == '\n' || c == '\t' || c == '\r':
			n++
		case c < 0x20:
			n += 5
		}
	}
	return n
}

// entryOf makes the element for a value, under key in a keyed container.
func entryOf(key string, v Value) entry {
	n := 1 // the comma
	if key != "" {
		n += textSize(key) + 1
	}
	switch {
	case v.isData():
		n += v.obj().Read().Bytes + 2
	case v.kind == KString || v.kind == KEnum:
		n += textSize(v.s)
	case v.s != "":
		n += len(v.s)
	case v.kind == KInt:
		for x := v.n; ; x /= 10 {
			n++
			if x > -10 && x < 10 {
				break
			}
		}
		if v.n < 0 {
			n++
		}
	default:
		n += 20
	}
	return entry{Key: key, Val: v, Size: int32(min(n, 1<<30))}
}

func container(k Kind, s *store) Value { return Value{kind: k, ref: unsafe.Pointer(data.New(s))} }

// build makes a container from entries, within the limits.
func (in *Interp) build(k Kind, meta any, entries []entry) (Value, error) {
	s := data.NewStore[Value](keyedKind(k), len(entries))
	s.Meta = meta
	for _, e := range entries {
		child := depthOf(e.Val)
		if err := in.fits(s.Len()+1, s.Bytes+int(e.Size), child); err != nil {
			return Value{}, err
		}
		s.Append(e)
		s.Note(child)
	}
	return container(k, s), nil
}

func keyedKind(k Kind) bool { return k == KMap || k == KSet || k == KTable || k == KPatset }

// newList is a list of the values.
func (in *Interp) newList(values []Value) (Value, error) {
	es := make([]entry, len(values))
	for i, v := range values {
		es[i] = entryOf("", v)
	}
	return in.build(KList, nil, es)
}

func stringList(in *Interp, values []string) (Value, error) {
	es := make([]entry, len(values))
	for i, v := range values {
		es[i] = entryOf("", Str(v))
	}
	return in.build(KList, nil, es)
}

// sameValue compares contents (data_eq): lists and queues in order, maps, sets
// and tables whatever the order, scalars by text.
func sameValue(a, b Value) bool {
	if !a.isData() || !b.isData() {
		return a.isData() == b.isData() && a.String() == b.String()
	}
	if a.kind != b.kind {
		return false
	}
	if a.ref == b.ref {
		return true
	}
	// b's storage is taken after a's: both reads stay good, as nothing changes.
	x, y := a.obj().Read(), b.obj().Read()
	if x.Len() != y.Len() {
		return false
	}
	same := true
	switch a.kind {
	case KMap, KSet, KTable:
		x.All(func(_ int, e *entry) bool {
			o := y.Get(e.Key)
			same = o != nil && sameValue(e.Val, o.Val)
			return same
		})
	default:
		ys := y.Entries()
		i := 0
		x.All(func(_ int, e *entry) bool {
			o := &ys[i]
			i++
			same = e.Key == o.Key && sameValue(e.Val, o.Val)
			if same && a.kind == KPatset {
				same = e.X.(*patEntry).style == o.X.(*patEntry).style
			}
			return same
		})
	}
	return same
}

// jsonText is the text form of a container (DATA-60).
func (v Value) jsonText() string {
	var b strings.Builder
	b.Grow(v.obj().Read().Bytes + 2)
	appendJSON(&b, v)
	return b.String()
}

func appendJSON(b *strings.Builder, v Value) {
	if !v.isData() {
		switch v.kind {
		case KInt, KDecimal, KATime:
			b.WriteString(v.String())
		case KFloat:
			s := v.String()
			if strings.ContainsAny(s, "ni") { // inf, nan
				appendJSONString(b, s)
				return
			}
			b.WriteString(s)
			if strings.HasSuffix(s, ".") {
				b.WriteByte('0')
			}
		default:
			appendJSONString(b, v.s)
		}
		return
	}
	s := v.obj().Read()
	open, shut := byte('['), byte(']')
	if v.kind == KMap {
		open, shut = '{', '}'
	}
	b.WriteByte(open)
	first := true
	s.All(func(_ int, e *entry) bool {
		if !first {
			b.WriteByte(',')
		}
		first = false
		switch v.kind {
		case KMap:
			appendJSONString(b, e.Key)
			b.WriteByte(':')
			appendJSON(b, e.Val)
		case KPatset:
			b.WriteByte('[')
			appendJSONString(b, e.Key)
			b.WriteByte(',')
			appendJSONString(b, styleName(e.X.(*patEntry).style))
			b.WriteByte(',')
			appendJSONString(b, e.Val.String())
			b.WriteByte(']')
		default:
			appendJSON(b, e.Val)
		}
		return true
	})
	b.WriteByte(shut)
}

func appendJSONString(b *strings.Builder, s string) {
	b.WriteByte('"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x20 && c < utf8.RuneSelf && c != '"' && c != '\\' {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if c >= utf8.RuneSelf && !(r == utf8.RuneError && size == 1) {
			i += size
			continue
		}
		b.WriteString(s[start:i])
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < 0x20:
			b.WriteString(`\u00`)
			if c < 16 {
				b.WriteByte('0')
			} else {
				b.WriteByte('1')
			}
			b.WriteString(strconv.FormatUint(uint64(c&15), 16))
		default:
			b.WriteRune(utf8.RuneError)
		}
		i += size
		start = i
	}
	b.WriteString(s[start:])
	b.WriteByte('"')
}

// mutation changes a container through a transaction. It must find all its
// errors before the first operation, and run no script once it has made one.
type mutation func(v Value, tx *changeTx) (Value, error)

// mutate changes the container in the variable ref names (DATA-05). create is
// the kind made for a missing variable, 0 for none. A refused write changes
// nothing and gives 0 (LANE-70).
func (in *Interp) mutate(c *Call, ref Value, create Kind, kind Kind, fn mutation) (Value, error) {
	if ref.kind != kRef {
		return Value{}, errors.New("needs a variable name")
	}
	// src is the name given and cell the variable it is, which differ for a
	// reference (ref.go).
	src := ref.cell()
	if src.isRef() && !in.mayRead(c.f.who, src) {
		return Value{}, errors.New("needs a variable name")
	}
	cell, at, ok := src.real()
	if !ok {
		return Value{}, fmt.Errorf("%s: the referenced variable is gone", src.name)
	}
	exists := src.exists()
	var cur Value
	owned := true // a new container is the variable's alone
	switch {
	case exists:
		slot := src.slot()
		cur = *slot
		if cur.kind != kind {
			return Value{}, notA(kind)
		}
		// Lent while the change runs: whatever reads the variable meanwhile
		// shares it, and a change from inside this one copies.
		if owned = cur.frac == own; owned {
			slot.frac = lent
		} else {
			slot.frac = shared
		}
		cur.share()
	case create == 0:
		return Value{}, fmt.Errorf("no such variable: %s", cell.name)
	default:
		cur = container(create, data.NewStore[Value](keyedKind(create), 0))
	}
	who := c.f.who
	local := at != nil
	var scoped *scopedBinding
	if !local && cell.scoped != nil {
		scoped = cell.scoped.here()
	}
	// Where the old value is read again, by a tighten-only lock or a VARCHANGE
	// hook, it has to stay: change a copy. Other locks and protections are
	// asked before the change.
	guarded := !local && (cell.special != nil || in.Policy.ComparesValues(cell.name) || len(in.hooks[evVARCHANGE]) > 0)
	ver := cur.obj()
	if exists && guarded {
		ver, owned = data.New(ver.Read().Clone()), true
	}
	// stillOwned gives the variable its container back if nothing read it.
	stillOwned := func() bool {
		s := src.slot()
		if s.kind != kind || s.ref != cur.ref || s.frac != lent {
			return false
		}
		s.frac = own
		return true
	}
	if scoped != nil {
		var unused Value
		if err := in.mayChangeScoped(who, cell, &unused); err != nil {
			stillOwned()
			in.report("", "%s", err)
			return Int(0), nil
		}
	} else if exists && !local {
		if err := in.mayChange(who, cell, guarded); err != nil {
			stillOwned()
			in.report("", "%s", err)
			return Int(0), nil
		}
	}
	// The transaction is kept for the next change: fn is called through a
	// pointer, so a local one would be allocated each time.
	tx := in.spareTx
	if tx == nil {
		tx = new(changeTx)
	}
	in.spareTx = nil
	defer func() { *tx, in.spareTx = changeTx{}, tx }()
	if owned {
		*tx = ver.EditOwned()
	} else {
		*tx = ver.Edit()
	}
	result, err := fn(cur, tx)
	if err != nil {
		stillOwned()
		return Value{}, err
	}
	next := cur
	next.ref = unsafe.Pointer(tx.Version())
	// A version made by this change is held by nobody yet. Behind a guard the
	// value goes through hooks, so it is left shared.
	if !guarded && (!exists || next.ref != cur.ref || stillOwned()) {
		next.frac = own
	}
	switch {
	case local:
		_, b, _ := src.real()
		b.val, b.set = next, in.site()
	case scoped != nil:
		scoped.val, scoped.set = next, in.site()
	case exists && !guarded:
		cell.global, cell.set = next, in.site()
	default:
		if err := in.setGlobal(who, cell, next, in.site()); err != nil {
			in.report("", "%s", err)
			return Int(0), nil
		}
	}
	return result, nil
}

// mayChange is asked before a global container is touched. Code below user
// needs var.write:<name> for a global it did not create (CAP-60, DATA-80).
// Locks and protections are asked by setGlobal.
func (in *Interp) mayChange(who *perm.Principal, c *VarCell, guarded bool) error {
	if c.hostOnly {
		return fmt.Errorf("%s is read-only", c.name)
	}
	if who.Rank() < perm.RankUser && (c.owner == nil || c.owner.Rank() > who.Rank()) {
		return in.Policy.Check(who, "var.write:"+c.name)
	}
	if guarded {
		return nil
	}
	var unused Value
	return in.permit(who, c, &unused)
}

var containerNames = map[Kind]string{KList: "list", KMap: "map", KSet: "set", KQueue: "queue", KTable: "table", KPatset: "pattern set"}

func notA(k Kind) error { return fmt.Errorf("not a %s", containerNames[k]) }

// want is the content of a container argument. A string is not converted
// (DATA-04).
func want(v Value, k Kind) (*store, error) {
	if v.kind != k {
		return nil, notA(k)
	}
	return v.obj().Read(), nil
}

// position resolves an index that must name an element (DATA-07).
func position(i Value, n int) (int, bool) {
	k := i.Int()
	if k < 0 {
		k += int64(n)
	}
	if k < 0 || k >= int64(n) {
		return 0, false
	}
	return int(k), true
}

var errRange = errors.New("index out of range")
