package match

import (
	"strings"

	pcre "github.com/waypointmu/go-pcre"
)

// Pattern is a compiled pattern.
type Pattern struct {
	src   string
	style Style
	glob  *glob
	re    *pcre.Regexp

	req    Literal
	hasReq bool
}

// Compile compiles src in the given style. Only glob and regexp can fail
// (PAT-3): the error is a *GlobError or a *RegexpError, whose text is what the
// script is shown. A pattern that failed to compile never matches.
func Compile(style Style, src string) (*Pattern, error) {
	p := &Pattern{src: src, style: style}
	switch style {
	case Simple, Substr:
		p.req, p.hasReq = Literal{Text: src}, src != ""
	case Glob:
		g, err := compileGlob(src)
		if err != nil {
			return nil, err
		}
		p.glob = g
		p.req, p.hasReq = g.required()
	case Regexp:
		re, err := pcre.CompileTF(src)
		if err != nil {
			return nil, regexpError(src, err)
		}
		p.re = re
		p.req, p.hasReq = regexpRequired(src)
	default:
		return nil, &StyleError{style.String()}
	}
	return p, nil
}

// String returns the pattern as written.
func (p *Pattern) String() string { return p.src }

// Style returns the style the pattern was compiled in.
func (p *Pattern) Style() Style { return p.style }

// SetsCaptures reports whether matching this pattern sets or clears the
// script's captures. Only regexp does (PAT-23).
func (p *Pattern) SetsCaptures() bool { return p.style == Regexp }

// Match reports whether text matches. A regexp search that exceeds the
// backtracking limit is no match (PAT-18).
func (p *Pattern) Match(text string) bool {
	switch p.style {
	case Simple:
		return text == p.src
	case Substr:
		return strings.Contains(text, p.src)
	case Glob:
		return p.glob.match(text)
	default:
		if p.hasReq && !p.req.In(text) {
			return false
		}
		return p.re.Match(text, 0, false) != nil
	}
}
