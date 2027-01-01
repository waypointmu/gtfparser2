package lang

// Who the engine says it is (ENH-18): the parser's own version and build, and
// what the application supplies about itself.

import (
	"cmp"
	"runtime/debug"
	"strconv"
	"strings"
)

// Version is this library's version, as /version and %version say it.
const Version = "2.0"

const modulePath = "github.com/waypointmu/gtfparser2/v2"

// Branch and Commit name the source this library was built from. A build sets
// them with
//
//	-ldflags "-X github.com/waypointmu/gtfparser2/v2/lang.Branch=main -X github.com/waypointmu/gtfparser2/v2/lang.Commit=abc1234"
//
// Without that the commit comes from Go's build information, which has no
// branch.
var Branch, Commit string

func init() {
	if info, ok := debug.ReadBuildInfo(); ok && Commit == "" {
		Commit = buildCommit(info)
	}
}

// buildCommit is this library's commit as info records it: the revision if it
// is what was built, else the one in the version the application requires.
func buildCommit(info *debug.BuildInfo) string {
	short := func(s string) string { return s[:min(len(s), 7)] }
	if info.Main.Path == modulePath {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				return short(s.Value)
			}
		}
		return ""
	}
	for _, d := range info.Deps {
		if d.Path != modulePath {
			continue
		}
		if d.Replace != nil {
			d = d.Replace
		}
		// A pseudo-version ends in -yyyymmddhhmmss-abcdefabcdef.
		v, _, _ := strings.Cut(d.Version, "+")
		parts := strings.Split(v, "-")
		if len(parts) >= 3 && len(parts[len(parts)-1]) == 12 {
			return short(parts[len(parts)-1])
		}
	}
	return ""
}

// Identity is what the application says about itself (ENH-18). Empty parts
// are left out of what is printed.
type Identity struct {
	Name, Version, Variant string
	Branch, Commit         string // of the application
	Year                   int    // of the copyright
	Holder                 string

	Engine, EngineVersion      string // the application's engine
	EngineBranch, EngineCommit string
}

// SetIdentity names the application, and may be called again. /version, /ver,
// %version, %app_name, %app_version and %TFVERSION follow it.
func (in *Interp) SetIdentity(id Identity) {
	in.app.id = id
	full := "gtfparser2 version " + Version
	if id.Name != "" {
		full = joinSome(" ", id.Name, prefixed("version ", id.Version), wrapped("(", id.Variant, ")"))
	}
	version, tf := id.Version, id.EngineVersion
	if version == "" {
		version = Version
	}
	if tf == "" {
		tf = version
	}
	for _, p := range [][2]string{{"version", full}, {"app_name", id.Name}, {"app_version", version}, {"TFVERSION", tf}} {
		c := in.varCell(p[0])
		c.global, c.isSet = Str(p[1]), true
		c.def, c.set = in.reg.builtin, in.reg.builtin
	}
}

// versionLines is what /version prints (SYS-01).
func (in *Interp) versionLines() []string {
	id := in.app.id
	source := func(branch, commit string) string {
		return wrapped("[", joinSome(":", branch, commit), "]")
	}
	own := source(Branch, Commit)

	var first string
	if id.Name != "" {
		first = joinSome(" ", id.Name, prefixed("version ", id.Version), source(id.Branch, id.Commit),
			wrapped("(", id.Variant, ")"))
	} else {
		first = joinSome(" ", "gtfparser2 version "+Version, own)
	}
	lines := []string{"% " + first + "."}

	year := ""
	if id.Year > 0 {
		year = strconv.Itoa(id.Year)
	}
	// With nothing from the application the notice is the library's own.
	if id == (Identity{}) {
		year, id.Holder = "2026", "Rick Bird"
	}
	if who := joinSome(" ", year, id.Holder); who != "" {
		lines = append(lines, "% Copyright (C) "+strings.TrimSuffix(who, ".")+".")
	}

	engine := ""
	if id.Engine != "" {
		engine = joinSome(" ", joinSome("-", id.Engine, id.EngineVersion), source(id.EngineBranch, id.EngineCommit))
	}
	return append(lines, "% Engine: "+joinSome(", ", engine, joinSome(" ", "gtfparser2-"+Version, own)))
}

// joinSome joins the parts that are not empty.
func joinSome(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func prefixed(before, s string) string { return wrapped(before, s, "") }

// wrapped is s between before and after, or nothing if s is empty.
func wrapped(before, s, after string) string {
	if s == "" {
		return ""
	}
	return before + s + after
}

func (in *Interp) registerVersion() {
	in.command0("version", func(c *Call) Value {
		for _, l := range in.versionLines() {
			c.Out(l)
		}
		return Int(1)
	})
	// /ver is the version number alone, as tf's: shown and returned, for
	// vercmp().
	in.command0("ver", func(c *Call) Value {
		v := cmp.Or(in.app.id.Version, Version)
		c.Out(v)
		return Str(v)
	})
}
