// Package interop holds example runtimes for gopher-lua and go-quickjs.
//
// Each keeps one interpreter per InteropContext.Realm, so code of one lane or
// jail cannot plant globals that another then runs. Guest code sees a "tf"
// object: tf.call(name, ...) calls an offered macro, tf.offers() lists those it may
// call, tf.exec(line) runs TF,
// tf.export(module, name, fn) makes a function callable from TF, and print
// writes where the calling script writes.
package interop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	lua "github.com/waypointmu/gopher-lua"
	"github.com/waypointmu/gtfparser2/v2/engine"
)

// stopper is the Interrupt of both adapters.
type stopper struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

// begin gives the context guest code runs under, until end is called.
func (s *stopper) begin() (ctx context.Context, end func()) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	old := s.cancel
	s.cancel = func() {
		cancel()
		if old != nil {
			old()
		}
	}
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		s.cancel = old
		s.mu.Unlock()
		cancel()
	}
}

// Interrupt is safe from any goroutine.
func (s *stopper) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

var errTaken = errors.New("the export belongs to another lane or jail")

type luaRealm struct {
	l   *lua.LState
	ctx *engine.InteropContext // the latest entry; all of a realm are equal in authority
}

type luaExport struct {
	realm *luaRealm
	fn    *lua.LFunction
	owner engine.Export
}

// Lua is an engine.Runtime.
type Lua struct {
	stopper
	realms  map[string]*luaRealm
	exports map[string]luaExport
}

// NewLua returns a runtime with no state.
func NewLua() *Lua {
	return &Lua{realms: map[string]*luaRealm{}, exports: map[string]luaExport{}}
}

// Close frees the interpreters.
func (r *Lua) Close() {
	for _, s := range r.realms {
		s.l.Close()
	}
}

func (r *Lua) realm(c *engine.InteropContext) *luaRealm {
	s := r.realms[c.Realm()]
	if s == nil {
		// No io, os or package loading: those would bypass capabilities.
		l := lua.NewState(lua.Options{SkipOpenLibs: true})
		for _, open := range []lua.LGFunction{lua.OpenBase, lua.OpenTable, lua.OpenString, lua.OpenMath} {
			open(l)
			l.SetTop(0)
		}
		for _, n := range []string{"dofile", "loadfile"} {
			l.SetGlobal(n, lua.LNil)
		}
		s = &luaRealm{l: l}
		r.install(s)
		r.realms[c.Realm()] = s
	}
	s.ctx = c
	return s
}

func (r *Lua) install(s *luaRealm) {
	l := s.l
	tf := l.NewTable()
	push := func(x any, err error) int {
		if err != nil {
			l.RaiseError("%s", err.Error())
		}
		l.Push(toLua(l, x))
		return 1
	}
	l.SetField(tf, "call", l.NewFunction(func(l *lua.LState) int {
		name := l.CheckString(1)
		var args []any
		for i := 2; i <= l.GetTop(); i++ {
			x, err := fromLua(l.Get(i), nil)
			if err != nil {
				return push(nil, err)
			}
			args = append(args, x)
		}
		return push(s.ctx.CallOffer(name, args...))
	}))
	l.SetField(tf, "offers", l.NewFunction(func(l *lua.LState) int {
		var names []any
		for _, n := range s.ctx.Offers() {
			names = append(names, n)
		}
		return push(names, nil)
	}))
	l.SetField(tf, "exec", l.NewFunction(func(l *lua.LState) int {
		return push(s.ctx.Exec(l.CheckString(1)))
	}))
	l.SetField(tf, "export", l.NewFunction(func(l *lua.LState) int {
		key := l.CheckString(1) + "#" + l.CheckString(2)
		if old, ok := r.exports[key]; ok && old.realm != s {
			return push(nil, errTaken)
		}
		r.exports[key] = luaExport{s, l.CheckFunction(3), engine.Export{Owner: s.ctx.Principal()}}
		return 0
	}))
	l.SetGlobal("tf", tf)
	l.SetGlobal("print", l.NewFunction(func(l *lua.LState) int {
		var words []string
		for i := 1; i <= l.GetTop(); i++ {
			words = append(words, l.ToStringMeta(l.Get(i)).String())
		}
		s.ctx.Echo(strings.Join(words, "\t"))
		return 0
	}))
}

// run calls fn, which is on no stack, and converts its first result.
func (r *Lua) run(s *luaRealm, fn *lua.LFunction, args []any) (any, error) {
	l := s.l
	ctx, end := r.begin()
	defer end()
	old := l.RemoveContext()
	l.SetContext(ctx)
	defer func() {
		l.RemoveContext()
		if old != nil {
			l.SetContext(old)
		}
	}()
	values := make([]lua.LValue, len(args))
	for i, a := range args {
		values[i] = toLua(l, a)
	}
	if err := l.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}, values...); err != nil {
		return nil, err
	}
	v := l.Get(-1)
	l.Pop(1)
	return fromLua(v, nil)
}

// Eval runs a chunk; what it returns is the result.
func (r *Lua) Eval(c *engine.InteropContext, code string) (any, error) {
	s := r.realm(c)
	fn, err := s.l.LoadString(code)
	if err != nil {
		return nil, err
	}
	return r.run(s, fn, nil)
}

// Export implements engine.Runtime.
func (r *Lua) Export(module, name string) (engine.Export, bool) {
	e, ok := r.exports[module+"#"+name]
	return e.owner, ok
}

// Call implements engine.Runtime.
func (r *Lua) Call(c *engine.InteropContext, module, name string, args []any) (any, error) {
	e := r.exports[module+"#"+name]
	old := e.realm.ctx
	e.realm.ctx = c
	defer func() { e.realm.ctx = old }()
	return r.run(e.realm, e.fn, args)
}

func toLua(l *lua.LState, x any) lua.LValue {
	switch x := x.(type) {
	case bool:
		return lua.LBool(x)
	case string:
		return lua.LString(x)
	case int64:
		return lua.LNumber(x)
	case float64:
		return lua.LNumber(x)
	case []any:
		t := l.NewTable()
		for _, v := range x {
			t.Append(toLua(l, v))
		}
		return t
	case engine.Object:
		t := l.NewTable()
		for _, m := range x {
			t.RawSetString(m.Key, toLua(l, m.Value))
		}
		return t
	}
	return lua.LNil
}

// fromLua converts a value; above holds the tables that contain it.
func fromLua(v lua.LValue, above []*lua.LTable) (any, error) {
	switch v := v.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(v), nil
	case lua.LNumber:
		return float64(v), nil
	case lua.LString:
		return string(v), nil
	case *lua.LTable:
		if slices.Contains(above, v) || len(above) >= 64 {
			return nil, errors.New("cannot convert a cycle or a table this deep")
		}
		above = append(above, v)
		keys := map[string]lua.LValue{}
		count, sequence := 0, true
		var err error
		v.ForEach(func(k, e lua.LValue) {
			count++
			switch k := k.(type) {
			case lua.LNumber:
				sequence = sequence && float64(k) == math.Trunc(float64(k)) && k >= 1
			case lua.LString:
				sequence = false
			default:
				err = fmt.Errorf("cannot convert a table with a %s key", k.Type())
				return
			}
			keys[k.String()] = e
		})
		if err != nil {
			return nil, err
		}
		// A sequence has exactly the keys 1..count.
		for i := 1; sequence && i <= count; i++ {
			sequence = v.RawGetInt(i) != lua.LNil
		}
		if sequence {
			list := make([]any, count)
			for i := range list {
				if list[i], err = fromLua(v.RawGetInt(i+1), above); err != nil {
					return nil, err
				}
			}
			return list, nil
		}
		m := map[string]any{}
		for k, e := range keys {
			if m[k], err = fromLua(e, above); err != nil {
				return nil, err
			}
		}
		return m, nil
	}
	return nil, fmt.Errorf("cannot convert a %s", v.Type())
}
