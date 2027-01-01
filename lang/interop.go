package lang

// Interop with the host's other languages (docs/specification/core/interop.md,
// PROP-50 to PROP-54). The engine contains none of them: a host registers a
// Runtime for each. Arguments and results cross as data (interop_values.go);
// only the code of /interop and interop() is ever evaluated, by the runtime.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Runtime is one language of the host, such as "lua" or "js". The engine calls
// it on the engine's goroutine.
//
// Results are Go data: nil, bool, any integer or float type, string, []any,
// map[string]any or Object. Anything else is an error, so a runtime returns an
// error for a function, userdata or a cycle. A result that is not there yet is
// an InteropPending.
//
// A runtime must keep separate interpreter state per InteropContext.Realm, and
// must give guest code no way back into the engine except the context.
type Runtime interface {
	Eval(ctx *InteropContext, code string) (any, error)
	// Export looks up a named export of a running module, without calling.
	Export(module, name string) (Export, bool)
	// Call calls it. args hold nil-free data: int64, float64, string, []any
	// and Object. They are data and must never be evaluated as code.
	Call(ctx *InteropContext, module, name string, args []any) (any, error)
}

// Export says whose a module's export is.
type Export struct {
	Package string // the package that owns the module; "" for the host's own
	// Owner is the authority the module was loaded with (InteropContext.
	// Principal at that time). A call runs with no more than both this and the
	// caller have. Nil: the caller's, or for a package no authority at all.
	Owner *perm.Principal
}

// Interrupter is a Runtime that can stop running guest code. Interrupt is
// called from any goroutine.
type Interrupter interface{ Interrupt() }

// InteropPending is a result that is waited for: a promise, a yielded
// coroutine.
type InteropPending interface {
	// Wait registers done, which is called once, on the engine's goroutine,
	// with the result or the error. It may be called before Wait returns.
	Wait(done func(result any, err error))
	Cancel()
}

// offer marks a macro that /offer made callable by guest code. It lives on the
// definition, so whatever removes or replaces the macro (/undef, /purge, /edit,
// a new /def) takes the offer with it.
type offer struct {
	rank int    // lane that offered it; /unoffer needs this one or higher
	file string // file whose code offered it, for CancelSource; "" if none
}

type interopState struct {
	runtimes map[string]Runtime
	running  atomic.Pointer[Interrupter] // the runtime now in guest code
	as       *perm.Principal             // authority of InteropContext.Do
}

// RegisterRuntime adds or replaces the runtime for a language; nil removes it.
// The name is lower-case letters, digits and "_", and is what the capability
// "script.<name>" names.
func (in *Interp) RegisterRuntime(language string, r Runtime) {
	if in.interop.runtimes == nil {
		in.interop.runtimes = map[string]Runtime{}
	}
	if r == nil {
		delete(in.interop.runtimes, language)
		return
	}
	in.interop.runtimes[language] = r
}

func (in *Interp) interruptRuntime() {
	if r := in.interop.running.Load(); r != nil {
		(*r).Interrupt()
	}
}

// InteropContext is the authority and place of one entry into a runtime. A
// runtime may keep it for guest code that runs later (a timer, an event): it
// stays limited to what the code that entered had, and to the grants in force
// at the time of use (LANE-80, LANE-81).
type InteropContext struct {
	in       *Interp
	language string
	who      *perm.Principal
	world    *workspace
}

var errJailGone = errors.New("the jail was unloaded")

// Language is the name the runtime was registered under.
func (x *InteropContext) Language() string { return x.language }

// World is the world the entering script ran for.
func (x *InteropContext) World() string { return x.world.String() }

// Principal is the authority of the entering script.
func (x *InteropContext) Principal() *perm.Principal { return x.who }

// Realm keys the interpreter state this code may use (perm.Principal.Realm).
func (x *InteropContext) Realm() string { return x.who.Realm() }

// Check asks for a capability, such as "send" or "net:host:80".
func (x *InteropContext) Check(capability string) error {
	return x.in.Policy.Check(x.who, capability)
}

// Do runs fn, which may call the engine; what it runs or defines has at most
// this context's authority. Guest code must reach the engine only through Do,
// Exec, CallOffer, Offers and Echo.
func (x *InteropContext) Do(fn func()) error {
	if j := x.who.Jail(); j != nil && j.Dead() {
		return errJailGone
	}
	in := x.in
	old := in.interop.as
	as := x.who
	if old != nil {
		as = perm.Call(old, as)
	}
	in.interop.as = as
	defer func() { in.interop.as = old }()
	// The context is the one the runtime was entered in. A /fg made while
	// already there stays.
	if x.world != in.ctx {
		in.within(x.world, fn)
		return nil
	}
	in.pinned++
	defer func() { in.pinned-- }()
	fn()
	return nil
}

// Echo shows a line where the entering script's output goes.
func (x *InteropContext) Echo(line string) {
	if n := len(x.in.ex.frames); n > 0 {
		x.in.ex.frames[n-1].out.add(line)
		return
	}
	x.in.Host.Echo(line)
}

// Exec runs a line of TF that guest code wrote, like Interp.Exec. It needs the
// "eval" capability.
func (x *InteropContext) Exec(line string) (any, error) {
	if err := x.Check("eval"); err != nil {
		return nil, err
	}
	var v Value
	if err := x.Do(func() { v = x.in.Exec(line) }); err != nil {
		return nil, err
	}
	return toForeign(v), nil
}

// offeredTo is the offered macro that a name means to who: the latest offered
// definition it may resolve and reach. A later definition that was not offered
// is passed over, never called in its place.
func (in *Interp) offeredTo(name string, who *perm.Principal) *Macro {
	c := in.cmds[strings.ToLower(name)]
	if c == nil {
		return nil
	}
	var found *Macro
	for i := len(c.defs) - 1; i >= 0; i-- {
		m := c.defs[i]
		if m.offer == nil || jailGone(m.Principal) || !perm.Resolves(who, m.Principal.SelfRank()) ||
			who.Jailed() && !perm.CanCall(who, m.Principal, false, false) ||
			in.Policy.HasPrivate() && in.hidden(who, m) {
			continue
		}
		if found == nil {
			found = m
			continue
		}
		// A lower lane's shadow of a protected name does not stand in for the
		// protected definition (LANE-51).
		if r := found.Principal.SelfRank(); m.Principal.SelfRank() > r {
			if level, _ := in.Policy.Level(r, m.def()); level != perm.Open {
				found = m
			}
		}
	}
	return found
}

// Offers lists, sorted, the offered names that CallOffer would accept from this
// context now. It is empty once the context's jail is unloaded.
func (x *InteropContext) Offers() []string {
	in := x.in
	names := []string{}
	_ = x.Do(func() { // the only error is the unloaded jail
		who := in.principal()
		for key := range in.cmds {
			m := in.offeredTo(key, who)
			if m == nil {
				continue
			}
			// Level, not CheckCall: listing is not a refused call.
			if level, _ := in.Policy.Level(who.SelfRank(), m.def()); level.CanSee() {
				names = append(names, key)
			}
		}
	})
	slices.Sort(names)
	return names
}

// CallOffer calls a macro that /offer made available (PROP-54), as a function.
// Each argument is one parameter. A list or map stays a container where the
// body uses the parameter in an expression ({1}); only text substitution gives
// its JSON. Nothing in an argument is evaluated.
func (x *InteropContext) CallOffer(name string, args ...any) (result any, err error) {
	in := x.in
	values := make([]Value, len(args))
	for i, a := range args {
		if values[i], err = in.fromForeign(a); err != nil {
			return nil, err
		}
	}
	derr := x.Do(func() {
		who := in.principal()
		m := in.offeredTo(name, who)
		if m == nil {
			err = fmt.Errorf("%s is not offered", name)
			return
		}
		if err = in.Policy.CheckCall(who, m.def()); err != nil {
			return
		}
		run := perm.Call(who, m.Principal)
		v := in.entry(run, func() {
			f := in.newFrame(fLine, rCmd)
			f.p, f.isFunc, f.args = in.empty(), true, &argList{}
			in.enter(f, true)
			a := in.newParams()
			a.join(m.Name, values)
			m.used[usedName]++
			if in.pushMacro(m, a, rCmd, run) {
				top := in.ex.top()
				top.isFunc, top.params = true, a
			}
		})
		result = toForeign(v)
	})
	if derr != nil {
		return nil, derr
	}
	return result, err
}

// context is what the running script enters a runtime with.
func (in *Interp) context(language string, who *perm.Principal) *InteropContext {
	return &InteropContext{in: in, language: language, who: who.Stored(), world: in.ctx}
}

func validLanguage(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return s != ""
}

// runtime checks the capability and finds the language.
func (in *Interp) runtime(who *perm.Principal, language string) (Runtime, error) {
	if in.testing != nil {
		return nil, fmt.Errorf("%s is not called in test mode", language)
	}
	if !validLanguage(language) {
		return nil, fmt.Errorf("illegal language name: %s", language)
	}
	if err := in.Policy.Check(who, "script."+language); err != nil {
		return nil, err
	}
	r := in.interop.runtimes[language]
	if r == nil {
		return nil, fmt.Errorf("no interpreter for %s", language)
	}
	return r, nil
}

// guest runs one entry into a runtime, open to Interrupt. Whatever the runtime
// calls on the engine meanwhile, not only through the context, has at most the
// context's authority.
func (in *Interp) guest(ctx *InteropContext, r Runtime, fn func() (any, error)) (any, error) {
	old := in.interop.as
	in.interop.as = ctx.who
	if old != nil {
		in.interop.as = perm.Call(old, ctx.who)
	}
	defer func() { in.interop.as = old }()
	if i, ok := r.(Interrupter); ok {
		old := in.interop.running.Swap(&i)
		defer in.interop.running.Store(old)
	}
	return fn()
}

func (in *Interp) interopEval(who *perm.Principal, language, code string) (any, error) {
	r, err := in.runtime(who, language)
	if err != nil {
		return nil, err
	}
	ctx := in.context(language, who)
	return in.guest(ctx, r, func() (any, error) { return r.Eval(ctx, code) })
}

// splitTarget reads "module#name".
func splitTarget(target string) (module, name string, err error) {
	i := strings.LastIndexByte(target, '#')
	if i <= 0 || i == len(target)-1 {
		return "", "", fmt.Errorf("not a module#name: %s", target)
	}
	return target[:i], target[i+1:], nil
}

// mayCall finds an export and gives the authority to call it with (PROP-52).
func (in *Interp) mayCall(who *perm.Principal, r Runtime, target string) (run *perm.Principal, module, name string, err error) {
	module, name, err = splitTarget(target)
	if err != nil {
		return
	}
	exp, ok := r.Export(module, name)
	if !ok {
		err = fmt.Errorf("no export %s", target)
		return
	}
	if exp.Package != "" && exp.Package != who.Origin() {
		if err = in.Policy.Check(who, "call:"+exp.Package+"/"+name); err != nil {
			return
		}
	}
	// From a jail only libraries and the jail's own are reachable (JAIL-14).
	if who.Jailed() && exp.Package == "" && (exp.Owner == nil || exp.Owner.Jail() != who.Jail()) {
		err = in.Policy.Check(who, "call:"+module+"/"+name)
		if err != nil {
			return
		}
	}
	switch {
	case exp.Owner != nil:
		run = perm.Call(who, exp.Owner)
	case exp.Package != "":
		run = perm.Call(who, in.Policy.Enter(perm.Source{Channel: perm.Package, Origin: exp.Package}))
	default:
		run = who
	}
	return
}

func (in *Interp) interopCall(who *perm.Principal, language, target string, args []Value) (any, error) {
	r, err := in.runtime(who, language)
	if err != nil {
		return nil, err
	}
	run, module, name, err := in.mayCall(who, r, target)
	if err != nil {
		return nil, err
	}
	data := make([]any, len(args))
	for i, a := range args {
		data[i] = toForeign(a)
	}
	ctx := in.context(language, run)
	return in.guest(ctx, r, func() (any, error) { return r.Call(ctx, module, name, data) })
}

// InteropOp is a call started for waiting on (ASYNC-02, op_call): the seam for
// /await. If Done, Result and Err are final; otherwise use Then or Cancel.
type InteropOp struct {
	Done    bool
	Result  Value
	Err     error
	in      *Interp
	pending InteropPending
}

// Then calls done once with the converted result, on the engine's goroutine.
func (o *InteropOp) Then(done func(Value, error)) {
	if o.Done {
		done(o.Result, o.Err)
		return
	}
	o.pending.Wait(func(x any, err error) {
		var v Value
		if err == nil {
			v, err = o.in.fromForeign(x)
		}
		done(v, err)
	})
}

// Cancel gives up a pending call.
func (o *InteropOp) Cancel() {
	if !o.Done {
		o.pending.Cancel()
	}
}

// StartCall calls an export whose result may come later. Checks are made now
// (ASYNC-41); a refusal is a *perm.Refusal in Err.
func (in *Interp) StartCall(who *perm.Principal, language, target string, args []Value) *InteropOp {
	return in.op(in.interopCall(who, language, target, args))
}

// StartEval is StartCall for a piece of code.
func (in *Interp) StartEval(who *perm.Principal, language, code string) *InteropOp {
	return in.op(in.interopEval(who, language, code))
}

func (in *Interp) op(x any, err error) *InteropOp {
	if p, ok := x.(InteropPending); ok && err == nil {
		return &InteropOp{in: in, pending: p}
	}
	o := &InteropOp{in: in, Done: true, Err: err}
	if err == nil {
		o.Result, o.Err = in.fromForeign(x)
	}
	return o
}

var errWaits = errors.New("the result is waited for; it needs /await")

// now is the result of a form that cannot wait. A stopped run has no error:
// it ends at its next statement, which /try cannot catch (PROP-22).
func (in *Interp) now(x any, err error) (Value, error) {
	if in.interrupted.Load() {
		return Str(""), nil
	}
	if err != nil {
		return Value{}, err
	}
	if p, ok := x.(InteropPending); ok {
		p.Cancel()
		return Value{}, errWaits
	}
	return in.fromForeign(x)
}

// interopCommand is /interop [-v<var>] lang code.
func (in *Interp) interopCommand(c *Call) Value {
	rest := strings.TrimLeft(c.Args, " \t")
	variable := ""
	for strings.HasPrefix(rest, "-") {
		word, r := cutBlank(rest)
		rest = r
		if word == "--" {
			break
		}
		name, ok := strings.CutPrefix(word, "-v")
		if !ok || !validName(name) {
			return c.err("invalid option: %s", word)
		}
		variable = name
	}
	language, code := cutBlank(rest)
	if language == "" {
		return c.err("usage: /interop [-v<var>] <lang> <code>")
	}
	v, err := in.now(in.interopEval(c.f.who, language, code))
	if err != nil {
		var refused *perm.Refusal
		if errors.As(err, &refused) || errors.Is(err, perm.ErrRestricted) {
			return c.err("%s", err) // LANE-70: status 0, nothing changes
		}
		return c.fail("%s", err)
	}
	if variable != "" {
		cell := in.varCell(variable)
		if len(cell.locals) > 0 || cell.scoped != nil && cell.scoped.here() != nil {
			in.store(c.f, cell, v)
		} else if err := in.setGlobal(c.f.who, cell, v, in.site()); err != nil {
			return c.err("%s", err)
		}
		return Int(1)
	}
	return v
}

func cutBlank(s string) (word, rest string) {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], strings.TrimLeft(s[i:], " \t")
	}
	return s, ""
}

// offerCommand is /offer name... (PROP-54).
func (in *Interp) offerCommand(c *Call) Value {
	names := strings.Fields(c.Args)
	if len(names) == 0 {
		return c.err("missing macro name")
	}
	who, status := c.f.who, Int(1)
	for _, name := range names {
		m := in.lookup(in.cmds[strings.ToLower(name)], who)
		switch {
		case m == nil:
			status = c.err("no such macro: %s", name)
		case who.Rank() < m.Principal.SelfRank() || m.Principal.Jail() != who.Jail() ||
			in.Policy.CheckCall(who, m.def()) != nil:
			status = c.err("permission denied: %s may not be offered by this lane", name)
		default:
			// Offering again never lowers who may take it back.
			if m.offer == nil || who.Rank() >= m.offer.rank {
				m.offer = &offer{who.Rank(), in.Location(in.site()).File}
			}
		}
	}
	return status
}

// unofferCommand is /unoffer name...: the lane that offered a macro, or a
// higher one, takes the offer back. A jail reaches only its own offers.
func (in *Interp) unofferCommand(c *Call) Value {
	names := strings.Fields(c.Args)
	if len(names) == 0 {
		return c.err("missing macro name")
	}
	who, status := c.f.who, Int(1)
	for _, name := range names {
		var defs []*Macro
		if cell := in.cmds[strings.ToLower(name)]; cell != nil {
			defs = cell.defs
		}
		found, removed := false, false
		for _, m := range defs {
			if m.offer == nil || who.Jailed() && m.Principal.Jail() != who.Jail() {
				continue
			}
			found = true
			if who.Rank() >= m.offer.rank {
				m.offer, removed = nil, true
			}
		}
		switch {
		case !found:
			status = c.err("not offered: %s", name)
		case !removed:
			status = c.err("permission denied: the offer of %s belongs to a higher lane", name)
		}
	}
	return status
}

// dropOffers ends the offers that a file's code made, or that are of macros it
// defined.
func (in *Interp) dropOffers(file string) {
	if file == "" {
		return
	}
	for _, m := range in.numbered {
		if m.offer != nil && (m.offer.file == file || in.Location(m.Site).File == file) {
			m.offer = nil
		}
	}
}

func (in *Interp) registerInterop() {
	// All are in quietRedefine: no CONFLICT for a script's own (PROP-00).
	in.command0("interop", in.interopCommand).dataToo = true
	in.command0("offer", in.offerCommand)
	in.command0("unoffer", in.unofferCommand)
	// /~yield_to_host name... lets a library's macros stand aside for commands
	// of the same name that the application gives, whenever it gives them.
	in.command0("~yield_to_host", func(c *Call) Value {
		for _, name := range strings.Fields(c.Args) {
			if m := in.lookup(in.cmdCell(name), c.f.who); m != nil && in.Policy.CheckModify(c.f.who, m.def()) == nil {
				m.yields = true
			}
		}
		return Int(1)
	})
	in.dataFn("interop", 2, 2, func(c *Call, a []Value) (Value, error) {
		return in.now(in.interopEval(c.f.who, a[0].String(), a[1].String()))
	})
	in.dataFn("interop_call", 2, -1, func(c *Call, a []Value) (Value, error) {
		return in.now(in.interopCall(c.f.who, a[0].String(), a[1].String(), a[2:]))
	})
	// export_exists(target) asks every language; export_exists(lang, target)
	// one. A language the caller may not use counts as not having it.
	in.dataFn("export_exists", 1, 2, func(c *Call, a []Value) (Value, error) {
		module, name, err := splitTarget(a[len(a)-1].String())
		if err != nil {
			return Int(0), nil
		}
		for language, r := range in.interop.runtimes {
			if len(a) == 2 && language != a[0].String() || in.Policy.Check(c.f.who, "script."+language) != nil {
				continue
			}
			if _, ok := r.Export(module, name); ok {
				return Int(1), nil
			}
		}
		return Int(0), nil
	})
}
