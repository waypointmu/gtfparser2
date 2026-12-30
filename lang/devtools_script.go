package lang

// Script-side controls of the developer tools.

import (
	"strconv"
	"strings"
)

// macroIDs reads what macro_delete and macro_enable take: an id, or a set or
// list of ids, or a macro's name.
func (in *Interp) macroIDs(v Value) []int {
	var ids []int
	switch v.kind {
	case KList:
		v.obj().Read().All(func(_ int, e *entry) bool {
			ids = append(ids, int(e.Val.Int()))
			return true
		})
	case KSet:
		v.obj().Read().All(func(_ int, e *entry) bool {
			n, _ := strconv.Atoi(e.Key)
			ids = append(ids, n)
			return true
		})
	default:
		s := v.String()
		if n, err := strconv.Atoi(s); err == nil {
			ids = []int{n}
		} else if m := in.Macro(strings.TrimPrefix(s, "/")); m != nil {
			ids = []int{m.Num}
		}
	}
	return ids
}

// macro_enable(macro, on) disables (on 0) or enables macros without removing
// them: their triggers, hooks and keys do not run them (DBG-22). The macro is
// a name, or an id of macro_query or a list of them. It returns how many the
// caller may change.
func (in *Interp) macroEnable(c *Call, a []Value) (Value, error) {
	who := c.f.who
	if err := in.Policy.Check(who, "define"); err != nil {
		in.reportIn("macro_enable", "%s", err)
		return Int(0), nil
	}
	n := 0
	for _, id := range in.macroIDs(a[0]) {
		if m := in.numbered[id]; m != nil && in.sees(who, m) && in.Policy.CheckModify(who, m.def()) == nil {
			in.SetEnabled(id, a[1].Bool())
			n++
		}
	}
	return Int(int64(n)), nil
}

// export_call(target, args...) calls a named export of a running module and
// gives its result (PROP-50). The target is "module#name", or a language and
// then that. An export whose result must be waited for is an error (PROP-51).
func (in *Interp) exportCall(c *Call, a []Value) (Value, error) {
	if err := count(a, 1, -1); err != nil {
		return Value{}, err
	}
	language, target, args, err := in.exportTarget(c, a)
	if err != nil {
		return Value{}, err
	}
	return in.now(in.interopCall(c.f.who, language, target, args))
}

func (in *Interp) registerDevtools() {
	in.dataFn("test_mode", 0, 0, func(*Call, []Value) (Value, error) { return Bool(in.testing != nil), nil })
	in.command0("script", in.scriptCommand)
	in.command0("profile", in.profileCommand)
	in.dataFn("profile_data", 0, 0, in.profileData)
	in.dataFn("macro_enable", 2, 2, in.macroEnable)
	in.dataFn("export_call", 0, -1, in.exportCall)
}
