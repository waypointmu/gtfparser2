package interop

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-quickjs/go-quickjs"
	"github.com/waypointmu/gtfparser2/v2/engine"
)

type jsRealm struct {
	rt    *quickjs.Runtime
	ctx   *engine.InteropContext
	parse quickjs.Value // JSON.parse as it was before guest code ran
}

type jsExport struct {
	realm *jsRealm
	fn    quickjs.Value
	owner engine.Export
}

// JS is an engine.Runtime.
type JS struct {
	stopper
	realms  map[string]*jsRealm
	exports map[string]jsExport
}

// NewJS returns a runtime with no state.
func NewJS() *JS {
	return &JS{realms: map[string]*jsRealm{}, exports: map[string]jsExport{}}
}

// Close frees the interpreters.
func (r *JS) Close() {
	for _, s := range r.realms {
		s.rt.Close()
	}
}

func (r *JS) realm(c *engine.InteropContext) (*jsRealm, error) {
	s := r.realms[c.Realm()]
	if s == nil {
		s = &jsRealm{rt: quickjs.New(quickjs.WithMemoryLimit(64 << 20))}
		if err := r.install(s); err != nil {
			s.rt.Close()
			return nil, err
		}
		r.realms[c.Realm()] = s
	}
	s.ctx = c
	return s, nil
}

func (r *JS) install(s *jsRealm) error {
	var err error
	if s.parse, err = s.rt.Eval(`JSON.parse`); err != nil {
		return err
	}
	tf := s.rt.NewObject()
	call := func(name string, args ...quickjs.Value) (quickjs.Value, error) {
		data := make([]any, len(args))
		for i, a := range args {
			x, err := fromJS(a, nil)
			if err != nil {
				return quickjs.Value{}, err
			}
			data[i] = x
		}
		x, err := s.ctx.CallOffer(name, data...)
		if err != nil {
			return quickjs.Value{}, err
		}
		return s.value(x)
	}
	exec := func(line string) (quickjs.Value, error) {
		x, err := s.ctx.Exec(line)
		if err != nil {
			return quickjs.Value{}, err
		}
		return s.value(x)
	}
	offers := func() (quickjs.Value, error) {
		names := []any{}
		for _, n := range s.ctx.Offers() {
			names = append(names, n)
		}
		return s.value(names)
	}
	export := func(module, name string, fn quickjs.Value) error {
		key := module + "#" + name
		if old, ok := r.exports[key]; ok && old.realm != s {
			return errTaken
		}
		if !fn.IsFunction() {
			return errors.New("not a function")
		}
		r.exports[key] = jsExport{s, fn, engine.Export{Owner: s.ctx.Principal()}}
		return nil
	}
	for name, fn := range map[string]any{"call": call, "offers": offers, "exec": exec, "export": export} {
		if err := tf.Set(name, fn); err != nil {
			return err
		}
	}
	if err := s.rt.Set("tf", tf); err != nil {
		return err
	}
	return s.rt.Set("print", func(words ...string) { s.ctx.Echo(strings.Join(words, " ")) })
}

// value makes a JavaScript value of engine data, without evaluating any of it.
func (s *jsRealm) value(x any) (quickjs.Value, error) {
	var b strings.Builder
	if err := writeJSON(&b, x); err != nil {
		return quickjs.Value{}, err
	}
	return s.parse.Call(b.String())
}

func writeJSON(b *strings.Builder, x any) error {
	switch x := x.(type) {
	case []any:
		b.WriteByte('[')
		for i, v := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSON(b, v); err != nil {
				return err
			}
		}
		b.WriteByte(']')
		return nil
	case engine.Object:
		b.WriteByte('{')
		for i, m := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSON(b, m.Key); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := writeJSON(b, m.Value); err != nil {
				return err
			}
		}
		b.WriteByte('}')
		return nil
	case int64:
		// Beyond 2^53 a number is not exact: a string instead (DATA-70).
		if x > 1<<53 || x < -(1<<53) {
			return writeJSON(b, strconv.FormatInt(x, 10))
		}
	}
	text, err := json.Marshal(x)
	b.Write(text)
	return err
}

// fromJS converts a value; above holds the objects that contain it.
func fromJS(v quickjs.Value, above []quickjs.Value) (any, error) {
	switch v.Kind() {
	case quickjs.KindUndefined, quickjs.KindNull:
		return nil, nil
	case quickjs.KindBool:
		return v.Bool(), nil
	case quickjs.KindNumber:
		return v.Float(), nil
	case quickjs.KindString:
		return v.String(), nil
	case quickjs.KindObject, quickjs.KindArray:
		for _, a := range above {
			if v.StrictEqual(a) {
				return nil, errors.New("cannot convert a cycle")
			}
		}
		if len(above) >= 64 || v.Len() > 1000000 {
			return nil, errors.New("value too large or too deep")
		}
		above = append(above, v)
		if v.IsArray() {
			list := make([]any, v.Len())
			for i := range list {
				e, err := v.Index(i)
				if err != nil {
					return nil, err
				}
				if list[i], err = fromJS(e, above); err != nil {
					return nil, err
				}
			}
			return list, nil
		}
		o := engine.Object{}
		for _, k := range v.Keys() {
			e, err := v.Get(k)
			if err != nil {
				return nil, err
			}
			x, err := fromJS(e, above)
			if err != nil {
				return nil, err
			}
			o = append(o, engine.Member{Key: k, Value: x})
		}
		return o, nil
	}
	return nil, fmt.Errorf("cannot convert a %s", v.Kind())
}

// promise waits for a thenable to settle.
type promise struct {
	settled, cancelled bool
	value              any
	err                error
	done               func(any, error)
}

func (p *promise) Wait(done func(any, error)) {
	p.done = done
	p.deliver()
}

func (p *promise) Cancel() { p.cancelled = true }

func (p *promise) deliver() {
	if p.settled && !p.cancelled && p.done != nil {
		done := p.done
		p.done = nil
		done(p.value, p.err)
	}
}

// result converts what guest code gave. A promise that has not settled when
// the job queue is empty is pending: it settles during a later entry.
func (s *jsRealm) result(v quickjs.Value) (any, error) {
	if v.Kind() != quickjs.KindObject {
		return fromJS(v, nil)
	}
	then, err := v.Get("then")
	if err != nil || !then.IsFunction() {
		return fromJS(v, nil)
	}
	p := &promise{}
	_, err = then.CallWithThis(v,
		func(x quickjs.Value) {
			p.settled = true
			p.value, p.err = fromJS(x, nil)
			p.deliver()
		},
		func(x quickjs.Value) {
			p.settled, p.err = true, errors.New(x.String())
			p.deliver()
		})
	if err != nil {
		return nil, err
	}
	if err := s.rt.RunJobs(); err != nil {
		return nil, err
	}
	if p.settled {
		return p.value, p.err
	}
	return p, nil
}

// Eval runs a script; the value of its last expression is the result.
func (r *JS) Eval(c *engine.InteropContext, code string) (any, error) {
	s, err := r.realm(c)
	if err != nil {
		return nil, err
	}
	ctx, end := r.begin()
	defer end()
	v, err := s.rt.EvalContext(ctx, code)
	if err != nil {
		return nil, err
	}
	return s.result(v)
}

// Export implements engine.Runtime.
func (r *JS) Export(module, name string) (engine.Export, bool) {
	e, ok := r.exports[module+"#"+name]
	return e.owner, ok
}

// Call implements engine.Runtime.
func (r *JS) Call(c *engine.InteropContext, module, name string, args []any) (any, error) {
	e := r.exports[module+"#"+name]
	s := e.realm
	old := s.ctx
	s.ctx = c
	defer func() { s.ctx = old }()
	values := make([]any, len(args))
	for i, a := range args {
		v, err := s.value(a)
		if err != nil {
			return nil, err
		}
		values[i] = v
	}
	ctx, end := r.begin()
	defer end()
	v, err := e.fn.CallContext(ctx, values...)
	if err != nil {
		return nil, err
	}
	return s.result(v)
}
