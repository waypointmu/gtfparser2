package lang

// Appends to a file system other than the disk wait for the end of the run.
// Such a system (a browser's or a database's) may save the whole file each
// time one is closed, which would make a loop of writes cost the square of its
// length. What a script wrote is put down before anything reads a file, and
// before the run ends or suspends, so nothing waits for a Close.

import (
	"errors"
	"io"
	"slices"

	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// pendingWrite is text still to be appended to one file.
type pendingWrite struct {
	path string
	data []byte
}

// pendingLimit bounds what one file's appends hold before they are written.
const pendingLimit = 1 << 22

// buffered reports a file system whose appends are gathered.
func (in *Interp) buffered() bool {
	_, disk := in.FS.(vfs.Disk)
	return !disk
}

func (in *Interp) pendingFor(path string) *pendingWrite {
	for _, p := range in.pending {
		if p.path == path {
			return p
		}
	}
	return nil
}

// queueWrite appends text to path at the end of the run, at once outside one.
func (in *Interp) queueWrite(path, text string) {
	p := in.pendingFor(path)
	if p == nil {
		p = &pendingWrite{path: path}
		in.pending = append(in.pending, p)
	}
	p.data = append(p.data, text...)
	if in.nest == 0 || len(p.data) > pendingLimit {
		in.flushWrites()
	}
}

// flushWrites puts down every waiting append. A file that cannot be written
// loses its logs, and is reported.
func (in *Interp) flushWrites() {
	for len(in.pending) > 0 {
		p := in.pending[0]
		in.pending = slices.Delete(in.pending, 0, 1)
		err := in.writeNow(p.path, p.data)
		if err == nil {
			continue
		}
		what := "% "
		n := len(in.logs)
		in.logs = slices.DeleteFunc(in.logs, func(f logFile) bool { return f.path == p.path })
		if len(in.logs) < n {
			what = "% /log: "
		}
		in.warn(what + err.Error())
	}
}

func (in *Interp) writeNow(path string, data []byte) error {
	fs, ok := in.FS.(WriteFS)
	if !ok {
		return errors.New("not supported by this client")
	}
	w, err := fs.OpenWrite(path, true)
	if err != nil {
		return fileError(path, err)
	}
	_, err = w.Write(data)
	return errors.Join(err, w.Close())
}

// queued is the writer of a stream or append whose text waits.
type queued struct {
	in   *Interp
	path string
}

func (q queued) Write(b []byte) (int, error) {
	q.in.queueWrite(q.path, string(b))
	return len(b), nil
}

func (queued) Close() error { return nil }

var _ io.WriteCloser = queued{}
