package perm

import (
	"fmt"
	"strings"
	"unicode"
)

// Refusal is the error of every denied action (LANE-70). The engine prints
// Error() with source file and line, changes nothing and returns 0.
type Refusal struct {
	Who   string
	Cap   string // capability refusal
	Name  string // protected-name refusal
	Lane  string
	Level Level
	Why   string // other refusals
}

func (r *Refusal) Error() string {
	switch {
	case r.Cap != "":
		return fmt.Sprintf("permission denied: %s needs the \"%s\" permission, which it does not have", clean(r.Who), clean(r.Cap))
	case r.Name != "":
		return fmt.Sprintf("permission denied: %s is protected by %s (%s)", clean(r.Name), clean(r.Lane), r.Level)
	}
	return "permission denied: " + clean(r.Why)
}

// clean keeps names supplied by content from forging lines or terminal codes.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
			return '?'
		}
		return r
	}, s)
}
