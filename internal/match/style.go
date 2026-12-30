package match

import (
	"fmt"
	"strings"
)

// Style is a match style. The values are the numbers scripts may use (PAT-1).
type Style uint8

// The four styles.
const (
	Simple Style = iota
	Glob
	Regexp
	Substr
)

var styleNames = [...]string{Simple: "simple", Glob: "glob", Regexp: "regexp", Substr: "substr"}

func (s Style) String() string {
	if int(s) < len(styleNames) {
		return styleNames[s]
	}
	return fmt.Sprintf("Style(%d)", uint8(s))
}

// StyleError reports a value that does not name a match style.
type StyleError struct{ Value string }

// Error gives the reference's text (PAT-3).
func (e *StyleError) Error() string {
	b := fmt.Appendf(nil, "Invalid -m value \"%s\".  Valid values are:", e.Value)
	for i, n := range styleNames {
		if i > 0 {
			b = append(b, ',')
		}
		b = fmt.Appendf(b, " %s (%d)", n, i)
	}
	return string(b)
}

// ParseStyle reads the value of -m or %matching: a whole style name in any
// letter case, or its number written with digits only.
func ParseStyle(v string) (Style, error) {
	for i, n := range styleNames {
		if strings.EqualFold(v, n) {
			return Style(i), nil
		}
	}
	if v != "" {
		n := 0
		for i := 0; i < len(v) && n < len(styleNames); i++ {
			if v[i] < '0' || v[i] > '9' {
				n = len(styleNames)
				break
			}
			n = n*10 + int(v[i]-'0')
		}
		if n < len(styleNames) {
			return Style(n), nil
		}
	}
	return 0, &StyleError{v}
}
