package engine

// What the application supplies and asks for the platform variables, module
// storage, unloading a script file and reading typed lines.

import "github.com/waypointmu/gtfparser2/v2/lang"

type (
	// Platform fills %gtf_platform, %gtf_os and the rest.
	Platform = lang.Platform
	// Storage keeps what store_set() stores.
	Storage = lang.Storage
	// MemoryStorage is the store the engine uses when it is given none.
	MemoryStorage = lang.MemoryStorage
	StoreName     = lang.StoreName
	UnloadReport  = lang.UnloadReport
)

// WithPlatform sets the platform variables of a new engine.
func WithPlatform(p Platform) Option { return func(e *Engine) { e.in.SetPlatform(p) } }

// SetPlatform changes them.
func (e *Engine) SetPlatform(p Platform) {
	defer e.direct("platform")()
	e.in.SetPlatform(p)
}

// WithStorage gives the engine its persistent store. Without one, stored values
// are kept in memory and lost with the engine.
func WithStorage(s Storage) Option { return func(e *Engine) { e.in.SetStorage(s) } }

// Unload removes what a script file created. src says on whose authority.
func (e *Engine) Unload(path string, src Source) (r UnloadReport, err error) {
	defer e.direct("/unload " + path)()
	e.from(src, func() { r, err = e.in.Unload(path) })
	return r, err
}

// Reading is how many scripts wait for a typed line. While it is not 0 the next
// line typed (Type, TypeIn, a typed Exec or Submit) goes to one of them.
func (e *Engine) Reading() int { return e.in.Reading() }

// EndRead ends the newest read without a line, as at end of input.
func (e *Engine) EndRead() bool {
	defer e.direct("end of input")()
	return e.in.EndRead()
}

// CancelReads stops the scripts that wait for a typed line.
func (e *Engine) CancelReads() int {
	defer e.direct("cancel reads")()
	return e.in.CancelReads()
}
