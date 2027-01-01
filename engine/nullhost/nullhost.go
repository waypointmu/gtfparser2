// Package nullhost implements every seam of engine.Seams, does nothing with
// them but keep what happened, and records each call with its context. It is
// for tests and as a template: copy it and replace one method at a time.
//
// Like the engine it belongs to one goroutine.
package nullhost

import (
	"io"
	"io/fs"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// Call is one call the engine made of a seam.
type Call struct {
	Seam    string // the field of engine.Seams
	Method  string
	Context string // the world, "" for the system
	Args    string
}

// Host records everything. Worlds are up once Up says so.
type Host struct {
	Calls   []Call
	Out     []engine.Output
	Sent    map[string][]string // lines by world
	Raw     []string
	Files   map[string]string // the file system
	Records []engine.HistoryRecord

	Translations []engine.TranslateRequest
	Cancelled    []int // translations given up

	// Watched and Every are what scripts last asked to have watched.
	Watched []string
	Every   time.Duration

	worlds []engine.WorldDef
	up     map[string]bool
	stored engine.MemoryStorage
}

// New returns a host with no worlds.
func New() *Host {
	return &Host{Sent: map[string][]string{}, Files: map[string]string{}, up: map[string]bool{},
		stored: engine.MemoryStorage{}}
}

// Seams has every field filled.
func (h *Host) Seams() engine.Seams {
	s := engine.SeamsOf(h)
	s.Permissions = perm.New()
	return s
}

// Up says whether Send takes lines for world.
func (h *Host) Up(world string, up bool) { h.up[world] = up }

// Called reports that some method of a seam was called.
func (h *Host) Called(seam string) bool {
	return slices.ContainsFunc(h.Calls, func(c Call) bool { return c.Seam == seam })
}

func (h *Host) call(seam, method, context string, args ...string) {
	h.Calls = append(h.Calls, Call{seam, method, context, strings.Join(args, " ")})
}

// Mail: the fake only notes what to watch; a test reports with
// Engine.ReportMail.
func (h *Host) WatchMail(files []string, every time.Duration) {
	h.call("Mail", "WatchMail", "", files...)
	h.Watched, h.Every = files, every
}

// Display and Network.

func (h *Host) Output(o engine.Output) {
	h.call("Display", "Output", o.Context.Name, o.Text)
	h.Out = append(h.Out, o)
}

func (h *Host) Send(c engine.Context, line string) error {
	h.call("Network", "Send", c.Name, line)
	if !h.up[c.Name] {
		return engine.ErrNotConnected
	}
	h.Sent[c.Name] = append(h.Sent[c.Name], line)
	return nil
}

// Views.

func (h *Host) Focus(c engine.Context) error { h.call("Views", "Focus", c.Name); return nil }

// Worlds.

func (h *Host) index(name string) int {
	return slices.IndexFunc(h.worlds, func(w engine.WorldDef) bool { return strings.EqualFold(w.Name, name) })
}

func (h *Host) HasWorld(name string) bool { return h.index(name) >= 0 }

func (h *Host) WorldType(name string) string {
	if i := h.index(name); i >= 0 {
		return h.worlds[i].Type
	}
	return ""
}

func (h *Host) WorldList() []engine.WorldDef { return slices.Clone(h.worlds) }

func (h *Host) AddWorld(w engine.WorldDef) (bool, error) {
	h.call("Worlds", "AddWorld", w.Name)
	if i := h.index(w.Name); i >= 0 {
		h.worlds[i] = w
		return true, nil
	}
	h.worlds = append(h.worlds, w)
	return false, nil
}

func (h *Host) RemoveWorld(name string) error {
	h.call("Worlds", "RemoveWorld", name)
	if h.up[name] {
		return engine.ErrWorldInUse
	}
	if i := h.index(name); i >= 0 {
		h.worlds = slices.Delete(h.worlds, i, i+1)
	}
	return nil
}

func (h *Host) RenameWorld(old, name string) error {
	h.call("Worlds", "RenameWorld", old, name)
	if i := h.index(old); i >= 0 {
		h.worlds[i].Name = name
	}
	if h.up[old] {
		delete(h.up, old)
		h.up[name] = true
	}
	return nil
}

// Connections.

func (h *Host) Connect(r engine.ConnectRequest) error {
	h.call("Connections", "Connect", r.World.Name, r.World.Host, r.World.Port)
	h.up[r.World.Name] = true
	return nil
}

func (h *Host) Disconnect(world string) (bool, error) {
	h.call("Connections", "Disconnect", world)
	was := h.up[world]
	h.up[world] = false
	return was, nil
}

func (h *Host) SendRaw(world, text string) bool {
	h.call("Connections", "SendRaw", world, text)
	h.Raw = append(h.Raw, text)
	return h.up[world]
}

// Sockets lists the worlds that are up.
func (h *Host) Sockets() ([]engine.Socket, bool) {
	h.call("Connections", "Sockets", "")
	var out []engine.Socket
	for _, w := range h.worlds {
		if h.up[w.Name] {
			out = append(out, engine.Socket{World: w.Name, Connected: true})
		}
	}
	return out, true
}

// Control says the person controls every world.
func (h *Host) Control(world string) (string, bool) {
	h.call("Connections", "Control", world)
	return "", true
}

// Files.

func (h *Host) ReadFile(p string) ([]byte, error) {
	h.call("Files", "ReadFile", "", p)
	if s, ok := h.Files[p]; ok {
		return []byte(s), nil
	}
	return nil, &fs.PathError{Op: "open", Path: p, Err: syscall.ENOENT}
}

type file struct {
	h    *Host
	path string
}

func (f file) Write(b []byte) (int, error) { f.h.Files[f.path] += string(b); return len(b), nil }
func (file) Close() error                  { return nil }

func (h *Host) OpenWrite(p string, appendTo bool) (io.WriteCloser, error) {
	h.call("Files", "OpenWrite", "", p)
	if !appendTo {
		h.Files[p] = ""
	}
	return file{h, p}, nil
}

// The rest makes it a complete vfs.FS: paths are absolute, nothing is on disk,
// and no file ranks above the user.

func (h *Host) Getwd() (string, error)           { h.call("Files", "Getwd", ""); return "/", nil }
func (h *Host) Resolve(p string) (string, error) { h.call("Files", "Resolve", "", p); return p, nil }

func (h *Host) Stat(p string) (vfs.Info, error) {
	h.call("Files", "Stat", "", p)
	if _, ok := h.Files[p]; ok {
		return vfs.Info{Writers: perm.RankUser}, nil
	}
	dir := strings.TrimSuffix(p, "/") + "/"
	for name := range h.Files {
		if strings.HasPrefix(name, dir) {
			return vfs.Info{Dir: true, Writers: perm.RankUser}, nil
		}
	}
	if p == "/" {
		return vfs.Info{Dir: true, Writers: perm.RankUser}, nil
	}
	return vfs.Info{}, &fs.PathError{Op: "stat", Path: p, Err: syscall.ENOENT}
}

func (h *Host) ReadDir(p string) ([]string, error) {
	h.call("Files", "ReadDir", "", p)
	return vfs.NewMem(h.Files).ReadDir(p)
}

// Debugger: attached, with nothing set to stop on.
func (h *Host) Debugging() (engine.Viewer, engine.DebugHooks) {
	h.call("Debugger", "Debugging", "")
	return engine.Viewer{}, engine.DebugHooks{}
}

// Locations: no library and no start files.
func (h *Host) Locations() engine.Locations {
	h.call("Locations", "Locations", "")
	return engine.Locations{Home: "/home"}
}

var _ vfs.FS = (*Host)(nil)

// Shell runs nothing.
func (h *Host) Shell(c engine.Context, command, _ string, _ []string) ([]string, int, error) {
	h.call("Shell", "Shell", c.Name, command)
	return nil, 0, nil
}

// Operations are taken and never completed.
func (h *Host) StartOp(r engine.OpRequest) error {
	h.call("Operations", "StartOp", "", r.Kind)
	return nil
}

func (h *Host) CancelOp(int) { h.call("Operations", "CancelOp", "") }

// Terminal: an 80 by 24 screen that is not a terminal.

func (h *Host) ScreenSize() (int, int, int) { h.call("Terminal", "ScreenSize", ""); return 80, 24, 23 }
func (h *Host) IsTerminal() bool            { h.call("Terminal", "IsTerminal", ""); return false }
func (h *Host) MorePaused(w string) bool    { h.call("Terminal", "MorePaused", w); return false }
func (h *Host) MoreScroll(int) int          { h.call("Terminal", "MoreScroll", ""); return 0 }
func (h *Host) InputLine() (string, int)    { h.call("Terminal", "InputLine", ""); return "", 0 }
func (h *Host) SetInputLine(s string, _ int) {
	h.call("Terminal", "SetInputLine", "", s)
}
func (h *Host) Dokey(name string, _ int) (int, bool) {
	h.call("Terminal", "Dokey", "", name)
	return 1, true
}
func (h *Host) Keycode(name string) string { h.call("Terminal", "Keycode", "", name); return "" }
func (h *Host) KeyIdle() time.Duration     { h.call("Terminal", "KeyIdle", ""); return 0 }
func (h *Host) Bell() bool                 { h.call("Terminal", "Bell", ""); return true }
func (h *Host) Limit(op, args string) (bool, error) {
	h.call("Terminal", "Limit", "", op, args)
	return op != "active", nil
}
func (h *Host) StatusChanged(int) { h.call("Terminal", "StatusChanged", "") }

// History: the engine keeps the buffers; this only hears.

func (h *Host) Recorded(r engine.HistoryRecord) {
	h.call("History", "Recorded", r.World, r.Line.Text)
	h.Records = append(h.Records, r)
}

// Logs.

func (h *Host) Logs() []string { h.call("Logs", "Logs", ""); return nil }

func (h *Host) Log(selector, target string) error {
	h.call("Logs", "Log", "", selector, target)
	return nil
}

// Client.

func (h *Host) Client(action, arg string) error {
	h.call("Client", "Client", "", action, arg)
	return nil
}

// Platform.

func (h *Host) Platform() engine.Platform {
	h.call("Platform", "Platform", "")
	return engine.Platform{Kind: "terminal", OS: "test"}
}

// Identity.

func (h *Host) Identity() engine.Identity {
	h.call("Identity", "Identity", "")
	return engine.Identity{Name: "nullhost", Version: "0"}
}

// Storage: kept in memory.

func (h *Host) Get(n engine.StoreName, key string) (string, bool, error) {
	h.call("Storage", "Get", n.World, n.Module, key)
	return h.stored.Get(n, key)
}

func (h *Host) Set(n engine.StoreName, key, json string) error {
	h.call("Storage", "Set", n.World, n.Module, key, json)
	return h.stored.Set(n, key, json)
}

func (h *Host) Delete(n engine.StoreName, key string) error {
	h.call("Storage", "Delete", n.World, n.Module, key)
	return h.stored.Delete(n, key)
}

func (h *Host) Keys(n engine.StoreName) ([]string, error) {
	h.call("Storage", "Keys", n.World, n.Module)
	return h.stored.Keys(n)
}

func (h *Host) Size(module string) (int, error) {
	h.call("Storage", "Size", "", module)
	return h.stored.Size(module)
}

// Translator: it "translates" by naming the language, when the test says so
// with Translate and Engine.CompleteTranslation; requests are kept.
func (h *Host) Translate(r engine.TranslateRequest) error {
	h.call("Translator", "Translate", r.World, r.Text, r.To)
	h.Translations = append(h.Translations, r)
	return nil
}

func (h *Host) CancelTranslation(id int) {
	h.call("Translator", "CancelTranslation", "")
	h.Cancelled = append(h.Cancelled, id)
}
