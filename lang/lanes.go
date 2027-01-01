package lang

// The engine's side of lanes, protection and jails
// (core/security-lanes.md). perm/ decides; this file makes the engine ask.

import (
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// boundary is what a frame whose authority differs from its caller's has set
// aside; drop puts it back.
type boundary struct {
	locals      []heldLocal
	world, jail *workspace // the context before a jailed body, and the jail's
}

// cross separates a new frame from its caller where their authority differs.
// The body does not see the caller's locals, nor can it change them (dynamic
// scope would otherwise carry values across lanes both ways). A jailed body
// has its own world as the current one (JAIL-03).
func (in *Interp) cross(f *frame, from, to *perm.Principal) {
	b := f.bound // one frame may cross twice
	all := from.Rank() != to.Rank() || from.Jail() != to.Jail()
	// A lower caller's local never stands in for a variable that higher code
	// protects or locks (LANE-57).
	up := to.SelfRank() > from.SelfRank()
	if all || up {
		for _, under := range in.ex.frames {
			for _, c := range under.own.cells {
				// A reference never crosses: code above would write through it
				// with its own authority.
				if len(c.locals) == 0 || !all && c.hidden == 0 && !in.guardsSet(c) && !c.hasRef() {
					continue
				}
				if b == nil {
					b = &boundary{}
				}
				b.locals = append(b.locals, heldLocal{c, c.locals})
				c.locals = nil
			}
		}
	}
	if len(in.jails) > 0 {
		in.jailEntered(from, to)
	}
	if j := to.Jail(); j != nil && !strings.EqualFold(in.Here(), j.World) {
		if b == nil {
			b = &boundary{}
		}
		if b.jail == nil {
			b.world = in.ctx
		}
		b.jail = in.space(j.World)
		in.ctx = b.jail
	}
	f.bound = b
}

func (in *Interp) uncross(b *boundary) {
	for _, l := range b.locals {
		l.cell.locals = l.locals
	}
	if b.jail != nil && in.ctx == b.jail {
		in.ctx = b.world
	}
}

// leave is for frames being lifted off the run to wait (moved, whose scopes are
// given): the locals they had set aside of frames that stay go back now, and so
// does the current world that a jailed body changed.
func (in *Interp) leave(moved []*frame, scopes map[*scope]bool) {
	for i := len(moved) - 1; i >= 0; i-- {
		if moved[i].switched {
			in.ctx = moved[i].from
		}
		b := moved[i].bound
		if b == nil {
			continue
		}
		kept := b.locals[:0]
		for _, h := range b.locals {
			n := 0
			for n < len(h.locals) && !scopes[h.locals[n].owner] {
				n++
			}
			if n > 0 {
				h.cell.locals = append(slices.Clone(h.locals[:n]), h.cell.locals...)
				h.locals = h.locals[n:]
			}
			if len(h.locals) > 0 {
				kept = append(kept, h)
			}
		}
		b.locals = kept
		if b.jail != nil && in.ctx == b.jail {
			in.ctx = b.world // the task runs in the jail's world again
		}
	}
}

// curLib is the library a definition made now belongs to (LANE-65). Code that
// a lower lane or a jail has a part in does not add to a library.
func (in *Interp) curLib(who *perm.Principal) string {
	n := len(in.ex.frames)
	if n <= in.floor {
		return ""
	}
	lib := in.ex.frames[n-1].lib
	if lib == "" || who.Jail() != nil || who.Rank() < in.Policy.LibRank(lib) {
		return ""
	}
	return lib
}

// jailSees applies jail privacy to a macro of cell c, which is nil for an
// unnamed one (JAIL-06, JAIL-08, JAIL-14).
func (in *Interp) jailSees(c *CmdCell, who *perm.Principal, m *Macro) bool {
	mine, theirs := who.Jail(), m.Principal.Jail()
	switch {
	case mine == theirs:
		return mine != nil || !who.Jailed()
	case theirs == nil:
		return perm.CanCall(who, m.Principal, m.lib != "", false)
	case !m.shared || !perm.CanCall(who, m.Principal, false, true):
		return false
	}
	// A shared name never replaces an outside one.
	if c != nil && (c.builtin != nil || slices.ContainsFunc(c.defs, func(d *Macro) bool { return d.Principal.Jail() == nil })) {
		return false
	}
	return !who.IsTyped() || in.Policy.Check(m.Principal, "command:"+m.Name) == nil
}

// hidden reports a private definition, which behaves as not defined (LANE-53).
func (in *Interp) hidden(who *perm.Principal, m *Macro) bool {
	// Kept with the macro until the rules change: every command looks.
	rank, gen := who.SelfRank(), in.Policy.Gen()
	if m.hidGen != gen || m.hidRank != rank {
		lv, _ := in.Policy.Level(rank, m.def())
		m.hidGen, m.hidRank, m.hid = gen, rank, lv == perm.Private
	}
	return m.hid
}

// sees reports that who may know of a macro at all.
func (in *Interp) sees(who *perm.Principal, m *Macro) bool {
	var c *CmdCell
	if m.Name != "" {
		c = in.cmds[strings.ToLower(m.Name)]
	}
	return perm.Resolves(who, m.Principal.SelfRank()) &&
		(m.Principal.Jail() == nil && !who.Jailed() || in.jailSees(c, who, m)) &&
		(!in.Policy.HasPrivate() || !in.hidden(who, m))
}

// protectedDef is the definition /@name reaches under a lower lane's shadow
// (LANE-51).
func (in *Interp) protectedDef(c *CmdCell, who *perm.Principal) *Macro {
	for i := len(c.defs) - 1; i >= 0; i-- {
		m := c.defs[i]
		if lv, _ := in.Policy.Level(who.Rank(), m.def()); lv != perm.Open && in.sees(who, m) {
			return m
		}
	}
	return nil
}

// placeDef decides where a named definition goes among those of its name: at is
// the index, old the one it replaces.
func (in *Interp) placeDef(c *CmdCell, m *Macro, who *perm.Principal) (at int, old *Macro, err error) {
	at = len(c.defs)
	jail := who.Jail()
	if jail == nil && c.builtin != nil {
		if err := in.Policy.CheckShadow(who, perm.Def{Name: m.Name, Core: true}); err != nil {
			return 0, nil, err
		}
	}
	// shadow reports a definition that stays on top of m: a lower lane's own
	// under hook protection (LANE-51).
	shadow := func(d *Macro) bool {
		r := d.Principal.SelfRank()
		if r >= who.Rank() {
			return false
		}
		lv, _ := in.Policy.Level(r, m.def())
		return lv == perm.Hook
	}
	protected := in.Policy.Protected()
	for i := len(c.defs) - 1; i >= 0; i-- {
		d := c.defs[i]
		if d.Principal.Jail() != jail || !perm.Resolves(who, d.Principal.SelfRank()) || protected && shadow(d) {
			continue
		}
		if in.Policy.CheckModify(who, d.def()) == nil {
			return i, d, nil
		}
		if err := in.Policy.CheckShadow(who, d.def()); err != nil {
			return 0, nil, err
		}
		return at, nil, nil
	}
	if jail == nil {
		if err := in.Policy.CheckShadow(who, perm.Def{Name: m.Name, Lib: m.lib}); err != nil {
			return 0, nil, err
		}
	}
	for protected && at > 0 && shadow(c.defs[at-1]) {
		at--
	}
	return at, nil, nil
}

// displace removes what lower lanes defined under a name that m now locks
// (LANE-58).
func (in *Interp) displace(c *CmdCell, m *Macro) {
	rank := m.Principal.SelfRank()
	for _, d := range slices.Clone(c.defs) {
		r := d.Principal.SelfRank()
		if d == m || r >= rank || d.Principal.Jail() != nil {
			continue
		}
		if lv, by := in.Policy.Level(r, m.def()); lv >= perm.Lock {
			in.remove(d)
			in.report("DEF", "warning: macro %s of a lower lane replaced: the name is protected by %s", d.Name, by)
		}
	}
}

// mayRebind refuses a key binding that would take a protected or higher one's
// place (LANE-52).
func (in *Interp) mayRebind(m *Macro, who *perm.Principal) error {
	for _, letter := range []byte{'b', 'B'} {
		seq := m.option(letter)
		if seq == "" {
			continue
		}
		list := in.bound.byName[seq]
		if letter == 'b' {
			list = in.bound.byKeys[keyBytes(seq)]
		}
		var err error
		list.has(func(d *Macro) bool {
			if d.option(letter) == seq && d.Principal.Jail() == who.Jail() {
				err = in.Policy.CheckModify(who, d.def())
			}
			return err != nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// setting is a command changing a setting of the engine for the running code.
func (in *Interp) setting(c *Call, cell *VarCell, v string) bool {
	if err := in.setGlobal(c.f.who, cell, Str(v), in.site()); err != nil {
		c.err("%s", err)
		return false
	}
	return true
}

// mayWatch reports that a VARCHANGE hook may be told a variable's value.
func (in *Interp) mayWatch(m *Macro, text string) bool {
	name, _, _ := strings.Cut(text, " ")
	c := in.lookupVar(name)
	return c == nil || c.hidden == 0 && !m.Principal.Jailed() || in.mayReadOwn(m.Principal, c)
}

// stubCapability is what a client's own version of a stub still needs.
var stubCapability = map[string]string{
	"calllua": "script.lua", "loadlua": "script.lua", "purgelua": "script.lua",
	"python": "process", "python_call": "process", "python_kill": "process", "python_load": "process",
	"control": "client.control", "squat": "client.control",
	"atcp": "send", "gmcp": "send", "msdp": "send", "option102": "send",
}

// RegisterHostFunction is RegisterFunction for a host's own: jailed and
// untrusted code needs command:<name> for it (CAP-80).
func (in *Interp) RegisterHostFunction(f *Function) {
	name, fn := f.Name, f.Fn
	g := *f
	need := stubCapability[strings.ToLower(name)]
	g.Fn = func(c *Call, a []Value) (Value, error) {
		if need != "" {
			if err := in.Policy.Check(c.f.who, need); err != nil {
				in.reportIn(name, "%s", err)
				return Str(""), nil
			}
		}
		if c.f.who.Restricted() {
			if err := in.Policy.Check(c.f.who, "command:"+name); err != nil {
				in.reportIn(name, "%s", err)
				return Str(""), nil
			}
		}
		return fn(c, a)
	}
	if in.app.replacedFn == nil {
		in.app.replacedFn = map[string]bool{}
	}
	in.app.replacedFn[name] = true
	in.RegisterFunction(&g)
}

// ApplyProtections makes rules a host added to the Policy itself take hold on
// variables that already exist.
func (in *Interp) ApplyProtections() {
	for _, c := range in.vars {
		c.hidden = in.hiddenBelow(c)
	}
}

// Jails lists the live jails, one entry per loaded jail.
func (in *Interp) Jails() []*perm.Jail { return slices.Clone(in.jails) }

// UnloadJail removes everything a jail created (JAIL-12).
func (in *Interp) UnloadJail(j *perm.Jail) {
	j.Unload()
	for _, m := range in.Macros() {
		if m.Principal.Jail().Dead() {
			in.remove(m)
		}
	}
	in.cancelTasks(func(t *task) bool { return jailGone(t.who) })
	in.cancelOps(func(o *operation) bool { return jailGone(o.who) })
	in.add.done = slices.DeleteFunc(in.add.done, func(w *doneWait) bool { return jailGone(w.who) })
	for jail := range in.jailUses {
		if jail.Dead() {
			delete(in.jailUses, jail)
		}
	}
	for jail := range in.ext.jailFiles {
		if jail.Dead() {
			delete(in.ext.jailFiles, jail)
			delete(in.ext.jailRanks, jail)
		}
	}
	in.procs = slices.DeleteFunc(in.procs, func(p *Process) bool {
		p.dead = p.dead || p.who.Jail().Dead()
		return p.dead
	})
	for n, s := range in.streams {
		if s.who.Jail().Dead() {
			delete(in.streams, n)
			if s.w != nil {
				s.w.Close()
			}
		}
	}
	for name, c := range in.vars {
		if c.owner != nil && c.owner.Jail().Dead() && c.isSet {
			in.vars[name].global, in.vars[name].isSet, in.vars[name].owner = Value{}, false, nil
		}
	}
	in.jails = slices.DeleteFunc(in.jails, (*perm.Jail).Dead)
}
