package lang

// Contexts (docs/specification/core/31-context-scopes.md): where code runs. There is
// the system context, which belongs to no world, and one context per world.
// A context never gives or takes authority.
//
// Two things are kept apart. The front is the world the person is looking at:
// the host and /fg set it. The run context belongs to the code now running: it
// is set where a run is queued or entered, saved in the frame that switches it
// for a while, and restored when that frame is dropped, however that happens.

import (
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// workspace is a world's context; nil is the system context. Whatever outlives
// a run holds the pointer, so it follows a rename.
type workspace struct {
	id   uint32
	name string
	gone bool // the world was removed (CTX-05)
	// trigRate and hookRate count %max_trig and %max_hook per context.
	trigRate, hookRate rate
	secret             bool // typed lines are not kept (echo off)
	prompt             string
}

// maxSpaces bounds the worlds a script can name into being.
const maxSpaces = 4096

// space is the context of a world, made if need be; nil for "".
func (in *Interp) space(name string) *workspace {
	if name == "" {
		return nil
	}
	if w := in.lastSpace; w != nil && w.name == name && !w.gone {
		return w
	}
	key := strings.ToLower(name)
	w := in.spaces[key]
	if w == nil {
		in.spaceID++
		w = &workspace{id: in.spaceID, name: name}
		if len(in.spaces) < maxSpaces {
			if in.spaces == nil {
				in.spaces = map[string]*workspace{}
			}
			in.spaces[key] = w
		}
	}
	in.lastSpace = w
	return w
}

func (w *workspace) String() string {
	if w == nil || w.gone {
		return ""
	}
	return w.name
}

// ContextID is a number for a world that stays with it through renames.
func (in *Interp) ContextID(world string) uint32 {
	if w := in.space(world); w != nil {
		return w.id
	}
	return 0
}

// StoredFront is what SetFront or /fg last said, for a host that lists sockets
// from it.
func (in *Interp) StoredFront() string { return in.front }

// Here is the world of the run context; "" is the system context.
func (in *Interp) Here() string { return in.ctx.String() }

// Front is the world in front, "" if none: the current socket's, else what
// SetFront or /fg last said when the host lists no sockets.
func (in *Interp) Front() string { return in.foreground() }

// Current is the world script is running for, and the front when none is.
func (in *Interp) Current() string {
	if in.idle() {
		return in.foreground()
	}
	return in.Here()
}

// SetFront is the host saying which world the person is looking at. A host
// that lists its sockets says so there, and that list wins. No running run
// moves with it (CTX-02).
func (in *Interp) SetFront(world string) {
	in.front = world
	if in.idle() {
		in.ctx = in.space(world)
	}
}

// idle reports that no script is running and no context has been named for a
// call now being made.
func (in *Interp) idle() bool { return len(in.ex.frames) == 0 && in.nest == 0 && in.pinned == 0 }

// hostContext is the context of a host call that names none: that of the
// front. A call made by the host while script runs keeps the script's.
func (in *Interp) hostContext() {
	if in.idle() {
		in.ctx = in.space(in.foreground())
	}
}

// In runs fn with the run context of world, "" for the system context: the
// engine calls it makes belong there. The context before is restored.
func (in *Interp) In(world string, fn func()) { in.within(in.space(world), fn) }

func (in *Interp) within(w *workspace, fn func()) {
	old := in.ctx
	in.ctx = w
	in.pinned++
	defer func() {
		in.pinned--
		in.ctx = old
	}()
	fn()
}

// switchFrame changes the run context for as long as f is on the stack.
func (in *Interp) switchFrame(f *frame, w *workspace) {
	f.switched, f.from = true, in.ctx
	in.ctx = w
}

// broughtForward follows /fg run by script: the front changes, and the running
// run goes with it until it ends or an enclosing switch returns (CTX-03). Jail
// code stays in its world.
func (in *Interp) broughtForward(who *perm.Principal, world string) {
	in.front = world
	if who.Jail() == nil {
		in.ctx = in.space(world)
	}
}

// WorldRenamed carries a world's context and everything tied to it over to the
// new name (CTX-36). /renameworld calls it; a host that renames worlds itself
// must. Saying it twice does no harm.
func (in *Interp) WorldRenamed(old, name string) {
	if old == "" || name == "" || old == name {
		return
	}
	oldKey, key := strings.ToLower(old), strings.ToLower(name)
	in.appRenamed(old, name)
	if w := in.spaces[oldKey]; w != nil {
		delete(in.spaces, oldKey)
		w.name = name
		in.spaces[key] = w
	}
	h := &in.hist
	if b := h.worlds[oldKey]; b != nil {
		delete(h.worlds, oldKey)
		h.worlds[key] = b
	}
	h.lastName, h.lastWorld = "", nil
	for _, m := range in.numbered {
		if strings.EqualFold(m.spec.world, old) {
			m.spec.world = name
			for i, o := range m.Options {
				if o.Letter == 'w' {
					m.Options[i].Arg = name
				}
			}
		}
	}
	for _, p := range in.procs {
		if strings.EqualFold(p.World, old) {
			p.World = name
		}
	}
	for _, j := range in.jails {
		if strings.EqualFold(j.World, old) {
			j.World = name
		}
	}
	if strings.EqualFold(in.front, old) {
		in.front = name
	}
}

// WorldRemoved ends what belongs to a world that is gone (CTX-36, ASYNC-27):
// its workspace, history, -w macros, pinned processes, waits and callbacks.
// /unworld calls it; a host that removes worlds itself must.
func (in *Interp) WorldRemoved(world string) {
	if world == "" {
		return
	}
	in.cancelWorld(world)
	in.appRemoved(world)
	for _, m := range in.numbered {
		if strings.EqualFold(m.spec.world, world) {
			in.remove(m)
		}
	}
	var ended []*Process
	kept := in.procs[:0]
	for _, p := range in.procs {
		if strings.EqualFold(p.World, world) {
			in.processEnded(p)
			ended = append(ended, p)
		}
		if p.dead = p.dead || strings.EqualFold(p.World, world); !p.dead {
			kept = append(kept, p)
		}
	}
	clear(in.procs[len(kept):])
	in.procs = kept
	for _, p := range ended {
		in.processKilled(p)
	}
	for _, j := range in.jails {
		if strings.EqualFold(j.World, world) {
			j.Unload()
		}
	}
	key := strings.ToLower(world)
	if w := in.spaces[key]; w != nil {
		in.endSession(w)
		w.gone = true
		delete(in.spaces, key)
	}
	delete(in.hist.worlds, key)
	in.hist.lastName, in.hist.lastWorld = "", nil
	if strings.EqualFold(in.front, world) {
		in.front = ""
	}
}

// HasWorld reports a world of that name; a host that cannot say has only the
// current and front ones.
func (in *Interp) HasWorld(name string) bool { return in.hasWorld(name) }
