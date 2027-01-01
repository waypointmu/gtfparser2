package lang

// Platform variables: the engine names them, the host fills them with
// SetPlatform, scripts read them and cannot write them. (%reader_announce, a
// preference, is not one of them: scripts write it.) And the older names a
// library gives variables and hook events.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Platform is what the application says about where it runs.
type Platform struct {
	Kind           string // "terminal", "desktop", "web" or "mobile"
	OS             string // "windows", "darwin", "linux", "js", ...
	Terminal       string
	Capabilities   []string // "dialogs", "charset_menu", ...
	Clipboard      string
	ScreenReader   bool
	ReaderAnnounce string
	// NoKeyboard says there is no keyboard to press keys on, as on a phone or
	// tablet without one. The zero value means there is a keyboard.
	NoKeyboard bool
	// OwnEditor says the application edits its own input line, as a web page
	// or a text field does: the library then binds no editing keys.
	OwnEditor bool
}

var platformNames = [...]string{
	"gtf_platform", "gtf_os", "gtf_terminal", "gtf_capabilities", "gtf_dialogs",
	"gtf_has_charset_menu", "gtf_clipboard", "gtf_reader", "gtf_keyboard", "gtf_own_editor",
}

// SetPlatform fills the platform variables. It may be called again when
// something changes; VARCHANGE hooks hear of it. A keyboard that comes or goes
// also raises KEYBOARD, with "attached" or "detached".
func (in *Interp) SetPlatform(p Platform) {
	caps := make([]Value, len(p.Capabilities))
	for i, c := range p.Capabilities {
		caps[i] = Str(c)
	}
	list, err := in.newList(caps)
	if err != nil {
		in.report("", "platform: %s", err)
		list, _ = in.newList(nil)
	}
	// Unset counts as a keyboard, as it does for scripts.
	kb := in.varCell("gtf_keyboard")
	had := !kb.isSet || kb.global.String() != "0"
	has := func(c string) Value { return Bool(slices.Contains(p.Capabilities, c)) }
	values := [len(platformNames)]Value{
		Str(p.Kind), Str(p.OS), Str(p.Terminal), list, has("dialogs"), has("charset_menu"),
		Str(p.Clipboard), Bool(p.ScreenReader),
		Bool(!p.NoKeyboard), Bool(p.OwnEditor),
	}
	for i, name := range platformNames {
		if err := in.setGlobal(nil, in.varCell(name), values[i], in.reg.builtin); err != nil {
			in.report("", "%s", err)
		}
	}
	// %reader_announce is the person's preference, not a fact of the
	// platform: the application gives its first value, and one set by a
	// script stays.
	if c := in.varCell("reader_announce"); !c.isSet || c.set == in.reg.builtin {
		if err := in.setGlobal(nil, c, Str(p.ReaderAnnounce), in.reg.builtin); err != nil {
			in.report("", "%s", err)
		}
	}
	if had == p.NoKeyboard {
		state := "attached"
		if p.NoKeyboard {
			state = "detached"
		}
		in.raise(evKEYBOARD, state, nil)
	}
}

func (in *Interp) registerPlatform() {
	for _, name := range platformNames {
		in.varCell(name).hostOnly = true
	}
	// var_alias(old, name) makes old another name of the variable name;
	// hook_alias(old, event) does the same for a hook event. A library uses
	// them so that scripts written for its earlier names go on working.
	in.dataFn("var_alias", 2, 2, func(c *Call, a []Value) (Value, error) {
		return Int(1), c.In.aliasVar(c.f.who, a[0].String(), a[1].String())
	})
	in.dataFn("hook_alias", 2, 2, func(c *Call, a []Value) (Value, error) {
		return Int(1), c.In.aliasEvent(c.f.who, a[0].String(), a[1].String())
	})
	// output_captured() is 1 while what this prints goes to $() or a pipe
	// and not to the screen (BOOT-31).
	in.dataFn("output_captured", 0, 0, func(c *Call, _ []Value) (Value, error) {
		_, screen := c.f.out.(screenSink)
		return Bool(!screen), nil
	})
}

// mayAlias: a name is shared by every lane, so code below user may not.
func mayAlias(who *perm.Principal) error {
	if who.Jailed() || who.SelfRank() < perm.RankUser {
		return fmt.Errorf("not allowed to give names")
	}
	return nil
}

// aliasVar makes old and name one variable: the same value, set, unset and
// read-only alike, and VARCHANGE hears of both. A value old already has moves
// to name if name has none and scripts may write it. Code compiled with old before this keeps the
// variable it had, so a library does this as it loads.
func (in *Interp) aliasVar(who *perm.Principal, old, name string) error {
	if err := mayAlias(who); err != nil {
		return err
	}
	if !validName(old) || !validName(name) {
		return fmt.Errorf("invalid variable name")
	}
	c, o := in.varCell(name), in.vars[old]
	// Neither name may be one that is kept from the caller, set yet or not
	// (LANE-52, LANE-53, LANE-55).
	for _, n := range [...]struct {
		name string
		cell *VarCell
	}{{old, o}, {name, c}} {
		if err := in.mayRename(who, n.name, n.cell); err != nil {
			return err
		}
	}
	switch {
	case o == c:
		return nil
	case o != nil && (o.hostOnly || o.special != nil || len(o.aliases) > 0):
		return fmt.Errorf("%s is already in use", old)
	case o != nil && o.isSet && !c.isSet && !c.hostOnly:
		if err := in.setGlobal(who, c, o.global, in.hostSite()); err != nil {
			return err
		}
	}
	in.vars[old] = c
	c.aliases = append(c.aliases, old)
	// A rule made before now on either name holds for both.
	c.hidden = max(c.hidden, in.hiddenBelow(c))
	return nil
}

// mayRename refuses a name, and the variable now under it if there is one,
// that a lock or protection keeps from who.
func (in *Interp) mayRename(who *perm.Principal, name string, c *VarCell) error {
	if c == nil {
		c = &VarCell{name: name}
	}
	var unused Value
	if err := in.permitName(who, c, name, &unused); err != nil {
		return err
	}
	for i := -1; i < len(c.aliases); i++ {
		n := c.name
		if i >= 0 {
			n = c.aliases[i]
		}
		if err := in.permitName(who, c, n, &unused); err != nil {
			return err
		}
	}
	return nil
}

// aliasEvent makes old another name of a hook event, in /def -h, /trigger -h,
// /purge -h and FireHook. Whether the host enabled it is asked of the event.
func (in *Interp) aliasEvent(who *perm.Principal, old, event string) error {
	if err := mayAlias(who); err != nil {
		return err
	}
	ev := eventIndex(event)
	if ev < 0 {
		return fmt.Errorf("unknown hook event %q", event)
	}
	if !validName(old) {
		return fmt.Errorf("invalid hook event %q", old)
	}
	if i := in.eventNamed(old); i >= 0 && i != ev {
		return fmt.Errorf("%s is already a hook event", old)
	}
	if in.eventAliases == nil {
		in.eventAliases = map[string]int{}
	}
	in.eventAliases[strings.ToUpper(old)] = ev
	return nil
}

// eventNamed is eventIndex, with the older names.
func (in *Interp) eventNamed(name string) int {
	if i := eventIndex(name); i >= 0 {
		return i
	}
	if i, ok := in.eventAliases[strings.ToUpper(name)]; ok {
		return i
	}
	return -1
}

// typedRun says that what runs now came of a line the person typed.
func (in *Interp) typedRun() bool {
	return in.source != nil && in.source.Typed && !in.automatic()
}
