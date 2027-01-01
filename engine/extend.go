package engine

import (
	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/width"
)

// CommandFunc is a command the application adds. args is the text after the
// name.
type CommandFunc func(e *Engine, args string) Value

// FunctionFunc is an expression function the application adds. A returned
// error abandons the calling body.
type FunctionFunc func(e *Engine, args []Value) (Value, error)

// RegisterCommand adds or replaces /name. A macro of the same name still wins.
func (e *Engine) RegisterCommand(name string, f CommandFunc) {
	e.in.RegisterCommand(name, func(_ *lang.Interp, args string) Value { return f(e, args) })
}

// Command returns the present implementation of /name, built-in or
// registered, so that the application can wrap it.
func (e *Engine) Command(name string) (CommandFunc, bool) {
	f, ok := e.in.Command(name)
	if !ok {
		return nil, false
	}
	return func(_ *Engine, args string) Value {
		defer e.direct("/" + name + " " + args)()
		return f(e.in, args)
	}, true
}

// RegisterFunction adds name(). The function checks its own argument count.
// Register before loading scripts.
func (e *Engine) RegisterFunction(name string, f FunctionFunc) {
	e.in.RegisterHostFunction(&lang.Function{Name: name, Max: -1,
		Fn: func(_ *lang.Call, args []Value) (Value, error) { return f(e, args) }})
}

// Var returns a global variable, or "" when unset.
func (e *Engine) Var(name string) string {
	v, _ := e.in.Var(name)
	return v.String()
}

// SetVar assigns a global variable.
func (e *Engine) SetVar(name, value string) error { return e.in.SetVar(name, Str(value)) }

// SetFeature switches what features() reports for name; false if there is no
// such feature.
func (e *Engine) SetFeature(name string, on bool) bool { return e.in.SetFeature(name, on) }

// SetLocalEcho says local echo has changed, for /localecho.
func (e *Engine) SetLocalEcho(on bool) { e.in.SetLocalEcho(on) }

// SetWorldLocalEcho says one world's server has taken over, or given back,
// echoing: what is typed for that world is kept out of history until then.
func (e *Engine) SetWorldLocalEcho(world string, on bool) { e.in.SetWorldLocalEcho(world, on) }

// SetWidth gives the columns each character takes where the application's
// drawing differs from package width's; nil restores it. status rows, pad(),
// strwidth(), listings and cursor movement use it.
func (e *Engine) SetWidth(m width.Measure) { e.in.Width = m }
