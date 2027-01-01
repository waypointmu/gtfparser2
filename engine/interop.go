package engine

import "github.com/waypointmu/gtfparser2/v2/lang"

// The host seam for other languages; see lang.Runtime.
type (
	Runtime        = lang.Runtime
	InteropContext = lang.InteropContext
	InteropPending = lang.InteropPending
	Interrupter    = lang.Interrupter
	Export         = lang.Export
	Object         = lang.Object
	Member         = lang.Member
)

// RegisterRuntime adds or replaces the runtime for a language ("lua", "js");
// nil removes it.
func (e *Engine) RegisterRuntime(language string, r Runtime) { e.in.RegisterRuntime(language, r) }
