package lang

// The value mapping of docs/specification/core/interop.md, both ways.

import (
	"fmt"
	"math"
	"slices"
)

// Member is one key of an Object.
type Member struct {
	Key   string
	Value any
}

// Object is a map that keeps its order.
type Object []Member

// Get returns the value of a key.
func (o Object) Get(key string) (any, bool) {
	for _, m := range o {
		if m.Key == key {
			return m.Value, true
		}
	}
	return nil, false
}

// toForeign gives a value as Go data. Containers are copies (DATA-70).
func toForeign(v Value) any {
	if !v.isData() {
		switch v.kind {
		case KInt:
			return v.n
		case KDecimal, KATime, KFloat:
			return v.num().float()
		}
		return v.String()
	}
	s := v.obj().Read()
	if v.kind == KMap {
		o := make(Object, 0, s.Len())
		s.All(func(_ int, e *entry) bool {
			o = append(o, Member{e.Key, toForeign(e.Val)})
			return true
		})
		return o
	}
	l := make([]any, 0, s.Len())
	s.All(func(_ int, e *entry) bool {
		if v.kind == KPatset {
			l = append(l, []any{e.Key, styleName(e.X.(*patEntry).style), e.Val.String()})
		} else {
			l = append(l, toForeign(e.Val))
		}
		return true
	})
	return l
}

// Native gives a value to a Go host as data, not text: int64, float64, string,
// []any for a list, set or queue, Object for a map. Containers are copies.
func (v Value) Native() any { return toForeign(v) }

// FromNative makes a value of Go data, as a Runtime's result is read.
func (in *Interp) FromNative(x any) (Value, error) { return in.fromForeign(x) }

type foreignReader struct {
	in           *Interp
	depth, count int
}

// fromForeign converts a runtime's data. The limits of DATA-82 also end a
// cycle.
func (in *Interp) fromForeign(x any) (Value, error) {
	r := foreignReader{in: in}
	return r.value(x)
}

func (r *foreignReader) value(x any) (Value, error) {
	switch x := x.(type) {
	case nil:
		return Str(""), nil
	case bool:
		return Bool(x), nil
	case string:
		if len(x) > maxString {
			return Value{}, errTooLong
		}
		return Str(x), nil
	case int:
		return Int(int64(x)), nil
	case int8:
		return Int(int64(x)), nil
	case int16:
		return Int(int64(x)), nil
	case int32:
		return Int(int64(x)), nil
	case int64:
		return Int(x), nil
	case uint8:
		return Int(int64(x)), nil
	case uint16:
		return Int(int64(x)), nil
	case uint32:
		return Int(int64(x)), nil
	case uint:
		return r.unsigned(uint64(x)), nil
	case uint64:
		return r.unsigned(x), nil
	case float32:
		return r.float(float64(x)), nil
	case float64:
		return r.float(x), nil
	case []any:
		return r.container(KList, len(x), func(i int) (string, any) { return "", x[i] })
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return r.container(KMap, len(keys), func(i int) (string, any) { return keys[i], x[keys[i]] })
	case Object:
		// A repeated key keeps its first place and its last value.
		at := make(map[string]int, len(x))
		u := make(Object, 0, len(x))
		for _, m := range x {
			if i, ok := at[m.Key]; ok {
				u[i].Value = m.Value
				continue
			}
			at[m.Key] = len(u)
			u = append(u, m)
		}
		return r.container(KMap, len(u), func(i int) (string, any) { return u[i].Key, u[i].Value })
	}
	return Value{}, fmt.Errorf("cannot convert a %T", x)
}

func (r *foreignReader) unsigned(n uint64) Value {
	if n > math.MaxInt64 {
		return floatValue(float64(n), r.in.sigfigs())
	}
	return Int(int64(n))
}

// float is an integer when whole and in range.
func (r *foreignReader) float(f float64) Value {
	if f == math.Trunc(f) && f >= math.MinInt64 && f < math.MaxInt64 {
		return Int(int64(f))
	}
	return floatValue(f, r.in.sigfigs())
}

func (r *foreignReader) container(k Kind, n int, at func(int) (string, any)) (Value, error) {
	limits := r.in.limits()
	if r.depth++; r.depth > limits.Depth {
		return Value{}, errDepth
	}
	defer func() { r.depth-- }()
	// Counted before the work: shared parts are converted each time.
	if r.count += n; r.count > limits.Elements {
		return Value{}, errElements
	}
	es := make([]entry, n)
	bytes := 0
	for i := range es {
		key, x := at(i)
		v, err := r.value(x)
		if err != nil {
			return Value{}, err
		}
		es[i] = entryOf(key, v)
		es[i].Key = key // "" is a key too
		if bytes += int(es[i].Size); bytes > limits.Bytes {
			return Value{}, errBytes
		}
	}
	return r.in.build(k, nil, es)
}
