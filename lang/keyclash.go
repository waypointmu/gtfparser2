package lang

// Key bindings as written may not shadow each other: one that is the start of
// another is refused (MAC-24), and one for the same keys replaces it.

import (
	"slices"
	"strconv"
	"strings"
)

// keyBytes is the input a key sequence stands for: ^x is a control character
// and \ takes a number or the next character.
func keyBytes(seq string) string {
	if !strings.ContainsAny(seq, "^\\") {
		return seq // the usual case, with nothing to decode
	}
	var room [32]byte // most sequences: one allocation at the end
	b := room[:0]
	for i := 0; i < len(seq); i++ {
		c := seq[i]
		switch {
		case c == '^' && i+1 < len(seq):
			i++
			if seq[i] == '?' {
				b = append(b, 127)
			} else {
				b = append(b, seq[i]&0x1f)
			}
		case c == '\\' && i+1 < len(seq):
			i++
			j := i
			for j < len(seq) && (seq[j] >= '0' && seq[j] <= '9' || j == i+1 && seq[i] == '0' && seq[j]|0x20 == 'x' ||
				j > i+1 && seq[i] == '0' && seq[i+1]|0x20 == 'x' && seq[j]|0x20 >= 'a' && seq[j]|0x20 <= 'f') {
				j++
			}
			if n, err := strconv.ParseUint(seq[i:j], 0, 8); err == nil {
				b = append(b, byte(n))
				i = j - 1
			} else {
				b = append(b, seq[i])
			}
		default:
			b = append(b, c)
		}
	}
	return string(b)
}

// rebound removes the bindings m took over, saying so if any differed.
func (in *Interp) rebound(m *Macro, same []*Macro) {
	differs := false
	for _, old := range same {
		differs = differs || old.Name != m.Name || old.Body != m.Body || !slices.Equal(old.Options, m.Options)
		in.remove(old)
	}
	if differs && !in.silentLoad() {
		in.reportIn("DEF", "Redefined binding %s", m.option('b'))
	}
}
