package lang

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/attr"
	"github.com/waypointmu/gtfparser2/v2/internal/match"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// Line is one received line.
type Line struct {
	World string // "" if the line belongs to no world
	Text  string
	Attrs string // line attributes, as /def -a writes them
	// Spans are attributes of parts of Text, in order and not overlapping,
	// such as attr.FromANSI gives.
	Spans []HistorySpan
	// Styled is the host's own form of the line, kept in history with it.
	Styled any
	// Amend is the application's last word on the result, called before the
	// line goes into history, the logs and a HistoryReceiver.
	Amend func(*LineResult)
}

// LineResult says what the host does with a line.
type LineResult struct {
	Text    string // the text to show, after substitute()
	Changed bool   // substitute() replaced it
	Attrs   string // attributes added by the triggers, for the whole line
	// Spans are the attributes of parts of Text: what the line arrived with
	// (unless substitute() replaced it) and what -P added.
	Spans []HistorySpan
	// Ref is what line_ref() gave for this line, 0 if it was not asked.
	Ref uint64
	// Added are lines echo_under() put under this one, to show after it,
	// gagged or not.
	Added      []AddedLine
	Gag        bool
	NoLog      bool
	NoHistory  bool
	NoActivity bool
	Bell       bool
	Count      int // non-quiet, non-empty bodies run (TRG-07)
}

// lineAttrs is a parsed attribute list.
type lineAttrs struct {
	gag, nolog, nohistory, noactivity, bell bool
	style                                   string // the display attributes, comma separated
}

func (a lineAttrs) empty() bool { return a == lineAttrs{} }

// add merges b into a; x in the source list has already cleared what it must.
func (a *lineAttrs) add(b lineAttrs) {
	a.gag = a.gag || b.gag
	a.nolog = a.nolog || b.nolog
	a.nohistory = a.nohistory || b.nohistory
	a.noactivity = a.noactivity || b.noactivity
	a.bell = a.bell || b.bell
	switch {
	case b.style == "":
	case a.style == "":
		a.style = b.style
	default:
		a.style += "," + b.style
	}
}

// parseAttrs reads an attribute string: letters, and C<colour> up to a comma.
func parseAttrs(s, hilite string) (a lineAttrs, ok bool) {
	var style []string
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case 'n', ',':
		case 'x':
			style = style[:0]
		case 'g':
			a.gag = true
		case 'G':
			a.nohistory = true
		case 'L':
			a.nolog = true
		case 'A':
			a.noactivity = true
		case 'b':
			a.bell = true
		case 'u', 'r', 'f', 'd', 'B', 'E', 'W', 'I':
			style = append(style, string(c))
		case 'h':
			if hilite != "" && !strings.Contains(hilite, "h") {
				h, _ := parseAttrs(hilite, "")
				if h.style != "" {
					style = append(style, h.style)
				}
			} else {
				style = append(style, "h")
			}
		case 'C':
			n, word := attr.ColorToken(s[i:])
			if n < 2 {
				return a, false
			}
			style = append(style, word)
			i += n - 1
		case '@':
			end := strings.IndexByte(s[i:], ',')
			if end < 0 {
				end = len(s) - i
			}
			if end < 2 {
				return a, false
			}
			style = append(style, s[i:i+end])
			i += end - 1
		default:
			return a, false
		}
	}
	a.style = strings.Join(style, ",")
	return a, true
}

// trigSpec is what /def's options say about when a macro runs.
type trigSpec struct {
	priority, chance, shots int
	fall, quiet             bool

	world     string // "" is every world
	worldType Matcher

	cond     *Proto
	pattern  Matcher // nil: not a trigger
	isRegexp bool
	literal  match.Literal
	pair     uint16 // where the index filed it
	quad     uint32 // and by which four bytes
	seen     uint32

	attrs lineAttrs
	parts []partAttr // -P
	req   *lineAttrs // -A

	events uint64
	user   string  // -h'user:name', lower case; then events is 0
	hook   Matcher // hook argument pattern; nil matches all
	hookRe bool

	dead bool
}

func (m *Macro) isTrigger() bool { return m.spec.pattern != nil }

// option returns the argument of the last use of a /def option.
func (m *Macro) option(letter byte) string {
	for i := len(m.Options) - 1; i >= 0; i-- {
		if m.Options[i].Letter == letter {
			return m.Options[i].Arg
		}
	}
	return ""
}

var matchNames = []string{"simple", "glob", "regexp", "substr"}

func matchStyle(s string) (MatchStyle, bool) {
	st, err := match.ParseStyle(s)
	if err != nil {
		return 0, false
	}
	for k, v := range matchStyles {
		if v == st {
			return MatchStyle(k), true
		}
	}
	return 0, false
}

// number reads an integer option, which may be an expression.
func (in *Interp) optionNumber(m *Macro, who *perm.Principal, s string) (int, error) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	p, err := in.expression(s, m.smap)
	if err != nil {
		return 0, err
	}
	if len(p.code) == 0 {
		return 0, fmt.Errorf("invalid or missing numeric argument")
	}
	return int(in.evalSync(who, p).Int()), nil
}

// compileSpec turns a definition's options into its trigger and hook tables.
// An error defines nothing (MAC-22).
func (in *Interp) compileSpec(m *Macro, who *perm.Principal) (result error) {
	// A failure names the option it came from.
	var letter byte
	defer func() {
		if result != nil && letter != 0 {
			result = &optError{letter, result}
		}
	}()
	s := trigSpec{priority: 1, chance: 100}
	style := MatchGlob
	if in.vMatching.isSet {
		style = MatchStyle(in.vMatching.global.n)
	}
	explicit, partial := false, false
	var trig, wtype, hook string
	hasTrig, hasType, hasHook := false, false, false
	for _, o := range m.Options {
		var err error
		letter = o.Letter
		switch o.Letter {
		case 'p', 'c', 'n':
			var n int
			if n, err = in.optionNumber(m, who, o.Arg); err != nil {
				return err
			}
			switch o.Letter {
			case 'p':
				if n >= 0 {
					s.priority = n
				}
			case 'c':
				if n >= 0 {
					s.chance = min(n, 100)
				}
			default:
				s.shots = max(n, 0)
			}
		case '1':
			s.shots = 1
		case 'F':
			s.fall = true
		case 'q':
			s.quiet = true
		case 'w':
			switch o.Arg {
			case "-":
				s.world = ""
			case "", "+":
				if s.world = in.Here(); s.world == "" {
					return fmt.Errorf("No world %s", o.Arg)
				}
			default:
				if h, ok := in.Host.(WorldHost); ok && !in.restoring && !h.HasWorld(o.Arg) {
					return fmt.Errorf("No world %s", o.Arg)
				}
				s.world = o.Arg
			}
		case 't':
			trig, hasTrig = o.Arg, true
		case 'T':
			wtype, hasType = o.Arg, true
		case 'h':
			hook, hasHook = o.Arg, true
		case 'm':
			st, ok := in.matchStyle(o.Arg)
			if !ok {
				return &match.StyleError{Value: o.Arg}
			}
			if explicit && st != style {
				return fmt.Errorf("-m%s conflicts with earlier -m%s", in.styleName(st), in.styleName(style))
			}
			style, explicit = st, true
		case 'P':
			if partial {
				return fmt.Errorf("-P may be given only once")
			}
			partial = true
			var parts []partAttr
			if parts, err = in.parsePartial(o.Arg); err != nil {
				return err
			}
			s.parts = append(s.parts, parts...)
		case 'a', 'f', 'A':
			a, ok := parseAttrs(o.Arg, in.text("hiliteattr"))
			if !ok {
				return fmt.Errorf("invalid display attribute %q", o.Arg)
			}
			if o.Letter == 'A' {
				s.req = &a
			} else {
				s.attrs.add(a)
			}
		case 'E':
			if s.cond, err = in.expression(o.Arg, m.smap); err != nil {
				return err
			}
		}
	}
	letter = 0
	if partial {
		if explicit && style != MatchRegexp {
			return fmt.Errorf("-P requires -mregexp")
		}
		style = MatchRegexp
	}
	compile := func(src string) (Matcher, error) {
		if style == MatchRegexp && in.enumOn(in.vCurly) && match.NeedsCurlyWarning(src) {
			in.report("DEF", "%s", match.CurlyWarning)
		}
		return in.matcher(style, src)
	}
	var err error
	letter = 'T'
	if hasType {
		if s.worldType, err = compile(wtype); err != nil {
			return err
		}
	}
	letter = 't'
	if hasTrig {
		if s.pattern, err = compile(trig); err != nil {
			return err
		}
		if err = checkPartial(s.pattern, s.parts); err != nil {
			letter = 0
			return err
		}
		s.isRegexp = style == MatchRegexp
		if r, ok := s.pattern.(interface{ Required() (match.Literal, bool) }); ok {
			if lit, ok := r.Required(); ok {
				s.literal = lit
			}
		}
	}
	letter = 'h'
	if hasHook {
		// One blank ends the event names: the rest is the pattern, and one that
		// is empty matches only an empty text, as in tf.
		names, pattern, hasPattern := strings.Cut(strings.TrimLeft(hook, " \t"), " ")
		if name, ok := cutEvent(names); ok {
			if !validEvent(name) {
				return fmt.Errorf("invalid hook event %q", names)
			}
			s.user = strings.ToLower(name)
		} else if s.events, err = in.eventMask(names); err != nil {
			return err
		}
		if hasPattern {
			if s.hook, err = compile(pattern); err != nil {
				return err
			}
			s.hookRe = style == MatchRegexp
		}
	}
	m.spec = s
	return nil
}

// capabilities checks what defining this macro needs (CAP-02 to CAP-05).
func (in *Interp) mayDefine(m *Macro, who *perm.Principal) error {
	var room [6]string // no allocation: a library makes hundreds of bindings
	need := append(room[:0], "define")
	if m.spec.pattern != nil || !m.spec.attrs.empty() {
		need = append(need, "lines")
	}
	if m.spec.events != 0 || m.spec.user != "" {
		need = append(need, "hook")
	}
	if m.option('b') != "" || m.option('B') != "" {
		need = append(need, "bind", "input")
	}
	return in.Policy.CheckAll(who, need...)
}

// text reads a global as text.
func (in *Interp) text(name string) string {
	v, _ := in.Var(name)
	return v.String()
}

// index adds an installed macro to the trigger and hook tables.
func (in *Interp) indexMacro(m *Macro) {
	if m.disabled {
		return
	}
	if m.isTrigger() {
		in.trig.add(m)
	}
	in.addHook(m)
}

// remove takes a macro out of the engine. A pass already holding it skips it
// (LTRG-8).
func (in *Interp) remove(m *Macro) {
	if m.spec.dead {
		return
	}
	m.spec.dead = true
	delete(in.numbered, m.Num)
	in.bound.remove(m)
	defer in.changed(m, true)
	if m.Name != "" {
		if c := in.cmds[strings.ToLower(m.Name)]; c != nil {
			for i, d := range c.defs {
				if d == m {
					c.defs = append(c.defs[:i:i], c.defs[i+1:]...)
					break
				}
			}
		}
	}
	in.unindexMacro(m)
}

func (in *Interp) unindexMacro(m *Macro) {
	if m.disabled {
		return
	}
	if m.isTrigger() {
		in.trig.remove(m)
	}
	in.removeHook(m)
}

// SetEnabled stops one macro's trigger, hook and key from running it, or lets
// them again, without removing it (DBG-22). A new definition is enabled. It
// reports whether there is such a macro.
func (in *Interp) SetEnabled(number int, on bool) bool {
	m := in.numbered[number]
	if m == nil {
		return false
	}
	if m.disabled != on {
		return true
	}
	if on {
		m.disabled = false
		in.indexMacro(m)
	} else {
		in.unindexMacro(m)
		m.disabled = true
	}
	in.changed(m, false)
	return true
}

// rate is the limit of LTRG-19: at most max runs in 10 seconds.
type rate struct {
	at   []time.Time
	next int
}

func (r *rate) allow(now time.Time, max int) bool {
	if max <= 0 {
		return true
	}
	if len(r.at) > max {
		r.at, r.next = nil, 0
	}
	if len(r.at) < max {
		r.at = append(r.at, now)
		return true
	}
	if now.Sub(r.at[r.next]) < 10*time.Second {
		r.at, r.next = nil, 0
		return false
	}
	r.at[r.next] = now
	r.next = (r.next + 1) % max
	return true
}

// pass is one run of the triggers over a line (TRG-01).
type pass struct {
	text    string
	changed bool
	in      lineAttrs // the line's own attributes, for -A
	out     lineAttrs
	world   string
	attrs   string // of the line received, for history
	spans   []HistorySpan
	line    bool // a line received from a game
	ref     uint64
	added   []AddedLine
	styled  any
	amend   func(*LineResult)
	global  bool // only unrestricted macros
	only    bool // only macros of world

	cands     []*Macro
	i         int
	floor     int
	floorRank int
	floored   bool
	equal     []*Macro
	start     int // macros defined during the pass do not run in it
	cause     *perm.Principal
	count     int
	rewritten bool
	caps      captures // the caller's, put back after the pass
}

func (in *Interp) newPass() *pass {
	var p *pass
	if n := len(in.passPool); n > 0 {
		p, in.passPool = in.passPool[n-1], in.passPool[:n-1]
		c, e := p.cands[:0], p.equal[:0]
		*p = pass{cands: c, equal: e}
	} else {
		p = &pass{}
	}
	p.start = in.lastNum
	return p
}

func (in *Interp) freePass(p *pass) {
	clear(p.cands)
	clear(p.equal)
	in.passPool = append(in.passPool, p)
}

// matches applies TRG-02 to one candidate.
func (in *Interp) matches(p *pass, m *Macro) bool {
	s := &m.spec
	if s.dead || m.Num > p.start {
		return false
	}
	live := s.chance > 0 && in.enumOn(in.vBorg)
	if !live && !(s.attrs.gag && in.enumOn(in.vGag)) && !(s.attrs != (lineAttrs{gag: s.attrs.gag}) && in.enumOn(in.vHilite)) {
		return false
	}
	switch {
	case p.global && s.world != "":
		return false
	case p.only && !sameWorld(s.world, p.world):
		return false
	case s.world != "" && !sameWorld(s.world, p.world):
		return false
	}
	if j := m.Principal.Jail(); j != nil && !strings.EqualFold(j.World, p.world) {
		return false
	}
	if p.cause != nil && p.cause.Jailed() && !perm.CanCall(p.cause, m.Principal, false, false) {
		return false
	}
	if _, ok := s.pattern.Match(p.text); !ok {
		return false
	}
	if s.worldType != nil {
		if in.WorldType == nil {
			return false
		}
		if _, ok := s.worldType.Match(in.WorldType(p.world)); !ok {
			return false
		}
	}
	if s.req != nil && *s.req != p.in {
		return false
	}
	// The capability is checked when the trigger acts (CAP-R2).
	if in.Policy.Check(m.Principal, "lines") != nil {
		return false
	}
	if s.cond == nil {
		return true
	}
	in.caps = p.caps
	return in.evalSync(m.Principal, s.cond).Bool()
}

func (in *Interp) applyAttrs(p *pass, m *Macro) {
	in.applyParts(p, m)
	a := m.spec.attrs
	if a.empty() {
		return
	}
	if !in.enumOn(in.vGag) {
		a.gag = false
	}
	if !in.enumOn(in.vHilite) {
		a = lineAttrs{gag: a.gag}
	}
	p.out.add(a)
}

// fire runs a selected trigger's body by pushing its frame.
func (in *Interp) fire(p *pass, m *Macro) bool {
	if !in.enumOn(in.vBorg) {
		return false
	}
	in.fired = true
	limit := int(in.vMaxTrig.global.Int())
	trigRate := &in.trigRate
	if in.ctx != nil {
		trigRate = &in.ctx.trigRate
	}
	if !trigRate.allow(in.Now(), limit) {
		in.alert(func() {
			in.reportIn("TRIGGER", "Trigger rate exceeded %%max_trig (%d) in less than 10s.  Setting %%borg off.", limit)
		})
		in.setSpecial(in.vBorg, "off")
		return false
	}
	if m.spec.chance < 100 && in.intN(100) >= m.spec.chance {
		return false
	}
	if in.testing != nil {
		in.testing.ran[m.Num] = true
	}
	// Only a regexp sets captures: any other body sees the caller's, not those
	// of an earlier trigger of this pass (PAT-23).
	in.caps = p.caps
	if m.spec.isRegexp {
		if g, ok := m.spec.pattern.Match(p.text); ok {
			in.caps = captures{p.text, g, in.lineStyle(p)}
		}
	}
	if m.spec.shots > 0 && in.testing == nil {
		if m.spec.shots--; m.spec.shots == 0 {
			in.remove(m)
		}
	}
	if m.Body == "" {
		return false
	}
	name := m.Name
	if name == "" {
		name = "#" + strconv.Itoa(m.Num)
	}
	who := m.Principal
	if p.cause != nil {
		who = perm.Call(p.cause, who)
	}
	m.used[usedTrigger]++
	args := splitArgs(name, p.text)
	if s := in.lineStyle(p); s != nil {
		args.splitStyled(name, p.text, s)
	}
	if !in.pushMacro(m, args, rNone, who) {
		return false
	}
	if !m.spec.quiet {
		p.count++
	}
	return true
}

// lineStyle is the attributes of the pass's line as a trigger sees them: what
// it arrived with and what the triggers, the running one included, have given
// it.
func (in *Interp) lineStyle(p *pass) []HistorySpan {
	switch {
	case p.attrs == "" && p.out.style == "":
		return p.spans
	case p.text == "":
		return nil
	}
	return overLine(p.text, attr.Merge(p.attrs, p.out.style), p.spans)
}

// recollect finds the candidates for a rewritten line among the macros ordered
// after the current one (LTRG-15).
func (in *Interp) recollect(p *pass) {
	p.rewritten = false
	var cur *Macro
	if p.i > 0 {
		cur = p.cands[p.i-1]
	}
	all := in.trig.candidates(p.text, nil)
	p.cands, p.i = p.cands[:0], 0
	for _, m := range all {
		if cur == nil || before(cur, m) {
			p.cands = append(p.cands, m)
		}
	}
}

// outranked reports that a matching macro of rank floor may not stop m
// (LANE-52: a lower lane does not stop a protected trigger).
func (in *Interp) protected(floorRank int, m *Macro) bool {
	lv, _ := in.Policy.Level(floorRank, m.def())
	return !lv.CanCompete()
}

// passStep is the native frame of a pass: it selects until there is a body to
// run, and is called again when that body has finished (TRG-03).
func (in *Interp) passStep(f *frame) bool {
	p := f.pass
	for {
		if p.rewritten {
			in.recollect(p)
		}
		if p.i >= len(p.cands) {
			break
		}
		m := p.cands[p.i]
		p.i++
		if p.floored && m.spec.priority < p.floor && !in.protected(p.floorRank, m) {
			continue
		}
		if in.dbg == nil {
			if !in.matches(p, m) {
				continue
			}
		} else if !in.dbg.matched(p, m) {
			continue
		}
		// A jail's triggers neither stop nor compete with others (JAIL-09).
		if m.spec.fall || m.Principal.Jail() != nil {
			in.applyAttrs(p, m)
			if in.fire(p, m) {
				return true
			}
			continue
		}
		if !p.floored {
			p.floored, p.floor, p.floorRank = true, m.spec.priority, m.Principal.SelfRank()
			p.equal = append(p.equal, m)
		} else if m.spec.priority == p.floor {
			p.equal = append(p.equal, m)
		} else if m.spec.priority < p.floor { // protected, so it runs anyway
			in.applyAttrs(p, m)
			if in.fire(p, m) {
				return true
			}
		}
	}
	for len(p.equal) > 0 {
		k := in.intN(len(p.equal))
		m := p.equal[k]
		if m.spec.dead {
			p.equal = append(p.equal[:k], p.equal[k+1:]...)
			continue
		}
		p.equal = p.equal[:0]
		in.applyAttrs(p, m)
		if in.fire(p, m) {
			return true
		}
	}
	f.status = Int(int64(p.count))
	f.value = f.status
	return false
}

// pushPass pushes the frame that runs a pass.
func (in *Interp) pushPass(p *pass, ret retKind) *frame {
	f := in.newFrame(fNative, ret)
	f.pass, f.args = p, &argList{}
	f.native = in.passFn
	p.caps = in.caps
	in.passes = append(in.passes, p)
	in.enter(f, false)
	return f
}

// ProcessLine runs the triggers over a received line. A line no trigger could
// match costs one read of its text and no allocation.
func (in *Interp) ProcessLine(l Line) LineResult {
	p, r := in.linePass(l)
	if p == nil {
		return r
	}
	// The pass outlives the frame: drop only unlists it.
	old := in.ctx
	in.ctx = in.space(l.World)
	in.entry(in.server(), func() { in.pushPass(p, rCmd) })
	in.ctx = old
	return in.lineResult(p)
}

// server is the authority of text a game sends.
func (in *Interp) server() *perm.Principal {
	return in.Policy.Enter(perm.Source{Channel: perm.Server})
}

// linePass makes the pass for a line, or none and the result if no trigger can
// match it.
func (in *Interp) linePass(l Line) (*pass, LineResult) {
	p := in.newPass()
	p.cands = in.trig.candidates(l.Text, p.cands)
	if len(p.cands) == 0 {
		in.freePass(p)
		r := LineResult{Text: l.Text, Spans: lineSpans(l.Text, l.Spans)}
		if l.Amend != nil {
			r = amended(l.Amend, r)
		}
		in.watchLine(l.World, &r)
		in.recordReceived(l.World, l.Attrs, l.Styled, &r)
		return nil, r
	}
	p.text, p.world, p.global = l.Text, l.World, l.World == ""
	p.attrs, p.styled, p.amend = l.Attrs, l.Styled, l.Amend
	p.spans = lineSpans(l.Text, l.Spans)
	p.line = true
	if l.Attrs != "" {
		p.in, _ = parseAttrs(l.Attrs, "")
	}
	return p, LineResult{}
}

func (in *Interp) lineResult(p *pass) LineResult {
	r := LineResult{
		Text: p.text, Changed: p.changed, Attrs: p.out.style, Gag: p.out.gag, NoLog: p.out.nolog,
		NoHistory: p.out.nohistory, NoActivity: p.out.noactivity, Bell: p.out.bell, Count: p.count,
		Spans: p.spans, Ref: p.ref, Added: p.added,
	}
	if p.amend != nil {
		r = amended(p.amend, r)
	}
	in.watchLine(p.world, &r)
	in.recordReceived(p.world, p.attrs, p.styled, &r)
	// What was put under a line that is not kept is not kept either.
	added := r.Added
	if r.NoHistory {
		added = nil
	}
	for _, a := range added {
		la, _ := parseAttrs(a.Attrs, "")
		in.recordMessage(a.Text, p.world, la, a.Spans)
	}
	in.freePass(p)
	return r
}

// amended is r as the application leaves it. Text it rewrote counts as
// changed, so that the line's earlier forms are not kept: the host's Styled one
// and, unless the application gave new ones, the spans.
func amended(amend func(*LineResult), r LineResult) LineResult {
	out := r // a copy, so that r need not be on the heap without a filter
	amend(&out)
	if out.Text != r.Text {
		out.Changed = true
		if slices.Equal(out.Spans, r.Spans) {
			out.Spans = nil
		}
	}
	return out
}

// substitute is substitute(text[, attrs[, inline]]) (LTRG-14).
func (in *Interp) substitute(c *Call, a []Value) (Value, error) {
	if err := in.Policy.Check(c.f.who, "lines"); err != nil {
		c.In.report("", "%s", err)
		return Int(0), nil
	}
	if len(in.passes) == 0 {
		// The reference rewrites the last line's buffer, if there was one.
		if in.fired {
			return Int(1), nil
		}
		in.report("", "not called from trigger")
		return Int(0), nil
	}
	p := in.passes[len(in.passes)-1]
	text, spans := a[0].String(), a[0].spans()
	if len(a) > 2 && a[2].Bool() {
		var err error
		if text, spans, err = markupStyled(text, spans); err != nil {
			in.report("", "%s", err)
			return Int(0), nil
		}
	}
	p.text, p.spans, p.changed, p.rewritten = text, spans, true, true
	// Markup alone leaves the line's attributes.
	if len(a) > 1 && !(len(spans) > 0 && a[1].String() == "") {
		attrs, ok := parseAttrs(a[1].String(), in.text("hiliteattr"))
		if !ok {
			in.report("", "invalid display attribute %q", a[1].String())
			return Int(0), nil
		}
		p.out.style = ""
		p.out.add(attrs)
	}
	return Int(1), nil
}

// list prints what a pass would run, without running it (TRG-11).
func (in *Interp) list(c *Call, p *pass, matched []*Macro, hooks bool) Value {
	var fall, one, no []*Macro
	floor, floored := 0, false
	for _, m := range matched {
		switch {
		case floored && m.spec.priority < floor:
			no = append(no, m)
		case m.spec.fall:
			fall = append(fall, m)
		default:
			floored, floor = true, m.spec.priority
			one = append(one, m)
		}
	}
	row := func(m *Macro) {
		flag := ' '
		if m.spec.fall {
			flag = 'F'
		}
		name := m.Name
		if name == "" {
			name = "#" + strconv.Itoa(m.Num)
		}
		c.Out(fmt.Sprintf("%% %c %10d %s", flag, m.spec.priority, name))
	}
	if len(fall) > 0 {
		c.Out("% All of the following macros would be applied:")
		for _, m := range fall {
			row(m)
		}
	}
	if len(one) > 0 {
		also := ""
		if len(fall) > 0 {
			also = "also "
		}
		c.Out("% One of the following macros would " + also + "be applied:")
		for _, m := range one {
			row(m)
		}
	}
	if len(no) > 0 {
		c.Out("% The following matching macros would not be applied:")
		for _, m := range no {
			row(m)
		}
	}
	n := len(fall)
	if len(one) > 0 {
		n++
	}
	verb, s := "Text would have triggered", "s"
	if hooks {
		verb = "Event would have hooked"
	}
	if n == 1 {
		s = ""
	}
	c.Out(fmt.Sprintf("%% %s %d macro%s.", verb, n, s))
	return Int(int64(n))
}

// triggerCommand is /trigger [-g] [-w[world]] [-h<event>] [-n|-l] text.
func (in *Interp) triggerCommand(c *Call) Value {
	args := strings.TrimLeft(c.Args, " \t")
	global, only, listing := false, false, false
	world, event := in.Here(), ""
	for strings.HasPrefix(args, "-") && len(args) > 1 {
		word, rest, err := cutOption(args, "wh")
		if err != nil {
			return in.reportOption("TRIGGER", err)
		}
		args = strings.TrimLeft(rest, " \t")
		if word == "--" {
			break
		}
		switch word[1] {
		case 'g':
			global = true
		case 'n', 'l':
			listing = true
		case 'w':
			only = true
			if word[2:] != "" {
				world = word[2:]
			}
		case 'h':
			event = word[2:]
		default:
			return c.report("invalid option")
		}
	}
	if err := in.Policy.CheckAll(c.f.who, "define", "lines"); err != nil {
		return c.report("%s", err)
	}
	if err := in.Policy.CheckWorld(c.f.who, world); err != nil {
		return c.report("%s", err)
	}
	if event != "" {
		return in.triggerHook(c, event, args, world, listing)
	}
	p := in.newPass()
	p.text, p.world, p.cause = args, world, c.f.who
	p.global, p.only = global || world == "" && !only, only
	p.cands = in.trig.candidates(args, p.cands)
	if listing {
		var found []*Macro
		for _, m := range p.cands {
			if in.matches(p, m) {
				found = append(found, m)
			}
		}
		in.freePass(p)
		return in.list(c, p, found, false)
	}
	if in.full() {
		in.freePass(p)
		return Int(0)
	}
	f := in.pushPass(p, c.ret)
	f.negate = c.negate
	f.args = c.f.args
	c.deferred = true
	return Value{}
}

// quick defines the unnamed trigger of /gag, /hilite and /trigpc, and the hook
// of /hook. They split at the first "=" (MAC-43).
func (in *Interp) quick(c *Call, pattern, body string, options ...DefOption) Value {
	m := &Macro{Body: body, Options: options, smap: c.here(body), Site: in.site()}
	if !in.define(m, c.f.who) {
		return Int(0)
	}
	return Int(int64(m.Num))
}

func splitEq(args string) (pattern, body string) {
	pattern, body, _ = strings.Cut(args, "=")
	return strings.Trim(pattern, " \t"), strings.TrimLeft(body, " \t")
}

func (in *Interp) registerTriggers() {
	in.passFn = in.passStep
	in.command0("list", in.listMacros)
	in.registerVersion()
	in.command0("trigger", in.triggerCommand)
	in.command0("whence", in.whence)
	gag := func(c *Call, name, message, priority, attrs string) Value {
		pattern, body := splitEq(c.Args)
		if pattern == "" && body == "" {
			if !in.setting(c, in.vars[name], "on") {
				return Int(0)
			}
			c.Out(message)
			return Int(0)
		}
		return in.quick(c, pattern, body, DefOption{'p', in.text(priority)}, DefOption{'t', pattern}, DefOption{'a', attrs})
	}
	in.command0("gag", func(c *Call) Value { return gag(c, "gag", "% Gags enabled.", "gpri", "g") })
	in.command0("hilite", func(c *Call) Value { return gag(c, "hilite", "% Hilites enabled.", "hpri", "h") })
	in.command0("trigpc", func(c *Call) Value {
		rest, nums := c.Args, [2]string{}
		for i := range nums {
			word, r, _ := strings.Cut(strings.TrimLeft(rest, " \t"), " ")
			if _, err := strconv.Atoi(word); err != nil {
				return c.report("invalid or missing numeric argument")
			}
			nums[i], rest = word, r
		}
		pattern, body := splitEq(rest)
		return in.quick(c, pattern, body, DefOption{'p', nums[0]}, DefOption{'c', nums[1]}, DefOption{'t', pattern})
	})
	in.RegisterFunction(&Function{Name: "substitute", Min: 1, Max: 3, Fn: func(c *Call, a []Value) (Value, error) {
		return in.substitute(c, a)
	}})
}

// WorldHost is implemented by a host that knows its worlds; /def -w then
// rejects a name that is not one of them.
type WorldHost interface{ HasWorld(name string) bool }

// listMacros is /list [name]: each macro as the /def that would make it. The
// status is the number of the last one shown.
func (in *Interp) listMacros(c *Call) Value {
	var name Matcher
	if pattern := strings.TrimSpace(c.Args); pattern != "" {
		m, err := in.matcher(MatchGlob, pattern)
		if err != nil {
			return c.report("%s", err)
		}
		name = m
	}
	nums := make([]int, 0, len(in.numbered))
	for n := range in.numbered {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	last := 0
	for _, n := range nums {
		m := in.numbered[n]
		if !perm.Resolves(c.f.who, m.Principal.SelfRank()) {
			continue
		}
		if name != nil {
			if _, ok := name.Match(m.Name); !ok {
				continue
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%% %d: /def ", m.Num)
		for _, o := range m.Options {
			switch {
			case o.Letter == 't' || o.Letter == 'h' || o.Letter == 'T' || o.Letter == 'b' || o.Letter == 'B':
				fmt.Fprintf(&b, "-%c\"%s\" ", o.Letter, strings.ReplaceAll(o.Arg, "\"", "\\\""))
			case (o.Letter == 'p' || o.Letter == 'n' || o.Letter == 'c') && (m.spec.pattern != nil || m.spec.events != 0 || m.spec.user != ""):
				fmt.Fprintf(&b, "-%c%s ", o.Letter, o.Arg)
			}
		}
		b.WriteString(m.Name)
		b.WriteByte(' ')
		if m.Body != "" {
			b.WriteString("= " + m.Body)
		}
		c.Out(b.String())
		last = m.Num
	}
	return Int(int64(last))
}

// cutEvent is the name in "user:name".
func cutEvent(spec string) (string, bool) {
	if len(spec) >= len(userEvent) && strings.EqualFold(spec[:len(userEvent)], userEvent) {
		return spec[len(userEvent):], true
	}
	return "", false
}
