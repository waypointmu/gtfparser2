package lang

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// VarCell holds one variable name: the global value and the stack of local
// bindings (dynamic scope by shallow binding, LVAR-3).
type VarCell struct {
	name    string
	global  Value
	isSet   bool
	locals  []binding
	special *Special
	export  bool
	owner   *perm.Principal // who created the global
	def     SiteID          // where the global was created
	set     SiteID          // where it was last set or unset
	lib     string          // library that created it
	hidden  int             // private: ranks below this do not see it
	// hostOnly: scripts read it and cannot write it (platform.go).
	hostOnly bool
	aliases  []string   // other names of this variable (var_alias)
	scoped   *scopedVar // bindings for single worlds (scoped.go)
}

type binding struct {
	owner    *scope
	val      Value
	def, set SiteID
	id       uint64 // set once a reference reaches this binding
	to       *link  // a reference (ref.go): val is not used
}

// scope is one local scope. cells are the names bound in it.
type scope struct {
	cells []*VarCell
}

// close removes the scope's bindings. Scopes close in the reverse order of
// their creation.
func (s *scope) close() {
	for _, c := range s.cells {
		c.locals = c.locals[:len(c.locals)-1]
	}
	s.cells = s.cells[:0]
}

// value is the variable as seen by running code, to read or copy. A container
// read this way may now be held twice, so it is no longer changed in place.
func (c *VarCell) value() *Value {
	v := c.slot()
	v.share()
	return v
}

// slot is where the value seen by running code is kept. What is copied from it
// must be shared first, unless the copy is gone before any script runs.
func (c *VarCell) slot() *Value {
	p := &c.global
	if n := len(c.locals); n > 0 {
		b := &c.locals[n-1]
		if p = &b.val; b.to == nil {
			return p
		}
	} else if c.scoped == nil {
		return p
	}
	return c.otherSlot()
}

func (c *VarCell) exists() bool {
	if b := c.ref(); b != nil {
		cell, at, ok := b.follow()
		return ok && (at != nil || cell.globalExists())
	}
	return len(c.locals) > 0 || c.globalExists()
}

// let creates or changes a local in s. It reports that a new local hides a
// global (LVAR-7).
func (c *VarCell) let(s *scope, v Value, at SiteID) (shadows bool) {
	if n := len(c.locals); n > 0 && c.locals[n-1].owner == s {
		c.locals[n-1].val, c.locals[n-1].set, c.locals[n-1].to = v, at, nil
		return false
	}
	shadows = len(c.locals) == 0 && c.isSet
	c.locals = append(c.locals, binding{owner: s, val: v, def: at, set: at})
	s.cells = append(s.cells, c)
	return shadows
}

// SpecialKind is the kind of a special variable (VAR-K1).
type SpecialKind uint8

const (
	SpecialString   SpecialKind = iota
	SpecialInt                  // >= 0
	SpecialPositive             // >= 1
	SpecialDuration
	SpecialEnum
	SpecialAttr // a display attribute list
)

// Special describes a special variable.
type Special struct {
	Name    string
	Kind    SpecialKind
	Default string
	Words   []string // SpecialEnum
}

// DefineSpecial adds a special variable with its default.
func (in *Interp) DefineSpecial(s Special) {
	c := in.varCell(s.Name)
	sp := s
	c.special, c.global, c.isSet = &sp, Str(s.Default), true
	c.def, c.set = in.reg.builtin, in.reg.builtin
	if s.Kind == SpecialEnum {
		c.global = Value{kind: KEnum, s: s.Default, cache: ncInt, n: int64(wordIndex(s.Words, s.Default))}
	}
}

// maxStatusRows bounds %status_height.
const maxStatusRows = 6

func wordIndex(words []string, w string) int {
	for i, x := range words {
		if strings.EqualFold(x, w) {
			return i
		}
	}
	return -1
}

// check validates a value for a special variable (VAR-K1, VAR-K2).
func (s *Special) check(v Value) (Value, error) {
	text := v.String()
	switch s.Kind {
	case SpecialString:
		return v, nil
	case SpecialAttr:
		if c, ok := badAttr(text); ok {
			return Value{}, fmt.Errorf("invalid display attribute '%c'", c)
		}
		return v, nil
	case SpecialInt, SpecialPositive:
		n := v.Int()
		least := int64(0)
		if s.Kind == SpecialPositive {
			least = 1
		}
		if n < least {
			return Value{}, fmt.Errorf("%s must be an integer greater than or equal to %d", s.Name, least)
		}
		if s.Name == "status_height" && n > maxStatusRows {
			return Value{}, fmt.Errorf("status_height must be <= %d", maxStatusRows)
		}
		return Int(n), nil
	case SpecialDuration:
		x := parseNumber(text)
		us, ok := micro(x)
		if x.kind == KFloat {
			us, ok = int64(x.f*usec), math.Abs(x.f) < 1e12
		}
		if !ok {
			us = 0
		}
		return decimal(us), nil
	}
	i := wordIndex(s.Words, text)
	if i < 0 {
		if n, err := strconv.Atoi(text); err == nil && text[0] != '+' && n >= 0 && n < len(s.Words) {
			i = n
		}
	}
	if i < 0 {
		shown := strconv.Quote(text)
		if v.kind == KInt {
			shown = text
		}
		list := make([]string, len(s.Words))
		for k, w := range s.Words {
			list[k] = fmt.Sprintf("%s (%d)", w, k)
		}
		return Value{}, fmt.Errorf("Invalid %s value %s.  Valid values are: %s", s.Name, shown, strings.Join(list, ", "))
	}
	return Value{kind: KEnum, s: s.Words[i], cache: ncInt, n: int64(i)}, nil
}

func (in *Interp) varCell(name string) *VarCell {
	c := in.vars[name]
	if c == nil {
		c = &VarCell{name: name}
		if v, ok := in.colorDefault(name); ok {
			c.global, c.isSet = Str(v), true
			c.def, c.set = in.reg.builtin, in.reg.builtin
		}
		if in.Policy.HasPrivate() {
			c.hidden = in.Policy.HiddenBelow(name, "")
		}
		in.vars[name] = c
	}
	return c
}

// permit asks whether who may change or unset a global, before anything is
// changed (LANE-55, CAP-60).
// v is the new value, or nil for unset.
func (in *Interp) permit(who *perm.Principal, c *VarCell, v *Value) error {
	if c.hostOnly {
		return fmt.Errorf("%s is read-only", c.name)
	}
	// A rule on any name of the variable holds for all of them.
	for i := -1; i < len(c.aliases); i++ {
		name := c.name
		if i >= 0 {
			name = c.aliases[i]
		}
		if err := in.permitName(who, c, name, v); err != nil {
			return err
		}
	}
	// Code below user, like a jail, changes only what it made (CAP-60).
	if c.isSet && (who.Rank() < perm.RankUser && (c.owner == nil || c.owner.Rank() > who.Rank()) ||
		who.Jailed() && (c.owner == nil || c.owner.Jail() != who.Jail())) {
		return in.Policy.Check(who, "var.write:"+c.name)
	}
	return nil
}

// permitName asks the locks and protections of one name of c.
func (in *Interp) permitName(who *perm.Principal, c *VarCell, name string, v *Value) error {
	if in.Policy.GuardsSet(name) {
		// Formatting a large container just to be ignored would be costly.
		old, text := "", ""
		if in.Policy.ComparesValues(name) {
			old = in.scratchText(&c.global, 1)
			if v != nil {
				text = in.scratchText(v, 0)
			}
		}
		if err := in.Policy.CheckSet(who, name, old, text, v == nil); err != nil {
			return err
		}
	}
	if c.lib != "" {
		return in.Policy.CheckSetLib(who, name, c.lib)
	}
	return nil
}

// hiddenBelow is the rank below which c cannot be read, by any of its names
// (LANE-57).
func (in *Interp) hiddenBelow(c *VarCell) int {
	n := in.Policy.HiddenBelow(c.name, c.lib)
	for _, a := range c.aliases {
		n = max(n, in.Policy.HiddenBelow(a, c.lib))
	}
	return n
}

// guardsSet reports that a lock or protection names c.
func (in *Interp) guardsSet(c *VarCell) bool {
	return in.Policy.GuardsSet(c.name) || slices.ContainsFunc(c.aliases, in.Policy.GuardsSet)
}

// setGlobal assigns the global value, validating special variables. A nil who
// is the host, which is not checked.
func (in *Interp) setGlobal(who *perm.Principal, c *VarCell, v Value, at SiteID) error {
	if who != nil && (c.name == "prompt_sec" || c.name == "prompt_usec") {
		in.reportIn("", "Warning: %s is obsolete.  Use prompt_wait instead.", c.name)
	}
	if c.special != nil {
		if v.isData() {
			v = Str(v.String()) // a setting holds text
		}
		w, err := c.special.check(v)
		if err != nil {
			return err
		}
		v = w
	}
	if who != nil {
		// A copy, so that v does not escape to the heap.
		tmp := v
		if err := in.permit(who, c, &tmp); err != nil {
			return err
		}
	}
	if v.kind == kRef {
		v.ref = nil
	}
	watched := len(in.hooks[evVARCHANGE]) > 0 || in.dbg != nil
	changed := watched && (!c.isSet || c.global.String() != v.String())
	c.set = at
	if !c.isSet {
		c.def, c.owner = at, nil
		if who != nil {
			c.owner = who.Stored()
			if lib := in.curLib(who); lib != "" {
				c.lib = lib
				c.hidden = in.hiddenBelow(c)
			}
		}
	}
	c.global, c.isSet = v, true
	if c.special != nil {
		in.specialChanged(c)
	}
	if changed {
		in.varChanged(c.name, v.String())
		for _, name := range c.aliases {
			in.varChanged(name, v.String())
		}
	}
	in.mailSet(who, c)
	return nil
}

// varChanged raises VARCHANGE, to a nesting limit.
func (in *Interp) varChanged(name, value string) {
	if in.varDepth >= 8 {
		in.report("", "VARCHANGE: %s keeps changing inside its own hooks; not run again", name)
		return
	}
	in.varDepth++
	in.raise(evVARCHANGE, name+" "+value, nil)
	in.varDepth--
}

// setSpecial is the engine setting one of its own settings.
func (in *Interp) setSpecial(c *VarCell, v string) {
	if err := in.setGlobal(nil, c, Str(v), in.site()); err != nil {
		in.report("", "%s", err)
	}
}

func (in *Interp) unset(who *perm.Principal, c *VarCell) (bool, error) {
	if !c.isSet {
		return false, nil
	}
	if c.special != nil && c.special.Kind == SpecialPositive {
		return false, fmt.Errorf("%s must be a positive integer, so can not be unset.", c.name)
	}
	if err := in.permit(who, c, nil); err != nil {
		return false, err
	}
	c.global, c.isSet, c.owner = Value{}, false, nil
	c.def, c.set = 0, in.site()
	if c.special != nil {
		in.specialChanged(c)
	}
	in.mailSet(who, c)
	if len(in.hooks[evVARCHANGE]) > 0 || in.dbg != nil {
		in.varChanged(c.name, "")
	}
	return true, nil
}

func (in *Interp) specialChanged(c *VarCell) {
	switch c.name {
	case "mecho":
		in.nextCheck = in.count // the next statement looks
	case "backslash":
		in.parseGen++
		in.cache = map[cacheKey]*cached{}
		in.cacheEpoch++
	}
}

// intVar reads an integer special; unset counts as ceiling (VAR-K4).
func (in *Interp) intVar(c *VarCell, ceiling int) int {
	if !c.isSet {
		return ceiling
	}
	// The parse is kept in the cell: settings are read on every operation.
	c.global.num()
	n := c.global.Int()
	if n > int64(ceiling) {
		return ceiling
	}
	return int(n)
}

func (in *Interp) enumOn(c *VarCell) bool { return c.isSet && c.global.n != 0 }

func (in *Interp) sigfigs() int {
	n := in.intVar(in.vSigfigs, 17)
	if n < 1 {
		return 15
	}
	return n
}

// Var returns a global variable. It never answers with a local (SEAM-RUN-06).
func (in *Interp) Var(name string) (Value, bool) {
	c := in.lookupVar(name)
	if c == nil || !c.isSet {
		return Value{}, false
	}
	c.global.share()
	return c.global, true
}

// SetVar assigns a global variable.
func (in *Interp) SetVar(name string, v Value) error {
	if !validName(name) {
		return fmt.Errorf("illegal variable name: %s", name)
	}
	var who *perm.Principal // the host is not checked, guest code is
	if in.interop.as != nil {
		who = in.principal()
	}
	return in.setGlobal(who, in.varCell(name), v, in.hostSite())
}

// VarNames returns the names of the set globals, sorted.
func (in *Interp) VarNames() []string {
	in.allColors()
	var out []string
	for n, c := range in.vars {
		if c.isSet {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func validName(s string) bool {
	if s == "" || !isAlpha(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdent(s[i]) {
			return false
		}
	}
	return true
}

// scratchText is v printed, valid only until the next call with the same slot.
// CheckSet only compares these, so a counter written in a loop is not formatted
// into a new string each time.
func (in *Interp) scratchText(v *Value, slot int) string {
	if v.kind != KInt || v.s != "" {
		return v.String()
	}
	b := strconv.AppendInt(in.numBuf[slot][:0], v.n, 10)
	return unsafe.String(&b[0], len(b))
}
