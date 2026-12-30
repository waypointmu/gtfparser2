package main

import (
	"bytes"
	"strings"
)

// Telnet bytes (RFC 854).
const (
	se   = 240
	sb   = 250
	will = 251
	wont = 252
	do   = 253
	dont = 254
	iac  = 255
)

// telnet removes negotiation from the server's bytes and refuses every option.
// It keeps its state, so a sequence may be cut anywhere between two reads.
type telnet struct {
	state byte // 0 text, iac, will/wont/do/dont, sb, or se (iac seen inside sb)
}

func (t *telnet) filter(in []byte) (text, reply []byte) {
	for _, c := range in {
		switch t.state {
		case 0:
			if c == iac {
				t.state = iac
			} else {
				text = append(text, c)
			}
		case iac:
			switch c {
			case will, wont, do, dont, sb:
				t.state = c
			case iac: // a literal 255
				text = append(text, c)
				t.state = 0
			default: // a command with no option, such as GA
				t.state = 0
			}
		case do:
			reply = append(reply, iac, wont, c)
			t.state = 0
		case will:
			reply = append(reply, iac, dont, c)
			t.state = 0
		case wont, dont:
			t.state = 0
		case sb: // skip everything up to IAC SE
			if c == iac {
				t.state = se
			}
		case se:
			if c == se {
				t.state = 0
			} else {
				t.state = sb
			}
		}
	}
	return text, reply
}

// splitter cuts the text into lines and keeps what has no newline yet.
type splitter struct{ rest []byte }

func (s *splitter) add(data []byte) []string {
	s.rest = append(s.rest, data...)
	var out []string
	for {
		i := bytes.IndexByte(s.rest, '\n')
		if i < 0 {
			return out
		}
		out = append(out, clean(s.rest[:i]))
		s.rest = s.rest[i+1:]
	}
}

func (s *splitter) take() string {
	text := clean(s.rest)
	s.rest = nil
	return text
}

// clean drops control characters, so that a server cannot send escape
// sequences to your terminal. Colour is lost with them.
func clean(b []byte) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && (r < 32 || r >= 127 && r < 160) {
			return -1
		}
		return r
	}, string(b))
}
