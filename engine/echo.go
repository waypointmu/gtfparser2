package engine

// Echo is a line of the application's own, put out as a script's echo() is:
// shown by Display, kept in history and written by /log; when the application
// was called by a script that is collecting output (a command of its own inside
// $(...) or a pipe) and l.World is "", it goes there instead. l.Attrs "L"
// keeps it out of logs and "G" out of history.
func (e *Engine) Echo(l Line) error {
	return e.output(l.World, "echo", func() { e.in.AppEcho(l.World, l.Text, l.Attrs, l.Spans) })
}

// Warn is a warning of the application's, world "" for the current one.
func (e *Engine) Warn(world, text string) error {
	return e.output(world, "warn", func() { e.in.AppWarn(world, text) })
}

func (e *Engine) output(world, what string, fn func()) error {
	if world != "" && !e.in.HasWorld(world) {
		return ErrNoWorld
	}
	defer e.direct(what)()
	fn()
	return nil
}
