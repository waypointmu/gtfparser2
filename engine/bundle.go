package engine

// Library bundles (.gtfx, docs/specification/core/33-bundle-format.md). Scripts load one with
// /load lib.gtfx. An application that ships one mounts it here, which gives it
// the lane of src, and then loads the entry it is given:
//
//	b, err := bundle.Parse(data)
//	entry, err := e.MountBundle(b, engine.Source{Channel: perm.SystemFile}, true)
//	err = e.LoadFile(entry, engine.Source{})

import (
	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

// BundleInfo describes a mounted bundle.
type BundleInfo = lang.BundleInfo

// MountBundle makes a bundle's files loadable as name:path. See
// lang.Interp.MountBundle.
func (e *Engine) MountBundle(b *bundle.Bundle, src Source, search bool) (entry string, err error) {
	defer e.direct("mount bundle")()
	return e.in.MountBundle(b, src, search)
}

// MountVouchedBundle is MountBundle for a compiled bundle whose stored code
// the application vouches for. Never for a file that can be written by the
// user or a script. See lang.Interp.MountVouchedBundle.
func (e *Engine) MountVouchedBundle(b *bundle.Bundle, src Source, search bool) (entry string, err error) {
	defer e.direct("mount bundle")()
	return e.in.MountVouchedBundle(b, src, search)
}

// Bundles lists the mounted bundles.
func (e *Engine) Bundles() []BundleInfo { return e.in.Bundles() }

// BundleSource is the text of a bundled file, named as errors name it.
func (e *Engine) BundleSource(name string) ([]byte, error) { return e.in.BundleSource(name) }

// SetSourceDirs sets the folders searched for the sources of compiled
// libraries. See lang.Interp.SetSourceDirs.
func (e *Engine) SetSourceDirs(dirs []string) {
	defer e.direct("set source folders")()
	e.in.SetSourceDirs(dirs)
}
