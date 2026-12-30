package lang

// Commands that act on the host's worlds and shell. The host owns both; without the matching interface the command reports that the client
// does not support it.

import (
	"encoding/json"
	"errors"
	"strings"
)

// WorldDef is what /addworld defines.
type WorldDef struct {
	Name      string
	Type      string // -T
	Character string
	Password  string
	Host      string
	Port      string
	File      string // macro file
	SrcHost   string // -s
	NoProxy   bool   // -p
	TLS       bool   // -x
	Echo      bool   // -e
	Temporary bool   // made by /connect host port
	// What has no argument slot of addworld() (ENH-13, SEAM-WORLD-22).
	ID          string // -i
	DisplayName string // -n
	Game        string // -g
	Link        string
	Charset     string
	// DefaultedCharset is the %default_charset a definition took when it named
	// none; while Charset still equals it, it is not saved (SEAM-WORLD-22).
	DefaultedCharset string
	Options          map[string]string // -o
}

// worldExtras is the ";;; -x" line of a saved world.
type worldExtras struct {
	Charset string            `json:"charset,omitempty"`
	Link    string            `json:"link,omitempty"`
	Name    string            `json:"name,omitempty"`
	Game    string            `json:"game,omitempty"`
	Options map[string]string `json:"opts,omitempty"`
}

// saveExtras are the comment lines written before a world's line.
func saveExtras(w WorldDef) string {
	out := ""
	if w.ID != "" {
		out = ";;; -i" + w.ID + "\n"
	}
	x := worldExtras{w.Charset, w.Link, w.DisplayName, w.Game, w.Options}
	if w.Charset == w.DefaultedCharset {
		x.Charset = ""
	}
	if x.Charset != "" || x.Link != "" || x.Name != "" || x.Game != "" || len(x.Options) > 0 {
		b, err := json.Marshal(x)
		if err == nil {
			out += ";;; -x" + string(b) + "\n"
		}
	}
	return out
}

// restore gives a world being loaded what its comment lines said.
func (w *WorldDef) restore(notes []string) {
	for _, n := range notes {
		if id, ok := strings.CutPrefix(n, ";;; -i"); ok {
			w.ID = strings.TrimSpace(id)
			continue
		}
		var x worldExtras
		if s, ok := strings.CutPrefix(n, ";;; -x"); ok && json.Unmarshal([]byte(s), &x) == nil {
			w.Charset, w.Link, w.DisplayName, w.Game, w.Options = x.Charset, x.Link, x.Name, x.Game, x.Options
		}
	}
}

// addworldWords splits at blanks. A double quote at the start of a word, of a
// switch's value or of an option's value groups up to the closing quote, with
// \" and \\ inside (ENH-13); elsewhere it is an ordinary character.
func addworldWords(s string) (words []string, ok bool) {
	for i := 0; i < len(s); {
		if s[i] == ' ' || s[i] == '\t' {
			i++
			continue
		}
		var b []byte
		start := i
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			opens := i == start || i == start+2 && s[start] == '-' || s[i-1] == '='
			if s[i] != '"' || !opens {
				b = append(b, s[i])
				i++
				continue
			}
			for i++; ; i++ {
				if i >= len(s) {
					return nil, false
				}
				if s[i] == '"' {
					i++
					break
				}
				if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
					i++
				}
				b = append(b, s[i])
			}
		}
		words = append(words, string(b))
	}
	return words, true
}

// WorldAdder is a Host that lets a script define worlds. AddWorld stores the
// record given in place of any of that name: the engine has merged a
// redefinition with what WorldList holds. A host that is not a WorldLister gets
// only what the redefinition named, and must merge it itself (MergeWorld).
type WorldAdder interface {
	AddWorld(WorldDef) (redefined bool, err error)
}

// Disconnecter is a Host that lets a script close connections. It reports
// false if the world is not connected.
type Disconnecter interface {
	Disconnect(world string) (bool, error)
}

var errUnsupported = errors.New("not supported by this client")

func (in *Interp) addworld(c *Call) Value {
	if err := in.Policy.Check(c.f.who, "worlds"); err != nil {
		return c.report("%s", err)
	}
	var w WorldDef
	words, ok := addworldWords(c.Args)
	if !ok {
		return c.report("unbalanced quotes")
	}
	for len(words) > 0 && len(words[0]) > 1 && words[0][0] == '-' {
		opt := words[0]
		words = words[1:]
		if opt == "--" {
			break
		}
	letters:
		for i := 1; i < len(opt); i++ {
			rest := opt[i+1:]
			switch opt[i] {
			case 'p':
				w.NoProxy = true
				continue
			case 'x':
				w.TLS = true
				continue
			case 'e':
				w.Echo = true
				continue
			case 'T':
				w.Type = rest
			case 's':
				w.SrcHost = rest
			case 'i':
				w.ID = rest
			case 'n':
				w.DisplayName = rest
			case 'g':
				w.Game = rest
			case 'o':
				k, v, _ := strings.Cut(rest, "=")
				if w.Options == nil {
					w.Options = map[string]string{}
				}
				w.Options[k] = v
			default:
				in.reportIn("/addworld", "ignoring unknown switch %s", opt)
			}
			break letters
		}
	}
	if len(words) == 0 {
		return c.report("%s", in.badName("", "illegal world name: "))
	}
	w.Name, words = words[0], words[1:]
	// A quoted name with spaces is saved with "_"; typed with spaces it is
	// found all the same.
	if strings.ContainsAny(w.Name, " \t") && strings.TrimSpace(w.Name) == w.Name {
		if w.DisplayName == "" {
			w.DisplayName = w.Name
		}
		w.Name = strings.Join(strings.Fields(w.Name), "_")
	}
	url := func(i int) bool {
		if i >= len(words) {
			return false
		}
		_, _, _, ok := gameAddress(words[i])
		return ok
	}
	// The words go into these in turn, and the rest name the file.
	var fields []*string
	switch {
	case strings.EqualFold(w.Name, "default"): // it has no address
		fields = []*string{&w.Character, &w.Password}
	case !url(0) && (url(2) || len(words) >= 4):
		w.Character, w.Password, words = words[0], words[1], words[2:]
		fallthrough
	default:
		fields = []*string{&w.Host, &w.Port}
		if url(0) {
			fields = fields[:1]
		}
	}
	for _, field := range fields {
		if len(words) > 0 {
			*field, words = words[0], words[1:]
		}
	}
	w.File = strings.Join(words, " ")
	if !in.addWorld("addworld", w) {
		return Int(0)
	}
	return Int(1)
}

func (in *Interp) addWorld(cmd string, w WorldDef) bool {
	if host, port, tls, ok := gameAddress(w.Host); ok && w.Port == "" {
		w.Host, w.Port, w.TLS = host, port, w.TLS || tls
	}
	w.restore(in.app.notes)
	in.app.notes = nil // they were for this one
	if w.Charset == "" {
		w.DefaultedCharset = in.text("default_charset")
		w.Charset = w.DefaultedCharset
	}
	full := in.redefinition(w)
	if !in.checkDef(w, full) {
		return false
	}
	w = full
	// A copied entry of a world file carries another world's id. No world is
	// dropped for that: it gets an id of its own.
	if id := w.ID; in.identify(&w) != nil {
		w.ID = ""
		if err := in.identify(&w); err != nil {
			in.reportIn(cmd, "%s", err)
			return false
		}
		in.reportIn(cmd, "world id %s is already in use; world %s has the id %s instead", id, w.Name, w.ID)
	}
	err := errUnsupported
	var redefined bool
	if h, ok := in.Host.(WorldAdder); ok {
		redefined, err = h.AddWorld(w)
	}
	if err != nil {
		in.reportIn(cmd, "%s", err)
		return false
	}
	if redefined {
		in.reportIn(cmd, "Redefined world %s", w.Name)
	}
	return true
}

// addworldFunc is addworld(name, type, host, port, char, pass, file, flags,
// srchost), which the script library's /addworld calls.
func (in *Interp) addworldFunc(c *Call, a []Value) (Value, error) {
	if err := in.Policy.Check(c.f.who, "worlds"); err != nil {
		in.reportIn("addworld", "%s", err)
		return Int(0), nil
	}
	var w WorldDef
	var flags string
	fields := []*string{&w.Name, &w.Type, &w.Host, &w.Port, &w.Character, &w.Password, &w.File, &flags, &w.SrcHost}
	for i, v := range a {
		*fields[i] = v.String()
	}
	if w.Name == "" {
		in.reportIn("addworld", "%s", in.badName("", "illegal world name: "))
		return Int(0), nil
	}
	w.NoProxy, w.TLS, w.Echo = strings.Contains(flags, "p"), strings.Contains(flags, "x"), strings.Contains(flags, "e")
	return Bool(in.addWorld("addworld", w)), nil
}

// dc is /dc [world]: close a connection, the current world's by default.
func (in *Interp) dc(c *Call) Value {
	if err := in.Policy.Check(c.f.who, "worlds:connect"); err != nil {
		return c.report("%s", err)
	}
	name := strings.TrimSpace(c.Args)
	if name == "" {
		name = in.Here()
	}
	if name == "" {
		in.reportIn("DC", "no current socket")
		return Int(0)
	}
	name = in.openName(name)
	h, ok := in.Host.(Disconnecter)
	if !ok {
		return c.report("%s", errUnsupported)
	}
	closed, err := h.Disconnect(name)
	switch {
	case err != nil:
		return c.report("%s", err)
	case !closed:
		in.reportIn("DC", "Not connected to %s", name)
		return Int(0)
	}
	c.Out("% Connection to " + name + " closed.")
	return Int(1)
}

// sys is /sys command: run it and show its output, each line marked "!".
func (in *Interp) sys(c *Call) Value {
	if err := in.Policy.Check(c.f.who, "process"); err != nil {
		return c.report("%s", err)
	}
	command := strings.TrimSpace(c.Args)
	if command == "" {
		return Int(0)
	}
	lines, status, err := in.shell(command)
	if err != nil {
		return c.report("%s", err)
	}
	for _, l := range lines {
		c.Out("!" + l)
	}
	return Int(int64(status))
}

// moresize is moresize([flags[, world]]): the lines waiting at a "more" prompt. The
// engine pages nothing, so it is always 0.
func (in *Interp) moresize(_ *Call, a []Value) (Value, error) {
	if len(a) > 0 {
		for _, f := range a[0].String() {
			if f != 'n' && f != 'l' {
				in.reportIn("moresize", "illegal flag '%c'", f)
				break
			}
		}
	}
	return Int(0), nil
}

func (in *Interp) registerWorlds() {
	in.command0("addworld", in.addworld)
	in.command0("dc", in.dc)
	in.command0("sys", in.sys)
	in.RegisterFunction(&Function{Name: "addworld", Min: 1, Max: 9, Fn: in.addworldFunc})
	in.RegisterFunction(&Function{Name: "moresize", Max: 2, Fn: in.moresize})
}
