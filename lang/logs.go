package lang

// Logs written by the engine itself, through the file system, when the host
// has no logger of its own (LogHost). Each line is written as it comes, so
// none waits for the log to be closed (ENH-07).

import (
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/attr"
)

// NoLogHost is for a Host that forwards LogHost to something that may not be
// there: true makes the engine write the logs.
type NoLogHost interface{ NoLogs() bool }

type logFile struct{ selector, path string }

// logger is what /log works on.
func (in *Interp) logger() LogHost {
	if h, ok := in.Host.(LogHost); ok {
		if n, ok := in.Host.(NoLogHost); !ok || !n.NoLogs() {
			return h
		}
	}
	return fileLogs{in}
}

type fileLogs struct{ in *Interp }

func (l fileLogs) Logs() []string {
	var out []string
	for _, f := range l.in.logs {
		what := "output"
		switch {
		case f.selector == "-i":
			what = "input"
		case f.selector == "-g":
			what = "global output"
		case strings.HasPrefix(f.selector, "-w"):
			what = "world " + f.selector[2:] + " output"
		}
		out = append(out, what+" to "+f.path)
	}
	return out
}

// Log starts a log, or with no path stops the logs of the selector, all of
// them for "".
func (l fileLogs) Log(selector, path string) error {
	in := l.in
	if selector == "-w" && in.Here() != "" {
		selector += in.Here()
	}
	drop := func(sel string) {
		in.logs = slices.DeleteFunc(in.logs, func(f logFile) bool { return sel == "" || strings.EqualFold(f.selector, sel) })
	}
	if path == "" {
		drop(selector)
		return nil
	}
	if selector == "" {
		selector = "-g"
	}
	if err := in.appendFile(path, ""); err != nil {
		return err
	}
	drop(selector)
	in.logs = append(in.logs, logFile{selector, path})
	return nil
}

func (in *Interp) appendFile(path, text string) error {
	if text != "" && in.buffered() {
		in.queueWrite(path, text)
		return nil
	}
	fs, ok := in.FS.(WriteFS)
	if !ok {
		return errors.New("not supported by this client")
	}
	w, err := fs.OpenWrite(path, true)
	if err != nil {
		return fileError(path, err)
	}
	_, err = io.WriteString(w, text)
	return errors.Join(err, w.Close())
}

// writeLogs puts a recorded line in the logs that take it.
func (in *Interp) writeLogs(r *HistoryRecord) {
	if strings.ContainsRune(r.Line.Attrs, 'L') { // nolog
		return
	}
	line := ""
	for _, f := range slices.Clone(in.logs) {
		var takes bool
		switch {
		case f.selector == "-i":
			takes = r.Input
		case f.selector == "-l":
			takes = r.Local
		case f.selector == "-g":
			takes = r.Global
		case strings.HasPrefix(f.selector, "-w"):
			takes = !r.Input && r.World != "" && (f.selector == "-w" || strings.EqualFold(f.selector[2:], r.World))
		}
		if !takes {
			continue
		}
		if line == "" {
			text := r.Line.Text
			if c := in.vars["ansi_log"]; c != nil && in.enumOn(c) {
				text = attr.ToANSI(text, r.Line.Attrs, r.Line.Spans)
			}
			line = in.wrapLog(in.logPrefix(r)+text) + "\n"
		}
		if err := in.appendFile(f.path, line); err != nil {
			// Closed before saying so, as the message is logged too.
			in.logs = slices.DeleteFunc(in.logs, func(x logFile) bool { return x == f })
			in.warn("% /log: " + err.Error())
		}
	}
}

// logPrefix is %log_prefix, its %t the line's time as %log_time_format.
func (in *Interp) logPrefix(r *HistoryRecord) string {
	prefix, ok := in.Var("log_prefix")
	if !ok {
		return ""
	}
	p := prefix.String()
	if !strings.Contains(p, "%t") {
		return p
	}
	format, _ := in.Var("log_time_format")
	return strings.ReplaceAll(p, "%t", formatTime(format.String(), r.Line.Time))
}
