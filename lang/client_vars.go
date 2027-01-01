package lang

// Settings and functions of a client that the engine acts on itself: wrapped
// logs (%wraplog), message styles (%error_attr, %warning_attr, %info_attr) and
// owner-only files.

import (
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser2/v2/vfs"
	"github.com/waypointmu/gtfparser2/v2/width"
)

// makePrivate is file_private(path): the file is left to its owner. 0 if the
// file system cannot.
func (in *Interp) makePrivate(c *Call, a []Value) (Value, error) {
	p, err := in.filePath(in.who(), a[0].String(), "fs:write")
	if err != nil {
		return Int(0), err
	}
	f, ok := in.FS.(vfs.Private)
	if !ok {
		return Int(0), nil
	}
	in.flushWrites()
	return Bool(f.MakePrivate(p) == nil), nil
}

// makeDir is file_mkdir(path): the directory is there, made if need be, the
// owner's alone. 0 if the file system cannot make one.
func (in *Interp) makeDir(c *Call, a []Value) (Value, error) {
	p, err := in.filePath(in.who(), a[0].String(), "fs:write")
	if err != nil {
		return Int(0), err
	}
	f, ok := in.FS.(vfs.DirMaker)
	if !ok {
		return Int(0), nil
	}
	return Bool(f.MakeDir(p) == nil), nil
}

// wrapText breaks a line as %wrapsize, %wrapspace would on a screen: each
// piece is narrower than the width, continuations are indented, and a break
// comes after a blank or one of - / \ ! ? | } where there is one. Escape
// sequences take no room.
func wrapText(s string, size, indent int) []string {
	room := size - 1
	if size <= 1 || width.String(s) <= room && !strings.Contains(s, "\x1b") {
		return []string{s}
	}
	if indent >= room || indent < 0 {
		indent = 0
	}
	var out []string
	pad := ""
	for {
		i, col, cut := 0, len(pad), 0
		for i < len(s) {
			if s[i] == '\x1b' {
				j := i + 1
				for j < len(s) && s[j] != 'm' {
					j++
				}
				i = min(j+1, len(s))
				continue
			}
			r, n := utf8.DecodeRuneInString(s[i:])
			w := width.String(s[i : i+n])
			if col+w > room && col > len(pad) {
				break
			}
			col, i = col+w, i+n
			if strings.ContainsRune(" \t-/\\!?|}", r) {
				cut = i
			}
		}
		if i >= len(s) {
			return append(out, pad+s)
		}
		if cut == 0 {
			cut = i
		}
		out = append(out, pad+s[:cut])
		s, pad = s[cut:], strings.Repeat(" ", indent)
		if s == "" {
			return out
		}
	}
}

// wrapLog is a log line as %wraplog has it.
func (in *Interp) wrapLog(line string) string {
	if c := in.vars["wraplog"]; c == nil || !in.enumOn(c) {
		return line
	}
	size := int(parseNumber(in.text("wrapsize")).n)
	indent := int(parseNumber(in.text("wrapspace")).n)
	return strings.Join(wrapText(line, size, indent), "\n")
}

// alert prints a notice the person must see: a limit turned something off.
func (in *Interp) alert(fn func()) {
	old := in.alerting
	in.alerting = true
	fn()
	in.alerting = old
}

// Alerting reports that the diagnostic being given to the Host is an alert.
func (in *Interp) Alerting() bool { return in.alerting }

// TraceEchoer is a Host that shows %mecho traces apart from script output.
type TraceEchoer interface{ EchoTrace(line, attrs string) }

// echoTrace shows a line of %mecho, styled by %mecho_attr.
func (in *Interp) echoTrace(line string) {
	attrs := in.text("mecho_attr")
	if h, ok := in.Host.(TraceEchoer); ok {
		h.EchoTrace(line, attrs)
		return
	}
	if h, ok := in.Host.(AttrEchoer); ok && attrs != "" {
		h.EchoAttr(line, attrs, nil, "")
		return
	}
	in.Host.Echo(line)
}

// AttrWarner is a Host that can style a diagnostic.
type AttrWarner interface{ WarnAttr(line, attrs string) }

// warnHost gives a diagnostic to the host, styled by %warning_attr if it is a
// warning and %error_attr if not.
func (in *Interp) warnHost(line string) {
	if h, ok := in.Host.(AttrWarner); ok {
		name := "error_attr"
		if strings.Contains(line, "Warning:") || strings.Contains(line, "warning:") {
			name = "warning_attr"
		}
		if attrs := in.text(name); attrs != "" {
			h.WarnAttr(line, attrs)
			return
		}
	}
	in.Host.Warn(line)
}
