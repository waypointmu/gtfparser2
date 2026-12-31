package lang

// json_encode and json_decode (DATA-60, DATA-61).

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

var errJSON = errors.New("invalid JSON")

type jsonReader struct {
	in    *Interp
	d     *json.Decoder
	count int
	depth int
	// stored reads what appendJSON wrote of a value this engine held. The
	// limits are then left to the containers being built: the text of one is
	// not measured as it is.
	stored bool
}

func (r *jsonReader) value(t json.Token) (Value, error) {
	switch x := t.(type) {
	case nil:
		return Str(""), nil
	case bool:
		return Bool(x), nil
	case string:
		return Str(x), nil
	case json.Number:
		return r.number(string(x))
	case json.Delim:
		return r.container(x == '{')
	}
	return Value{}, errJSON
}

func (r *jsonReader) number(s string) (Value, error) {
	if !strings.ContainsAny(s, ".eE") {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return Int(n), nil
		}
	} else if x := parseNumber(s); x.kind == KDecimal && !strings.ContainsAny(s, "eE") {
		return fixed(KDecimal, x.n, x.frac), nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return Value{}, errors.New("number out of range")
	}
	return floatValue(f, r.in.sigfigs()), nil
}

func (r *jsonReader) container(object bool) (Value, error) {
	// A pattern is written as an array of its own.
	if r.depth++; r.depth > r.in.limits().Depth && !(r.stored && r.depth == r.in.limits().Depth+1) {
		return Value{}, errDepth
	}
	defer func() { r.depth-- }()
	var es []entry
	for r.d.More() {
		key := ""
		if object {
			t, err := r.d.Token()
			if err != nil {
				return Value{}, errJSON
			}
			key, _ = t.(string)
		}
		t, err := r.d.Token()
		if err != nil {
			return Value{}, errJSON
		}
		v, err := r.value(t)
		if err != nil {
			return Value{}, err
		}
		if r.count++; r.count > r.in.limits().Elements && !r.stored {
			return Value{}, errElements
		}
		e := entryOf(key, v)
		e.Key = key // "" is a key too
		es = append(es, e)
	}
	if _, err := r.d.Token(); err != nil {
		return Value{}, errJSON
	}
	if object {
		return r.in.build(KMap, nil, es)
	}
	return r.in.build(KList, nil, es)
}

func (in *Interp) decodeJSON(s string) (Value, error) {
	if len(s) > in.limits().Bytes {
		return Value{}, errBytes
	}
	return in.readJSON(s, false)
}

func (in *Interp) readJSON(s string, stored bool) (Value, error) {
	if !json.Valid([]byte(s)) {
		return Value{}, errJSON
	}
	r := &jsonReader{in: in, d: json.NewDecoder(strings.NewReader(s)), stored: stored}
	r.d.UseNumber()
	t, err := r.d.Token()
	if err != nil {
		return Value{}, errJSON
	}
	return r.value(t)
}

func (in *Interp) registerJSON() {
	in.dataFn("json_encode", 1, 1, func(c *Call, a []Value) (Value, error) {
		var b strings.Builder
		appendJSON(&b, a[0])
		if b.Len() > maxString {
			return Value{}, errTooLong
		}
		return Str(b.String()), nil
	})
	in.dataFn("json_decode", 1, 1, func(c *Call, a []Value) (Value, error) {
		if a[0].isData() {
			return a[0], nil
		}
		return c.In.decodeJSON(a[0].String())
	})
}
