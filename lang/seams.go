package lang

import "github.com/waypointmu/gtfparser2/v2/vfs"

// The interfaces through which lang uses the host and pattern/. Permissions
// come from perm/.

// Host is the application.
type Host interface {
	Echo(line string)                    // script output
	Warn(line string)                    // diagnostics, not captured by $()
	Send(world string, line string) bool // false: not connected
}

// MatchStyle is one of the four pattern styles (PAT-1).
type MatchStyle int

const (
	MatchSimple MatchStyle = iota
	MatchGlob
	MatchRegexp
	MatchSubstr
)

// Matcher is a compiled pattern. For a regexp, groups holds index pairs of the
// match and its groups (-1 for an unused group), as in regexp.
type Matcher interface {
	Match(text string) (groups []int, ok bool)
}

// Patterns compiles patterns (implemented over pattern/). An error's text is
// the warning to print.
type Patterns interface {
	Compile(style MatchStyle, pattern string) (Matcher, error)
}

// Tracer is the hook for the debugger and profiler. Statement is called before
// every statement while one is attached.
type Tracer interface {
	Statement(at Position, macro string, depth int)
}

// FS reads script files (SEAM-SEC). The default is the OS file system
// (vfs.Disk). Give a vfs.FS: it covers writing, listing, links, ownership and
// middleware. A narrower one adds WriteFS, ListFS and DirFS as it can.
type FS interface {
	ReadFile(path string) ([]byte, error)
}

// osFS is the disk, the default.
type osFS = vfs.Disk

type nullHost struct{}

func (nullHost) Echo(string)              {}
func (nullHost) Warn(string)              {}
func (nullHost) Send(string, string) bool { return false }
