package lang

// /list, /save and /edit (core/10-macros-triggers.md). /list here replaces the
// plain one: it takes MAC-32's selection and prints MAC-34's forms.

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

func (m *Macro) has(letter byte) bool {
	return slices.ContainsFunc(m.Options, func(o DefOption) bool { return o.Letter == letter })
}

func quoteArg(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// style is the match style the definition used.
func (in *Interp) style(m *Macro) string {
	if m.has('P') {
		return "regexp"
	}
	if s := m.option('m'); s != "" {
		if st, ok := in.matchStyle(s); ok {
			return in.styleName(st)
		}
	}
	// What %matching was then is what the compiled patterns show.
	if m.spec.isRegexp || m.spec.hookRe {
		return "regexp"
	}
	st := MatchGlob
	if in.vMatching.isSet {
		st = MatchStyle(in.vMatching.global.n)
	}
	return in.styleName(st)
}

// definition is the /def that makes m again, without the number.
func (in *Interp) definition(m *Macro) string {
	s := &m.spec
	var b strings.Builder
	b.WriteString("/def ")
	for _, letter := range []byte{'i', 'I'} {
		if m.has(letter) {
			b.WriteString("-" + string(letter) + " ")
		}
	}
	scored := m.has('t') || m.has('h') // else the priority means nothing
	fall := ""
	if s.fall {
		fall = "F"
	}
	switch {
	case scored:
		b.WriteString("-" + fall + "p" + strconv.Itoa(s.priority) + " ")
	case s.fall:
		b.WriteString("-F ")
	}
	if s.chance != 100 {
		b.WriteString("-c" + strconv.Itoa(s.chance) + " ")
	}
	all := func(letters string) string {
		var v strings.Builder
		for _, o := range m.Options {
			if strings.IndexByte(letters, o.Letter) >= 0 {
				v.WriteString(o.Arg)
			}
		}
		return v.String()
	}
	if a := all("af"); a != "" {
		b.WriteString("-a" + a + " ")
	}
	if m.has('A') {
		b.WriteString("-A" + m.option('A') + " ")
	}
	if m.has('P') {
		b.WriteString("-P" + m.option('P') + " ")
	}
	if m.has('n') || m.has('1') {
		b.WriteString("-n" + strconv.Itoa(s.shots) + " ")
	}
	if m.has('w') {
		b.WriteString("-w" + quoteArg(s.world) + " ")
	}
	if m.has('E') {
		b.WriteString("-E" + quoteArg(m.option('E')) + " ")
	}
	names, pattern, _ := strings.Cut(strings.TrimLeft(m.option('h'), " \t"), " ")
	// -P implies -mregexp, so tf leaves it out.
	if (m.has('t') || m.has('T') || pattern != "") && !m.has('P') {
		b.WriteString("-m" + in.style(m) + " ")
	}
	if m.has('T') {
		b.WriteString("-T" + quoteArg(m.option('T')) + " ")
	}
	if m.has('t') {
		b.WriteString("-t" + quoteArg(m.option('t')) + " ")
	}
	if m.has('h') {
		names = strings.ToUpper(names)
		if pattern != "" {
			b.WriteString("-h" + quoteArg(names+" "+pattern) + " ")
		} else {
			b.WriteString("-h" + names + " ")
		}
	}
	for _, letter := range []byte{'b', 'B'} {
		if m.has(letter) {
			b.WriteString("-" + string(letter) + quoteArg(m.option(letter)) + " ")
		}
	}
	if s.quiet {
		b.WriteString("-q ")
	}
	if strings.HasPrefix(m.Name, "-") {
		b.WriteString("- ")
	}
	if m.Name != "" {
		b.WriteString(m.Name + " ")
	}
	if m.Body != "" {
		b.WriteString("= " + m.Body)
	}
	return b.String()
}

var attrNames = map[byte]string{'u': "underline", 'r': "reverse", 'f': "flash", 'd': "dim", 'B': "bold", 'h': "hilite",
	'E': "error", 'W': "warning", 'I': "info"}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

// short is /list -s's form, without the number.
func short(m *Macro, counts bool) string {
	n := func(route int) string {
		if !counts {
			return ""
		}
		return " " + strconv.Itoa(m.used[route])
	}
	s := &m.spec
	var b strings.Builder
	if s.attrs.nohistory {
		b.WriteString("(nohistory) ")
	}
	if s.attrs.nolog {
		b.WriteString("(nolog) ")
	}
	shown := s.attrs.gag || s.attrs.style != ""
	if s.attrs.gag {
		b.WriteString("(gag) ")
	}
	if s.attrs.style != "" {
		// Styles in a fixed order, then colors as written.
		parts := strings.Split(s.attrs.style, ",")
		rank := func(a string) int {
			if i := strings.IndexByte("urfdBh", firstByte(a)); i >= 0 {
				return i
			}
			return len("urfdBh")
		}
		slices.SortStableFunc(parts, func(x, y string) int { return rank(x) - rank(y) })
		for _, a := range parts {
			switch {
			case a == "":
			case a[0] == 'C':
				b.WriteString("(" + a[1:] + ") ")
			default:
				b.WriteString("(" + cmp.Or(attrNames[a[0]], a) + ") ")
			}
		}
	}
	if m.has('P') {
		b.WriteString("(partial) ")
		shown = true
	}
	if m.has('t') {
		if !shown && !s.attrs.nohistory && !s.attrs.nolog {
			b.WriteString("(trig" + n(usedTrigger) + ") ")
		}
		b.WriteString("'" + m.option('t') + "' ")
	}
	if m.has('b') {
		b.WriteString("(bind" + n(usedKey) + ") " + quoteArg(m.option('b')) + " ")
	}
	if m.has('h') {
		names, _, _ := strings.Cut(strings.TrimLeft(m.option('h'), " \t"), " ")
		b.WriteString("(hook" + n(usedHook) + ") " + strings.ToUpper(names) + " ")
	}
	b.WriteString(m.Name + " ")
	if counts && m.Name != "" {
		b.WriteString("(" + strconv.Itoa(m.used[usedName]) + ") ")
	}
	return b.String()
}

// selected are the macros /list and /save act on, oldest first.
func (in *Interp) selected(c *Call, args string) ([]*Macro, bool) {
	match, bad := in.selection(args)
	if match == nil {
		c.badSelection(bad)
		return nil, false
	}
	want, _ := parseDef(args)
	var out []*Macro
	for m := range in.pool(args) {
		if !in.sees(c.f.who, m) {
			continue
		}
		// -I hides as -i does.
		if m.has('I') && !want.has('i') && !want.has('I') {
			continue
		}
		if match(m) {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b *Macro) int { return a.Num - b.Num })
	return out, true
}

func (in *Interp) listCommand(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	brief, byName, counts := false, false, false
	for {
		word, rest, _ := strings.Cut(args, " ")
		if len(word) < 2 || word[0] != '-' || strings.Trim(word[1:], "sSu") != "" {
			break
		}
		brief = brief || strings.Contains(word, "s")
		byName = byName || strings.Contains(word, "S")
		counts = counts || strings.Contains(word, "u")
		args = strings.TrimLeft(rest, " \t")
	}
	list, ok := in.selected(c, args)
	if !ok {
		return Int(0)
	}
	if byName {
		slices.SortStableFunc(list, func(a, b *Macro) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}
	last := 0
	for _, m := range list {
		text := ""
		if brief {
			text = short(m, counts)
		} else {
			text = in.definition(m)
		}
		c.Out("% " + strconv.Itoa(m.Num) + ": " + text)
		last = m.Num
	}
	return Int(int64(last))
}

// save is /save [-a] file [selection].
func (in *Interp) save(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	appendTo := false
	word, rest, _ := strings.Cut(args, " ")
	if word == "-a" {
		appendTo, args = true, strings.TrimLeft(rest, " \t")
	}
	file, args, _ := strings.Cut(args, " ")
	if file == "" {
		return c.err("missing filename")
	}
	if in.restricted(c.f.who, 2) {
		return c.err("%s", errRestricted)
	}
	list, ok := in.selected(c, strings.TrimLeft(args, " \t"))
	if !ok {
		return Int(0)
	}
	w, err := in.openWrite(c.f.who, file, appendTo)
	if err != nil {
		return c.err("%s", err)
	}
	verb := "Writing"
	if appendTo {
		verb = "Appending"
	}
	c.Out("% " + verb + " macros to " + file)
	var b strings.Builder
	for _, m := range list {
		b.WriteString(in.definition(m) + "\n")
	}
	_, err = w.Write([]byte(b.String()))
	if err = errors.Join(err, w.Close()); err != nil {
		return c.err("%s", err)
	}
	return Int(1)
}

// edit is /edit [def options] name [= body]: what is given replaces that part,
// and the number stays.
func (in *Interp) edit(c *Call) Value {
	want, bad := parseDef(c.Args)
	if want == nil {
		return c.err("invalid option %s", bad[:1])
	}
	var old *Macro
	if num, ok := strings.CutPrefix(want.Name, "#"); ok {
		n, _ := strconv.Atoi(num)
		if m := in.numbered[n]; m != nil && in.visible(c.f.who, m) {
			old = m
		}
	} else if want.Name != "" {
		old = in.lookup(in.cmds[strings.ToLower(want.Name)], c.f.who)
	}
	if old == nil {
		return c.err("macro %s does not exist", want.Name)
	}
	if err := in.Policy.CheckModify(c.f.who, old.def()); err != nil {
		return c.err("%s", err)
	}
	m := &Macro{Name: old.Name, Body: old.Body, smap: old.smap, Site: old.Site, pre: old.pre}
	if c.f.who.Rank() >= in.Policy.LibRank(old.lib) {
		m.lib = old.lib
	}
	for _, o := range old.Options {
		if !want.has(o.Letter) {
			m.Options = append(m.Options, o)
		}
	}
	m.Options = append(m.Options, want.Options...)
	rewritten := want.has('E')
	if strings.Contains(c.Args[strings.LastIndex(c.Args, want.Name):], "=") {
		m.Body, rewritten = want.Body, true
		m.smap, m.Site = c.here(want.Body), in.site()
		m.pre = m.smap.storedCode(want.Body)
	}
	// Check before the old one is gone.
	m.Principal = c.f.who.Stored()
	if err := in.compileSpec(m, c.f.who); err != nil {
		return c.err("%s", err)
	}
	if err := in.mayDefine(m, c.f.who); err != nil {
		return c.err("%s", err)
	}
	owner := old.Principal
	in.remove(old)
	if !in.define(m, c.f.who) {
		return Int(0)
	}
	// Back to the old number; the indexes order by it.
	in.remove(m)
	m.spec.dead = false
	in.lastNum--
	m.Num = old.Num
	if !rewritten {
		// Only a new body or condition changes authority; a lower editor
		// does not keep a higher owner's.
		m.Principal = perm.Call(c.f.who, owner)
		m.hidRank = -1 // the owner changed (lanes.go)
	}
	in.enroll(m)
	if m.Name != "" {
		cell := in.cmdCell(m.Name)
		cell.defs = append(cell.defs, m)
	}
	in.indexMacro(m)
	in.changed(m, false)
	return Int(int64(m.Num))
}

func (in *Interp) registerMacroOps() {
	in.command0("list", in.listCommand)
	in.gatedCommand("save", in.save)
	in.gatedCommand("edit", in.edit, "define")
}
