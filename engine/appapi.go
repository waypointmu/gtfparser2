package engine

// What an application may ask of the engine or set in it
// (docs/specification/core/30-differences.md). Each is described on the method
// of the same name of lang.Interp.

import (
	"github.com/waypointmu/gtfparser2/v2/lang"
)

type (
	Ceilings    = lang.Ceilings
	Identity    = lang.Identity
	GlobalVar   = lang.GlobalVar
	Special     = lang.Special
	Builtin     = lang.Builtin
	MacroChange = lang.MacroChange
	Matcher     = lang.Matcher
	SeamState   = lang.SeamState
)

// WithCeilings sets limits no script can raise (ENH-08).
func WithCeilings(c Ceilings) Option { return func(e *Engine) { e.in.SetCeilings(c) } }

// WithInstalledLibDir says which directory %TFLIBDIR names when others are
// searched before it (ENH-06).
func WithInstalledLibDir(dir string) Option { return func(e *Engine) { e.in.InstalledLibDir = dir } }

// WithRandom replaces the random source, for tests: f gives a number in [0, n)
// (ENH-22).
func WithRandom(f func(n int64) int64) Option { return func(e *Engine) { e.in.Random = f } }

// SetIdentity names the application (ENH-18).
func (e *Engine) SetIdentity(id Identity) { e.in.SetIdentity(id) }

// ImportEnvironment makes "NAME=value" pairs exported globals (ENH-03).
func (e *Engine) ImportEnvironment(environ []string) { e.in.ImportEnvironment(environ) }

// PauseAutomation stops what triggers, hooks and timers send to a world
// (ENH-10).
func (e *Engine) PauseAutomation(world string, on bool) { e.in.PauseAutomation(world, on) }

// AutomationPaused says whether world is paused, and the lines dropped.
func (e *Engine) AutomationPaused(world string) (int, bool) { return e.in.AutomationPaused(world) }

// TypedByPlayer is for an application's command or function (ENH-19).
func (e *Engine) TypedByPlayer() bool { return e.in.TypedByPlayer() }

// RestoreHistory puts saved lines before those already held (ENH-16).
func (e *Engine) RestoreHistory(id HistoryID, lines []HistoryLine) { e.in.RestoreHistory(id, lines) }

// PassesLimit reports whether a line passes world's /limit (ENH-17).
func (e *Engine) PassesLimit(world string, l HistoryLine) bool { return e.in.PassesLimit(world, l) }

// Running is where the script now calling the host came from: the file and
// line, or the kind of typed or host text. False when no script runs.
func (e *Engine) Running() (lang.Location, bool) { return e.in.Running() }

// ReportWidth is the width to tell a game, given the window's (ENH-15).
func (e *Engine) ReportWidth(window int) int {
	n := e.in.SetWrapSize()
	if n == 0 || e.Var("wrap") != "on" || e.Var("emulation") == "raw" {
		return window
	}
	return n
}

// Globals lists the global variables; SpecialInfo describes a setting
// (ENH-20).
func (e *Engine) Globals() []GlobalVar                    { return e.in.Globals() }
func (e *Engine) SpecialInfo(name string) (Special, bool) { return e.in.SpecialInfo(name) }

// Disable turns a built-in off or on; SetHelp, Help and Builtins describe them
// (ENH-21).
func (e *Engine) Disable(name string, off bool) bool      { return e.in.Disable(name, off) }
func (e *Engine) SetHelp(name, help, usage string)        { e.in.SetHelp(name, help, usage) }
func (e *Engine) Help(name string) (string, string, bool) { return e.in.Help(name) }
func (e *Engine) Builtins() []Builtin                     { return e.in.Builtins() }

// SetEnabled disables or enables one macro's trigger, hook and key, by number
// (DBG-22).
func (e *Engine) SetEnabled(number int, on bool) bool { return e.in.SetEnabled(number, on) }

// ObserveMacros hears of definitions and removals (ENH-22).
func (e *Engine) ObserveMacros(f func(MacroChange)) { e.in.ObserveMacros(f) }

// Preview is how the triggers would show a line, running nothing (ENH-22).
func (e *Engine) Preview(l Line) LineResult { return e.in.Preview(l) }

// AddMatchStyle adds a pattern style for -m<name> (ENH-22).
func (e *Engine) AddMatchStyle(name string, compile func(pattern string) (Matcher, error)) bool {
	return e.in.AddMatchStyle(name, compile)
}

// SetLineFilters lets the application see each received line around the
// triggers (ENH-22). before may change the line, and returning false drops it:
// no trigger sees it and it is shown nowhere. after may change the result,
// and runs before the line is recorded: history, /recall, the logs and a
// HistoryReceiver get the Text and NoHistory, NoLog and Gag it leaves. A line
// the application hides for privacy needs NoHistory and NoLog, Gag alone keeps
// it for /recall -ag. Added holds the echo_under() lines; clear those that
// repeat hidden text. Either may be nil.
func (e *Engine) SetLineFilters(before func(*Line) bool, after func(Line, *LineResult)) {
	e.before, e.after = before, after
}

// LoadedFiles lists the files loaded, by resolved path, first load first;
// FileLoaded asks about one (ENH-05).
func (e *Engine) LoadedFiles() []string       { return e.in.LoadedFiles() }
func (e *Engine) FileLoaded(path string) bool { return e.in.FileLoaded(path) }
