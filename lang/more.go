package lang

// The rest of the built-ins of core specs 10 to 19. Each group registers its
// own; registerMore runs after the earlier registrations, so a name given
// again here replaces the first version (echo, send, list, load).

import (
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/perm"
)

// extState is what these built-ins keep between calls.
type extState struct {
	dir       string         // /lcd; "" is the process directory
	loaded    map[string]int // the load-once record: tokens and paths, by loadRank
	files     map[string]int // every file loaded, by resolved path, by loadRank
	fileOrder []string
	jailFiles map[*perm.Jail]string // the file each jail was loaded from
	required  map[*loading]bool
	echoOff   bool // /localecho off
	watch     [2]watchSetting
	lastRecv  map[string]time.Time
}

type watchSetting struct{ n, m int }

func (in *Interp) registerMore() {
	in.ext.watch = [2]watchSetting{{2, 5}, {4, 5}}
	in.registerStringFuncs()
	in.registerTimeFuncs()
	in.registerOutput()
	in.registerInput()
	in.registerWorldOps()
	in.registerMacroOps()
	in.registerVarOps()
	in.registerClientOps()
	in.registerLanes()
}

func (in *Interp) def(name string, minArgs, maxArgs int, fn func(*Call, []Value) (Value, error)) {
	in.RegisterFunction(&Function{Name: name, Min: minArgs, Max: maxArgs, Fn: fn})
}

// gated is def for a function that needs a capability (CAP-40 and on). A
// refusal is a message and the value refused.
func (in *Interp) gated(capName string, refused Value, name string, minArgs, maxArgs int, fn func(*Call, []Value) (Value, error)) {
	in.def(name, minArgs, maxArgs, func(c *Call, a []Value) (Value, error) {
		if err := in.Policy.Check(c.f.who, capName); err != nil {
			in.reportIn(name, "%s", err)
			return refused, nil
		}
		return fn(c, a)
	})
}

// command is command0 for a command that needs capabilities.
func (in *Interp) gatedCommand(name string, fn func(*Call) Value, caps ...string) {
	in.command0(name, func(c *Call) Value {
		if err := in.Policy.CheckAll(c.f.who, caps...); err != nil {
			return c.err("%s", err)
		}
		return fn(c)
	})
}

// err reports under the command's own name, not the calling macro's.
func (c *Call) err(format string, args ...any) Value {
	c.In.reportIn(strings.ToUpper(c.Name), format, args...)
	return Int(0)
}

// arg is argument i as text, or "".
func arg(a []Value, i int) string {
	if i < len(a) {
		return a[i].String()
	}
	return ""
}

// options splits the leading "-x" words from a command's arguments. "-" or
// "--" ends them.
func options(args string) (opts []string, rest string) {
	rest = strings.TrimLeft(args, " \t")
	for len(rest) > 0 && rest[0] == '-' {
		word, r := rest, ""
		if i := strings.IndexAny(rest, " \t"); i >= 0 {
			word, r = rest[:i], strings.TrimLeft(rest[i:], " \t")
		}
		rest = r
		if word == "-" || word == "--" {
			break
		}
		opts = append(opts, word[1:])
	}
	return opts, rest
}

var errRestricted = perm.ErrRestricted

// restricted refuses, with tf's wording, what /restrict has ruled out for who.
func (in *Interp) restricted(who *perm.Principal, level int) bool {
	return in.Policy.Restriction(who) >= level
}

// stopLoad ends the innermost file being loaded, successfully.
func (in *Interp) stopLoad() bool {
	if !slices.ContainsFunc(in.ex.frames[in.floor:], func(f *frame) bool { return f.load != nil }) {
		return false
	}
	for len(in.ex.frames) > in.floor {
		if f := in.drop(); f.load != nil {
			in.deliver(f, Int(1))
			break
		}
	}
	return true
}
