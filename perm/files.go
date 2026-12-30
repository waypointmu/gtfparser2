package perm

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strings"
)

// Node is what the checks need to know about one path element.
type Node struct {
	Dir  bool
	Link string // target, for a symbolic link
	// Writers is the lowest rank of anyone who can write it, through owner,
	// group, mode or access list. Unknown must be 0 (LANE-24).
	Writers int
}

// File is an open file. Stat describes the opened file itself, not its name.
type File interface {
	io.ReadCloser
	Stat() (Node, error)
}

// FileSystem is what the host provides for checks. A missing element is an
// error satisfying errors.Is(err, fs.ErrNotExist).
type FileSystem interface {
	Lstat(p string) (Node, error)
	Open(p string) (File, error)
}

// Skipped records a file that was not run.
type Skipped struct{ Path, Reason string }

var errLoop = errors.New("too many symbolic links")

// resolve follows links and .. one element at a time, from the root down.
// visit sees every directory and link holder before anything under it is used,
// so whoever fails the check cannot have swapped what follows. With visit nil,
// missing elements are kept as written (a file about to be created).
func resolve(fsys FileSystem, p string, visit func(dir string, n Node) error) (string, error) {
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("not an absolute path")
	}
	todo := strings.Split(p, "/")
	done := "/"
	links := 0
	root := func() error {
		if visit == nil {
			return nil
		}
		n, err := fsys.Lstat("/")
		if err != nil {
			return err
		}
		return visit("/", n)
	}
	if err := root(); err != nil {
		return "", err
	}
	for len(todo) > 0 {
		e := todo[0]
		todo = todo[1:]
		switch e {
		case "", ".":
			continue
		case "..":
			done = path.Dir(done)
			continue
		}
		next := path.Join(done, e)
		n, err := fsys.Lstat(next)
		if err != nil {
			if visit == nil && isNotExist(err) {
				done = next
				continue
			}
			return "", err
		}
		if n.Link != "" {
			if links++; links > 32 {
				return "", errLoop
			}
			if strings.HasPrefix(n.Link, "/") {
				done = "/"
			}
			todo = append(strings.Split(n.Link, "/"), todo...)
			continue
		}
		if visit != nil && len(todo) > 0 {
			if err := visit(next, n); err != nil {
				return "", err
			}
		}
		done = next
	}
	return done, nil
}

// LoadRequest describes a file to run.
type LoadRequest struct {
	// Caller is the code running /load; nil for a host loading at start.
	Caller *Principal
	// Channel is used when Caller is nil: SystemFile, AdminFile or UserFile.
	Channel Channel
	Path    string // absolute
	// OwnerOnly is the ./.tfrc rule (LANE-25).
	OwnerOnly bool
}

// Loaded is a checked file: run Data, not the file again (LANE-21).
type Loaded struct {
	Principal *Principal
	Path      string // real path
	Data      []byte
	Hash      string
}

const maxFile = 16 << 20

// Load checks and reads a file and gives the authority to run it with
// (LANE-15, LANE-20..26). The lane is the lower of the caller's (or channel's)
// and any -p glob's; above user the whole path must pass the ownership check
// for that lane, else the file is not run (LANE-23).
func (pol *Policy) Load(r LoadRequest) (*Loaded, error) {
	p := r.Caller
	if p == nil {
		c := r.Channel
		if c != SystemFile && c != AdminFile && c != UserFile {
			c = Unknown
		}
		p = pol.Enter(Source{Channel: c})
	}
	skip := func(reason string) error {
		pol.skipped = append(pol.skipped, Skipped{r.Path, reason})
		return pol.deny(p, "%s was not run: %s", r.Path, reason)
	}
	if pol.FS == nil {
		return nil, skip("no file system")
	}
	real, err := resolve(pol.FS, r.Path, nil)
	if err != nil {
		return nil, err
	}
	// The lane of the file itself: the lowest matching glob.
	lane := p.self.lane
	for i, l := range pol.lanes {
		for _, g := range l.globs {
			if globMatch(g, real) && l.rank < pol.lanes[lane].rank {
				lane = i
			}
		}
	}
	rank := min(pol.lanes[lane].rank, p.rank)
	if rank > RankUser {
		check := func(dir string, n Node) error {
			if n.Writers < rank {
				return errors.New(dir + " can be written by a lower lane")
			}
			return nil
		}
		// Checked walk of the name as given, so a link's own directories
		// count too (LANE-22).
		again, err := resolve(pol.FS, r.Path, check)
		if isNotExist(err) {
			return nil, err
		}
		if err != nil {
			return nil, skip(err.Error())
		}
		if again != real {
			return nil, skip("the path changed while being checked")
		}
	}
	f, err := pol.FS.Open(real)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Dir || st.Link != "" {
		return nil, skip("not a regular file")
	}
	if rank > RankUser && st.Writers < rank {
		return nil, skip("the file can be written by a lower lane")
	}
	if r.OwnerOnly {
		d, err := pol.FS.Lstat(path.Dir(real))
		if err != nil || st.Writers < RankUser || d.Writers < RankUser {
			lane = idxUntrusted
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFile {
		return nil, skip("file too large")
	}
	// The file runs inside the caller's jail and unit.
	file := pol.principal(lane, p.self.unit, p.self.jail)
	file.declares = p.declares && file.rank >= RankAdmin
	c := *Call(p, file)
	c.path = real
	sum := sha256.Sum256(data)
	return &Loaded{&c, real, data, hex.EncodeToString(sum[:])}, nil
}

// LoadFirst tries candidates of a searched name in order and runs the first
// that exists and passes. For callers above user a user-writable file earlier
// on the path is passed over (LANE-13).
func (pol *Policy) LoadFirst(r LoadRequest, candidates []string) (*Loaded, error) {
	var first error
	high := r.Caller != nil && r.Caller.Rank() > RankUser
	for _, c := range candidates {
		r.Path = c
		l, err := pol.Load(r)
		if err == nil {
			return l, nil
		}
		if isNotExist(err) {
			continue
		}
		if !high {
			return nil, err
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = errNotExist
	}
	return nil, first
}

// realGlob resolves the directory part before the first wildcard, so a pattern
// matches real paths (/etc is a link on macOS).
func (pol *Policy) realGlob(g string) string {
	i := strings.IndexAny(g, "*?")
	if i < 0 {
		if r, ok := pol.realPath(g); ok {
			return r
		}
		return g
	}
	j := strings.LastIndexByte(g[:i], '/')
	if j <= 0 {
		return g
	}
	if r, ok := pol.realPath(g[:j]); ok {
		return strings.TrimSuffix(r, "/") + g[j:]
	}
	return g
}

type autoload struct {
	glob string
	rank int
}

// Autoload names files (a real path or * pattern) that a channel of the given
// lane runs at start (LANE-82). Lane -p globs above user count as well.
func (pol *Policy) Autoload(pattern, lane string) {
	if i := pol.laneIndex(lane); i >= 0 {
		pol.autoload = append(pol.autoload, autoload{pol.realGlob(pattern), pol.lanes[i].rank})
		pol.guarded = true
	}
}

func (pol *Policy) writableStart(p *Principal, real string) bool {
	match := func(g string) bool {
		if pol.FoldCase {
			return globMatch(strings.ToLower(g), strings.ToLower(real))
		}
		return globMatch(g, real)
	}
	for _, a := range pol.autoload {
		if !match(a.glob) {
			continue
		}
		if p.rank < a.rank {
			return false
		}
		// Persisting code that runs later also needs define.
		if p.restricted && !pol.allowed(p, capability{base: "define"}) {
			return false
		}
	}
	for _, l := range pol.lanes {
		if l.rank <= RankUser {
			continue
		}
		for _, g := range l.globs {
			if p.rank < l.rank && match(g) {
				return false
			}
		}
	}
	return true
}

// RealPath follows the links of an absolute path through fsys; missing
// elements are kept as written.
func RealPath(fsys FileSystem, p string) (string, error) { return resolve(fsys, p, nil) }
