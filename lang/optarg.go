package lang

import "strings"

// An option's argument may be quoted: -w"name". A quote is special only
// directly after an option letter that takes an argument; inside it a
// backslash escapes the quote and itself, and what follows the closing quote is
// read as more option letters.

// quotedArg reads the quoted string that starts at s[i]. end is the position
// after the closing quote.
func quotedArg(s string, i int) (value string, end int, ok bool) {
	q := s[i]
	var b strings.Builder
	for i++; i < len(s); i++ {
		c := s[i]
		if c == q {
			return b.String(), i + 1, true
		}
		if c == '\\' && i+1 < len(s) && (s[i+1] == q || s[i+1] == '\\') {
			i++
			c = s[i]
		}
		b.WriteByte(c)
	}
	return "", 0, false
}

func isQuote(c byte) bool { return c == '"' || c == '\'' || c == '`' }

func unmatched(letter, quote byte) error {
	return optionError{letter, "unmatched " + string(quote)}
}

// cutOption splits the option word that starts s from what follows one blank.
// takes names the letters that have an argument; a quoted one is returned
// without its quotes.
func cutOption(s, takes string) (word, rest string, err error) {
	blank := func(i int) bool { return s[i] == ' ' || s[i] == '\t' }
	i := min(1, len(s))
	for i < len(s) && !blank(i) && strings.IndexByte(takes, s[i]) < 0 {
		i++
	}
	if i+1 < len(s) && !blank(i) && isQuote(s[i+1]) {
		value, end, ok := quotedArg(s, i+1)
		if !ok {
			return "", "", unmatched(s[i], s[i+1])
		}
		word = s[:i+1] + value
		switch {
		case end == len(s):
			return word, "", nil
		case blank(end):
			return word, s[end+1:], nil
		}
		return word, "-" + s[end:], nil
	}
	for i < len(s) && !blank(i) {
		i++
	}
	if i == len(s) {
		return s, "", nil
	}
	return s[:i], s[i+1:], nil
}

// options splits the leading "-x" words from the command's arguments. "-" or
// "--" ends them. It reports a bad one and returns false.
func (c *Call) options(takes string) (opts []string, rest string, ok bool) {
	rest = strings.TrimLeft(c.Args, " \t")
	for len(rest) > 0 && rest[0] == '-' {
		word, r, err := cutOption(rest, takes)
		if err != nil {
			c.In.reportOption(strings.ToUpper(c.Name), err)
			return nil, "", false
		}
		rest = strings.TrimLeft(r, " \t")
		if word == "-" || word == "--" {
			break
		}
		opts = append(opts, word[1:])
	}
	return opts, rest, true
}
