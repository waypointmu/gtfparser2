package lang

// /lane, /deny, /allow, /protect, /lockset and /grant. A macro of one of these
// names wins, as over any command; system and admin code always reaches these.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func words(s string) (out []string) {
	for s = strings.TrimLeft(s, " \t"); s != ""; {
		var w string
		w, s = optionWord(s)
		out = append(out, w)
	}
	return out
}

// refused reports an error of the policy under the command's name.
func (in *Interp) refused(c *Call, err error) Value {
	if err != nil {
		return c.err("%s", err)
	}
	return Int(1)
}

func (in *Interp) laneCommand(c *Call) Value {
	pol, who := in.Policy, c.f.who
	a := words(c.Args)
	if len(a) == 0 {
		for _, l := range pol.Lanes() {
			line := "% " + l.Name + " rank " + strconv.Itoa(l.Rank)
			for _, g := range l.Globs {
				line += " -p'" + g + "'"
			}
			if len(l.Sources) > 0 {
				s := make([]string, len(l.Sources))
				for i, ch := range l.Sources {
					s[i] = ch.String()
				}
				line += " -source=" + strings.Join(s, ",")
			}
			c.Out(line)
		}
		for _, s := range pol.Skipped() {
			c.Out("% skipped " + s.Path + ": " + s.Reason)
		}
		return Int(1)
	}
	switch {
	case a[0] == "-seal" && len(a) == 1:
		return in.refused(c, pol.Seal(who))
	case a[0] == "-c" && len(a) == 2:
		rank, rules, ok := pol.DescribeRules(a[1])
		if !ok {
			return c.err("no lane %q", a[1])
		}
		c.Out("% lane " + a[1] + " rank " + strconv.Itoa(rank))
		if rank < perm.RankUser {
			c.Out("% holds nothing that no rule allows")
		}
		for _, r := range rules {
			c.Out("% " + r)
		}
		return Int(1)
	case a[0] == "-w" && len(a) == 2:
		return in.laneWhich(c, a[1])
	}
	spec := perm.LaneSpec{Rank: -1}
	for _, w := range a {
		switch {
		case strings.HasPrefix(w, "-r"):
			n, err := strconv.Atoi(w[2:])
			if err != nil {
				return c.err("invalid rank")
			}
			spec.Rank = n
		case strings.HasPrefix(w, "-p"):
			spec.Globs = append(spec.Globs, w[2:])
		case strings.HasPrefix(w, "-source="):
			for _, s := range strings.Split(w[len("-source="):], ",") {
				ch, ok := perm.ParseChannel(s)
				if !ok {
					return c.err("unknown source %q", s)
				}
				spec.Sources = append(spec.Sources, ch)
			}
		case strings.HasPrefix(w, "-") || spec.Name != "":
			return c.err("invalid argument %q", w)
		default:
			spec.Name = w
		}
	}
	if spec.Name == "" || spec.Rank < 0 {
		return c.err("usage: /lane -r<rank> [-p'<glob>'] [-source=a,b] name")
	}
	return in.refused(c, pol.Define(who, spec))
}

// laneWhich is /lane -w name (LANE-71).
func (in *Interp) laneWhich(c *Call, name string) Value {
	pol, who := in.Policy, c.f.who
	found := false
	describe := func(what string, owner *perm.Principal, at SiteID, def perm.Def, extra string) {
		found = true
		line := "% " + what + " " + name + ": lane " + pol.SelfLane(owner)
		if at != 0 {
			line += ", from " + in.Location(at).String()
		}
		if j := owner.Jail(); j != nil {
			line += ", jailed to " + j.World
		}
		// What it is against the lanes below its owner.
		for _, r := range []int{perm.RankUntrusted, perm.RankUser, perm.RankUser + 1} {
			if lv, by := pol.Level(r, def); lv != perm.Open && r < max(owner.SelfRank(), who.SelfRank()+1) {
				line += ", " + lv.String() + " by " + by + " against rank " + strconv.Itoa(r)
				break
			}
		}
		c.Out(line + extra)
	}
	if m := in.lookup(in.cmds[strings.ToLower(name)], who); m != nil && in.sees(who, m) {
		extra := ""
		if m.lib != "" {
			extra += ", library " + m.lib
		}
		if m.exported {
			extra += ", exported"
		}
		describe("macro", m.Principal, m.Site, m.def(), extra)
	}
	if v := in.lookupVar(name); v != nil && v.isSet && in.mayReadOwn(who, v) {
		owner := v.owner
		if owner == nil {
			owner = pol.Enter(perm.Source{Channel: perm.Builtin})
		}
		describe("variable", owner, v.def, perm.Def{Name: name, Lib: v.lib}, "")
	}
	if !found {
		return c.err("nothing named %s", name)
	}
	return Int(1)
}

func (in *Interp) ruleCommand(deny bool) func(*Call) Value {
	return func(c *Call) Value {
		a := words(c.Args)
		if deny && len(a) > 2 && a[1] == "-c" {
			return in.refused(c, in.Policy.DenyCommand(c.f.who, a[0], a[2:]...))
		}
		if len(a) < 2 {
			return c.err("usage: /%s lane permission...", c.Name)
		}
		if deny {
			return in.refused(c, in.Policy.Deny(c.f.who, a[0], a[1:]...))
		}
		return in.refused(c, in.Policy.Allow(c.f.who, a[0], a[1:]...))
	}
}

// protect is /protect [-l level[:lane]] [-core] [-lib name] [-export] [name...].
func (in *Interp) protect(c *Call) Value {
	who := c.f.who
	if who.Rank() < perm.RankUser || who.Jailed() {
		return c.err("permission denied: %s may not protect names", who.CallerLane())
	}
	a := words(c.Args)
	var t perm.Target
	level, lane, hasLevel, export := perm.Open, "", false, false
	i := 0
	for ; i < len(a) && strings.HasPrefix(a[i], "-"); i++ {
		switch a[i] {
		case "-l":
			i++
			ok := false
			if i < len(a) {
				level, lane, ok = perm.ParseLevel(a[i])
			}
			if !ok {
				return c.err("-l needs open, hook, lock or private[:lane]")
			}
			hasLevel = true
		case "-core":
			t.Core = true
		case "-lib":
			if i++; i >= len(a) {
				return c.err("-lib needs a name")
			}
			t.Lib = a[i]
		case "-export":
			export = true
		default:
			return c.err("invalid option %s", a[i])
		}
	}
	names := a[i:]
	if export {
		if len(names) == 0 {
			return c.err("-export needs a name")
		}
		for _, n := range names {
			m := in.lookup(in.cmds[strings.ToLower(n)], who)
			if m == nil {
				return c.err("macro %s does not exist", n)
			}
			if err := in.Policy.CheckExport(who, m.Principal, n); err != nil {
				return c.err("%s", err)
			}
			m.exported = true
		}
	}
	if !hasLevel {
		if export {
			return Int(1)
		}
		return c.err("usage: /protect -l level[:lane] [-core] [-lib name] [-export] [name...]")
	}
	if len(names) == 0 {
		names = []string{""}
	}
	for _, n := range names {
		t.Name, t.OwnerRank = n, 0
		if m := in.Macro(n); m != nil {
			t.OwnerRank = m.Principal.SelfRank()
		}
		if v := in.vars[n]; v != nil && v.isSet && v.owner != nil {
			t.OwnerRank = max(t.OwnerRank, v.owner.SelfRank())
		}
		if err := in.Policy.Protect(who, level, lane, t); err != nil {
			return c.err("%s", err)
		}
	}
	in.protectionChanged(who)
	return Int(1)
}

// protectionChanged hides private variables and drops what lower lanes had
// defined under names that are now locked (LANE-58).
func (in *Interp) protectionChanged(who *perm.Principal) {
	in.ApplyProtections()
	rank := who.Rank()
	for _, m := range in.Macros() {
		r := m.Principal.SelfRank()
		if r >= rank || m.Name == "" || m.Principal.Jail() != nil {
			continue
		}
		c := in.cmds[strings.ToLower(m.Name)]
		d := perm.Def{Name: m.Name, Lib: m.lib, Core: c != nil && c.builtin != nil}
		if lv, by := in.Policy.Level(r, d); lv >= perm.Lock {
			in.remove(m)
			in.reportIn("PROTECT", "warning: macro %s of a lower lane removed: the name is protected by %s", m.Name, by)
		}
	}
}

// lockset is /lockset [-tighten] name=value (LANE-55).
func (in *Interp) lockset(c *Call) Value {
	args, tighten := strings.TrimLeft(c.Args, " \t"), false
	if rest, ok := strings.CutPrefix(args, "-tighten "); ok {
		args, tighten = strings.TrimLeft(rest, " \t"), true
	}
	if who := c.f.who; who.Rank() < perm.RankUser || who.Jailed() {
		return c.err("permission denied: %s may not lock settings", who.CallerLane())
	}
	name, value, _, _ := assignment(args)
	if !validName(name) {
		return c.err("illegal variable name: %s", name)
	}
	cell := in.varCell(name)
	// The value first: a refused one must not leave a lock behind.
	if cell.special != nil {
		if _, err := cell.special.check(Str(value)); err != nil {
			return c.err("%s", err)
		}
	}
	if err := in.permit(c.f.who, cell, &Value{kind: KString, s: value}); err != nil {
		return c.err("%s", err)
	}
	if err := in.Policy.Lockset(c.f.who, name, tighten); err != nil {
		return c.err("%s", err)
	}
	return Bool(in.setting(c, cell, value))
}

// grant is /grant [-d] [-w world] script permission... (GRANT-01). Only the
// player or a system or admin file answers for the player.
func (in *Interp) grant(c *Call) Value {
	who := c.f.who
	a := words(c.Args)
	allow, world := true, ""
	i := 0
	for ; i < len(a) && strings.HasPrefix(a[i], "-"); i++ {
		switch {
		case a[i] == "-d":
			allow = false
		case strings.HasPrefix(a[i], "-w"):
			if world = a[i][2:]; world == "" {
				world = in.Here()
			}
		default:
			return c.err("invalid option %s", a[i])
		}
	}
	if len(a)-i < 2 {
		return c.err("usage: /grant [-d] [-w<world>] script permission...")
	}
	if who.Restricted() || who.Rank() < perm.RankUser || !who.Declares() && !who.UseTyped() {
		return c.err("permission denied: only the player may grant permissions")
	}
	store, ok := in.Policy.Gate.(perm.Granter)
	if !ok {
		return c.err("%s", errUnsupported)
	}
	script, caps := a[i], a[i+1:]
	var keys []perm.GrantKey
	for _, u := range in.units {
		if u.Origin == script && (world == "" || u.World == world) {
			keys = append(keys, perm.GrantKey{Origin: u.Origin, Hash: u.Hash, World: u.World})
		}
	}
	if len(keys) == 0 {
		return c.err("no script %s is loaded", script)
	}
	if allow {
		for _, capName := range caps {
			if err := in.Policy.Check(who, capName); err != nil {
				return c.err("%s", err)
			}
		}
	}
	for _, k := range keys {
		for _, capName := range caps {
			store.Grant(k, capName, allow)
			for _, j := range in.jails {
				if allow {
					in.Policy.Extend(j, k, capName)
				}
			}
		}
	}
	return Int(1)
}

func (in *Interp) registerLanes() {
	in.command0("lane", in.laneCommand)
	in.command0("deny", in.ruleCommand(true))
	in.command0("allow", in.ruleCommand(false))
	in.command0("protect", in.protect)
	in.command0("lockset", in.lockset)
	in.command0("grant", in.grant)
	in.registerLaneLoad()
	// Like the data functions, these give way to a macro of the name.
	in.dataFns = cloneFns(in.dataFns)
	in.dataFns["caller_lane"] = &Function{Name: "caller_lane", Fn: func(c *Call, _ []Value) (Value, error) {
		return Str(c.f.who.CallerLane()), nil
	}}
	// typed() is 1 in what a person typed, and in what that runs; 0 in
	// triggers, hooks, timers and host calls. An exported command called from
	// a lower lane asks about its caller instead: was that the typed line
	// itself (LANE-40).
	in.dataFns["typed"] = &Function{Name: "typed", Fn: func(c *Call, _ []Value) (Value, error) {
		who := c.f.who
		return Bool(c.In.typedRun() && (who.CallerLane() == "" || who.IsTyped())), nil
	}}
}

func cloneFns(m map[string]*Function) map[string]*Function {
	out := map[string]*Function{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// sortedUnits keeps one entry per script identity.
func (in *Interp) noteUnit(u *perm.Unit) {
	if !slices.ContainsFunc(in.units, func(x *perm.Unit) bool { return *x == *u }) {
		in.units = append(in.units, u)
	}
}
