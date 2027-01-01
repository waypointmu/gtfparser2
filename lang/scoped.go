package lang

// Workspace variables: "/set -w[world] name=value" (31-context-scopes.md). A
// plain script sees one global space, as before. A name set for a world is
// read, by code running in that world, before the global; /set without -w
// still writes the global. The bindings last as long as the world's session.

import (
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// scopedVar holds the per-world bindings of one name. A variable that has none
// costs one nil check when it is read.
type scopedVar struct {
	in     *Interp
	m      map[*workspace]*scopedBinding
	warned bool // /set of a shadowed name has said so
}

type scopedBinding struct {
	val   Value
	owner *perm.Principal
	set   SiteID
}

// here is the binding of the run context, or nil.
func (s *scopedVar) here() *scopedBinding {
	if w := s.in.ctx; w != nil {
		return s.m[w]
	}
	return nil
}

// workspaceFor reads the world of a -w option: the named one, or the run
// context's. It refuses what the running code may not reach.
func (c *Call) workspaceFor(world string, write bool) (*workspace, bool) {
	in, who := c.In, c.f.who
	if world == "" {
		if world = in.Here(); world == "" {
			c.report("-w: no world here")
			return nil, false
		}
	}
	err := in.Policy.CheckWorld(who, world)
	if err == nil && !strings.EqualFold(world, in.Here()) {
		if write {
			err = in.Policy.Check(who, "define")
		} else {
			err = in.Policy.Check(who, "worlds:read")
		}
	}
	if err != nil {
		c.report("%s", err)
		return nil, false
	}
	if in.spaces[strings.ToLower(world)] == nil && !in.hasWorld(world) {
		c.report("No world %s", world)
		return nil, false
	}
	return in.space(world), true
}

// mayChangeScoped asks what writing the global would, and more: a binding
// stands in front of the global for everyone running in that world, so code
// below user, and jail code, needs var.write:<name> to make or change one.
func (in *Interp) mayChangeScoped(who *perm.Principal, c *VarCell, v *Value) error {
	if err := in.permit(who, c, v); err != nil {
		return err
	}
	if who.Rank() < perm.RankUser || who.Jailed() {
		return in.Policy.Check(who, "var.write:"+c.name)
	}
	return nil
}

func (in *Interp) setScoped(who *perm.Principal, c *VarCell, w *workspace, v Value) error {
	if v.kind == kRef {
		v.ref = nil
	}
	if err := in.mayChangeScoped(who, c, &v); err != nil {
		return err
	}
	if c.scoped == nil {
		c.scoped = &scopedVar{in: in, m: map[*workspace]*scopedBinding{}}
		if !slices.Contains(in.scopedCells, c) {
			in.scopedCells = append(in.scopedCells, c)
		}
	}
	b := c.scoped.m[w]
	if b == nil {
		b = &scopedBinding{owner: who.Stored()}
		c.scoped.m[w] = b
	}
	b.val, b.set = v, in.site()
	return nil
}

// setWorkspace is /set -w[world] [name[=value]].
func (c *Call) setWorkspace(args string) Value {
	in := c.In
	word, rest, err := cutOption(args, "w")
	if err != nil {
		return in.reportOption("SET", err)
	}
	rest = strings.TrimLeft(rest, " \t")
	name, value, has, _ := assignment(rest)
	w, ok := c.workspaceFor(word[2:], has)
	if !ok {
		return Int(0)
	}
	if name == "" {
		var names []string
		for _, cell := range in.scopedCells {
			if cell.scoped != nil && cell.scoped.m[w] != nil && in.visibleName(c.f.who, cell) {
				names = append(names, cell.name)
			}
		}
		slices.Sort(names)
		for _, n := range names {
			c.Out("/set -w" + w.name + " " + n + "=" + in.vars[n].scoped.m[w].val.String())
		}
		return Int(int64(len(names)))
	}
	if !validName(name) {
		return c.report("illegal variable name: %s", name)
	}
	cell := in.varCell(name)
	if !has {
		var b *scopedBinding
		if cell.scoped != nil {
			b = cell.scoped.m[w]
		}
		if b == nil || !in.visibleName(c.f.who, cell) {
			c.Out("% " + name + " not set for " + w.name)
			return Int(0)
		}
		c.Out("% " + name + "=" + b.val.String())
		return Int(1)
	}
	if cell.special != nil {
		return c.report("%s is a setting and cannot be set for one world", name)
	}
	if err := in.setScoped(c.f.who, cell, w, Str(value)); err != nil {
		in.report("", "%s", err)
		return Int(0)
	}
	return c.f.status
}

// unsetWorkspace is /unset -w[world] name.
func (c *Call) unsetWorkspace(args string) Value {
	in := c.In
	word, name, err := cutOption(args, "w")
	if err != nil {
		return in.reportOption("UNSET", err)
	}
	w, ok := c.workspaceFor(word[2:], true)
	if !ok {
		return Int(0)
	}
	cell := in.lookupVar(strings.TrimSpace(name))
	if cell == nil || cell.scoped == nil || cell.scoped.m[w] == nil {
		return Int(0)
	}
	if err := in.mayChangeScoped(c.f.who, cell, nil); err != nil {
		return c.report("%s", err)
	}
	in.dropScoped(cell, w)
	return Int(1)
}

// visibleName reports whether who may see that the name exists (LANE-57,
// JAIL-07).
func (in *Interp) visibleName(who *perm.Principal, c *VarCell) bool {
	if c.hidden != 0 && who.SelfRank() < c.hidden {
		return false
	}
	if !who.Jailed() || c.scoped == nil {
		return true
	}
	j := who.Jail()
	if b := c.scoped.here(); b != nil && (perm.CanCall(who, b.owner, false, false) || j != nil && j.Exposed(c.name)) {
		return true
	}
	return false
}

func (in *Interp) dropScoped(c *VarCell, w *workspace) {
	delete(c.scoped.m, w)
	if len(c.scoped.m) == 0 {
		c.scoped = nil
	}
}

// endSession drops the workspace variables of a world.
func (in *Interp) endSession(w *workspace) {
	kept := in.scopedCells[:0]
	for _, c := range in.scopedCells {
		if c.scoped != nil {
			in.dropScoped(c, w)
		}
		if c.scoped != nil {
			kept = append(kept, c)
		}
	}
	clear(in.scopedCells[len(kept):])
	in.scopedCells = kept
	w.secret = false
}

// sessionEnded follows a disconnect, after its hooks have run.
func (in *Interp) sessionEnded(world string) {
	if w := in.spaces[strings.ToLower(world)]; w != nil {
		in.endSession(w)
	}
}
