package lang

import (
	"fmt"
	"strings"
)

// SeamState is one of the things an application wires up, as /seams and seam()
// show it (SEAM-APP-10).
type SeamState struct {
	Name     string
	Required bool
	State    string // "connected", "default" or "absent"
	Affects  string
	Note     string
}

// SeamHost is a Host that knows what is wired.
type SeamHost interface{ SeamStates() []SeamState }

// StrictHost is a Host that wants no action to do nothing without saying so
// (SEAM-APP-20), where a Host of the older kind gets the reference's silence.
type StrictHost interface{ Strict() bool }

func (in *Interp) strict() bool {
	h, ok := in.Host.(StrictHost)
	return ok && h.Strict()
}

// RawPresence says whether raw sending is wired at all, apart from whether
// one send went.
type RawPresence interface{ CanSendRaw() bool }

func (in *Interp) canSendRaw() bool {
	h, ok := in.Host.(RawPresence)
	return !ok || h.CanSendRaw()
}

func (in *Interp) seamStates() []SeamState {
	if h, ok := in.Host.(SeamHost); ok {
		return h.SeamStates()
	}
	return nil
}

func (in *Interp) registerSeams() {
	in.command0("seams", func(c *Call) Value {
		list := in.seamStates()
		if len(list) == 0 {
			return c.err("%s", errUnsupported)
		}
		for i, s := range list {
			// A jail sees only names and states.
			if c.f.who.Jailed() {
				c.Out(s.Name + " " + s.State)
				continue
			}
			need := "optional"
			if s.Required {
				need = "required"
			}
			line := strings.TrimRight(fmt.Sprintf("%2d %-19s %-8s %-9s %s", i+1, s.Name, need, s.State, s.Affects), " ")
			if s.Note != "" {
				line += "  [" + s.Note + "]"
			}
			c.Out(line)
		}
		return Int(int64(len(list)))
	})
	// seam(name) is the state of one, "" for a name there is none of.
	in.dataFn("seam", 1, 1, func(c *Call, a []Value) (Value, error) {
		for _, s := range c.In.seamStates() {
			if strings.EqualFold(s.Name, a[0].String()) {
				return Str(s.State), nil
			}
		}
		return Str(""), nil
	})
}
