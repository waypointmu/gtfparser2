package lang

import (
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type frameKind uint8

const (
	fMacro  frameKind = iota // a macro, trigger or hook body
	fEval                    // /eval or eval() text
	fLine                    // a typed line or a line of a file
	fExpr                    // an expression run for /test, /return, test()
	fNative                  // a Go step function (file loading)
)

// body frames are the units of abandonment (ERR-3) and of /return.
func (k frameKind) body() bool { return k <= fLine }

// retKind says what to do with a frame's result.
type retKind uint8

const (
	rNone   retKind = iota
	rCmd            // the status of the calling statement
	rValue          // a value in the calling expression
	rReturn         // /return: leave the calling body with it
	rResult         // /result: as rReturn, and print it
)

type sink interface {
	add(line string)
	addStyled(line string, spans []HistorySpan)
}

// lineQueue is lines waiting to be read, with their attributes. attrs is nil
// until a line has some, and then runs beside lines.
type lineQueue struct {
	lines []string
	attrs [][]HistorySpan
}

func (q *lineQueue) add(s string) {
	q.lines = append(q.lines, s)
	if q.attrs != nil {
		q.attrs = append(q.attrs, nil)
	}
}

func (q *lineQueue) addStyled(s string, spans []HistorySpan) {
	if len(spans) > 0 && q.attrs == nil {
		q.attrs = make([][]HistorySpan, len(q.lines), len(q.lines)+1)
	}
	q.lines = append(q.lines, s)
	if q.attrs != nil {
		q.attrs = append(q.attrs, spans)
	}
}

// at is line i with its attributes.
func (q *lineQueue) at(i int) Value {
	if i < len(q.attrs) {
		return styled(q.lines[i], q.attrs[i])
	}
	return Str(q.lines[i])
}

// next takes the first line, if there is one.
func (q *lineQueue) next() (Value, bool) {
	if len(q.lines) == 0 {
		return Value{}, false
	}
	v := q.at(0)
	q.lines = q.lines[1:]
	if len(q.attrs) > 0 {
		q.attrs = q.attrs[1:]
	}
	return v, true
}

// joined is the lines as one value, a blank between them.
func (q *lineQueue) joined() Value {
	if q.attrs == nil {
		return Str(strings.Join(q.lines, " "))
	}
	var b textBuilder
	for i := range q.lines {
		if i > 0 {
			b.WriteByte(' ')
		}
		v := q.at(i)
		b.add(v.s, v.spans())
	}
	return b.value()
}

type bufSink struct{ lineQueue }

type screenSink struct{ in *Interp }

func (s screenSink) add(line string) { s.in.show(line) }

func (s screenSink) addStyled(line string, spans []HistorySpan) { s.in.showStyled(line, spans) }

// stream is the input of a piped command (LEX-21).
type stream struct{ lineQueue }

type savedIO struct {
	out     sink
	input   *stream
	scope   *scope
	capture bool
}

type frame struct {
	unnamed bool // evaluated text, and what it opens: %0 is empty
	p       *Proto
	who     *perm.Principal // authority of the running code
	pc      int
	stmt    int // index of the current statement
	base    int // value stack height on entry
	kind    frameKind
	ret     retKind
	own     scope
	scope   *scope
	args    *argList
	out     sink
	input   *stream
	saved   []savedIO
	status  Value
	value   Value // the value of the last command that produced one (EXP-25)
	isFunc  bool  // called as name()
	negate  bool  // called as /!name
	// hush marks the body of an invisible macro, unseen one that whoever
	// started the run may not read: neither is traced by %mecho.
	hush, unseen bool
	name         string
	native       func(*frame) bool // false when finished
	through      bool              // fNative: the code above keeps the name below
	load         *loading
	pass         *pass
	hook         *hookRun
	sync         *syncRun
	params       *argList  // returned to the pool when the frame is dropped
	ext          *frameExt // blocks and waits; nil until one is used
	lib          string    // library the code belongs to (/load -lib)
	bound        *boundary // set aside where authority changes (lanes.go)
	// switched marks a frame that runs in another context than the one below;
	// from is put back when it goes (context.go).
	switched bool
	from     *workspace
}

// exec is all the state of a run: a suspended run is just this, kept.
type exec struct {
	frames []*frame
	vals   []Value
	free   []*frame
}

func (x *exec) top() *frame { return x.frames[len(x.frames)-1] }

func (x *exec) push(v Value) { x.vals = append(x.vals, v) }

func (x *exec) pop() Value {
	v := x.vals[len(x.vals)-1]
	x.vals = x.vals[:len(x.vals)-1]
	return v
}

// argList holds positional parameters. Words are byte ranges of text.
type argList struct {
	name       string
	text       string
	start, end []int
	shifted    int
	// data holds the arguments of a function call as values when one is a
	// container, so that the body's {1} is that container; nil otherwise.
	data []Value
	// spans are the attributes of parts of text (D-08), nil for none.
	spans []HistorySpan
}

// splitArgs splits a command's argument text into words at blanks (SUB-4).
func splitArgs(name, text string) *argList {
	a := &argList{}
	a.split(name, text)
	return a
}

func (a *argList) split(name, text string) {
	a.name, a.text, a.shifted, a.data, a.spans = name, trimBlanks(text), 0, nil, nil
	a.start, a.end = a.start[:0], a.end[:0]
	s := a.text
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && s[j] != ' ' && s[j] != '\t' {
			j++
		}
		a.start, a.end = append(a.start, i), append(a.end, j)
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		i = j
	}
}

// trimBlanks is strings.Trim(s, " \t"), which is slow with two characters and
// runs on every call of a macro.
func trimBlanks(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

// splitStyled is split for text with attributes.
func (a *argList) splitStyled(name, text string, spans []HistorySpan) {
	a.split(name, text)
	if spans != nil {
		lead := len(text) - len(strings.TrimLeft(text, " \t"))
		a.spans = cutSpans(spans, lead, lead+len(a.text))
	}
}

// funcArgs makes each argument exactly one parameter (EXP-24).
func funcArgs(name string, args []Value) *argList {
	a := &argList{}
	a.join(name, args)
	return a
}

func (a *argList) join(name string, args []Value) {
	a.name, a.shifted, a.data, a.spans = name, 0, nil, nil
	a.start, a.end = a.start[:0], a.end[:0]
	for _, v := range args {
		if v.isData() {
			a.data = slices.Clone(args)
			for i := range a.data {
				a.data[i].share()
			}
			break
		}
	}
	if len(args) == 1 { // the text is the argument: nothing to build
		a.text, a.spans = args[0].String(), args[0].spans()
		a.start, a.end = append(a.start, 0), append(a.end, len(a.text))
		return
	}
	var b strings.Builder
	n := len(args)
	for _, v := range args {
		n += len(v.s)
	}
	b.Grow(n)
	for i, v := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		a.start = append(a.start, b.Len())
		if s := v.spans(); s != nil {
			a.spans = addSpans(a.spans, s, b.Len())
		}
		b.WriteString(v.String())
		a.end = append(a.end, b.Len())
	}
	a.text = b.String()
}

func (a *argList) count() int { return len(a.start) - a.shifted }

// word returns parameter n, from 1.
func (a *argList) word(n int) string {
	if n < 1 || n > a.count() {
		return ""
	}
	i := a.shifted + n - 1
	return a.text[a.start[i]:a.end[i]]
}

// value is parameter n as an operand: the container, if it is one.
func (a *argList) value(n int) Value {
	if a.data != nil && n >= 1 && n <= a.count() {
		if v := a.data[a.shifted+n-1]; v.isData() {
			return v
		}
	}
	if a.spans != nil && n >= 1 && n <= a.count() {
		i := a.shifted + n - 1
		return a.part(a.start[i], a.end[i])
	}
	return Str(a.word(n))
}

// part is the bytes from to to of the text, with their attributes.
func (a *argList) part(from, to int) Value {
	if a.spans == nil {
		return Str(a.text[from:to])
	}
	return styled(a.text[from:to], cutSpans(a.spans, from, to))
}

// star, after and before are from and butLast as values with attributes.
func (a *argList) after(n int) Value {
	s := a.from(n)
	if a.spans == nil {
		return Str(s)
	}
	if n == 0 && a.shifted == 0 {
		return a.part(0, len(a.text))
	}
	if s == "" {
		return Str("")
	}
	return a.part(a.start[a.shifted+n], len(a.text))
}

func (a *argList) before(n int) Value {
	s := a.butLast(n)
	if a.spans == nil || s == "" {
		return Str(s)
	}
	return a.part(a.start[a.shifted], a.start[a.shifted]+len(s))
}

// from returns the text from word n+1 on (%-n); from(0) is %*.
func (a *argList) from(n int) string {
	if n == 0 && a.shifted == 0 {
		return a.text
	}
	if n >= a.count() {
		return ""
	}
	return a.text[a.start[a.shifted+n]:]
}

// butLast returns all but the last n words.
func (a *argList) butLast(n int) string {
	k := a.count() - n
	if k <= 0 {
		return ""
	}
	return a.text[a.start[a.shifted]:a.end[a.shifted+k-1]]
}

func (a *argList) shift(n int) bool {
	if n < 0 {
		return false
	}
	if n > a.count() {
		a.shifted = len(a.start)
		return false
	}
	a.shifted += n
	return true
}

// captures is the last regexp match (PAT-14).
type captures struct {
	text   string
	groups []int
	spans  []HistorySpan // attributes of text
}

func (c *captures) group(n int) string {
	if n < 0 || n >= len(c.groups)/2 || c.groups[2*n] < 0 {
		return ""
	}
	return c.text[c.groups[2*n]:c.groups[2*n+1]]
}

// value is a group, or a part of the text, with its attributes.
func (c *captures) value(from, to int) Value {
	if c.spans == nil {
		return Str(c.text[from:to])
	}
	return styled(c.text[from:to], cutSpans(c.spans, from, to))
}

func (in *Interp) selectorValue(f *frame, s selector) Value {
	a := f.args
	switch s.kind {
	case selArg:
		return a.value(s.n)
	case selStar:
		return a.after(0)
	case selCount:
		return Int(int64(a.count()))
	case selName:
		if f.unnamed {
			return Str("")
		}
		return Str(a.name)
	case selFrom:
		return a.after(s.n)
	case selLast:
		return a.value(a.count() - s.n + 1)
	case selButLst:
		return a.before(s.n)
	case selRandom:
		if a.count() == 0 {
			return Str("")
		}
		return a.value(1 + in.intN(a.count()))
	case selCap:
		if g := in.caps.groups; s.n >= 0 && s.n < len(g)/2 && g[2*s.n] >= 0 {
			return in.caps.value(g[2*s.n], g[2*s.n+1])
		}
	case selCapL:
		if len(in.caps.groups) > 1 {
			return in.caps.value(0, in.caps.groups[0])
		}
	case selCapR:
		if len(in.caps.groups) > 1 {
			return in.caps.value(in.caps.groups[1], len(in.caps.text))
		}
	}
	return Str("")
}

// frameExt is what only some frames have.
type frameExt struct {
	tries []tryMark   // the /try blocks it is inside
	iters []iteration // its running /foreach loops
	wait  *waitFrame  // /await, /async
}

func (f *frame) more() *frameExt {
	if f.ext == nil {
		f.ext = &frameExt{}
	}
	return f.ext
}
