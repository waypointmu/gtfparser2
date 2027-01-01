package engine

import "github.com/waypointmu/gtfparser2/v2/lang"

type (
	// Definition is a macro as it stands.
	Definition = lang.MacroInfo
	KeyBinding = lang.KeyBinding
)

// Definition returns the latest macro of a name.
func (e *Engine) Definition(name string) (Definition, bool) {
	m := e.in.Macro(name)
	if m == nil {
		return Definition{}, false
	}
	return e.in.Describe(m), true
}

// DefinitionByNumber returns macro n.
func (e *Engine) DefinitionByNumber(n int) (Definition, bool) {
	m := e.in.MacroByNumber(n)
	if m == nil {
		return Definition{}, false
	}
	return e.in.Describe(m), true
}

// Definitions is every macro, oldest first; the invisible ones too.
func (e *Engine) Definitions() []Definition {
	all := e.in.Macros()
	out := make([]Definition, len(all))
	for i, m := range all {
		out[i] = e.in.Describe(m)
	}
	return out
}

// KeyBindings is what each bound key runs.
func (e *Engine) KeyBindings() []KeyBinding { return e.in.KeyBindings() }

// Undefine removes macro n for the application, whatever its lane. It
// reports whether there was one.
func (e *Engine) Undefine(n int) bool {
	defer e.direct("undefine")()
	return e.in.UndefID(n)
}
