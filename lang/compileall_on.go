//go:build gtfxall

package lang

// Built with -tags gtfxall, every script loaded from source is compiled and
// run from the compiled form, so that any test compares the two (CB-08). With
// -tags gtfxall,gtfxstrip the macro body text is left out too.
const compileAll = true
