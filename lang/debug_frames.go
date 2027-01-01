package lang

// Stack, scopes and evaluation for the debugger (SEAM-DT-40 to -45).

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

const (
	debugTextLimit = 2000   // bytes of one value in a result
	debugItemLimit = 500    // entries in one list
	debugBudget    = 100000 // statements of one evaluation
)

func cut(s string) string {
	if len(s) <= debugTextLimit {
		return s
	}
	return strings.ToValidUTF8(s[:debugTextLimit], "") + "...[cut]"
}

// Frame is one entry of the stack, a copy.
type Frame struct {
	Index     int      `json:"index"` // 0 is the innermost
	Kind      string   `json:"kind"`  // macro, eval, line, load
	Cause     string   `json:"cause,omitempty"`
	Name      string   `json:"name,omitempty"`
	Script    string   `json:"script,omitempty"` // tf:file/<path> or tf:macro/<name>
	File      string   `json:"file,omitempty"`
	Line      int      `json:"line,omitempty"`
	Column    int      `json:"column,omitempty"`
	Row       int      `json:"row"`
	Statement string   `json:"statement,omitempty"`
	World     string   `json:"world,omitempty"`
	Lane      string   `json:"lane,omitempty"`
	Args      []string `json:"args,omitempty"`
	Hidden    bool     `json:"hidden,omitempty"` // above the viewer's lane: name only
}

type visibility int

const (
	shown    visibility = iota
	nameOnly            // above the viewer's lane
	absent              // private
)

// ruled reports that lane rules or protections exist (SEAM-DT-22).
func (d *Debugger) ruled() bool {
	p := d.in.Policy
	return p.Protected() || d.in.ruled() || len(p.Lanes()) > 4
}

func (d *Debugger) private(def perm.Def) bool {
	if !d.in.Policy.HasPrivate() {
		return false
	}
	lv, _ := d.in.Policy.Level(d.rank, def)
	return lv == perm.Private
}

func (d *Debugger) macroVisibility(m *Macro) visibility {
	switch {
	case d.private(m.def()):
		return absent
	case m.Principal.SelfRank() > d.rank && d.ruled():
		return nameOnly
	}
	return shown
}

// visibility of the code of a frame.
func (d *Debugger) visibility(f *frame) visibility {
	if c := d.s.calls[f]; c != nil && d.private(c.m.def()) {
		return absent
	}
	if f.who != nil && f.who.SelfRank() > d.rank && d.ruled() {
		return nameOnly
	}
	return shown
}

// stack is the frames to look at: those running, or those of the paused run.
func (d *Debugger) stack() []*frame {
	if in := d.in; len(in.ex.frames) == 0 && in.held != nil {
		return in.held.ex.frames
	}
	return d.in.ex.frames
}

// listed reports a frame the debugger shows; the rest are the engine's own.
func listed(f *frame) bool { return f.kind <= fLine && f.p != nil && f.p.nstmt > 0 }

// frameAt maps a debugger frame index to the stack; -1 if there is none.
func (d *Debugger) frameAt(fr []*frame, n int) int {
	for i := len(fr) - 1; i >= 0; i-- {
		if !listed(fr[i]) || d.visibility(fr[i]) == absent {
			continue
		}
		if n == 0 {
			return i
		}
		n--
	}
	return -1
}

// Frames is the stack, innermost first.
func (d *Debugger) Frames() []Frame {
	fr := d.stack()
	var out []Frame
	for i := len(fr) - 1; i >= 0 && len(out) < debugItemLimit; i-- {
		if !listed(fr[i]) || d.visibility(fr[i]) == absent {
			continue
		}
		f := d.describeFrame(fr, i)
		f.Index = len(out)
		out = append(out, f)
	}
	return out
}

// frameState is what a frame sees: its context and captures, which frames
// above it may have set aside.
func (d *Debugger) frameState(fr []*frame, i int) (ctx *workspace, caps captures) {
	in := d.in
	ctx, caps = in.ctx, in.caps
	if h := in.held; h != nil && len(fr) > 0 && len(h.ex.frames) > 0 && fr[0] == h.ex.frames[0] {
		ctx, caps = h.ctx, h.caps
	}
	for j := len(fr) - 1; j > i; j-- {
		f := fr[j]
		if f.switched {
			ctx = f.from
		}
		if f.bound != nil && f.bound.jail != nil {
			ctx = f.bound.world
		}
		if f.hook != nil {
			caps = f.hook.caps
		}
		if f.pass != nil {
			caps = f.pass.caps
		}
	}
	return ctx, caps
}

func (d *Debugger) describeFrame(fr []*frame, i int) Frame {
	in, f := d.in, fr[i]
	out := Frame{Row: f.stmt, Cause: "command"}
	ctx, _ := d.frameState(fr, i)
	out.World = ctx.String()
	if f.who != nil {
		out.Lane = in.Policy.SelfLane(f.who)
	}
	switch f.kind {
	case fMacro:
		out.Kind, out.Name = "macro", f.name
		if c := d.s.calls[f]; c != nil {
			out.Name = c.name
		}
	case fEval:
		out.Kind = "eval"
	default:
		out.Kind = "line"
	}
	if i > 0 {
		switch b := fr[i-1]; {
		case b.pass != nil:
			out.Cause = "trigger"
		case b.hook != nil:
			out.Cause = "hook"
		case b.sync != nil:
			out.Cause = "timer"
		case b.load != nil:
			out.Cause = "load"
			if f.kind == fLine {
				out.Kind = "load"
			}
		case f.ret == rValue:
			out.Cause = "function"
		}
	} else if in.curProc != nil {
		out.Cause = "timer"
	}
	if d.visibility(f) == nameOnly {
		return Frame{Kind: out.Kind, Name: out.Name, Lane: out.Lane, Hidden: true, Row: -1}
	}
	at := f.position()
	out.Line, out.Column = at.Line, at.Column
	out.File = in.sourceFile(at.Source)
	switch {
	case out.File != "":
		out.Script = "tf:file/" + out.File
	case f.kind == fMacro:
		out.Script = "tf:macro/" + out.Name
		out.Line = 0
	case at.Source != nil && at.Source.Parent != nil:
		// Built at run time: the statement that made it.
		out.File, out.Line = in.sourceFile(at.Source.Parent.Source), at.Source.Parent.Real().Line
		out.Column = 0
	}
	out.Statement = d.redact(cut(d.statementText(f, at)))
	login := false
	for _, b := range fr[:i] {
		if b.hook != nil && b.hook.ev == eventIndex("LOGIN") {
			login = true
		}
	}
	if f.args != nil {
		for n := 1; n <= f.args.count() && n <= debugItemLimit; n++ {
			if login {
				out.Args = append(out.Args, redacted)
				continue
			}
			out.Args = append(out.Args, d.redact(cut(f.args.word(n))))
		}
	}
	return out
}

// statementText is the current statement as written, where the text is known.
func (d *Debugger) statementText(f *frame, at Position) string {
	off := f.p.stmtOff(f.stmt)
	text := f.p.text
	if text == "" && f.kind == fMacro {
		if c := d.s.calls[f]; c != nil {
			text = c.m.Body
		}
	}
	if text == "" || off >= len(text) {
		id := d.in.fileNamed(d.in.sourceFile(at.Source))
		loaded, _ := d.in.textOf(id)
		lines := strings.Split(loaded, "\n")
		if id == 0 || at.Line < 1 || at.Line > len(lines) || at.Column < 1 || at.Column > len(lines[at.Line-1])+1 {
			if name := f.commandName(); name != "" {
				return "/" + name
			}
			return ""
		}
		text, off = strings.TrimRight(lines[at.Line-1], "\\\r "), at.Column-1
		off = min(off, len(text))
	}
	s := text[off:]
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' {
			if s[i+1] == ';' || s[i+1] == '|' {
				return strings.TrimSpace(s[:i])
			}
			i++
		}
	}
	return strings.TrimSpace(s)
}

// Var is one variable or value, a copy.
type Var struct {
	Name     string `json:"name"`
	Value    string `json:"value,omitempty"`
	Type     string `json:"type,omitempty"`
	Size     int    `json:"size,omitempty"` // entries of a container
	World    string `json:"world,omitempty"`
	Export   bool   `json:"export,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
	Lane     string `json:"lane,omitempty"`
	Defined  string `json:"defined,omitempty"`
	Set      string `json:"set,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	Builtin  bool   `json:"builtin,omitempty"` // one of the engine's settings
}

// Scope is one group of variables of a frame.
type Scope struct {
	Kind string `json:"kind"` // tf-params, tf-locals, tf-world, globals
	Vars []Var  `json:"vars"`
	Cut  bool   `json:"cut,omitempty"`
}

// describeValue reads a value without sharing, running or changing anything.
func (d *Debugger) describeValue(name string, v Value) Var {
	out := Var{Name: name, Type: v.Kind().String()}
	if v.isData() {
		out.Size = v.obj().Read().Len()
		out.Value = fmt.Sprintf("%s[%d]", out.Type, out.Size)
		return out
	}
	out.Value = d.redact(cut(v.String()))
	return out
}

// bindingByID finds the binding a reference reaches, wherever it has been put.
func (d *Debugger) bindingByID(fr []*frame, c *VarCell, id uint64) *binding {
	if b := c.bound(id); b != nil {
		return b
	}
	lists := [][]heldLocal{}
	for _, f := range fr {
		if f.bound != nil {
			lists = append(lists, f.bound.locals)
		}
	}
	if h := d.in.held; h != nil {
		lists = append(lists, h.locals)
	}
	for _, list := range lists {
		for _, h := range list {
			if h.cell != c {
				continue
			}
			for i := range h.locals {
				if h.locals[i].id == id {
					return &h.locals[i]
				}
			}
		}
	}
	return nil
}

// bindingsOf finds a variable's binding owned by s, wherever it has been put.
func (d *Debugger) binding(fr []*frame, c *VarCell, s *scope) *binding {
	search := func(l []binding) *binding {
		for i := len(l) - 1; i >= 0; i-- {
			if l[i].owner == s {
				return &l[i]
			}
		}
		return nil
	}
	if b := search(c.locals); b != nil {
		return b
	}
	for _, f := range fr {
		if f.bound == nil {
			continue
		}
		for _, h := range f.bound.locals {
			if h.cell == c {
				if b := search(h.locals); b != nil {
					return b
				}
			}
		}
	}
	if h := d.in.held; h != nil {
		for _, l := range h.locals {
			if l.cell == c {
				return search(l.locals)
			}
		}
	}
	return nil
}

func scopesOf(f *frame) []*scope {
	var out []*scope
	for _, s := range f.saved {
		if s.capture && s.scope != nil {
			out = append(out, s.scope)
		}
	}
	if !slices.Contains(out, f.scope) {
		out = append(out, f.scope)
	}
	return out
}

// Scopes is the variables of a frame: parameters, /let locals, captures and
// the frame's world. Globals are listed by Variables.
func (d *Debugger) Scopes(n int) ([]Scope, error) {
	fr := d.stack()
	i := d.frameAt(fr, n)
	if i < 0 {
		return nil, errors.New("no such frame")
	}
	f := fr[i]
	if d.visibility(f) != shown {
		return nil, errors.New("that frame is above the viewer's lane")
	}
	info := d.describeFrame(fr, i)
	ctx, caps := d.frameState(fr, i)
	params := Scope{Kind: "tf-params", Vars: []Var{}}
	if f.args != nil {
		params.Vars = append(params.Vars,
			Var{Name: "%*", Value: strings.Join(info.Args, " "), Type: "string"},
			Var{Name: "%#", Value: fmt.Sprint(f.args.count()), Type: "int"})
		for j, a := range info.Args {
			params.Vars = append(params.Vars, Var{Name: fmt.Sprintf("%%%d", j+1), Value: a, Type: "string"})
		}
	}
	for g := 0; g < len(caps.groups)/2 && g < debugItemLimit; g++ {
		params.Vars = append(params.Vars, Var{Name: fmt.Sprintf("%%P%d", g), Value: d.redact(cut(caps.group(g))), Type: "string"})
	}
	locals := Scope{Kind: "tf-locals", Vars: []Var{}}
	for _, s := range scopesOf(f) {
		for _, c := range s.cells {
			if b := d.binding(fr, c, s); b != nil && !d.varPrivate(c) {
				if len(locals.Vars) == debugItemLimit {
					locals.Cut = true
					break
				}
				locals.Vars = append(locals.Vars, d.local(fr, i, c, b))
			}
		}
	}
	slices.SortFunc(locals.Vars, func(a, b Var) int { return strings.Compare(a.Name, b.Name) })
	out := []Scope{params, locals}
	if ctx != nil && ctx.String() != "" {
		if world := d.Variables(ctx.String()); len(world) > 0 {
			out = append(out, Scope{Kind: "tf-world", Vars: world})
		}
	}
	return out, nil
}

// referred is what a reference reaches, as the viewer of a frame sees it: the
// binding, or for a global its cell, value, owner and world binding. ok is
// false when it is gone or kept from the viewer.
func (d *Debugger) referred(fr []*frame, i int, b *binding) (cell *VarCell, at *binding, w *workspace, ok bool) {
	for b.to != nil {
		cell, at = b.to.cell, nil
		if b.to.id == 0 {
			break
		}
		if at = d.bindingByID(fr, cell, b.to.id); at == nil {
			return nil, nil, nil, false
		}
		b = at
	}
	if d.varPrivate(cell) {
		return nil, nil, nil, false
	}
	if at == nil {
		ctx, _ := d.frameState(fr, i)
		if s := cell.scoped; s != nil && s.m[ctx] != nil {
			return cell, nil, ctx, !d.varAbove(s.m[ctx].owner)
		}
		return cell, nil, nil, cell.isSet && !d.varAbove(cell.owner)
	}
	return cell, at, nil, true
}

// local describes the binding b of c as frame i has it.
func (d *Debugger) local(fr []*frame, i int, c *VarCell, b *binding) Var {
	if b.to == nil {
		return d.describeValue(c.name, b.val)
	}
	cell, at, w, ok := d.referred(fr, i, b)
	if !ok {
		return d.describeValue(c.name, Str(""))
	}
	var out Var
	switch {
	case at != nil:
		out = d.describeValue(c.name, at.val)
	case w != nil:
		out = d.describeValue(c.name, cell.scoped.m[w].val)
	default:
		out = d.describeValue(c.name, cell.global)
	}
	if at == nil && d.isSecretName(cell.name) {
		out.Value = redacted
	}
	return out
}

func (d *Debugger) varPrivate(c *VarCell) bool { return c.hidden != 0 && d.rank < c.hidden }

func (d *Debugger) varAbove(owner *perm.Principal) bool {
	return owner != nil && owner.SelfRank() > d.rank && d.ruled()
}

func (d *Debugger) variable(c *VarCell, v Value, owner *perm.Principal, set SiteID) Var {
	var out Var
	if d.varAbove(owner) {
		out = Var{Name: c.name, Hidden: true}
	} else {
		out = d.describeValue(c.name, v)
		out.Export, out.ReadOnly = c.export, c.hostOnly
		out.Builtin = c.special != nil || c.def == d.in.reg.builtin
		if d.isSecretName(c.name) {
			out.Value = redacted
		}
		if c.def != 0 {
			out.Defined = d.in.Location(c.def).String()
		}
		if set != 0 {
			out.Set = d.in.Location(set).String()
		}
	}
	if owner != nil {
		out.Lane = d.in.Policy.SelfLane(owner)
	}
	return out
}

// Variables lists the globals, or with a world its /set -w values. Private
// names are not listed; values above the viewer's lane are not shown.
func (d *Debugger) Variables(world string) []Var {
	in := d.in
	out := []Var{}
	if world == "" {
		for _, name := range in.VarNames() {
			c := in.vars[name]
			if !d.varPrivate(c) {
				out = append(out, d.variable(c, c.global, c.owner, c.set))
			}
		}
		return out
	}
	for _, c := range in.scopedCells {
		if c.scoped == nil || d.varPrivate(c) {
			continue
		}
		for w, b := range c.scoped.m {
			if strings.EqualFold(w.String(), world) {
				v := d.variable(c, b.val, b.owner, b.set)
				v.World = w.String()
				out = append(out, v)
			}
		}
	}
	slices.SortFunc(out, func(a, b Var) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// VarRef names a variable: a frame's local (Frame >= 0, World ""), a world's
// value or a global (Frame < 0).
type VarRef struct {
	Frame int    `json:"frame"`
	World string `json:"world,omitempty"`
	Name  string `json:"name"`
}

// Global is the reference of a global variable.
func Global(name string) VarRef { return VarRef{Frame: -1, Name: name} }

func (d *Debugger) lookupVar(r VarRef) (*VarCell, *Value, error) {
	in := d.in
	missing := fmt.Errorf("no variable %q there", r.Name)
	c := in.lookupVar(r.Name)
	if c == nil || d.varPrivate(c) {
		return nil, nil, missing
	}
	switch {
	case r.World != "":
		if c.scoped != nil {
			for w, b := range c.scoped.m {
				if strings.EqualFold(w.String(), r.World) && !d.varAbove(b.owner) {
					return c, &b.val, nil
				}
			}
		}
	case r.Frame >= 0:
		fr := d.stack()
		i := d.frameAt(fr, r.Frame)
		if i < 0 || d.visibility(fr[i]) != shown {
			return nil, nil, missing
		}
		// A local the frame sees: its own or an outer frame's.
		for ; i >= 0; i-- {
			if d.visibility(fr[i]) != shown {
				continue
			}
			for _, s := range scopesOf(fr[i]) {
				b := d.binding(fr, c, s)
				if b == nil {
					continue
				}
				if b.to == nil {
					return c, &b.val, nil
				}
				cell, at, w, ok := d.referred(fr, i, b)
				switch {
				case !ok:
					return nil, nil, missing
				case at != nil:
					return cell, &at.val, nil
				case w != nil:
					return cell, &cell.scoped.m[w].val, nil
				}
				return cell, &cell.global, nil
			}
		}
	default:
		if c.isSet && !d.varAbove(c.owner) {
			return c, &c.global, nil
		}
	}
	return nil, nil, missing
}

// Child is one entry of a container.
type Child struct {
	Key string `json:"key"`
	Var
}

// Page is part of a container, in the order it is kept.
type Page struct {
	Type  string  `json:"type"`
	Size  int     `json:"size"`
	Items []Child `json:"items"`
	Cut   bool    `json:"cut,omitempty"` // there are more
}

// Children reads count entries of the container at ref and path (keys, or
// indexes of a list), from entry start.
func (d *Debugger) Children(ref VarRef, path []string, start, count int) (Page, error) {
	_, p, err := d.lookupVar(ref)
	if err != nil {
		return Page{}, err
	}
	v := *p
	for _, key := range path {
		if !v.isData() {
			return Page{}, fmt.Errorf("%q is not in a container", key)
		}
		st := v.obj().Read()
		found := false
		if st.Keyed() {
			if e := st.Get(key); e != nil {
				v, found = e.Val, true
			}
		} else {
			var n int
			if _, err := fmt.Sscan(key, &n); err == nil && n >= 0 && n < st.Slots() {
				if e := st.At(n); e != nil {
					v, found = e.Val, true
				}
			}
		}
		if !found {
			return Page{}, fmt.Errorf("no entry %q", key)
		}
	}
	if !v.isData() {
		return Page{}, errors.New("not a container")
	}
	st := v.obj().Read()
	if count <= 0 || count > debugItemLimit {
		count = debugItemLimit
	}
	page := Page{Type: v.Kind().String(), Size: st.Len(), Items: []Child{}}
	n := 0
	for i := 0; i < st.Slots(); i++ {
		e := st.At(i)
		if e == nil {
			continue
		}
		if n++; n <= start {
			continue
		}
		if len(page.Items) == count {
			page.Cut = true
			break
		}
		key := e.Key
		if !st.Keyed() {
			key = fmt.Sprint(i)
		}
		page.Items = append(page.Items, Child{Key: key, Var: d.describeValue("", e.Val)})
	}
	return page, nil
}

// SetVariable changes a local of a frame, a world's value or a global, as
// /set by the viewer's lane would.
func (d *Debugger) SetVariable(ref VarRef, value string) error {
	in := d.in
	who := d.principal()
	if ref.Frame < 0 && ref.World == "" {
		c := in.varCell(ref.Name)
		if d.varPrivate(c) || d.varAbove(c.owner) {
			return errors.New("permission denied")
		}
		return in.setGlobal(who, c, Str(value), 0)
	}
	c, p, err := d.lookupVar(ref)
	if err != nil {
		return err
	}
	if ref.World != "" {
		return in.setScoped(who, c, in.space(ref.World), Str(value))
	}
	// Through a reference a frame's local may be a global or a world's value.
	if p == &c.global {
		return in.setGlobal(who, c, Str(value), 0)
	}
	if c.scoped != nil {
		for w, b := range c.scoped.m {
			if p == &b.val {
				return in.setScoped(who, c, w, Str(value))
			}
		}
	}
	*p = Str(value)
	return nil
}

// principal is the viewer's authority. It is never typed.
func (d *Debugger) principal() *perm.Principal {
	c := perm.Unknown
	switch {
	case d.rank >= perm.RankSystem:
		c = perm.SystemFile
	case d.rank >= perm.RankAdmin:
		c = perm.AdminFile
	case d.rank >= perm.RankUser:
		c = perm.UserFile
	}
	return d.in.Policy.Enter(perm.Source{Channel: c})
}

// Eval evaluates an expression in a frame (-1: the top level).
func (d *Debugger) Eval(n int, expr string) (Var, error) {
	in := d.in
	p, err := in.expression(expr, in.typed())
	if err != nil {
		return Var{}, err
	}
	return d.within(n, func() {
		if len(p.code) > 0 {
			e := in.newFrame(fExpr, rReturn)
			e.p = p
			in.enter(e, false)
		}
	})
}

// Expand expands % and $ substitutions of a text in a frame.
func (d *Debugger) Expand(n int, text string) (s string, err error) {
	in := d.in
	p, err := in.substitution(text)
	if err != nil {
		return "", err
	}
	v, err := d.within(n, func() {
		e := in.newFrame(fLine, rReturn)
		e.p = p
		in.enter(e, false)
	})
	return v.Value, err
}

// substitution compiles a text to be expanded and returned.
func (in *Interp) substitution(text string) (p *Proto, err error) {
	defer catch(&err)
	c := in.newCompiler(text, in.typed(), in.mode(false))
	c.stmt(0)
	c.template(tmplStatement)
	c.emit(opTest, testReturn)
	if c.i < len(c.s) {
		c.fail("text must not have %%; or %%|")
	}
	return c.finish()
}

// Exec runs a line in a frame, with what that may change.
func (d *Debugger) Exec(n int, line string) (Var, error) {
	in := d.in
	return d.within(n, func() {
		if !strings.HasPrefix(line, "/") {
			in.sendText(line)
			return
		}
		in.pushText(fLine, line, in.typed(), false, rCmd, false)
	})
}

// within runs what push pushes as if in frame n: its locals, parameters,
// captures and world, with the lower of the frame's and the viewer's
// authority. No events are raised, and the run's state is as before.
func (d *Debugger) within(n int, push func()) (result Var, err error) {
	in, s := d.in, d.s
	fr := d.stack()
	i := -1
	if n >= 0 {
		if i = d.frameAt(fr, n); i < 0 {
			return Var{}, errors.New("no such frame")
		}
		if d.visibility(fr[i]) != shown {
			return Var{}, errors.New("that frame is above the viewer's lane")
		}
	}
	who := d.principal()
	var args argList
	ctx, caps := in.ctx, captures{}
	status := in.last
	type origin struct{ to, from *binding }
	var origins []origin
	visible := map[*VarCell][]binding{}
	if i >= 0 {
		f := fr[i]
		who = perm.Call(who, f.who)
		if f.args != nil {
			args = *f.args
		}
		status = f.status
		ctx, caps = d.frameState(fr, i)
		var originals []*binding
		for j := 0; j <= i; j++ {
			g := fr[j]
			if g.bound != nil {
				for _, h := range g.bound.locals {
					delete(visible, h.cell)
				}
			}
			if d.visibility(g) != shown || j > 0 && g.scope == fr[j-1].scope {
				continue
			}
			for _, sc := range scopesOf(g) {
				for _, c := range sc.cells {
					if b := d.binding(fr, c, sc); b != nil && !d.varPrivate(c) {
						visible[c] = append(visible[c], *b)
						originals = append(originals, b)
					}
				}
			}
		}
		for _, list := range visible {
			for k := range list {
				for _, o := range originals {
					if o.owner == list[k].owner && o.def == list[k].def && o.val == list[k].val {
						origins = append(origins, origin{o, &list[k]})
						break
					}
				}
			}
		}
	}

	// Only what the frame sees is bound while it runs.
	saved := map[*VarCell][]binding{}
	for _, c := range in.vars {
		if len(c.locals) > 0 {
			saved[c], c.locals = c.locals, nil
		}
	}
	for c, l := range visible {
		c.locals = l
	}
	// Values above the viewer's lane are not to be read either.
	var masked []*VarCell
	for _, c := range in.vars {
		if c.hidden == 0 && c.isSet && c.special == nil && d.varAbove(c.owner) {
			c.hidden = d.rank + 1
			masked = append(masked, c)
		}
	}

	last, oldCaps, res, ending := in.last, in.caps, in.result, in.ending
	count, base, next := in.count, in.countBase, in.nextCheck
	interrupted, thrown, oldCtx, ceil := in.interrupted.Load(), in.thrown, in.ctx, in.app.ceil.Statements
	suspending := in.suspending
	var diags []string
	captured := d.captured
	d.captured = &diags
	s.quiet++
	defer func() {
		s.quiet--
		d.captured = captured
		for _, o := range origins {
			o.to.val, o.to.set = o.from.val, o.from.set
		}
		for c := range visible {
			c.locals = nil
		}
		for c, l := range saved {
			c.locals = l
		}
		for _, c := range masked {
			c.hidden = 0
		}
		in.last, in.caps, in.result, in.ending = last, oldCaps, res, ending
		in.count, in.countBase, in.nextCheck = count, base, next
		in.interrupted.Store(interrupted)
		in.thrown, in.ctx, in.app.ceil.Statements = thrown, oldCtx, ceil
		in.suspending = suspending
		if err == nil && len(diags) > 0 {
			err = errors.New(strings.Join(diags, "\n"))
		}
	}()
	in.ctx, in.caps, in.thrown = ctx, caps, nil
	in.interrupted.Store(false)
	in.countBase, in.nextCheck = in.count, in.count
	if ceil == 0 || ceil > debugBudget {
		in.app.ceil.Statements = debugBudget
	}
	v := in.entry(who, func() {
		f := in.newFrame(fLine, rCmd)
		if f.bound != nil {
			in.uncross(f.bound)
			f.bound = nil
			in.ctx = ctx
		}
		f.p, f.isFunc, f.args, f.who, f.status = in.empty(), true, &args, who, status
		in.enter(f, true)
		push()
	})
	return d.describeValue("", v), nil
}
