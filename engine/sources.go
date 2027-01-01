package engine

import "github.com/waypointmu/gtfparser2/v2/lang"

// Queries on the source registry: what was loaded, and where each thing the
// engine holds came from. All results are copies.

type (
	// SourceInfo is one loaded file or other origin of script text.
	SourceInfo = lang.FileInfo
	// Item is one macro, trigger, hook, binding, variable or process.
	Item = lang.Item
	// Location is a file and line.
	Location = lang.Location
)

// Sources lists the registry.
func (e *Engine) Sources() []SourceInfo { return e.in.Files() }

// Items lists what the engine holds; with a file name, only what that file
// defined.
func (e *Engine) Items(file string) []Item {
	all := e.in.Items()
	if file == "" {
		return all
	}
	var out []Item
	for _, it := range all {
		if it.Defined.File == file {
			out = append(out, it)
		}
	}
	return out
}

// VarSources returns where a global was defined and where it was last set.
func (e *Engine) VarSources(name string) (defined, set Location, ok bool) {
	return e.in.VarLocation(name)
}
