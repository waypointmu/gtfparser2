package lang

// Variables, loading, system and restriction commands
// (core/13-language-process.md, core/15-system-status-limits.md).

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// globals are the set globals a pattern matches, sorted, that who may read.
func (in *Interp) listvar(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	names, values, onlyGlobal, onlyExported := false, false, false, false
	style := MatchGlob
	if in.vMatching.isSet {
		style = MatchStyle(in.vMatching.global.n)
	}
	for strings.HasPrefix(args, "-") {
		word, rest, err := cutOption(args, "m")
		if err != nil {
			return in.reportOption("LISTVAR", err)
		}
		args = strings.TrimLeft(rest, " \t")
		if word == "-" || word == "--" {
			break
		}
		for i := 1; i < len(word); i++ {
			switch word[i] {
			case 's':
				names = true
			case 'v':
				values = true
			case 'g':
				onlyGlobal = true
			case 'x':
				onlyExported = true
			case 'm':
				st, ok := in.matchStyle(word[i+1:])
				if !ok {
					in.reportIn("LISTVAR -m", `Invalid -m value "%s".  Valid values are: simple (0), glob (1), regexp (2), substr (3)`, word[i+1:])
					return Int(0)
				}
				style, i = st, len(word)
			default:
				return c.err("invalid option %c", word[i])
			}
		}
	}
	name, value, _ := strings.Cut(args, " ")
	var matchName, matchValue Matcher
	for _, p := range []struct {
		source string
		to     *Matcher
	}{{name, &matchName}, {strings.TrimSpace(value), &matchValue}} {
		if p.source == "" {
			continue
		}
		m, err := in.matcher(style, p.source)
		if err != nil {
			return c.err("%s", err)
		}
		*p.to = m
	}
	n := 0
	for _, name := range in.VarNames() {
		cell := in.vars[name]
		if matchName != nil {
			if _, ok := matchName.Match(name); !ok {
				continue
			}
		}
		if onlyGlobal && cell.export || onlyExported && !cell.export {
			continue
		}
		if (cell.hidden != 0 || c.f.who.Jailed()) && !in.mayReadOwn(c.f.who, cell) {
			continue
		}
		text := ""
		if matchValue != nil || !names {
			text = cell.global.String()
		}
		if matchValue != nil {
			if _, ok := matchValue.Match(text); !ok {
				continue
			}
		}
		switch {
		case names:
			c.Out(name)
		case values:
			c.Out(text)
		case cell.export:
			c.Out("/setenv " + name + "=" + text)
		default:
			c.Out("/set " + name + "=" + text)
		}
		n++
	}
	return Int(int64(n))
}

func (in *Interp) export(c *Call) Value {
	name := strings.TrimSpace(c.Args)
	// In a jail, /export shares a macro with the loader (JAIL-08).
	if j := c.f.who.Jail(); j != nil {
		if m := in.lookup(in.cmds[strings.ToLower(name)], c.f.who); m != nil && m.Principal.Jail() == j {
			m.shared = true
			return Int(1)
		}
	}
	// The environment reaches programs higher lanes start (CAP-22).
	if c.f.who.Restricted() {
		if err := in.Policy.Check(c.f.who, "process"); err != nil {
			return c.err("%s", err)
		}
	}
	cell := in.lookupVar(name)
	if cell == nil || !cell.isSet || !in.mayReadOwn(c.f.who, cell) {
		if c.ret == rValue {
			c.In.reportIn("", "%s not defined.", name)
			return Int(0)
		}
		return c.err("%s not defined.", name)
	}
	if cell.owner != nil {
		if err := in.Policy.CheckExport(c.f.who, cell.owner, name); err != nil {
			return c.err("%s", err)
		}
	}
	cell.export = true
	return Int(1)
}

// Exported returns the exported globals as "NAME=value", for programs a host
// starts (VARC-05).
func (in *Interp) Exported() []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(in.vars)) {
		if c := in.vars[name]; c.isSet && c.export {
			out = append(out, name+"="+c.global.String())
		}
	}
	return out
}

// require is /require [-q] file: a load that /loaded may cut short.
func (in *Interp) require(load func(*Call) Value) func(*Call) Value {
	return func(c *Call) Value {
		v := load(c)
		if c.deferred {
			if in.ext.required == nil {
				in.ext.required = map[*loading]bool{}
			}
			in.ext.required[in.ex.top().load] = true
			in.ownUnit(in.ex.top().load.src.Name)
		}
		return v
	}
}

func (in *Interp) loadedToken(c *Call) Value {
	token := strings.TrimSpace(c.Args)
	if !in.recordLoaded(token, c.f.who) {
		in.noteToken(token)
		return Int(1)
	}
	for i := len(in.ex.frames) - 1; i >= in.floor; i-- {
		if l := in.ex.frames[i].load; l != nil {
			if in.ext.required[l] {
				c.done = true
				in.stopLoad()
			}
			break
		}
	}
	return Int(1)
}

// inDir puts a relative name under the /lcd directory.
func (in *Interp) inDir(p string) string {
	if in.ext.dir == "" && in.WorkDir == "" || p == "" || filepath.IsAbs(p) || p[0] == '~' {
		return p
	}
	return filepath.Join(in.cwd(), p)
}

func (in *Interp) lcd(c *Call) Value {
	dir := in.expandHome(strings.TrimSpace(c.Args))
	if dir == "" {
		c.Out("% Current directory is " + in.cwd())
		return Int(1)
	}
	if in.restricted(c.f.who, 2) {
		return c.err("%s", errRestricted)
	}
	if err := in.changeDir(c.f.who, dir); err != nil {
		return c.err("%s", err)
	}
	return Int(1)
}

// changeDir makes dir the /lcd directory, if who may read it and it is one.
func (in *Interp) changeDir(who *perm.Principal, dir string) error {
	abs := in.abs(in.inDir(dir))
	real, err := in.rewrite(abs)
	if err != nil {
		return errors.New(loadError(dir, err))
	}
	if err := in.Policy.Check(who, "fs:read:"+real); err != nil {
		return err
	}
	check := errUnsupported
	switch h := in.FS.(type) {
	case vfs.FS:
		var st vfs.Info
		if st, check = h.Stat(in.fileKey(real)); check == nil && !st.Dir {
			check = errors.New("Not a directory")
		}
	case DirFS:
		check = h.CheckDir(real)
	}
	if check != nil {
		return errors.New(loadError(dir, check))
	}
	in.ext.dir = abs
	return nil
}

// shell runs a command through the host, with the /lcd directory and the
// exported variables if it takes them.
func (in *Interp) shell(command string) ([]string, int, error) {
	defer func() { in.dirs = nil }() // it may have changed links
	if h, ok := in.Host.(ShellContextHost); ok {
		return h.ShellIn(command, in.ext.dir, in.Exported())
	}
	if h, ok := in.Host.(ShellHost); ok {
		return h.Shell(command)
	}
	return nil, 0, errUnsupported
}

func (in *Interp) sh(c *Call) Value {
	if in.restricted(c.f.who, 1) {
		return c.err("%s", errRestricted)
	}
	if err := in.Policy.Check(c.f.who, "process"); err != nil {
		return c.err("%s", err)
	}
	command := strings.TrimSpace(c.Args)
	// -q: without the message and the SHELL hook.
	quiet := false
	if rest, ok := strings.CutPrefix(command, "-q"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
		command, quiet = strings.TrimSpace(rest), true
	}
	if command == "" {
		return c.err("%s", errUnsupported)
	}
	// SHELL: a shell command is about to run. A gag hides the message only.
	if !quiet {
		in.raise(evSHELL, "command "+command, func() { c.Out("% Executing command: " + command) })
	}
	lines, status, err := in.shell(command)
	if err != nil {
		c.err("%s", err)
		return Int(-1)
	}
	for _, l := range lines {
		c.Out(l)
	}
	return Int(int64(status))
}

// client asks the application to act; without it the answer is 0.
func (in *Interp) client(action string, silent bool) func(*Call) Value {
	return func(c *Call) Value {
		h, ok := in.Host.(ClientHost)
		if !ok {
			if !silent {
				c.err("%s", errUnsupported)
			}
			return Int(0)
		}
		if err := h.Client(action, strings.TrimSpace(c.Args)); err != nil {
			if silent && errors.Is(err, errUnsupported) && !in.strict() {
				return Int(0)
			}
			return c.err("%s", err)
		}
		return Int(1)
	}
}

func (in *Interp) beep(c *Call) Value {
	on := in.varCell("beep")
	n := 3
	switch a := strings.TrimSpace(c.Args); {
	case strings.EqualFold(a, "on") || strings.EqualFold(a, "off"):
		return Bool(in.setting(c, on, strings.ToLower(a)))
	case a != "":
		n = int(parseNumber(a).n)
	}
	if n < 0 {
		return Int(0)
	}
	if !in.enumOn(on) {
		return Int(1)
	}
	h, ok := in.Host.(Beller)
	for range min(n, 10) {
		if !ok || !h.Bell() {
			c.err("%s", errUnsupported)
			break
		}
	}
	return Int(1)
}

func (in *Interp) localecho(c *Call) Value {
	switch a := strings.ToLower(strings.TrimSpace(c.Args)); a {
	case "":
		return Bool(!in.ext.echoOff && (in.ctx == nil || !in.ctx.secret))
	case "on", "off":
		if err := in.Policy.Check(c.f.who, "send"); err != nil {
			return c.err("%s", err)
		}
		h, ok := in.Host.(ClientHost)
		if !ok {
			return c.err("%s", errUnsupported)
		}
		if err := h.Client("localecho", a); err != nil {
			return c.err("%s", err)
		}
		if in.ctx != nil {
			in.ctx.secret = a == "off" // this world's session only
		} else {
			in.ext.echoOff = a == "off"
		}
		return Int(1)
	}
	return c.err("invalid argument")
}

// watch is /watchdog and /watchname: [on|off|n m].
func (in *Interp) watch(which int, name string) func(*Call) Value {
	return func(c *Call) Value {
		s, on := &in.ext.watch[which], in.varCell(name)
		words := strings.Fields(c.Args)
		switch {
		case len(words) == 0:
		case len(words) == 1 && (strings.EqualFold(words[0], "on") || strings.EqualFold(words[0], "off")):
			if !in.setting(c, on, strings.ToLower(words[0])) {
				return Int(0)
			}
		default:
			var n, m int
			var errN, errM error = errRestricted, errRestricted
			if len(words) == 2 {
				n, errN = strconv.Atoi(words[0])
				m, errM = strconv.Atoi(words[1])
			}
			if errN != nil || errM != nil || n <= 0 || m < n {
				in.reportIn(strings.ToUpper(name), "invalid or missing numeric argument")
				return Int(0)
			}
			if !in.setting(c, on, "on") {
				return Int(0)
			}
			*s = watchSetting{n, m}
		}
		if which == 1 && len(words) > 0 {
			in.watcher = c.f.who.Stored()
		}
		if !in.enumOn(on) {
			c.Out("% " + name + " disabled.")
			return Int(1)
		}
		c.Out("% " + name + " enabled, searching for " + strconv.Itoa(s.n) + " out of " + strconv.Itoa(s.m) + " lines")
		return Int(1)
	}
}

var restrictNames = []string{"none", "shell", "file", "world"}

// restrict is /restrict [level]. The level only rises. Code of a named origin
// raises that origin's level and nobody else's (RES-03); other code raises it
// for all code under the engine's policy.
func (in *Interp) restrict(c *Call) Value {
	a := strings.TrimSpace(c.Args)
	now := in.Policy.Restriction(c.f.who)
	if a == "" {
		c.Out("% restriction level: " + restrictNames[now])
		return Int(int64(now))
	}
	level := wordIndex(restrictNames, a)
	if n, err := strconv.Atoi(a); level < 0 && err == nil && n >= 0 && n < len(restrictNames) {
		level = n
	}
	switch {
	case level < 0:
		return c.err("Invalid /restrict value %q.  Valid values are: none (0), shell (1), file (2), world (3)", a)
	case level < now:
		in.reportIn("", "Restriction level can not be lowered.")
		return Int(0)
	}
	// Without an origin it holds for all code, so code below user may not
	// raise it.
	if !c.f.who.HasOrigin() && c.f.who.Restricted() && level > now {
		if err := in.Policy.Check(c.f.who, "client.control"); err != nil {
			return c.err("%s", err)
		}
	}
	in.Policy.RestrictAs(c.f.who, level)
	return Int(int64(level))
}

func (in *Interp) registerVarOps() {
	in.command0("listvar", in.listvar)
	in.command0("export", in.export)
	load := in.cmdCell("load").builtin.fn
	guarded := func(c *Call) Value {
		if in.restricted(c.f.who, 2) {
			return c.err("%s", errRestricted)
		}
		return load(c)
	}
	in.command0("load", guarded)
	in.command0("require", in.require(guarded))
	in.command0("loaded", in.loadedToken)
}

func (in *Interp) registerClientOps() {
	in.gatedCommand("quit", in.client("quit", false), "client.control")
	in.gatedCommand("suspend", in.client("suspend", true), "client.control")
	in.gatedCommand("reboot", in.client("reboot", true), "client.control")
	in.gatedCommand("core", in.client("core", true), "client.control")
	in.command0("help", in.client("help", true))
	in.command0("color_on", in.colorCommand(true))
	in.command0("color_off", in.colorCommand(false))
	in.command0("restrict", in.restrict)
	in.gatedCommand("lcd", in.lcd)
	in.command0("sh", in.sh)
	in.gatedCommand("beep", in.beep, "notify")
	in.command0("localecho", in.localecho)
	in.command0("watchdog", in.watch(0, "watchdog"))
	in.command0("watchname", in.watch(1, "watchname"))
}
