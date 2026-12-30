package lang

// What translation needs of the engine; it translates nothing itself. A
// Translator of the host's does the work, as an operation a script can await,
// and a translated line can be put under the one it came from without running
// any trigger. Text typed while input is secret reaches neither.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// TranslateRequest is one text to translate.
type TranslateRequest struct {
	ID        int
	Text      string
	From, To  string // language tags; From "" is to be detected
	Direction string // "in" for received text, "out" for text to be sent, or ""
	World     string // of the script that asked
	Timeout   time.Duration
}

// TranslateHost is a Host that may translate. StartTranslation must not block;
// the end is reported with CompleteOpData (the translated string) on the
// engine's goroutine. CancelTranslation says the result is no longer wanted.
type TranslateHost interface {
	CanTranslate() bool
	StartTranslation(TranslateRequest) error
	CancelTranslation(id int)
}

// TranslationFailed reports why, before the operation is completed with the
// reason "error".
func (in *Interp) TranslationFailed(err error) { in.logScript("translate: " + err.Error()) }

// secretInput reports that what is typed is not to be kept or passed on.
func (in *Interp) secretInput() bool {
	return in.hist.secret || in.ext.echoOff || in.ctx != nil && in.ctx.secret
}

// SecretInput is secretInput for the application.
func (in *Interp) SecretInput() bool { return in.secretInput() }

func (in *Interp) translator() (TranslateHost, bool) {
	h, ok := in.Host.(TranslateHost)
	return h, ok && h.CanTranslate()
}

// opTranslate is op_translate(text, to [, from [, direction]]).
func (in *Interp) opTranslate(c *Call, a []Value) (Value, error) {
	if err := count(a, 2, 4); err != nil {
		return Value{}, err
	}
	r := TranslateRequest{Text: a[0].String(), To: a[1].String(), From: arg(a, 2), Direction: strings.ToLower(arg(a, 3))}
	if r.Direction != "" && r.Direction != "in" && r.Direction != "out" {
		return Value{}, errors.New(`direction is "in", "out" or ""`)
	}
	refusal := in.Policy.Check(c.f.who, "translate")
	if refusal == nil && in.secretInput() {
		// Whatever the text is said to be: it may be what was just typed.
		refusal = errors.New("translate: refused while input is secret")
	}
	o, ok := in.newOp(c, "translate", defaultOpTime, refusal)
	handle := Str(fmt.Sprintf("op:%d", o.id))
	if !ok {
		return handle, nil
	}
	h, can := in.translator()
	if !can {
		in.logScript("translate: not available in this client")
		in.endOp(o, "error", Str("not available"))
		return handle, nil
	}
	r.ID, r.World, r.Timeout = o.id, o.world.String(), defaultOpTime
	o.hostHasIt = true
	if err := h.StartTranslation(r); err != nil {
		in.TranslationFailed(err)
		o.hostHasIt = false
		in.endOp(o, "error", Str(""))
	}
	return handle, nil
}

// AddedLine is a line a script put under a received one.
type AddedLine struct {
	Text  string
	Attrs string
	Spans []HistorySpan
}

// UnderHost is a Host that can show a line under an earlier one, which it
// knows by the Ref it was given with it.
type UnderHost interface {
	EchoUnder(ref uint64, line, attrs string, spans []HistorySpan, world string)
}

// received is the pass of the line from the game being processed, if any.
func (in *Interp) received() *pass {
	if n := len(in.passes); n > 0 && in.passes[n-1].line {
		return in.passes[n-1]
	}
	return nil
}

// lineRef is line_ref(): a number for the received line whose triggers are
// running, 0 elsewhere.
func (in *Interp) lineRef(c *Call, a []Value) (Value, error) {
	p := in.received()
	if p == nil {
		return Int(0), nil
	}
	if p.ref == 0 {
		in.lineSeq++
		p.ref = in.lineSeq
	}
	return Int(int64(p.ref)), nil
}

// echoUnder is echo_under(ref, text [, attrs]). ref 0 is the line being
// processed. No trigger or hook sees the text.
func (in *Interp) echoUnder(c *Call, a []Value) (Value, error) {
	ref, text, attrs := uint64(max(a[0].Int(), 0)), a[1].String(), arg(a, 2)
	var la lineAttrs
	if attrs != "" {
		var ok bool
		if la, ok = parseAttrs(attrs, in.text("hiliteattr")); !ok {
			in.reportIn("echo_under", "invalid display attribute '%s'", attrs)
			return Int(0), nil
		}
	}
	world := in.Here()
	if err := in.Policy.CheckWorld(c.f.who, world); err != nil {
		in.reportIn("echo_under", "%s", err)
		return Int(0), nil
	}
	if p := in.received(); p != nil && (ref == 0 || ref == p.ref) {
		// The line is not on the screen yet: this follows it.
		if p.ref == 0 {
			in.lineSeq++
			p.ref = in.lineSeq
		}
		p.added = append(p.added, AddedLine{Text: text, Attrs: attrs})
		return Int(1), nil
	}
	in.recordMessage(text, world, la, nil)
	switch h := in.Host.(type) {
	case UnderHost:
		h.EchoUnder(ref, text, attrs, nil, world)
	case AttrEchoer:
		h.EchoAttr(text, attrs, nil, world)
	default:
		in.Host.Echo(text)
	}
	return Int(1), nil
}

func (in *Interp) registerTranslate() {
	in.dataFn("op_translate", 0, -1, in.opTranslate)
	in.dataFn("translate_available", 0, 0, func(*Call, []Value) (Value, error) {
		_, ok := in.translator()
		return Bool(ok), nil
	})
	in.dataFn("line_ref", 0, 0, in.lineRef)
	in.dataFn("echo_under", 2, 3, in.echoUnder)
}
