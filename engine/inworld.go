package engine

import (
	"errors"
	"fmt"
)

// ErrNoWorld is for a world that does not exist.
var ErrNoWorld = errors.New("no such world")

// The application running code of its own for a world: a button, a panel, a
// widget's binding. It is not the person typing: nothing is recorded as input,
// a script waiting for a typed line does not get it, and it has no typed
// authority whatever src says.

func (e *Engine) inWorld(world, what string, src Source, fn func()) error {
	if world != "" && !e.in.HasWorld(world) {
		return fmt.Errorf("%w: %q", ErrNoWorld, world)
	}
	defer e.direct(what)()
	src.Typed = false
	e.from(src, func() { e.in.In(world, fn) })
	return nil
}

// ExecIn runs a line as Exec does, to its end, with world ("" for none) as
// the current one, whatever world is in front.
func (e *Engine) ExecIn(world, line string, src Source) (v Value, err error) {
	if werr := e.inWorld(world, line, src, func() { v = e.in.RunLine(line) }); werr != nil {
		return v, werr
	}
	return v, nil
}

// EvalIn evaluates an expression in a world: EvalIn("aard", "world_info()",
// src). The error is ErrNoWorld or a syntax error.
func (e *Engine) EvalIn(world, expr string, src Source) (v Value, err error) {
	if werr := e.inWorld(world, expr, src, func() { v, err = e.in.EvalExpr(expr) }); werr != nil {
		return v, werr
	}
	return v, err
}
