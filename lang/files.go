package lang

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/perm"
)

// Script files and streams (core/17-functions-general.md, "Files and
// streams"). The handles i, o, e and a are the running code's own streams;
// numbers from 1, never reused, are what tfopen opened.

// WriteFS is an FS that can also write. Without it, opening a file for
// writing fails. A file it creates is to be the owner's alone, as the history
// files are kept (vfs.Disk makes them mode 0600).
type WriteFS interface {
	OpenWrite(path string, appendTo bool) (io.WriteCloser, error)
}

const maxStreams = 256

// fileError words a failure to open a stream as tf does, with the reason
// capitalised.
func fileError(name string, err error) error {
	reason := strings.TrimPrefix(loadError(name, err), name+": ")
	if reason != "" {
		reason = strings.ToUpper(reason[:1]) + reason[1:]
	}
	return errors.New(name + ": " + reason)
}

type stream1 struct {
	w         io.WriteCloser // a file being written
	lineQueue                // what is left to read, or a queue
	queue     bool
	read      bool
	write     bool
	status    int // of a command
	name      string
	who       *perm.Principal
	site      SiteID // where it was opened
}

// expandHome is filename() (FN-filename), for ~ and ~/x.
func (in *Interp) expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, ok := in.Var("HOME"); ok {
			return home.String() + p[1:]
		}
		if in.Home != "" {
			return in.Home + p[1:]
		}
	}
	return p
}

// filePath locates a name and checks that who may use it.
func (in *Interp) filePath(who *perm.Principal, name, access string) (string, error) {
	p, err := in.locate(name)
	if err != nil {
		return "", fileError(name, err)
	}
	return p, in.Policy.Check(who, access+":"+in.abs(p))
}

func (in *Interp) openWrite(who *perm.Principal, name string, appendTo bool) (io.WriteCloser, error) {
	p, err := in.filePath(who, name, "fs:write")
	if err != nil {
		return nil, err
	}
	fs, ok := in.FS.(WriteFS)
	if !ok {
		return nil, errors.New("not supported by this client")
	}
	if !in.buffered() {
		w, err := fs.OpenWrite(p, appendTo)
		if err != nil {
			return nil, fileError(name, err)
		}
		return w, nil
	}
	// A file already waiting for text was opened before: nothing to try.
	if appendTo && in.pendingFor(p) != nil {
		return queued{in, p}, nil
	}
	if !appendTo {
		in.flushWrites()
	}
	w, err := fs.OpenWrite(p, appendTo)
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		return nil, fileError(name, err)
	}
	return queued{in, p}, nil
}

func splitLines(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (in *Interp) openStream(who *perm.Principal, name, mode string) (*stream1, error) {
	s := &stream1{who: who.Stored(), name: name}
	switch mode {
	case "q":
		s.queue, s.read, s.write = true, true, true
	case "r":
		p, err := in.filePath(who, name, "fs:read")
		if err != nil {
			return nil, err
		}
		in.flushWrites()
		data, err := in.FS.ReadFile(p)
		if err != nil {
			return nil, fileError(name, err)
		}
		s.read, s.lines = true, splitLines(string(data))
	case "w", "a":
		w, err := in.openWrite(who, name, mode == "a")
		if err != nil {
			return nil, err
		}
		s.write, s.w = true, w
	case "p":
		if err := in.Policy.Check(who, "process"); err != nil {
			return nil, err
		}
		sh, ok := in.Host.(ShellHost)
		if !ok {
			return nil, errors.New("not supported by this client")
		}
		lines, status, err := sh.Shell(name)
		in.dirs = nil // it may have changed links
		if err != nil {
			return nil, err
		}
		s.read, s.lines, s.status = true, lines, status
	case "P":
		return nil, errors.New("not supported by this client")
	default:
		return nil, errors.New("invalid mode '" + mode + "'")
	}
	return s, nil
}

// handle finds the numbered stream a value names, if the running code may use
// it: its own lane's and lower ones', in its own jail.
func (in *Interp) handle(who *perm.Principal, v string) (int, *stream1) {
	n, err := strconv.Atoi(v)
	s := in.streams[n]
	if err != nil || s == nil || who.Rank() < s.who.Rank() || who.Jailed() && s.who.Jail() != who.Jail() {
		return 0, nil
	}
	return n, s
}

func (in *Interp) badStream(fn, format string, args ...any) (Value, error) {
	in.reportIn(fn, format, args...)
	return Int(-1), nil
}

func (in *Interp) tfopen(c *Call, a []Value) (Value, error) {
	name, mode := "", "q"
	switch len(a) {
	case 1:
		mode = a[0].String()
	case 2:
		name, mode = a[0].String(), a[1].String()
	}
	if len(in.streams) >= maxStreams {
		return in.badStream("tfopen", "too many open streams")
	}
	s, err := in.openStream(c.f.who, name, mode)
	if err != nil {
		return in.badStream("tfopen", "%s", err)
	}
	if in.streams == nil {
		in.streams = map[int]*stream1{}
	}
	s.site = in.site()
	in.lastStream++
	in.streams[in.lastStream] = s
	return Int(int64(in.lastStream)), nil
}

func (in *Interp) tfclose(c *Call, a []Value) (Value, error) {
	h := a[0].String()
	switch h {
	case "i", "e", "a":
		return Int(0), nil
	case "o": // the rest of this call's output is lost
		c.f.out = &bufSink{}
		return Int(0), nil
	}
	n, s := in.handle(c.f.who, h)
	if s == nil {
		return in.badStream("tfclose", "%s: bad handle", h)
	}
	delete(in.streams, n)
	in.streamClosed(n, s)
	if s.w != nil {
		if err := s.w.Close(); err != nil {
			return in.badStream("tfclose", "%s", err)
		}
	}
	return Int(int64(s.status)), nil
}

func (in *Interp) tfwrite(c *Call, a []Value) (Value, error) {
	h, text := "o", a[len(a)-1].String()
	if len(a) > 1 {
		h = a[0].String()
	}
	switch h {
	case "o":
		c.OutStyled(text, a[len(a)-1].spans())
		return Int(1), nil
	case "e":
		in.warn(text)
		return Int(1), nil
	case "a":
		c.OutStyled(text, a[len(a)-1].spans())
		return Int(1), nil
	case "i":
		return in.badStream("tfwrite", "stream %s is not writable", h)
	}
	_, s := in.handle(c.f.who, h)
	switch {
	case s == nil:
		return in.badStream("tfwrite", "%s: bad handle", h)
	case !s.write:
		return in.badStream("tfwrite", "stream %s is not writable", h)
	case s.queue:
		if len(s.lines) >= maxQueue {
			return in.badStream("tfwrite", "queue is full")
		}
		s.addStyled(text, a[len(a)-1].spans())
		return Int(1), nil
	}
	if _, err := io.WriteString(s.w, strings.ReplaceAll(text, "\n", " ")+"\n"); err != nil {
		return in.badStream("tfwrite", "%s", err)
	}
	return Int(1), nil
}

const maxQueue = 1 << 20

// tfread is tfread([handle,] var). The variable comes unread.
func (in *Interp) tfread(c *Call, a []Value) (Value, error) {
	ref := a[len(a)-1]
	if ref.kind != kRef {
		return Value{}, errors.New("illegal object of assignment")
	}
	h := "i"
	if len(a) == 2 {
		h = in.deref(a[0]).String()
	}
	var from *lineQueue
	switch h {
	case "i":
		if c.f.input == nil {
			return in.readTyped(c, ref.cell())
		}
		from = &c.f.input.lineQueue
	case "o", "e", "a":
		return in.badStream("tfread", "stream %s is not readable", h)
	default:
		_, s := in.handle(c.f.who, h)
		if s == nil {
			return in.badStream("tfread", "%s: bad handle", h)
		}
		if !s.read {
			return in.badStream("tfread", "stream %s is not readable", h)
		}
		from = &s.lineQueue
	}
	line, ok := from.next()
	if !ok {
		return Int(-1), nil
	}
	in.store(c.f, ref.cell(), line)
	return Int(int64(len(line.s))), nil
}

func (in *Interp) registerFiles() {
	def := func(name string, minArgs, maxArgs int, fn func(*Call, []Value) (Value, error)) {
		in.RegisterFunction(&Function{Name: name, Min: minArgs, Max: maxArgs, Fn: fn})
	}
	def("tfopen", 0, 2, in.tfopen)
	def("tfclose", 1, 1, in.tfclose)
	def("tfwrite", 1, 2, in.tfwrite)
	in.RegisterFunction(&Function{Name: "tfread", Min: 1, Max: 2, Refs: true, Fn: in.tfread})
	def("tfreadable", 1, 1, func(c *Call, a []Value) (Value, error) {
		h := a[0].String()
		if h == "i" {
			return Bool(c.f.input != nil && len(c.f.input.lines) > 0), nil
		}
		_, s := in.handle(c.f.who, h)
		if s == nil {
			return in.badStream("tfreadable", "%s: bad handle", h)
		}
		return Bool(s.read && len(s.lines) > 0), nil
	})
	def("tfflush", 1, 2, func(c *Call, a []Value) (Value, error) {
		h := a[0].String()
		switch h {
		case "o", "e", "a":
			return Int(1), nil
		case "i":
			return in.badStream("tfflush", "stream %s is not writable", h)
		}
		_, s := in.handle(c.f.who, h)
		switch {
		case s == nil:
			return in.badStream("tfflush", "%s: bad handle", h)
		case !s.write:
			return in.badStream("tfflush", "stream %s is not writable", h)
		}
		in.flushWrites() // only appends to another file system wait
		return Int(1), nil
	})
	def("fwrite", 2, 2, func(c *Call, a []Value) (Value, error) {
		w, err := in.openWrite(c.f.who, a[0].String(), true)
		if err == nil {
			_, err = io.WriteString(w, strings.ReplaceAll(a[1].String(), "\n", " ")+"\n")
			err = errors.Join(err, w.Close())
		}
		if err != nil {
			in.reportIn("fwrite", "%s", err)
			return Int(0), nil
		}
		return Int(1), nil
	})
	def("filename", 1, 1, func(c *Call, a []Value) (Value, error) { return Str(in.expandHome(a[0].String())), nil })
}
