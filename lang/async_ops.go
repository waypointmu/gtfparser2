package lang

// The script-facing forms of the operations, /await and /async.

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// OpRequest is work the host is asked to do.
type OpRequest struct {
	ID    int
	Kind  string // capture, http
	World string // the world of the script that asked

	Commands []string // capture: lines to send, their output not shown or triggering
	URL      string   // http
	Options  string   // capture, http: the script's options
	Timeout  time.Duration

	// Allow checks a redirect of an http request (ASYNC-41).
	Allow func(url string) error
}

// OpHost is a Host that performs operations. StartOp must not block; the host
// reports the end with CompleteOp on the engine's goroutine, at once or later.
// CancelOp says that the result is no longer wanted.
type OpHost interface {
	StartOp(OpRequest) error
	CancelOp(id int)
}

// CompleteOp ends operation id. reason is "" for success, else timeout,
// cancelled, disconnected, refused or error; result is JSON ("" for none). It
// reports false for an operation that is over, whose result is discarded. Then
// NextDue says when to run what waited.
func (in *Interp) CompleteOp(id int, reason, result string) bool {
	o := in.hostOperation(id)
	if o == nil {
		return false
	}
	value := Str(result)
	var err error
	if result != "" && json.Valid([]byte(result)) {
		value, err = in.decodeJSON(result)
	}
	in.completeOp(o, reason, value, len(result), err)
	return true
}

// CompleteOpData is CompleteOp with the result as Go data (Interp.FromNative):
// nothing is read as JSON, so a string stays a string.
func (in *Interp) CompleteOpData(id int, reason string, result any) bool {
	o := in.hostOperation(id)
	if o == nil {
		return false
	}
	value, err := in.fromForeign(result)
	size := 0
	if err == nil {
		size = int(entryOf("", value).Size)
	}
	in.completeOp(o, reason, value, size, err)
	return true
}

func (in *Interp) hostOperation(id int) *operation {
	if in.async == nil {
		return nil
	}
	if o := in.async.ops[id]; o != nil && !o.done && o.kind != "sleep" {
		return o
	}
	return nil
}

func (in *Interp) completeOp(o *operation, reason string, value Value, size int, err error) {
	switch reason {
	case "", "timeout", "cancelled", "disconnected", "refused", "error":
	default:
		reason = "error"
	}
	if err != nil {
		reason, value = "error", Str("")
	}
	if value.isData() {
		s := value.obj().Read()
		tooLong := o.kind == "capture" && value.kind == KList && s.Len() > 10000
		if o.kind == "http" && value.kind == KMap {
			if e := s.Get("body"); e != nil && !e.Val.isData() && len(e.Val.String()) > 5<<20 {
				tooLong = true
			}
		}
		if tooLong {
			reason, value = "error", Str("")
		}
	}
	o.hostHasIt, o.size = false, size
	in.endOp(o, reason, value)
}

// hostOp starts an operation the host performs.
func (in *Interp) hostOp(c *Call, kind string, refusal error, r OpRequest) Value {
	o, ok := in.newOp(c, kind, defaultOpTime, refusal)
	handle := Str(fmt.Sprintf("op:%d", o.id))
	if !ok {
		return handle
	}
	h, is := in.Host.(OpHost)
	if !is {
		in.logScript(kind + ": not supported by this client")
		in.endOp(o, "error", Str(""))
		return handle
	}
	r.ID, r.Kind, r.World, r.Timeout = o.id, kind, o.world.String(), defaultOpTime
	o.hostHasIt = true
	if err := h.StartOp(r); err != nil {
		in.logScript(kind + ": " + err.Error())
		o.hostHasIt = false
		in.endOp(o, "error", Str(""))
	}
	return handle
}

func count(a []Value, least, most int) error {
	if len(a) < least || most >= 0 && len(a) > most {
		return fmt.Errorf("found %d arguments", len(a))
	}
	return nil
}

func (in *Interp) opSleep(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, 1); err != nil {
		return Value{}, err
	}
	d, ok := delayOption(a[0].String())
	if !ok || d < 0 {
		return Value{}, errors.New("not a number of seconds")
	}
	o, ok := in.newOp(c, "sleep", 0, in.Policy.Check(c.f.who, "timer"))
	if ok {
		o.wake = in.Now().Add(d)
	}
	return Str(fmt.Sprintf("op:%d", o.id)), nil
}

func (in *Interp) opCapture(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, 2); err != nil {
		return Value{}, err
	}
	var commands []string
	if a[0].isData() {
		a[0].obj().Read().All(func(_ int, e *entry) bool {
			commands = append(commands, e.Val.String())
			return true
		})
	} else {
		commands = strings.Split(a[0].String(), "\n")
	}
	refusal := in.Policy.CheckAll(c.f.who, "send", "lines")
	return in.hostOp(c, "capture", refusal, OpRequest{Commands: commands, Options: arg(a, 1)}), nil
}

func (in *Interp) netAllowed(who *perm.Principal, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("not an http address: %s", raw)
	}
	return in.Policy.Check(who, "net:"+strings.ToLower(u.Hostname()))
}

func (in *Interp) opHTTP(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, 2); err != nil {
		return Value{}, err
	}
	address, who := a[0].String(), c.f.who.Stored()
	return in.hostOp(c, "http", in.netAllowed(who, address), OpRequest{URL: address, Options: arg(a, 1),
		Allow: func(to string) error { return in.netAllowed(who, to) }}), nil
}

// op_call([lang,] "module#name", args...) calls an export (PROP-50, -51).
// Without a language every registered one is asked for the export.
func (in *Interp) opCall(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, -1); err != nil {
		return Value{}, err
	}
	language, target, args, err := in.exportTarget(c, a)
	if errors.Is(err, errNoExport) {
		return in.failedOp(c, "call", err), nil
	} else if err != nil {
		return Value{}, err
	}
	return in.guestOp(c, "call", func() *InteropOp { return in.StartCall(c.f.who, language, target, args) }), nil
}

// exportTarget reads "module#name", args... or language, "module#name",
// args.... Without a language it is the first runtime that has the export and
// that the caller may use.
func (in *Interp) exportTarget(c *Call, a []Value) (language, target string, args []Value, err error) {
	target, args = a[0].String(), a[1:]
	if !strings.Contains(target, "#") {
		if len(args) == 0 {
			return "", target, nil, fmt.Errorf("not a module#name: %s", target)
		}
		language, target, args = target, args[0].String(), args[1:]
	}
	module, name, err := splitTarget(target)
	if err != nil || language != "" {
		return language, target, args, err
	}
	for _, l := range slices.Sorted(maps.Keys(in.interop.runtimes)) {
		if _, ok := in.interop.runtimes[l].Export(module, name); ok && in.Policy.Check(c.f.who, "script."+l) == nil {
			return l, target, args, nil
		}
	}
	return "", target, nil, fmt.Errorf("%w %s", errNoExport, target)
}

var errNoExport = errors.New("no export")

// op_eval(lang, code) runs a piece of code of another language.
func (in *Interp) opEval(c *Call, a []Value) (Value, error) {
	if err := count(a, 2, 2); err != nil {
		return Value{}, err
	}
	return in.guestOp(c, "eval", func() *InteropOp { return in.StartEval(c.f.who, a[0].String(), a[1].String()) }), nil
}

// reasonFor is the result reason of an interop error.
func reasonFor(err error) string {
	if kind, _ := catchable(err); kind == "permission" {
		return "refused"
	}
	return "error"
}

func handleOf(o *operation) Value { return Str(fmt.Sprintf("op:%d", o.id)) }

func (in *Interp) failedOp(c *Call, kind string, err error) Value {
	o, ok := in.newOp(c, kind, 0, nil)
	if ok {
		in.logScript(kind + ": " + err.Error())
		in.endOp(o, reasonFor(err), Str(err.Error()))
	}
	return handleOf(o)
}

// guestOp is an operation on an InteropOp. The result of a failed one is the
// error's text.
func (in *Interp) guestOp(c *Call, kind string, start func() *InteropOp) Value {
	o, ok := in.newOp(c, kind, defaultOpTime, nil)
	if !ok {
		return handleOf(o)
	}
	finish := func(v Value, err error) {
		o.cancel = nil
		if err != nil {
			in.logScript(kind + ": " + err.Error())
			in.endOp(o, reasonFor(err), Str(err.Error()))
			return
		}
		in.endOp(o, "", v)
	}
	op := start()
	if !op.Done {
		o.cancel = op.Cancel
	}
	op.Then(finish)
	return handleOf(o)
}

func (in *Interp) opCancel(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, 1); err != nil {
		return Value{}, err
	}
	var n int
	if _, err := fmt.Sscanf(a[0].String(), "op:%d", &n); err != nil || in.async == nil {
		return Int(0), nil
	}
	o := in.async.ops[n]
	if o == nil || o.done || !may(c.f.who, o.who) {
		return Int(0), nil
	}
	in.endOp(o, "cancelled", Str(""))
	return Int(1), nil
}

// callback is the shorthand forms: /async of an operation just started.
func (in *Interp) callback(c *Call, handle Value, macro string) (Value, error) {
	t := in.newTask(c.f.who)
	t.callback = macro
	if in.waitingCount(t.who) >= maxPending {
		return Value{}, errors.New("too many waiting scripts")
	}
	if err := in.admit("callbacks", t.at); err != nil {
		return Value{}, err
	}
	if err := in.jailAdmit("callbacks", t.who); err != nil {
		return Value{}, err
	}
	o, err := in.claim(handle.String(), t, -1)
	if err != nil {
		return Value{}, err
	}
	in.addTask(t)
	if o.done {
		in.async.makeReady(t)
	}
	return Int(1), nil
}

// capture(commands, macro[, options]) (PROP-43).
func (in *Interp) capture(c *Call, a []Value) (Value, error) {
	if err := count(a, 2, 3); err != nil {
		return Value{}, err
	}
	h, err := in.opCapture(c, append([]Value{a[0]}, a[2:]...))
	if err != nil {
		return Value{}, err
	}
	return in.callback(c, h, a[1].String())
}

// export_call_async(target, macro, args...) (PROP-51).
func (in *Interp) exportCallAsync(c *Call, a []Value) (Value, error) {
	if err := count(a, 2, -1); err != nil {
		return Value{}, err
	}
	h, err := in.opCall(c, append([]Value{a[0]}, a[2:]...))
	if err != nil {
		return Value{}, err
	}
	return in.callback(c, h, a[1].String())
}

// waitOptions reads "-t<seconds>" and "-d".
func waitOptions(args string, w *waitFrame) (rest string, err error) {
	rest = strings.TrimLeft(args, " \t")
	w.limit = -1
	for strings.HasPrefix(rest, "-") {
		word := rest
		rest = ""
		if i := strings.IndexAny(word, " \t"); i >= 0 {
			word, rest = word[:i], strings.TrimLeft(word[i:], " \t")
		}
		switch {
		case word == "--":
			return rest, nil
		case word == "-d":
			w.onDisconnect = true
		case word == "-o" && !w.await:
			w.ordered = true
		case strings.HasPrefix(word, "-t"):
			d, ok := delayOption(word[2:])
			if !ok || d < 0 {
				return "", errors.New("invalid time")
			}
			w.limit = d
		default:
			return "", errors.New("invalid option")
		}
	}
	return rest, nil
}

// assignTarget splits "name := expression".
func assignTarget(s string) (name, expression string) {
	i := 0
	for i < len(s) && isIdent(s[i]) {
		i++
	}
	if rest, ok := strings.CutPrefix(strings.TrimLeft(s[i:], " \t"), ":="); ok && validName(s[:i]) {
		return s[:i], rest
	}
	return "", s
}

// await is /await [-t<seconds>] [-d] [name :=] expression.
func (in *Interp) await(c *Call) Value {
	w := &waitFrame{await: true}
	rest, err := waitOptions(c.Args, w)
	if err != nil {
		return c.report("%s", err)
	}
	if _, no := in.cannotWait(); no || c.ret == rValue {
		return c.fail("await: cannot wait here")
	}
	w.name, rest = assignTarget(rest)
	if strings.TrimSpace(rest) == "" {
		return c.report("missing expression")
	}
	return in.startWait(c, w, rest)
}

// async is /async [-t<seconds>] [-d] macro expression.
func (in *Interp) asyncCommand(c *Call) Value {
	w := &waitFrame{}
	rest, err := waitOptions(c.Args, w)
	if err != nil {
		return c.report("%s", err)
	}
	macro, expression := rest, ""
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		macro, expression = rest[:i], strings.TrimLeft(rest[i:], " \t")
	}
	if macro == "" || expression == "" {
		return c.report("usage: /async macro expression")
	}
	w.name = macro
	return in.startWait(c, w, expression)
}

func (in *Interp) registerAsync() {
	in.command0("throw", in.throwCommand)
	in.command0("await", in.await)
	in.command0("async", in.asyncCommand)
	in.dataFn("op_sleep", 0, -1, in.opSleep)
	in.dataFn("op_capture", 0, -1, in.opCapture)
	in.dataFn("op_http", 0, -1, in.opHTTP)
	in.dataFn("op_call", 0, -1, in.opCall)
	in.registerTranslate()
	in.dataFn("op_eval", 0, -1, in.opEval)
	in.dataFn("op_cancel", 0, -1, in.opCancel)
	in.dataFn("capture", 0, -1, in.capture)
	in.dataFn("export_call_async", 0, -1, in.exportCallAsync)
}
