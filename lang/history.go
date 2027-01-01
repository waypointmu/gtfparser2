package lang

// Core history (HIST-01..08): the input, local, global and per-world buffers,
// /recall, /recordline and /histsize. The buffers are data.Store rings. A host
// may supply a history of its own, which /recall then shows, and may receive
// every line the engine records.

import (
	"errors"
	"fmt"
	"github.com/waypointmu/gtfparser2/v2/attr"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser2/v2/internal/data"
)

// HistoryKind names a history.
type HistoryKind uint8

const (
	HistoryInput  HistoryKind = iota // lines typed
	HistoryLocal                     // output of the client itself
	HistoryGlobal                    // every world's lines and local output
	HistoryWorld                     // one world's lines
)

var historyNames = [...]string{"input", "local", "global", "world"}

// HistoryID is one history. World is set only for HistoryWorld.
type HistoryID struct {
	Kind  HistoryKind
	World string
}

// HistorySpan gives attributes to the bytes Start to End of a line.
type HistorySpan = attr.Span

// HistoryLine is a recorded line with all that is needed to show it again.
type HistoryLine struct {
	Num    int // from 1 in its history, never reused; 0 from a host is its position
	Text   string
	Time   time.Time
	Attrs  string        // line attributes, as /def -a writes them
	Spans  []HistorySpan // attributes of parts of Text
	Styled any           // the host's own form of the line, returned unchanged
	Error  bool          // a diagnostic: /recall leaves it out without -e
}

// HistoryOrigin says where a recorded line came from.
type HistoryOrigin uint8

const (
	FromOutput HistoryOrigin = iota // shown by the engine
	FromWorld                       // received from a world
	FromInput                       // typed
	FromScript                      // /recordline
	FromHost                        // given to RecordHistory
)

// HistoryRecord is a recorded line and the histories it went into.
type HistoryRecord struct {
	Line   HistoryLine // Num is not set: it differs between histories
	Origin HistoryOrigin
	Input  bool
	Local  bool
	Global bool
	World  string
}

// HistorySupplier is a Host that keeps a history of its own. ok false leaves
// that history to the engine's buffer. Lines are oldest first and are only read.
type HistorySupplier interface {
	History(id HistoryID) (lines []HistoryLine, ok bool)
}

// HistoryReceiver is a Host that is told of every line the engine records.
type HistoryReceiver interface{ Recorded(HistoryRecord) }

// RecallDisplayer is a Host that shows a recalled line with its attributes.
// prefix is the line number and time asked for; Spans are offsets into l.Text.
type RecallDisplayer interface {
	EchoRecalled(prefix string, l HistoryLine)
}

const (
	inputCapacity  = 100
	localCapacity  = 100
	globalCapacity = 1000
	maxCapacity    = 1 << 20
	maxWorlds      = 256 // world histories a script can make
)

type histBuf struct {
	s        *data.Store[HistoryLine]
	capacity int
	next     int // the number of the newest line
	last     string
}

func newHistBuf(capacity int) *histBuf {
	return &histBuf{s: data.NewStore[HistoryLine](false, 0), capacity: capacity}
}

func (b *histBuf) add(l HistoryLine) {
	for b.s.Len() >= b.capacity {
		b.s.DropFront()
	}
	b.next++
	l.Num = b.next
	b.s.Append(data.Entry[HistoryLine]{Val: l})
}

func (b *histBuf) resize(capacity int) {
	b.capacity = capacity
	for b.s.Len() > capacity {
		b.s.DropFront()
	}
}

func (b *histBuf) lines() []HistoryLine {
	out := make([]HistoryLine, 0, b.s.Len())
	b.s.All(func(_ int, e *data.Entry[HistoryLine]) bool { out = append(out, e.Val); return true })
	return out
}

type history struct {
	input, local, global *histBuf
	edit                 *histBuf // for line editing: typed lines only (HIST-02)
	worlds               map[string]*histBuf
	lastName             string // the world last recorded, and its buffer
	lastWorld            *histBuf
	secret               bool // input is not to be kept
}

func (in *Interp) histsize() int {
	return min(max(in.intVar(in.vHistsize, 1000), 1), maxCapacity)
}

// worldHistory is the buffer of a world, made if wanted.
func (in *Interp) worldHistory(name string, create bool) *histBuf {
	h := &in.hist
	if h.lastWorld != nil && name == h.lastName {
		return h.lastWorld
	}
	key := strings.ToLower(name)
	b := h.worlds[key]
	if b == nil {
		if !create || len(h.worlds) >= maxWorlds {
			return nil
		}
		if h.worlds == nil {
			h.worlds = map[string]*histBuf{}
		}
		b = newHistBuf(in.histsize())
		h.worlds[key] = b
	}
	h.lastName, h.lastWorld = name, b
	return b
}

// record puts a line in the histories r names and tells the host.
func (in *Interp) record(r *HistoryRecord) {
	if in.testing != nil {
		return
	}
	h := &in.hist
	if r.Input {
		if b := h.input; b.next == 0 || b.last != r.Line.Text {
			b.add(r.Line)
			b.last = r.Line.Text
		}
	}
	if r.Local {
		h.local.add(r.Line)
	}
	if r.Global {
		h.global.add(r.Line)
	}
	if r.World != "" {
		if b := in.worldHistory(r.World, true); b != nil {
			b.add(r.Line)
		}
	}
	if len(in.logs) > 0 {
		in.writeLogs(r)
	}
	if x, ok := in.Host.(HistoryReceiver); ok {
		x.Recorded(*r)
	}
}

// RecordHistory adds a line of the host's own. A world line goes into the
// global history too, as a local one does.
func (in *Interp) RecordHistory(id HistoryID, l HistoryLine) {
	if l.Time.IsZero() {
		l.Time = in.Now()
	}
	r := HistoryRecord{Line: l, Origin: FromHost}
	r.route(id)
	in.record(&r)
}

func (r *HistoryRecord) route(id HistoryID) {
	switch id.Kind {
	case HistoryInput:
		r.Input = true
	case HistoryLocal:
		r.Local, r.Global = true, true
	case HistoryGlobal:
		r.Global = true
	case HistoryWorld:
		r.World, r.Global = id.World, true
	}
}

// History returns a history as /recall sees it: the host's if it supplies one.
func (in *Interp) History(id HistoryID) []HistoryLine {
	if x, ok := in.Host.(HistorySupplier); ok {
		if lines, ok := x.History(id); ok {
			return lines
		}
	}
	var b *histBuf
	switch id.Kind {
	case HistoryInput:
		b = in.hist.input
	case HistoryLocal:
		b = in.hist.local
	case HistoryGlobal:
		b = in.hist.global
	case HistoryWorld:
		b = in.worldHistory(id.World, false)
	}
	if b == nil {
		return nil
	}
	return b.lines()
}

// EditHistory is the lines submitted, for line editing (HIST-02).
func (in *Interp) EditHistory() []string {
	var out []string
	for _, l := range in.hist.edit.lines() {
		out = append(out, l.Text)
	}
	return out
}

// SetSecretInput keeps what is typed out of the histories, as while a server
// has echo off.
func (in *Interp) SetSecretInput(on bool) { in.hist.secret = on }

// show prints a line of output and records it, in the history of the world it
// was made for too.
func (in *Interp) show(line string) { in.showStyled(line, nil) }

func (in *Interp) showStyled(line string, spans []HistorySpan) {
	if in.app.ceil.Output > 0 && !in.spend(len(line)) {
		return
	}
	if h, ok := in.Host.(AttrEchoer); ok && len(spans) > 0 {
		h.EchoAttr(line, "", spans, "")
	} else {
		in.Host.Echo(line)
	}
	in.record(&HistoryRecord{Line: HistoryLine{Text: line, Time: in.Now(), Spans: spans}, Local: true, Global: true, World: in.Here()})
}

// warn prints a diagnostic and records it as one.
func (in *Interp) warn(line string) {
	in.diagnostics++
	in.warnHost(line)
	in.record(&HistoryRecord{Line: HistoryLine{Text: line, Time: in.Now(), Error: true}, Local: true, Global: true,
		World: in.Here()})
}

// recordMessage records an event's message, which belongs to a world if the
// event has one.
func (in *Interp) recordMessage(msg, world string, a lineAttrs, spans []HistorySpan) {
	if a.nohistory {
		return
	}
	r := HistoryRecord{Line: HistoryLine{Text: msg, Time: in.Now(), Attrs: a.String(), Spans: spans}, Global: true, World: world}
	r.Local = world == ""
	in.record(&r)
}

// recordReceived records a line from a world as it is to be shown.
func (in *Interp) recordReceived(world, attrs string, styled any, res *LineResult) {
	var a lineAttrs
	if attrs != "" {
		a, _ = parseAttrs(attrs, "")
	}
	if a.nohistory || res.NoHistory {
		return
	}
	a.add(lineAttrs{gag: res.Gag, nolog: res.NoLog, noactivity: res.NoActivity, bell: res.Bell, style: res.Attrs})
	if res.Changed {
		styled = nil // it showed the text before substitute()
	}
	r := HistoryRecord{Line: HistoryLine{Text: res.Text, Time: in.Now(), Attrs: a.String(), Spans: res.Spans, Styled: styled},
		Origin: FromWorld, Global: true, World: world}
	in.record(&r)
}

// recordTyped records a line the person entered.
func (in *Interp) recordTyped(line string) {
	if in.secretInput() {
		return
	}
	l := HistoryLine{Text: line, Time: in.Now()}
	if b := in.hist.edit; line != "" && (b.next == 0 || b.last != line) {
		b.resize(in.histsize())
		b.add(l)
		b.last = line
	}
	in.record(&HistoryRecord{Line: l, Origin: FromInput, Input: true})
}

// String writes the list in a form parseAttrs reads back.
func (a lineAttrs) String() string {
	if a.empty() {
		return ""
	}
	var s []string
	for _, f := range []struct {
		on     bool
		letter string
	}{{a.gag, "g"}, {a.nohistory, "G"}, {a.nolog, "L"}, {a.noactivity, "A"}, {a.bell, "b"}} {
		if f.on {
			s = append(s, f.letter)
		}
	}
	if a.style != "" {
		s = append(s, a.style)
	}
	return strings.Join(s, ",")
}

// mayRecall checks the capabilities a history needs (CAP-17). A jailed script
// has only its own world's.
func (in *Interp) mayRecall(c *Call, id HistoryID) error {
	who := c.f.who
	if err := in.Policy.Check(who, "history"); err != nil {
		return err
	}
	switch id.Kind {
	case HistoryInput:
		if err := in.Policy.Check(who, "input"); err != nil {
			return err
		}
	case HistoryGlobal, HistoryWorld:
		if err := in.Policy.Check(who, "lines"); err != nil {
			return err
		}
	}
	if who.Jailed() {
		if j := who.Jail(); j == nil || id.Kind != HistoryWorld || !strings.EqualFold(j.World, id.World) {
			return fmt.Errorf("the %s history is outside the jail", historyNames[id.Kind])
		}
	}
	return nil
}

// histSelector holds the letters l, i, g and w of the history commands. rest is
// what follows the letter in its word.
type histSelector struct {
	id  HistoryID
	set bool
}

func (in *Interp) selectHistory(s *histSelector, letter byte, rest string) error {
	if s.set {
		return optionError{letter, "only one of the -ligw options may be used."}
	}
	s.set = true
	switch letter {
	case 'l':
		s.id.Kind = HistoryLocal
	case 'i':
		s.id.Kind = HistoryInput
	case 'g':
		s.id.Kind = HistoryGlobal
	case 'w':
		if rest == "" {
			rest = in.Here()
		}
		known := rest != ""
		if h, ok := in.Host.(WorldHost); ok && known {
			known = h.HasWorld(rest) || in.worldHistory(rest, false) != nil
		}
		if !known {
			return optionError{letter, "No world " + rest}
		}
		s.id = HistoryID{HistoryWorld, rest}
	}
	return nil
}

// optionWord takes the next word of args, with quotes around any part of it
// removed.
func optionWord(args string) (word, rest string) {
	var b strings.Builder
	quote := byte(0)
	i := 0
	for ; i < len(args); i++ {
		switch c := args[i]; {
		case quote != 0 && c == '\\' && i+1 < len(args):
			i++
			b.WriteByte(args[i])
		case c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\'' || c == '`'):
			quote = c
		case quote == 0 && (c == ' ' || c == '\t'):
			return b.String(), strings.TrimLeft(args[i:], " \t")
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), ""
}

type recallSpec struct {
	sel                   histSelector
	times                 string // -t format
	stamp                 bool
	invert, quiet, number bool
	errors                bool   // -e: diagnostics too
	shown                 string // -a: attributes not applied
	style                 MatchStyle
	after, before         int
}

const recallOptions = "options: -lig -w<string> -a<string> -f<string> -t<string> -m<string> -vq -A<integer> -B<integer> -C<integer>"

// optionError is an error in one option, which the message names.
type optionError struct {
	option  byte
	message string
}

func (e optionError) Error() string { return e.message }

// reportOption prints a history command's error under its own name, whatever
// macro runs it.
func (in *Interp) reportOption(command string, err error) Value {
	var bad optionError
	if errors.As(err, &bad) {
		command += " -" + string(bad.option)
	}
	in.reportIn(command, "%s", err)
	return Int(0)
}

func (in *Interp) recallOptions(args string) (o recallSpec, rest string, err error) {
	o.style = MatchGlob
	if in.vMatching.isSet {
		o.style = MatchStyle(in.vMatching.global.n)
	}
	rest = strings.TrimLeft(args, " \t")
	for len(rest) > 0 && rest[0] == '-' {
		word, r, err := cutOption(rest, "wtamfABC")
		if err != nil {
			return o, rest, err
		}
		rest = strings.TrimLeft(r, " \t")
		if word == "-" || word == "--" {
			return o, rest, nil
		}
	letters:
		for i := 1; i < len(word); i++ {
			arg := word[i+1:]
			switch c := word[i]; c {
			case 'l', 'i', 'g', 'w':
				if err := in.selectHistory(&o.sel, c, arg); err != nil {
					return o, rest, err
				}
				if c == 'w' {
					break letters
				}
			case 'v':
				o.invert = true
			case 'q':
				o.quiet = true
			case 'e':
				o.errors = true
			case 't':
				o.stamp, o.times = true, arg
				break letters
			case 'a':
				if _, ok := parseAttrs(arg, ""); !ok {
					return o, rest, fmt.Errorf("invalid display attribute '%s'", arg)
				}
				o.shown = arg
				break letters
			case 'f':
				break letters
			case 'm':
				st, ok := in.matchStyle(arg)
				if !ok {
					return o, rest, fmt.Errorf(`Invalid -m value "%s".  Valid values are: simple (0), glob (1), regexp (2), substr (3)`, arg)
				}
				o.style = st
				break letters
			case 'A', 'B', 'C':
				if arg == "" {
					return o, rest, optionError{c, "expression syntax error: expected operand, found end of body."}
				}
				n, err := strconv.Atoi(arg)
				if err != nil {
					n = 0
				}
				n = max(n, 0)
				if c != 'B' {
					o.after = n
				}
				if c != 'A' {
					o.before = n
				}
				break letters
			default:
				return o, rest, optionError{c, "invalid option"}
			}
		}
	}
	return o, rest, nil
}

// recallRange is the range argument of /recall (HIST-06).
type recallRange struct {
	last    int // the last so many lines, or -1
	matches int // the last so many matching lines, or -1
	back    int // the n-th previous line, if not 0
	from    int // line numbers
	to      int
	since   time.Time // times
	until   time.Time
}

var errRangeLarge = errors.New("integer value too large")

// rangeValue reads a number or a time (h:mm[:ss] or seconds.fraction) at the
// start of s.
func rangeValue(s string) (n int, d time.Duration, isTime bool, rest string, err error) {
	i := 0
	for i < len(s) && (isDigit(s[i]) || s[i] == ':' || s[i] == '.') {
		i++
	}
	word, rest := s[:i], s[i:]
	switch {
	case word == "" || !isDigit(word[0]):
		return 0, 0, false, s, nil
	case strings.ContainsRune(word, ':'):
		var secs int64
		parts := strings.Split(word, ":")
		if len(parts) > 3 {
			return 0, 0, false, s, nil
		}
		for k, p := range parts {
			v, err := strconv.ParseInt(p, 10, 32)
			if err != nil {
				return 0, 0, false, s, errRangeLarge
			}
			secs += v * []int64{3600, 60, 1}[k]
		}
		return 0, time.Duration(secs) * time.Second, true, rest, nil
	case strings.ContainsRune(word, '.'):
		f, err := strconv.ParseFloat(word, 64)
		if err != nil || f > 9e9 {
			return 0, 0, false, s, errRangeLarge
		}
		return 0, time.Duration(f * float64(time.Second)), true, rest, nil
	}
	v, err := strconv.ParseInt(word, 10, 64)
	if err != nil {
		return 0, 0, false, s, errRangeLarge
	}
	return int(min(v, math.MaxInt32)), 0, false, rest, nil
}

// parseRange reads the range at the start of s and returns what follows it.
func parseRange(s string, now time.Time) (r recallRange, rest string, err error) {
	r = recallRange{last: -1, matches: -1}
	whole := s
	bad := func(at string) error { return fmt.Errorf("extra characters after recall range: %s", at) }
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case s == "":
		return r, "", errors.New("missing arguments")
	case s[0] == '/' || s[0] == '-':
		// Both take a whole number only.
		i := 1
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		n, err := strconv.Atoi("0" + s[1:i])
		if err != nil || n > math.MaxInt32 {
			return r, "", errRangeLarge
		}
		rest = s[i:]
		switch {
		case s[0] == '/':
			r.matches = n
		case n == 0:
			r.last = 0
		default:
			r.back = n // the n-th previous line alone
		}
	default:
		n, d, isTime, after, err := rangeValue(s)
		if err != nil {
			return r, "", err
		}
		if after == s {
			return r, "", bad(whole)
		}
		rest = after
		if !strings.HasPrefix(rest, "-") {
			if isTime {
				r.since = now.Add(-d)
			} else {
				r.last = n
			}
			break
		}
		r.from, r.to = n, math.MaxInt
		if isTime {
			r.from, r.since = 0, day.Add(d)
		}
		n2, d2, time2, after2, err := rangeValue(rest[1:])
		if err != nil {
			return r, "", err
		}
		if after2 != rest[1:] {
			if time2 {
				r.until = day.Add(d2)
			} else {
				r.to = n2
			}
		}
		rest = after2
	}
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return r, "", bad(rest)
	}
	return r, strings.TrimLeft(rest, " \t"), nil
}

type recalled struct {
	sep    bool // the "--" between groups of context
	prefix string
	line   HistoryLine
}

// recallLines selects what /recall args shows (HIST-03, HIST-05, HIST-06).
// total is the length of the history searched.
func (in *Interp) recallLines(c *Call, args string) (o recallSpec, out []recalled, total int, err error) {
	o, rest, err := in.recallOptions(args)
	if err != nil {
		return o, nil, 0, err
	}
	if rest != "" && rest[0] == '#' {
		o.number, rest = true, strings.TrimLeft(rest[1:], " \t")
	}
	r, pattern, err := parseRange(rest, in.Now())
	if err != nil {
		return o, nil, 0, err
	}
	if !o.sel.set {
		o.sel.id = HistoryID{Kind: HistoryGlobal}
		if here := in.Here(); here != "" {
			o.sel.id = HistoryID{HistoryWorld, here}
		}
	}
	if err := in.mayRecall(c, o.sel.id); err != nil {
		return o, nil, 0, err
	}
	var m Matcher
	if pattern != "" {
		if m, err = in.matcher(o.style, pattern); err != nil {
			return o, nil, 0, err
		}
	}
	lines := in.History(o.sel.id)
	n := len(lines)
	num := func(i int) int {
		if lines[i].Num != 0 {
			return lines[i].Num
		}
		return i + 1
	}
	gagging := in.enumOn(in.vGag) && !strings.Contains(o.shown, "g")
	hidden := func(i int) bool {
		if lines[i].Error && !o.errors {
			return true
		}
		if !gagging || lines[i].Attrs == "" {
			return false
		}
		a, _ := parseAttrs(lines[i].Attrs, "")
		return a.gag
	}
	first := 0
	if r.last >= 0 {
		first = max(n-r.last, 0)
	}
	newest := n - 1
	if r.back > 0 { // the n-th previous line alone
		newest = n - r.back
		first = max(newest, 0)
	}
	var hits []int
	for i := newest; i >= first; i-- {
		if r.matches >= 0 && len(hits) >= r.matches {
			break
		}
		l := &lines[i]
		if r.to != 0 || r.from != 0 {
			if num(i) < r.from || num(i) > r.to {
				continue
			}
		}
		if !r.since.IsZero() && l.Time.Before(r.since) || !r.until.IsZero() && l.Time.After(r.until) || hidden(i) {
			continue
		}
		if m != nil {
			if _, ok := m.Match(l.Text); ok == o.invert {
				continue
			}
		} else if o.invert {
			continue
		}
		hits = append(hits, i)
	}
	format := o.times
	if o.stamp && format == "" {
		format = "[" + in.text("time_format") + "]"
	}
	format += " "
	add := func(i int) {
		l := lines[i]
		l.Num = num(i)
		var prefix string
		if o.number {
			prefix = strconv.Itoa(l.Num) + ": "
		}
		if o.stamp {
			prefix += formatTime(format, l.Time)
		}
		if o.shown != "" {
			l.Attrs, l.Spans, l.Styled = "", nil, nil
		}
		out = append(out, recalled{prefix: prefix, line: l})
	}
	next := 0 // the first line not yet shown
	for k := len(hits) - 1; k >= 0; k-- {
		i := hits[k]
		lo, hi := max(i-min(o.before, n), next), min(i+min(o.after, n), n-1)
		if k > 0 {
			hi = min(hi, hits[k-1]-1)
		}
		if (o.before > 0 || o.after > 0) && len(out) > 0 && lo > next {
			out = append(out, recalled{sep: true})
		}
		for j := lo; j <= hi; j++ {
			if j == i || !hidden(j) {
				add(j)
			}
		}
		next = max(next, hi+1)
	}
	return o, out, n, nil
}

// recall is /recall and recall().
func (in *Interp) recall(c *Call, args string) Value {
	o, lines, total, err := in.recallLines(c, args)
	if err != nil {
		in.reportOption("RECALL", err)
		var bad optionError
		if errors.As(err, &bad) && bad.message == "invalid option" {
			in.reportIn("RECALL", recallOptions)
		}
		return Int(0)
	}
	_, screen := c.f.out.(screenSink)
	frame := screen && !o.quiet && total > 0
	if frame {
		in.Host.Echo("================ Recall start ================")
	}
	count := 0
	for _, r := range lines {
		text := "--"
		if !r.sep {
			count++
			text = r.prefix + r.line.Text
		}
		if !screen {
			c.Out(text)
			continue
		}
		if x, ok := in.Host.(RecallDisplayer); ok && !r.sep {
			x.EchoRecalled(r.prefix, r.line)
		} else {
			in.Host.Echo(text)
		}
		// Only quiet output is output like any other, and kept again.
		if o.quiet {
			l := HistoryLine{Text: text, Time: in.Now()}
			if !r.sep {
				l.Attrs, l.Styled = r.line.Attrs, r.line.Styled
				if r.prefix != "" {
					l.Styled = nil
				}
				for _, s := range r.line.Spans {
					l.Spans = append(l.Spans, HistorySpan{Start: s.Start + len(r.prefix), End: s.End + len(r.prefix), Attrs: s.Attrs})
				}
			}
			in.record(&HistoryRecord{Line: l, Local: true, Global: true})
		}
	}
	if frame {
		in.Host.Echo("================= Recall end =================")
	}
	return Int(int64(count))
}

// markupStyled is markup of text that has attributes already: they move with
// their characters, and a code's attributes replace them.
func markupStyled(s string, spans []HistorySpan) (string, []HistorySpan, error) {
	if spans == nil {
		return markup(s)
	}
	// Each attributed piece is decoded in the style in force where it starts.
	var b textBuilder
	at, code := 0, ""
	piece := func(to int, attrs string) error {
		if at >= to {
			return nil
		}
		part := s[at:to]
		at = to
		text, marked, err := markup(code + part)
		if err != nil {
			return err
		}
		if attrs != "" {
			marked = underline(text, attrs, marked)
		}
		if i := strings.LastIndex(part, "@{"); i >= 0 {
			if j := strings.IndexByte(part[i:], '}'); j >= 0 {
				code = part[i : i+j+1]
			}
		}
		b.add(text, marked)
		return nil
	}
	for _, sp := range spans {
		if err := piece(sp.Start, ""); err != nil {
			return "", nil, err
		}
		if err := piece(sp.End, sp.Attrs); err != nil {
			return "", nil, err
		}
	}
	if err := piece(len(s), ""); err != nil {
		return "", nil, err
	}
	return b.String(), b.spans, nil
}

// markup turns @{...} codes into spans; @@ is @ (HIST-04).
func markup(s string) (string, []HistorySpan, error) {
	var b strings.Builder
	var spans []HistorySpan
	style, from := "", 0
	end := func() {
		if style != "" && b.Len() > from {
			spans = append(spans, HistorySpan{Start: from, End: b.Len(), Attrs: style})
		}
		from = b.Len()
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '@' && i+1 < len(s) {
			if s[i+1] == '@' {
				b.WriteByte('@')
				i++
				continue
			}
			if s[i+1] == '{' {
				n := strings.IndexByte(s[i+2:], '}')
				if n < 0 {
					return "", nil, fmt.Errorf("unmatched @{")
				}
				code := s[i+2 : i+2+n]
				a, ok := parseAttrs(code, "")
				if !ok {
					return "", nil, fmt.Errorf("invalid display attribute '%s'", code)
				}
				end()
				if code != "x" { // exclusive: it changes nothing here
					style = a.style
				}
				i += 2 + n
				continue
			}
		}
		b.WriteByte(s[i])
	}
	end()
	return b.String(), spans, nil
}

// recordline is /recordline [sel] [-t<time>] [-a<attrs>] [-p] text (HIST-04).
func (in *Interp) recordline(c *Call) Value {
	var sel histSelector
	var when time.Time
	var a lineAttrs
	codes := false
	rest := strings.TrimLeft(c.Args, " \t")
	for len(rest) > 0 && rest[0] == '-' {
		word, r, err := cutOption(rest, "wta")
		if err != nil {
			return in.reportOption("RECORDLINE", err)
		}
		rest = r // one blank: the text keeps the rest
		if word == "-" || word == "--" {
			break
		}
	letters:
		for i := 1; i < len(word); i++ {
			arg := word[i+1:]
			switch letter := word[i]; letter {
			case 'l', 'i', 'g', 'w':
				if err := in.selectHistory(&sel, letter, arg); err != nil {
					return in.reportOption("RECORDLINE", err)
				}
				if letter == 'w' {
					break letters
				}
			case 't':
				n, d, isTime, after, err := rangeValue(arg)
				if err != nil || after != "" || arg == "" {
					return c.report("invalid time '%s'", arg)
				}
				if !isTime {
					d = time.Duration(n) * time.Second
				}
				when = time.Unix(0, int64(d))
				break letters
			case 'a':
				x, ok := parseAttrs(arg, in.text("hiliteattr"))
				if !ok {
					return c.report("invalid display attribute '%s'", arg)
				}
				a.add(x)
				break letters
			case 'p':
				codes = true
			default:
				in.reportIn("RECORDLINE -"+string(letter), "invalid option")
				return Int(0)
			}
		}
	}
	if !sel.set {
		sel.id = HistoryID{Kind: HistoryGlobal}
	}
	if err := in.mayRecall(c, sel.id); err != nil {
		return c.report("%s", err)
	}
	l := HistoryLine{Text: rest, Time: when}
	if when.IsZero() {
		l.Time = in.Now()
	}
	if codes {
		var err error
		if l.Text, l.Spans, err = markup(rest); err != nil {
			return c.report("%s", err)
		}
	}
	if a.nohistory {
		return Int(1)
	}
	l.Attrs = a.String()
	r := HistoryRecord{Line: l, Origin: FromScript}
	r.route(sel.id)
	in.record(&r)
	return Int(1)
}

// histsizeCommand is /histsize [-l|-i|-g|-w] [size] (HIST-08).
func (in *Interp) histsizeCommand(c *Call) Value {
	var sel histSelector
	rest := strings.TrimSpace(c.Args)
	for len(rest) > 0 && rest[0] == '-' {
		word, r, err := cutOption(rest, "w")
		if err != nil {
			return in.reportOption("HISTSIZE", err)
		}
		rest = strings.TrimLeft(r, " \t")
		if word == "-" || word == "--" {
			break
		}
	letters:
		for i := 1; i < len(word); i++ {
			switch letter := word[i]; letter {
			case 'l', 'i', 'g', 'w':
				if err := in.selectHistory(&sel, letter, word[i+1:]); err != nil {
					return in.reportOption("HISTSIZE", err)
				}
				if letter == 'w' {
					break letters
				}
			default:
				in.reportIn("HISTSIZE -"+string(letter), "invalid option")
				in.reportIn("HISTSIZE", "options: -lgi -w<string>")
				return Int(0)
			}
		}
	}
	if !sel.set {
		sel.id = HistoryID{Kind: HistoryGlobal}
	}
	if err := in.mayRecall(c, sel.id); err != nil {
		return c.report("%s", err)
	}
	var b *histBuf
	switch sel.id.Kind {
	case HistoryInput:
		b = in.hist.input
	case HistoryLocal:
		b = in.hist.local
	case HistoryGlobal:
		b = in.hist.global
	case HistoryWorld:
		if b = in.worldHistory(sel.id.World, true); b == nil {
			return c.report("too many world histories")
		}
	}
	name := historyNames[sel.id.Kind]
	if rest == "" {
		c.Out(fmt.Sprintf("%% %s history capacity is %d lines.", name, b.capacity))
		return Int(int64(b.capacity))
	}
	size, err := strconv.Atoi(rest)
	if err != nil {
		return in.reportOption("HISTSIZE", errors.New("invalid or missing numeric argument"))
	}
	if size <= 0 {
		return Int(0)
	}
	b.resize(min(size, maxCapacity))
	c.Out(fmt.Sprintf("%% %s history capacity changed to %d lines.", name, b.capacity))
	return Int(int64(b.capacity))
}

func (in *Interp) registerHistory() {
	in.hist = history{input: newHistBuf(inputCapacity), local: newHistBuf(localCapacity),
		global: newHistBuf(globalCapacity), edit: newHistBuf(1000)}
	in.vHistsize = in.varCell("histsize")
	in.command0("recall", func(c *Call) Value { return in.recall(c, c.Args) })
	// The "options:" message stays tf's; -e is told of here (HIST-05).
	in.SetHelp("recall", "Shows stored lines. -e includes error messages, which are left out without it.",
		"/recall [-ligeq] [-w<world>] [-v] [-t<format>] [-a<attrs>] [-m<style>] [-A<n>] [-B<n>] [-C<n>] [#]range [pattern]")
	in.command0("recordline", in.recordline)
	in.command0("histsize", in.histsizeCommand)
	in.RegisterFunction(&Function{Name: "recall", Min: 1, Max: 1, Fn: func(c *Call, a []Value) (Value, error) {
		return in.recall(c, a[0].String()), nil
	}})
}
