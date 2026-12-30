package lang

// "/ref local=name" makes local a local name for another variable
// (language/04-variables.md, LVAR-16 on). The local's binding holds no value
// but where the variable is, and every access goes there, so it is checked as
// an access to that variable by whoever makes it.

import "strings"

// link is what a reference reaches: a local binding of cell, or with id 0 the
// variable as it is with no local (the global, or a world's value).
type link struct {
	cell *VarCell
	id   uint64
}

// ref is the binding that running code sees, if it is a reference.
func (c *VarCell) ref() *binding {
	if n := len(c.locals); n > 0 && c.locals[n-1].to != nil {
		return &c.locals[n-1]
	}
	return nil
}

func (c *VarCell) isRef() bool {
	n := len(c.locals)
	return n > 0 && c.locals[n-1].to != nil
}

// hasRef reports that any binding of the name is a reference.
func (c *VarCell) hasRef() bool {
	for i := range c.locals {
		if c.locals[i].to != nil {
			return true
		}
	}
	return false
}

func (c *VarCell) bound(id uint64) *binding {
	for i := len(c.locals) - 1; i >= 0; i-- {
		if c.locals[i].id == id {
			return &c.locals[i]
		}
	}
	return nil
}

// follow goes from a reference to the real variable: its cell, and the local
// binding there or nil for the global. It fails when that local is not there
// any more, or is set aside.
func (b *binding) follow() (cell *VarCell, at *binding, ok bool) {
	for {
		to := b.to
		if to.id == 0 {
			return to.cell, nil, true
		}
		at = to.cell.bound(to.id)
		if at == nil || at.to == nil {
			return to.cell, at, at != nil
		}
		b = at
	}
}

// real is the variable an access to the name goes to.
func (c *VarCell) real() (cell *VarCell, at *binding, ok bool) {
	n := len(c.locals)
	if n == 0 {
		return c, nil, true
	}
	if b := &c.locals[n-1]; b.to == nil {
		return c, b, true
	} else {
		return b.follow()
	}
}

// globalSlot is where the value is kept when no local is in the way.
func (c *VarCell) globalSlot() *Value {
	if c.scoped != nil {
		if b := c.scoped.here(); b != nil {
			return &b.val
		}
	}
	return &c.global
}

func (c *VarCell) globalExists() bool {
	return c.isSet || c.scoped != nil && c.scoped.here() != nil
}

// otherSlot is slot for a world's value or a reference. What has gone reads
// empty.
//
//go:noinline
func (c *VarCell) otherSlot() *Value {
	cell, at, ok := c.real()
	switch {
	case !ok:
		return &Value{}
	case at != nil:
		return &at.val
	}
	return cell.globalSlot()
}

// loadRef reads through a kRef. The read was allowed when the kRef was made,
// but a reference may have been pointed elsewhere since (by eval()).
//
//go:noinline
func (in *Interp) loadRef(v Value) Value {
	c := v.cell()
	if c.isRef() && !in.mayRead(in.who(), c) {
		return Str("")
	}
	return *c.value()
}

// letVar is a script's /let, or what binds a name as /let does: in the scope
// of a reference it writes what the reference reaches.
func (in *Interp) letVar(f *frame, c *VarCell, s *scope, v Value) (shadows, ok bool) {
	if b := c.ref(); b != nil && b.owner == s {
		return false, in.storeOK(f, c, v)
	}
	return c.let(s, v, in.site()), true
}

// makeRef points local, in scope s, at the variable name is now.
func (in *Interp) makeRef(s *scope, local, name string) (shadows, ok bool) {
	lc, cell := in.varCell(local), in.varCell(name)
	to := &link{cell: cell}
	for i := len(cell.locals) - 1; i >= 0; i-- {
		b := &cell.locals[i]
		// The binding being declared is passed over, so "/ref n=n" means the
		// outer n and no reference can reach itself.
		if cell == lc && b.owner == s {
			continue
		}
		if b.to == nil {
			if b.id == 0 {
				in.bindID++
				b.id = in.bindID
			}
			to.cell, to.id = cell, b.id
			break
		}
		cell = b.to.cell
		to.cell = cell
		if b.to.id == 0 {
			break
		}
		for i = len(cell.locals) - 1; i >= 0 && cell.locals[i].id != b.to.id; i-- {
		}
		if i < 0 {
			return false, false
		}
		i++ // look at that binding next
	}
	at := in.site()
	if n := len(lc.locals); n > 0 && lc.locals[n-1].owner == s {
		b := &lc.locals[n-1]
		b.val, b.set, b.to = Value{}, at, to
		return false, true
	}
	// A reference to the global of its own name hides nothing.
	shadows = len(lc.locals) == 0 && lc.isSet && (to.cell != lc || to.id != 0)
	lc.locals = append(lc.locals, binding{owner: s, def: at, set: at, to: to})
	s.cells = append(s.cells, lc)
	return shadows, true
}

// refCommand is /ref local=name.
func (c *Call) refCommand() Value {
	in := c.In
	local, name, has, _ := assignment(strings.TrimLeft(c.Args, " \t"))
	name = strings.Trim(name, " \t")
	if !has {
		return c.report("syntax error: expected local=name")
	}
	for _, n := range [...]string{local, name} {
		if !validName(n) {
			return c.report("illegal variable name: %s", n)
		}
	}
	shadows, ok := in.makeRef(c.f.scope, local, name)
	if !ok {
		return c.report("%s: the referenced variable is gone", name)
	}
	if shadows {
		in.raise(evSHADOW, local, func() {
			in.report("REF", "Warning:  Local variable %q overshadows global variable of same name.", local)
		})
	}
	return c.f.status
}
