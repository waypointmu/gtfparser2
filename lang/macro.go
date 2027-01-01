package lang

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// DefOption is one /def option as written. Triggers, hooks, binds and the
// rest (wave 2) read them.
type DefOption struct {
	Letter byte
	Arg    string
}

// Macro is a definition.
type Macro struct {
	Name      string // "" if unnamed
	Num       int
	Body      string
	Options   []DefOption
	Principal *perm.Principal // stored authority of the definer
	Site      SiteID          // where it was defined
	smap      SourceMap
	spec      trigSpec

	lib      string // library it was loaded as part of
	yields   bool   // a command the application gives under this name wins
	exported bool   // /protect -export: runs with its owner's authority
	shared   bool   // /export inside a jail

	proto *Proto
	err   error
	gen   int
	offer *offer // set by /offer (interop.go)
	// pre is the stored code of the body, from a compiled file.
	pre *precode
	// used counts runs by name, trigger, hook and key (SEAM-EXEC-41).
	used [4]int
	// disabled by SetEnabled: in no trigger or hook table.
	disabled bool
	// Whether it is hidden from rank hidRank, as of the rules hidGen.
	hidGen  uint32
	hidRank int
	hid     bool
}

// The routes a macro runs by, as Used counts them.
const (
	usedName = iota
	usedTrigger
	usedHook
	usedKey
)

// Used is how often the macro has run: by name, as a trigger, as a hook and
// from a key.
func (m *Macro) Used() [4]int { return m.used }

// Position is where the body starts.
func (m *Macro) Position() Position { return m.smap.Position(0).Real() }

func (m *Macro) def() perm.Def {
	return perm.Def{Name: m.Name, Lib: m.lib, OwnerRank: m.Principal.SelfRank()}
}

// CmdCell is one command name. Definitions, overrides and removal change the
// cell; compiled code keeps pointing at it.
type CmdCell struct {
	name    string   // lower case
	defs    []*Macro // usually one; more when a lower lane shadows
	builtin *builtin
	one     [1]*Macro // room for defs, which is all most names need
}

func (in *Interp) cmdCell(name string) *CmdCell {
	key := strings.ToLower(name)
	c := in.cmds[key]
	if c == nil {
		c = &CmdCell{name: key}
		c.defs = c.one[:0]
		in.cmds[key] = c
	}
	return c
}

// lookup returns the macro that who binds the name to: the latest definition
// it may resolve (LANE-13) and reach (JAIL-06).
func (in *Interp) lookup(c *CmdCell, who *perm.Principal) *Macro {
	if c == nil {
		return nil
	}
	for i := len(c.defs) - 1; i >= 0; i-- {
		m := c.defs[i]
		if perm.Resolves(who, m.Principal.SelfRank()) &&
			(m.Principal.Jail() == nil && !who.Jailed() || in.jailSees(c, who, m)) &&
			(!in.Policy.HasPrivate() || !in.hidden(who, m)) {
			return m
		}
	}
	return nil
}

// Macro returns the latest macro of a name, or nil.
func (in *Interp) Macro(name string) *Macro {
	if c := in.cmds[strings.ToLower(name)]; c != nil && len(c.defs) > 0 {
		return c.defs[len(c.defs)-1]
	}
	return nil
}

func (in *Interp) macroProto(m *Macro) (*Proto, error) {
	if (m.proto == nil && m.err == nil) || m.gen != in.parseGen {
		var stored bool
		if m.proto, m.err, stored = in.storedProto(m); !stored {
			m.proto, m.err = in.compileBody(m.Body, m.smap, in.mode(false))
		}
		m.gen = in.parseGen
		if m.proto != nil {
			for _, w := range m.proto.warns {
				in.reportIn(m.Name, "%s", w)
			}
		}
	}
	return m.proto, m.err
}

var reserved = map[string]bool{
	"break": true, "do": true, "done": true, "else": true, "elseif": true, "endif": true,
	"exit": true, "if": true, "let": true, "result": true, "return": true, "set": true,
	"setenv": true, "test": true, "then": true, "while": true, "eval": true,
}

var quietRedefine = map[string]bool{"echo": true, "send": true, "true": true, "false": true, ":": true, "addworld": true, "sys": true, "ver": true,
	"loaded": true, "require": true, "prompt": true, "substitute": true,
	"interop": true, "offer": true, "unoffer": true, "color_on": true, "color_off": true}

// optError is a /def option that cannot be used.
type optError struct {
	letter byte
	err    error
}

func (e *optError) Error() string { return e.err.Error() }

// define adds a macro for who. It reports false when nothing was defined.
func (in *Interp) define(m *Macro, who *perm.Principal) bool {
	if m.Name != "" {
		if strings.IndexByte("#@!/", m.Name[0]) >= 0 || strings.ContainsAny(m.Name, " \t") {
			in.reportIn("DEF", "illegal macro name %q.", m.Name)
			return false
		}
		if reserved[strings.ToLower(m.Name)] {
			in.reportIn("DEF", "%q is a reserved word.", m.Name)
			return false
		}
	}
	m.Principal = who.Stored()
	m.gen = in.parseGen
	if m.lib == "" {
		m.lib = in.curLib(who)
	}
	if err := in.compileSpec(m, who); err != nil {
		var opt *optError
		if errors.As(err, &opt) {
			in.reportIn("DEF -"+string(opt.letter), "%s", opt.err)
		} else {
			in.reportIn("DEF", "%s", err)
		}
		return false
	}
	if err := in.mayDefine(m, who); err != nil {
		in.reportIn("DEF", "%s", err)
		return false
	}
	if err := in.mayRebind(m, who); err != nil {
		in.report("DEF", "%s", err)
		return false
	}
	same, refused := in.keyClash(m)
	if refused != "" {
		in.reportIn("DEF", "%s", refused)
		return false
	}
	if m.Name == "" {
		in.number(m)
		in.indexMacro(m)
		in.rebound(m, same)
		if m.spec.shots == 0 && (m.option('t') != "" || m.option('h') != "") && in.enumOn(in.vars["pedantic"]) {
			in.reportIn("DEF", "Warning: new macro (#%d) does not have a name.", m.Num)
		}
		return true
	}
	if file, ok := standIn(m); ok {
		in.noteStandIn(m, file)
	}
	c := in.cmdCell(m.Name)
	at, replaced, err := in.placeDef(c, m, who)
	if err != nil {
		in.reportIn("DEF", "%s", err)
		return false
	}
	// A file loaded on demand leaves what others defined, and takes the place
	// of its stand-ins without a word.
	filled := false
	if l := in.keeping(); l != nil && replaced != nil {
		if _, filled = standIn(replaced); !filled && in.Location(replaced.Site).File != l.src.Name {
			return true
		}
	}
	if old := replaced; old != nil {
		if old.Body == m.Body && slices.Equal(old.Options, m.Options) && old.lib == m.lib &&
			old.Principal.SelfRank() == m.Principal.SelfRank() {
			m.Num = old.Num
			old.offer = nil // a redefinition, even an identical one
			// The newer definition says whether stored code is vouched for.
			if old.pre != m.pre {
				old.pre, old.proto, old.err = m.pre, nil, nil
			}
			return true // LMAC-6
		}
		if !in.enumOn(in.vRedef) {
			in.reportIn("DEF", "macro %s already exists", m.Name)
			return false
		}
	}
	// tf does not warn for these, which its library redefines.
	conflict := c.builtin != nil && !quietRedefine[strings.ToLower(m.Name)]
	if replaced != nil {
		in.remove(replaced)
	}
	in.number(m)
	c.defs = slices.Insert(c.defs, min(at, len(c.defs)), m)
	in.indexMacro(m)
	if in.Policy.Protected() {
		in.displace(c, m)
	}
	in.rebound(m, same)
	// An identical redefinition is silent.
	if replaced != nil && !filled && in.definition(replaced) != in.definition(m) {
		var say func()
		if !in.silentLoad() {
			say = func() { in.reportIn("DEF", "Redefined macro %s", replaced.Name) }
		}
		in.raise(evREDEF, "macro "+m.Name, say)
	}
	if conflict {
		var say func()
		if !in.silentLoad() {
			say = func() {
				in.reportIn("DEF", "warning: macro %q conflicts with the builtin command.", m.Name)
			}
		}
		in.raise(evCONFLICT, m.Name, say)
	}
	return true
}

func (in *Interp) number(m *Macro) {
	in.lastNum++
	m.Num = in.lastNum
	in.enroll(m)
	in.changed(m, false)
}

// enroll puts m under its number.
func (in *Interp) enroll(m *Macro) {
	in.numbered[m.Num] = m
	in.bound.add(m)
}

// undefine removes the named macro as who sees it.
func (in *Interp) undefine(name string, who *perm.Principal) (found bool, err error) {
	c := in.cmds[strings.ToLower(name)]
	m := in.lookup(c, who)
	if m == nil {
		return false, nil
	}
	if err := in.Policy.CheckModify(who, m.def()); err != nil {
		return true, err
	}
	in.remove(m)
	return true, nil
}

// undefineNumber removes macro number n as who sees it (MAC-31).
func (in *Interp) undefineNumber(n string, who *perm.Principal) (found bool, err error) {
	num, _ := strconv.Atoi(n)
	m := in.numbered[num]
	if m == nil || !in.sees(who, m) {
		return false, nil
	}
	if err := in.Policy.CheckModify(who, m.def()); err != nil {
		return true, err
	}
	in.remove(m)
	return true, nil
}

// Options that take no argument.
const (
	defFlags = "qFiI1"
	defArgs  = "abBcEhmnpPtTwfPHG"
)

// parseDef reads "[options] [name] [= body]" (LMAC-1 to LMAC-3).
func parseDef(args string) (m *Macro, badOption string) {
	m = &Macro{}
	i := 0
	blank := func(i int) bool { return i >= len(args) || args[i] == ' ' || args[i] == '\t' }
	for i < len(args) && args[i] == '-' {
		i++
		if i < len(args) && args[i] == '-' {
			i++
		}
		if blank(i) {
			for i < len(args) && blank(i) {
				i++
			}
			break
		}
		for !blank(i) {
			letter := args[i]
			i++
			if strings.IndexByte(defFlags, letter) >= 0 {
				m.Options = append(m.Options, DefOption{Letter: letter})
				continue
			}
			if strings.IndexByte(defArgs, letter) < 0 {
				return nil, string(letter)
			}
			var arg string
			if i < len(args) && strings.IndexByte("\"'`", args[i]) >= 0 {
				q := args[i]
				var b strings.Builder
				i++
				for i < len(args) && args[i] != q {
					if args[i] == '\\' && i+1 < len(args) && (args[i+1] == q || args[i+1] == '\\') {
						i++
					}
					b.WriteByte(args[i])
					i++
				}
				if i >= len(args) {
					return nil, string(letter) + "unmatched " + string(q)
				}
				i++
				arg = b.String()
			} else {
				j := i
				for !blank(j) {
					j++
				}
				arg, i = args[i:j], j
			}
			m.Options = append(m.Options, DefOption{letter, arg})
		}
		for i < len(args) && blank(i) {
			i++
		}
	}
	rest := args[i:]
	if eq := strings.IndexByte(rest, '='); eq >= 0 {
		m.Name = strings.Trim(rest[:eq], " \t")
		m.Body = strings.TrimLeft(rest[eq+1:], " \t")
	} else {
		m.Name = strings.Trim(rest, " \t")
	}
	return m, ""
}
