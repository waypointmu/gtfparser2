package engine

// The world database, and the sockets of a world. The records are the application's WorldStore's if
// it has one, and otherwise the engine's own.

import (
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/lang"
)

// The ways a change to the world database is refused, besides ErrWorldName,
// ErrWorldAddress and ErrWorldInUse.
var (
	ErrWorldNotFound = lang.ErrWorldNotFound
	ErrWorldExists   = lang.ErrWorldExists
	ErrWorldID       = lang.ErrWorldID
)

// SessionKey names socket n of a world: "name" for the first, then "name#2".
func SessionKey(world string, n int) string { return lang.SessionKey(world, n) }

// SplitSession is the world and socket number of a socket key.
func SplitSession(key string) (world string, n int) { return lang.SplitSession(key) }

// EnableWorldIDs gives worlds stable ids, in WorldDef.ID.
func (e *Engine) EnableWorldIDs(on bool) { e.in.EnableWorldIDs(on) }

// WorldIDsEnabled reports whether worlds get ids.
func (e *Engine) WorldIDsEnabled() bool { return e.in.WorldIDsEnabled() }

// Worlds are the world definitions, in the order they were made, temporary
// ones included.
func (e *Engine) Worlds() []WorldDef { return e.in.WorldDefs() }

// WorldByName is a world's definition. Case is ignored.
func (e *Engine) WorldByName(name string) (WorldDef, bool) { return e.in.WorldByName(name) }

// PutWorld adds or changes a definition and gives the stored record.
func (e *Engine) PutWorld(w WorldDef) (WorldDef, error) {
	defer e.direct("put world " + w.Name)()
	return e.in.PutWorld(w)
}

// DeleteWorld removes a definition and what belongs to the world. A world with
// an open socket is refused.
func (e *Engine) DeleteWorld(name string) error {
	defer e.direct("delete world " + name)()
	w, ok := e.in.WorldByName(name)
	if !ok {
		return ErrWorldNotFound
	}
	h, ok := e.host.(lang.WorldRemover)
	if !ok {
		return ErrUnsupported
	}
	if err := h.RemoveWorld(w.Name); err != nil {
		return err
	}
	e.in.WorldRemoved(w.Name)
	return nil
}

// RenameWorld renames a world, its sockets and everything tied to it.
func (e *Engine) RenameWorld(old, name string) error {
	defer e.direct("rename world " + old)()
	w, ok := e.in.WorldByName(old)
	if !ok {
		return ErrWorldNotFound
	}
	if name == "" || strings.ContainsAny(name, " \t") || name[0] == '(' {
		return ErrWorldName
	}
	if x, taken := e.in.WorldByName(name); taken && strings.EqualFold(x.Name, name) && !strings.EqualFold(w.Name, name) {
		return ErrWorldExists
	}
	h, ok := e.host.(lang.WorldRenamer)
	if !ok {
		return ErrUnsupported
	}
	if err := h.RenameWorld(w.Name, name); err != nil {
		return err
	}
	e.in.WorldRenamed(w.Name, name)
	return nil
}

// TempWorld makes a temporary world, "(unnamedN)", for a connection to an
// address that has no definition.
func (e *Engine) TempWorld(host, port string, tls bool) (WorldDef, error) {
	n := 1
	for ; ; n++ {
		if _, taken := e.in.WorldByName("(unnamed" + strconv.Itoa(n) + ")"); !taken {
			break
		}
	}
	return e.in.PutWorld(WorldDef{Name: "(unnamed" + strconv.Itoa(n) + ")", Host: host, Port: port, TLS: tls, Temporary: true})
}

// WorldDefinitions is the lines of a world file.
func (e *Engine) WorldDefinitions() []string { return e.in.WorldDefinitions() }

// merge is a redefinition (WORLD-03): only non-empty fields change, and flags
// only add.
func merge(old, w WorldDef) WorldDef {
	keep := func(into *string, from string) {
		if from != "" {
			*into = from
		}
	}
	out := old
	out.Name = w.Name
	keep(&out.Type, w.Type)
	keep(&out.Character, w.Character)
	keep(&out.Password, w.Password)
	keep(&out.Host, w.Host)
	keep(&out.Port, w.Port)
	keep(&out.File, w.File)
	keep(&out.SrcHost, w.SrcHost)
	keep(&out.ID, w.ID)
	keep(&out.DisplayName, w.DisplayName)
	keep(&out.Game, w.Game)
	keep(&out.Link, w.Link)
	// A defaulted charset does not replace one that was named.
	named := func(d WorldDef) bool { return d.Charset != "" && d.Charset != d.DefaultedCharset }
	if w.Charset != "" && (named(w) || !named(old)) {
		out.Charset, out.DefaultedCharset = w.Charset, w.DefaultedCharset
	}
	out.NoProxy = old.NoProxy || w.NoProxy
	out.TLS = old.TLS || w.TLS
	out.Echo = old.Echo || w.Echo
	out.Temporary = old.Temporary && w.Temporary
	if len(w.Options) > 0 {
		out.Options = map[string]string{}
		for _, m := range []map[string]string{old.Options, w.Options} {
			for k, v := range m {
				out.Options[k] = v
			}
		}
	}
	return out
}

// socketsOf are the open sockets of a world, the world itself or "name#n".
func (h *seamHost) socketsOf(world string) []string {
	return slices.DeleteFunc(slices.Clone(h.conns), func(k string) bool {
		base, _ := SplitSession(k)
		return !strings.EqualFold(base, world) && !strings.EqualFold(k, world)
	})
}

// dropTemp removes a temporary world the engine made for an address,
// "(unnamedN)", once no socket of it is left (SEAM-WORLD: WorldClosed).
func (e *Engine) dropTemp(key string) {
	h := e.seams
	if h == nil || h.s.Worlds != nil {
		return
	}
	base, _ := SplitSession(key)
	i := h.def(base)
	if i < 0 || !h.defs[i].Temporary || h.defs[i].Name[0] != '(' || len(h.socketsOf(base)) > 0 {
		return
	}
	name := h.defs[i].Name
	h.removed(name)
	e.in.WorldRemoved(name)
}

// ConnectFailed says a connection asked for never came up: CONFAIL runs, with
// the reason, and a temporary world goes.
func (e *Engine) ConnectFailed(world, reason string) {
	defer e.direct("connect failed " + world)()
	if h := e.seams; h != nil {
		delete(h.status, strings.ToLower(world))
	}
	args := []string{world}
	if reason != "" {
		args = append(args, reason)
	}
	e.FireHook(HookEvent{Name: "CONFAIL", Args: args, World: world})
	e.dropTemp(world)
}

// The ways SaveState and LoadState fail.
var (
	ErrStateCorrupt      = lang.ErrStateCorrupt
	ErrStateIncompatible = lang.ErrStateIncompatible
	ErrStateTooNew       = lang.ErrStateTooNew
	ErrStateBusy         = lang.ErrStateBusy
)

// SaveState writes what a later run of the application gives to LoadState:
// variables, the person's definitions, histories, processes and, when the
// engine keeps them, the worlds. It holds passwords. ErrStateBusy means a
// script is suspended: stop it first.
func (e *Engine) SaveState(w io.Writer) error {
	if e.depth > 0 || e.active != nil {
		return ErrStateBusy
	}
	var worlds []WorldDef
	if h := e.seams; h != nil && h.s.Worlds == nil {
		worlds = h.defs
	}
	return e.in.SaveState(w, worlds)
}

// LoadState restores it into an engine already set up: wired, its commands
// registered and its start files loaded. A failed load changes nothing.
// Connections are not state: the application says Connected again.
func (e *Engine) LoadState(r io.Reader) error {
	if e.depth > 0 || e.active != nil {
		return ErrStateBusy
	}
	defer e.direct("load state")()
	worlds, err := e.in.LoadState(r)
	if h := e.seams; err == nil && h != nil && h.s.Worlds == nil {
		for _, w := range worlds {
			h.AddWorld(w)
		}
	}
	return err
}
