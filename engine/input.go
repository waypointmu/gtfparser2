package engine

// The direct calls. Each runs to the end before it returns.

// enter marks the start of a call that runs script; the result ends it.
func (e *Engine) enter(run RunID, what string) func() {
	if e.depth == 0 {
		if e.active != nil && e.stopped.Load() {
			e.active.aborted = true // the Interrupt was for it, too
		}
		e.stopped.Store(false)
		e.current = Task{ID: TaskID{TaskRun, int(run)}, State: StateRunning, What: what}
	}
	e.depth++
	return func() { e.depth-- }
}

// direct numbers a run that did not come from the queue. A nested call is
// part of the run it is made from.
func (e *Engine) direct(what string) func() {
	if e.depth == 0 {
		e.lastRun++
	}
	return e.enter(e.lastRun, what)
}

// from runs fn with host input coming from src.
func (e *Engine) from(src Source, fn func()) {
	e.system(func() {
		if src == (Source{}) {
			fn()
			return
		}
		e.in.Do(src, fn)
	})
}

// Type runs a line the person entered at the keyboard: /cmd runs a command or
// macro, other text is sent to the current world.
func (e *Engine) Type(line string) Value {
	defer e.direct(e.label(line))()
	return e.in.Type(line)
}

// Exec is Type for text nobody typed: a button, a script of the application,
// remote control. src says which.
func (e *Engine) Exec(line string, src Source) (v Value) {
	defer e.direct(e.label(line))()
	e.from(src, func() { v = e.in.Exec(line) })
	return v
}

// Run runs text in macro-body form.
func (e *Engine) Run(script string, src Source) (v Value) {
	defer e.direct(script)()
	e.from(src, func() { v = e.in.Run(script) })
	return v
}

// Eval evaluates an expression. The error is a syntax error; errors while it
// runs go to the host.
func (e *Engine) Eval(expr string, src Source) (v Value, err error) {
	defer e.direct(expr)()
	e.from(src, func() { v, err = e.in.EvalExpr(expr) })
	return v, err
}

// ProcessLine runs the triggers over a line received from a game. The result
// is never nil; it says what to show.
func (e *Engine) ProcessLine(l Line) *LineResult {
	defer e.direct(l.Text)()
	if e.before != nil && !e.before(&l) {
		return &LineResult{Text: l.Text, Gag: true, NoHistory: true, NoLog: true, NoActivity: true}
	}
	e.arrived(l.World)
	r := e.in.ProcessLine(e.filtered(l))
	e.shown(l, &r)
	return &r
}

// filtered is l with the application's after filter on it.
func (e *Engine) filtered(l Line) Line {
	if after := e.after; after != nil {
		seen := l
		l.Amend = func(r *LineResult) { after(seen, r) }
	}
	return l
}

// ProcessPrompt runs prompt hooks and prompt-driven processes. It reports
// that a hook took the prompt.
func (e *Engine) ProcessPrompt(world, text string) bool {
	defer e.direct(text)()
	handled := e.in.ProcessPrompt(world, text)
	e.prompted(world, text, handled)
	return handled
}

// SetPrompt records a world's prompt, tells the application (PromptHost, or
// the Display) and wakes the processes waiting for a prompt. No hook runs; for
// a prompt scripts are to see, use ProcessPrompt.
func (e *Engine) SetPrompt(world, text string) {
	defer e.direct(text)()
	bridge{e}.SetPrompt(world, text)
	e.in.SetPrompt(world, text)
}

// Prompt is the last prompt of a world that no hook took.
func (e *Engine) Prompt(world string) string { return e.in.Prompt(world) }

// FireHook raises an event. The result is never nil.
func (e *Engine) FireHook(h HookEvent) *HookResult {
	defer e.direct(h.Name)()
	return e.in.FireHook(h)
}

// EnableHookEvents turns on optional events.
func (e *Engine) EnableHookEvents(names ...string) error { return e.in.EnableHookEvents(names...) }

// LoadFile runs a script file. The zero Source loads it as a user file.
func (e *Engine) LoadFile(path string, src Source) (err error) {
	defer e.direct("/load " + path)()
	e.from(src, func() { err = e.in.LoadFile(path) })
	return err
}

// RunDue runs the timers and processes whose time has come.
func (e *Engine) RunDue() {
	if e.dbg != nil && e.dbg.Paused() {
		return // timers do not run during a pause
	}
	defer e.direct("timers")()
	e.in.RunDue()
}
