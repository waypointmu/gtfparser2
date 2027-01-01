package lang

// Worlds, connections and streams (core/14-worlds-connections.md). The host
// keeps the worlds and owns the sockets.

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/waypointmu/gtfparser2/v2/perm"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrWorldInUse is what a WorldRemover returns for a world it cannot remove.
var ErrWorldInUse = errors.New("world is in use")

func (in *Interp) worldList() []WorldDef {
	if h, ok := in.Host.(WorldLister); ok {
		return h.WorldList()
	}
	return nil
}

// spacedKey is a world name with blanks and apostrophes read as "_", so that
// a name typed with spaces finds a world however it was saved.
func spacedKey(name string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\'' {
			return '_'
		}
		return r
	}, name)
}

// findName is the index of the name that is name: in any case, or failing
// that with blanks, apostrophes and "_" alike. -1 if none.
func findName[T any](list []T, name string, of func(T) string) int {
	for i, v := range list {
		if strings.EqualFold(of(v), name) {
			return i
		}
	}
	key := spacedKey(name)
	for i, v := range list {
		if strings.EqualFold(spacedKey(of(v)), key) {
			return i
		}
	}
	return -1
}

func (in *Interp) findWorld(name string) (WorldDef, bool) {
	list := in.worldList()
	of := func(w WorldDef) string { return w.Name }
	i := findName(list, name, of)
	if base, n := SplitSession(name); i < 0 && n > 1 {
		i = findName(list, base, of)
	}
	if i < 0 {
		return WorldDef{}, false
	}
	return list[i], true
}

// openName is name as the open socket or the saved world writes it, for the
// checks made on a name before it is used; name itself if there is none.
func (in *Interp) openName(name string) string {
	if name == "" {
		return name
	}
	if s, ok := in.socket(name); ok {
		return s.World
	}
	if w, ok := in.findWorld(name); ok {
		return w.Name
	}
	return name
}

func (in *Interp) socketList() ([]Socket, bool) {
	if h, ok := in.Host.(SocketHost); ok {
		return h.Sockets()
	}
	return nil, false
}

// Sockets is the open connections, each with its state and the host and port
// of its world where the application gave none.
func (in *Interp) Sockets() []Socket {
	list := slices.Clone(in.sockets())
	for i := range list {
		s := &list[i]
		switch {
		case s.State != SocketUnknown:
		case s.Connected:
			s.State = SocketConnected
		default:
			s.State = SocketConnecting
		}
		if s.Host == "" {
			if w, ok := in.findWorld(s.World); ok {
				s.Host, s.Port = w.Host, w.Port
			}
		}
	}
	return list
}

func (in *Interp) sockets() []Socket {
	list, _ := in.socketList()
	return list
}

// socket is the connection of a world; "" is the current one.
func (in *Interp) socket(world string) (Socket, bool) {
	if base, n := SplitSession(world); n > 1 {
		world = SessionKey(base, n)
	}
	list := in.sockets()
	i := -1
	if world == "" {
		i = slices.IndexFunc(list, func(s Socket) bool { return s.Current })
	} else {
		i = findName(list, world, func(s Socket) string { return s.World })
	}
	if i < 0 {
		return Socket{}, false
	}
	return list[i], true
}

// contextSocket is the connection of world, by default the run context's; the
// system context has none.
func (in *Interp) contextSocket(world string) (Socket, bool) {
	if world == "" {
		if world = in.Here(); world == "" {
			return Socket{}, false
		}
	}
	return in.socket(world)
}

// foreground is the world in front: the current socket's, else what SetFront
// or /fg said when the host lists no sockets.
func (in *Interp) foreground() string {
	if _, known := in.socketList(); known {
		s, _ := in.socket("")
		return s.World
	}
	return in.front
}

// checkDef applies WORLD-02 and WORLD-12 to the change w, which gives the
// record full.
func (in *Interp) checkDef(w, full WorldDef) bool {
	if err := checkRedefinition(w, full); err != nil {
		if errors.Is(err, ErrWorldName) {
			in.reportIn("addworld", "%s", in.badName(w.Name, err.Error()))
		} else {
			in.reportIn("addworld", "%s", err)
		}
		return false
	}
	return true
}

// SetWorldNameMessage words the refusal of a world name. words is given the
// name; "" keeps the engine's words. nil restores them.
func (in *Interp) SetWorldNameMessage(words func(name string) string) { in.nameWords = words }

func (in *Interp) badName(name, usual string) string {
	if in.nameWords != nil {
		return cmp.Or(in.nameWords(name), usual)
	}
	return usual
}

// The ways a world definition is refused; errors.Is tells them apart.
var (
	ErrWorldName    = errors.New("illegal world name")
	ErrWorldAddress = errors.New("host and port must be both blank or both non-blank")
)

// CheckWorldDef applies WORLD-02 and WORLD-12.
func CheckWorldDef(w WorldDef) error {
	switch {
	case w.Name == "" || strings.ContainsAny(w.Name, " \t") || w.Name[0] == '(' && (w.Host != "" || w.Port != ""):
		return fmt.Errorf("%w: %s", ErrWorldName, w.Name)
	case (w.Host == "") != (w.Port == ""):
		return fmt.Errorf("world %s: %w.", w.Name, ErrWorldAddress)
	}
	return nil
}

func (in *Interp) unworld(c *Call) Value {
	h, ok := in.Host.(WorldRemover)
	if !ok {
		return c.err("%s", errUnsupported)
	}
	count := 0
	names := strings.Fields(c.Args)
	// One world's name typed with spaces, when no word of it is a world.
	if len(names) > 1 && !slices.ContainsFunc(names, func(n string) bool { _, ok := in.findWorld(n); return ok }) {
		if w, ok := in.findWorld(strings.Join(names, " ")); ok {
			names = []string{w.Name}
		}
	}
	for _, name := range names {
		if w, ok := in.findWorld(name); ok {
			name = w.Name
		}
		if err := in.Policy.CheckWorld(c.f.who, name); err != nil {
			c.err("%s", err)
			continue
		}
		w, known := in.findWorld(name)
		if !known && !in.hasWorld(name) {
			in.reportIn("UNWORLD", "No world %s", name)
			continue
		}
		if known {
			name = w.Name
		}
		switch err := h.RemoveWorld(name); {
		case errors.Is(err, ErrWorldInUse):
			in.reportIn("UNWORLD", "%s is in use.", name)
			continue
		case err != nil:
			c.err("%s", err)
			continue
		}
		// The world's macros and processes go with it (WORLD-04, PROC-09).
		in.WorldRemoved(name)
		if !strings.EqualFold(name, "default") {
			count++
		}
	}
	return Int(int64(count))
}

func (in *Interp) renameworld(c *Call) Value {
	h, ok := in.Host.(WorldRenamer)
	if !ok {
		return c.err("%s", errUnsupported)
	}
	words := strings.Fields(c.Args)
	var old, name string
	switch len(words) {
	case 1:
		old, name = in.foreground(), words[0]
	case 2:
		old, name = words[0], words[1]
	default:
		return c.err("usage: /renameworld [old] new")
	}
	for _, w := range []string{old, name} {
		if err := in.Policy.CheckWorld(c.f.who, w); err != nil {
			return c.err("%s", err)
		}
	}
	w, known := in.findWorld(old)
	if !known && !in.hasWorld(old) {
		return c.err("no such world")
	}
	if known {
		old = w.Name
	}
	if strings.HasPrefix(name, "(") {
		return c.err("%s", in.badName(name, "illegal world name"))
	}
	if _, taken := in.findWorld(name); taken && !strings.EqualFold(old, name) {
		return c.err("a world named %s already exists", name)
	}
	if err := h.RenameWorld(old, name); err != nil {
		return c.err("%s", err)
	}
	in.WorldRenamed(old, name)
	c.Out("% World renamed.")
	if ev := eventIndex("WORLD_RENAMED"); in.enabled(ev) {
		in.raise(ev, old+" "+name, nil)
	}
	return Int(1)
}

// flags of a saved world, in the order p x e.
func (w WorldDef) flags() string {
	s := ""
	if w.NoProxy {
		s += "p"
	}
	if w.TLS {
		s += "x"
	}
	if w.Echo {
		s += "e"
	}
	return s
}

// saveLine is the /test addworld(...) that makes w again.
func saveLine(w WorldDef) string {
	quote := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	fields := []string{w.Name, w.Type, w.Host, w.Port, w.Character, w.Password, w.File, w.flags(), w.SrcHost}
	// Trailing empty groups are left out: name and type; host and port; char
	// and password; then one at a time.
	n := 2
	for i, f := range fields {
		if f != "" {
			switch {
			case i < 2:
			case i < 4:
				n = max(n, 4)
			case i < 6:
				n = max(n, 6)
			default:
				n = max(n, i+1)
			}
		}
	}
	quoted := make([]string, n)
	for i := range quoted {
		quoted[i] = quote(fields[i])
	}
	return "/test addworld(" + strings.Join(quoted, ", ") + ")"
}

// visibleWorlds are those the running code may know of (CAP-R3).
func (in *Interp) visibleWorlds(c *Call) []WorldDef {
	list := slices.DeleteFunc(slices.Clone(in.worldList()), func(w WorldDef) bool {
		return in.Policy.CheckWorld(c.f.who, w.Name) != nil
	})
	if c.f.who.Restricted() {
		for i := range list {
			list[i].Password = ""
		}
	}
	return list
}

func isDefault(w WorldDef) bool { return strings.EqualFold(w.Name, "default") }

func (in *Interp) saveworld(c *Call) Value {
	opts, file, ok := c.options("")
	if !ok {
		return Int(0)
	}
	appendTo := slices.Contains(opts, "a")
	if file == "" {
		m := in.lookup(in.cmds["worldfile"], c.f.who)
		if m == nil {
			return c.err("missing filename, and default macro WORLDFILE is not defined")
		}
		file = m.Body
	}
	if in.restricted(c.f.who, 2) {
		return c.err("%s", errRestricted)
	}
	// Passwords are in the file: other worlds need worlds:read.
	if c.f.who.Jailed() {
		if err := in.Policy.Check(c.f.who, "worlds:read"); err != nil {
			return c.err("%s", err)
		}
	}
	w, err := in.openWrite(c.f.who, strings.TrimSpace(file), appendTo)
	if err != nil {
		return c.err("%s", err)
	}
	verb := "Writing"
	if appendTo {
		verb = "Appending"
	}
	c.Out("% " + verb + " world definitions to " + strings.TrimSpace(file))
	worlds := in.visibleWorlds(c)
	slices.SortStableFunc(worlds, func(a, b WorldDef) int {
		switch {
		case isDefault(a) == isDefault(b):
			return 0
		case isDefault(a):
			return -1
		}
		return 1
	})
	var b strings.Builder
	n := 0
	for _, d := range worlds {
		if d.Temporary {
			continue
		}
		b.WriteString(saveExtras(d) + saveLine(d) + "\n")
		n++
	}
	_, err = w.Write([]byte(b.String()))
	if err = errors.Join(err, w.Close()); err != nil {
		return c.err("%s", err)
	}
	return Int(int64(n))
}

func (in *Interp) listworlds(c *Call) Value {
	opts, pattern, ok := c.options("TmS")
	if !ok {
		return Int(0)
	}
	temp, short, saved := false, false, false
	sortBy, kind, style := "name", "", MatchGlob
	if in.vMatching.isSet {
		style = MatchStyle(in.vMatching.global.n)
	}
	for _, o := range opts {
		if o == "" {
			continue
		}
		switch o[0] {
		case 'u':
			temp = true
		case 's':
			short = true
		case 'c':
			saved = true
		case 'T':
			kind = o[1:]
		case 'm':
			st, ok := in.matchStyle(o[1:])
			if !ok {
				return c.err("invalid matching style %s", o[1:])
			}
			style = st
		case 'S':
			if sortBy = o[1:]; sortBy == "" {
				sortBy = "name"
			}
		default:
			return c.err("invalid option")
		}
	}
	key := map[string]func(WorldDef) string{
		"name": func(w WorldDef) string { return w.Name }, "type": func(w WorldDef) string { return w.Type },
		"host": func(w WorldDef) string { return w.Host }, "port": func(w WorldDef) string { return w.Port },
		"character": func(w WorldDef) string { return w.Character }, "-": nil,
	}
	by, ok := key[sortBy]
	if !ok {
		in.reportIn("LISTWORLDS -S", "invalid sort criterion")
		return Int(0)
	}
	matcher := func(src string) (Matcher, error) {
		if src == "" {
			return nil, nil
		}
		return in.matcher(style, src)
	}
	name, err := matcher(strings.TrimSpace(pattern))
	if err != nil {
		return c.err("%s", err)
	}
	typed, err := matcher(kind)
	if err != nil {
		return c.err("%s", err)
	}
	matches := func(m Matcher, s string) bool {
		if m == nil {
			return true
		}
		_, ok := m.Match(s)
		return ok
	}
	list := slices.DeleteFunc(in.visibleWorlds(c), func(w WorldDef) bool {
		return w.Temporary && !temp || isDefault(w) || !matches(name, w.Name) || !matches(typed, w.Type)
	})
	if by != nil {
		slices.SortStableFunc(list, func(a, b WorldDef) int {
			x, y := strings.ToLower(by(a)), strings.ToLower(by(b))
			if sortBy == "port" {
				n, errN := strconv.Atoi(x)
				m, errM := strconv.Atoi(y)
				if errN == nil && errM == nil {
					return n - m
				}
			}
			return strings.Compare(x, y)
		})
	}
	switch {
	case short:
		for _, w := range list {
			c.Out(w.Name)
		}
	case saved:
		for _, w := range list {
			c.Out(saveLine(w))
		}
	case len(list) > 0:
		wn, wt, wh := 4, 4, 4
		for _, w := range list {
			wn, wt, wh = max(wn, in.Width.String(w.Name)), max(wt, in.Width.String(w.Type)), max(wh, in.Width.String(w.Host))
		}
		row := func(n, t, h, p string) {
			c.Out(in.Width.Pad(n, -wn) + " " + in.Width.Pad(t, -wt) + " " + in.Width.Pad(h, -wh) + " " + p)
		}
		row("NAME", "TYPE", "HOST", "PORT")
		for _, w := range list {
			row(w.Name, w.Type, w.Host, w.Port)
		}
	}
	return Int(int64(len(list)))
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

const noRelay = "% Relay connections are not supported on this platform."

// connect is /connect [-lqxfbaL] [-r [relay]] [name | host port | URL]. -L,
// connect from this computer, is what happens anyway.
func (in *Interp) connect(c *Call) Value {
	opts, rest, ok := c.options("")
	if !ok {
		return Int(0)
	}
	r := ConnectRequest{Quiet: in.enumOn(in.varCell("quiet"))}
	viaRelay, relay := false, ""
	for _, o := range opts {
	letters:
		for i, l := range o {
			switch l {
			case 'L':
			case 'r':
				viaRelay, relay = true, o[i+1:]
				break letters
			case 'l':
				r.NoLogin = true
			case 'q':
				r.Quiet = true
			case 'x':
				r.TLS = true
			case 'f':
				r.Background = false
			case 'b':
				r.Background = true
			case 'a':
				r.Additional = true
			default:
				return c.err("invalid option")
			}
		}
	}
	words := strings.Fields(rest)
	relayer, offered := in.Host.(RelayConnector)
	if viaRelay {
		if !offered {
			c.Out(noRelay)
			return Int(0)
		}
		// A first word that names no world, before an address or a world, is
		// the relay.
		if relay == "" && len(words) > 1 && !(len(words) == 2 && isNumber(words[1])) {
			if _, ok := in.findWorld(strings.Join(words, " ")); !ok {
				relay, words = words[0], words[1:]
			}
		}
	}
	address := false
	host, port, tls, isURL := "", "", false, false
	if len(words) == 1 {
		host, port, tls, isURL = gameAddress(words[0])
	}
	// A world's name typed with spaces. "host port" is never read as one.
	if len(words) > 1 && !(len(words) == 2 && isNumber(words[1])) {
		if w, ok := in.findWorld(strings.Join(words, " ")); ok {
			words = []string{w.Name}
			isURL = false
		}
	}
	switch {
	case isURL:
		r.World = WorldDef{Host: host, Port: port, TLS: tls, Temporary: true}
		r.TLS = r.TLS || tls
		address = true
	case len(words) == 2:
		r.World = WorldDef{Host: words[0], Port: words[1], Temporary: true}
		address = true
	case len(words) > 2:
		return c.err("usage: /connect [-lqxfba] [name | host port]")
	default:
		name := ""
		if len(words) == 1 {
			name = words[0]
		}
		list := in.worldList()
		if name == "" {
			i := slices.IndexFunc(list, func(w WorldDef) bool { return !isDefault(w) })
			if i < 0 {
				return c.err("no such world")
			}
			r.World = list[i]
		} else if w, ok := in.findWorld(name); ok && !isDefault(w) {
			r.World = w
		} else {
			return c.err("%s: no such world", name)
		}
	}
	capability := "worlds:connect"
	if address {
		if in.restricted(c.f.who, 3) {
			return c.err("arbitrary connections restricted")
		}
		capability = "session:connect:" + r.World.Host
		if r.World.Port != "" {
			capability += ":" + r.World.Port
		}
	}
	if err := in.Policy.Check(c.f.who, capability); err != nil {
		return c.err("%s", err)
	}
	if err := in.Policy.CheckWorld(c.f.who, r.World.Name); err != nil {
		return c.err("%s", err)
	}
	h, ok := in.Host.(Connector)
	if !ok && !viaRelay {
		return c.err("%s", errUnsupported)
	}
	if r.World.Name != "" {
		r.Session = r.World.Name
		for n := 2; r.Additional; n++ {
			if _, open := in.socket(r.Session); !open {
				break
			}
			r.Session = SessionKey(r.World.Name, n)
		}
	}
	var err error
	if viaRelay {
		err = relayer.ConnectRelay(relay, r)
	} else {
		err = h.Connect(r)
	}
	switch {
	case errors.Is(err, ErrNoRelay):
		c.Out(noRelay)
		return Int(0)
	case err != nil:
		return c.err("%s", err)
	}
	return Int(1)
}

// cycle brings the socket n places along to the front, and returns as /fg.
func (in *Interp) cycle(c *Call, n int) int {
	list := in.sockets()
	h, ok := in.Host.(Foregrounder)
	if !ok || len(list) == 0 {
		return 0
	}
	if err := in.Policy.Check(c.f.who, "worlds:connect"); err != nil {
		c.err("%s", err)
		return 0
	}
	cur := max(slices.IndexFunc(list, func(s Socket) bool { return s.Current }), 0)
	next := ((cur+n)%len(list) + len(list)) % len(list)
	if list[next].Current {
		return 2
	}
	if err := h.Foreground(list[next].World); err != nil {
		c.err("%s", err)
		return 0
	}
	in.broughtForward(c.f.who, list[next].World)
	return 1
}

// fg is /fg [-n] [-s] [-q] [-l] [-<] [->] [-c<n>] [world].
func (in *Interp) fg(c *Call) Value {
	opts, name, ok := c.options("c")
	if !ok {
		return Int(0)
	}
	name = strings.TrimSpace(name)
	none, silent, quiet := false, false, false
	step := 0
	for _, o := range opts {
		switch {
		case o == "n":
			none = true
		case o == "s":
			silent = true
		case o == "q":
			quiet = true
		case o == "l":
		case o == "<":
			step = -1
		case o == ">":
			step = 1
		case strings.HasPrefix(o, "c"):
			n, err := strconv.Atoi(o[1:])
			if err != nil {
				return c.err("invalid or missing numeric argument")
			}
			step = n
		default:
			return c.err("invalid option")
		}
	}
	if step != 0 {
		return Int(int64(in.cycle(c, step)))
	}
	name = in.openName(name)
	if err := in.Policy.CheckWorld(c.f.who, name); err != nil {
		return c.err("%s", err)
	}
	s, open := in.socket(name)
	switch {
	case none:
		name = ""
	case name == "" || !open:
		if !silent {
			in.reportIn("FG", "no socket named '%s'", name)
		}
		return Int(0)
	case s.Current:
		in.broughtForward(c.f.who, s.World)
		return Int(2)
	default:
		name = s.World
	}
	if err := in.Policy.Check(c.f.who, "worlds:connect"); err != nil {
		return c.err("%s", err)
	}
	h, ok := in.Host.(Foregrounder)
	if !ok {
		return c.err("%s", errUnsupported)
	}
	move := h.Foreground
	if q, ok := in.Host.(QuietForegrounder); ok && quiet {
		move = q.ForegroundQuiet
	}
	if err := move(name); err != nil {
		return c.err("%s", err)
	}
	in.broughtForward(c.f.who, name)
	return Int(1)
}

func (in *Interp) listsockets(c *Call) Value {
	opts, pattern, ok := c.options("TmS")
	if !ok {
		return Int(0)
	}
	short := slices.Contains(opts, "s")
	var match Matcher
	if pattern = strings.TrimSpace(pattern); pattern != "" {
		m, err := in.matcher(MatchGlob, pattern)
		if err != nil {
			return c.err("%s", err)
		}
		match = m
	}
	var list []Socket
	for _, s := range in.sockets() {
		if match != nil {
			if _, ok := match.Match(s.World); !ok {
				continue
			}
		}
		if in.Policy.CheckWorld(c.f.who, s.World) == nil {
			list = append(list, s)
		}
	}
	if len(list) == 0 {
		in.reportIn("LISTSOCKETS", "Not connected to any sockets.")
		return Int(0)
	}
	if !short {
		c.Out("    LINES IDLE     TYPE      NAME            HOST                       PORT")
	}
	for _, s := range list {
		if short {
			c.Out(s.World)
			continue
		}
		w, _ := in.findWorld(s.World)
		mark, state := ' ', "?"
		if s.Current {
			mark = '*'
		}
		if s.Connected {
			state = "C"
		}
		if s.TLS {
			state += "X"
		}
		c.Out(fmt.Sprintf("%c%-2s %5d %-8s %s %s %s %s", mark, state, s.Unseen, psTime(s.Idle), in.Width.Pad(w.Type, -9),
			in.Width.Pad(cmp.Or(s.Label, s.World), -15), in.Width.Pad(w.Host, -26), w.Port))
	}
	return Int(int64(len(list)))
}

func (in *Interp) liststreams(c *Call) Value {
	var list []int
	for n := range in.streams {
		if _, s := in.handle(c.f.who, strconv.Itoa(n)); s != nil {
			list = append(list, n)
		}
	}
	if len(list) == 0 {
		c.Out("% No open streams.")
		return Int(0)
	}
	slices.Sort(list)
	c.Out("HANDLE MODE FLUSH NAME")
	for _, n := range list {
		s := in.streams[n]
		mode := "p"
		switch {
		case s.queue:
			mode = "q"
		case s.w != nil:
			mode = "w"
		}
		c.Out(fmt.Sprintf("%6d   %-4s     %s", n, mode, s.name))
	}
	return Int(int64(len(list)))
}

// setPrompt is prompt(): the foreground world's prompt, and a step for the
// processes that wait for one.
func (in *Interp) setPrompt(c *Call, text string) bool {
	if err := in.Policy.Check(c.f.who, "send"); err != nil {
		in.reportIn("prompt", "%s", err)
		return false
	}
	world := in.Here()
	h, ok := in.Host.(PromptHost)
	if world == "" || !ok || in.Policy.CheckWorld(c.f.who, world) != nil {
		return false
	}
	if !h.SetPrompt(world, text) {
		return false
	}
	in.SetPrompt(world, text)
	return true
}

// fakeRecv is fake_recv(text[, world[, flags]]).
func (in *Interp) fakeRecv(c *Call, a []Value) (Value, error) {
	text, world, flags := a[0].String(), arg(a, 1), arg(a, 2)
	if world == "" {
		world = in.Here()
	}
	if err := in.Policy.CheckWorld(c.f.who, world); err != nil {
		in.reportIn("fake_recv", "%s", err)
		return Int(0), nil
	}
	open := world != "" && strings.EqualFold(world, in.Here())
	if _, known := in.socketList(); known {
		_, open = in.socket(world)
		open = open && world != ""
	}
	if !open {
		in.reportIn("fake_recv", "no open world %s", world)
		return Int(0), nil
	}
	lines, prompt, partial := []string{text}, "", false
	if strings.Contains(flags, "r") {
		lines = strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		prompt = lines[len(lines)-1]
		lines, partial = lines[:len(lines)-1], prompt != ""
	}
	for _, l := range lines {
		in.receive(c, world, l)
	}
	if partial {
		if h, ok := in.Host.(PromptHost); ok {
			h.SetPrompt(world, prompt)
		}
		in.ProcessPrompt(world, prompt)
	}
	return Int(1), nil
}

func (in *Interp) receive(c *Call, world, text string) {
	out := c.f.out
	p, r := in.linePass(Line{World: world, Text: text})
	if p != nil {
		// Text a script makes up gives triggers no more than the script has.
		p.cause = c.f.who
		old := in.ctx
		in.ctx = in.space(world)
		in.entry(in.server(), func() { in.pushPass(p, rCmd) })
		in.ctx = old
		r = in.lineResult(p)
	}
	if h, ok := in.Host.(ReceivedHost); ok {
		h.Received(world, r)
	} else if !r.Gag && strings.EqualFold(world, in.foreground()) {
		// A line of a world not in front is in its history only.
		if _, screen := out.(screenSink); screen {
			in.Host.Echo(r.Text) // linePass has recorded it
		} else {
			out.add(r.Text)
		}
	}
	if _, told := in.Host.(ReceivedHost); !told && strings.EqualFold(world, in.foreground()) {
		for _, a := range r.Added {
			in.Host.Echo(a.Text)
		}
	}
}

func seconds(d time.Duration) Value { return decimal(d.Microseconds()) }

func (in *Interp) registerWorldOps() {
	in.gatedCommand("unworld", in.unworld, "world.define")
	in.gatedCommand("renameworld", in.renameworld, "world.define")
	in.gatedCommand("saveworld", in.saveworld, "world.define")
	in.command0("listworlds", in.listworlds)
	in.command0("connect", in.connect)
	in.command0("fg", in.fg)
	in.command0("listsockets", in.listsockets)
	in.command0("liststreams", in.liststreams)
	in.command0("prompt", func(c *Call) Value {
		opts, text, ok := c.options("a")
		if !ok {
			return Int(0)
		}
		for _, o := range opts {
			if o == "p" {
				s, ok := decodeAttr(text)
				if !ok {
					return c.err("invalid display attribute")
				}
				text = s
			} else if !strings.HasPrefix(o, "a") {
				return c.err("invalid option")
			}
		}
		return Bool(in.setPrompt(c, text))
	})
	in.command0("substitute", func(c *Call) Value {
		opts, text, ok := c.options("a")
		if !ok {
			return Int(0)
		}
		attrs, decode := "", false
		for _, o := range opts {
			switch {
			case o == "p":
				decode = true
			case strings.HasPrefix(o, "a"):
				attrs = o[1:]
			default:
				return c.err("invalid option")
			}
		}
		args := []Value{c.text(text)}
		if attrs != "" || decode {
			args = append(args, Str(attrs), Bool(decode))
		}
		v, _ := in.substitute(c, args)
		return v
	})

	in.def("prompt", 1, 1, func(c *Call, a []Value) (Value, error) { return Bool(in.setPrompt(c, a[0].String())), nil })
	in.gated("lines", Int(0), "fake_recv", 1, 3, in.fakeRecv)

	// query is a function of a world: own world freely, others by worlds:read
	// (CAP-45).
	query := func(name string, refused Value, minArgs, maxArgs int, fn func([]Value) Value) {
		in.def(name, minArgs, maxArgs, func(c *Call, a []Value) (Value, error) {
			world := arg(a, 0)
			if name == "world_info" && len(a) < 2 {
				world = ""
			}
			err := in.Policy.CheckWorld(c.f.who, world)
			if err == nil && world != "" && !strings.EqualFold(world, in.Here()) {
				err = in.Policy.Check(c.f.who, "worlds:read")
			}
			if err != nil {
				return refused, nil
			}
			return fn(a), nil
		})
	}
	in.def("world_info", 0, 2, func(c *Call, a []Value) (Value, error) {
		world, field := "", "name"
		switch len(a) {
		case 1:
			field = a[0].String()
		case 2:
			world, field = a[0].String(), a[1].String()
		}
		return in.worldInfo(c.f.who, world, field), nil
	})
	query("fg_world", Str(""), 0, 0, func([]Value) Value {
		s, _ := in.socket("")
		return Str(s.World)
	})
	query("is_connected", Int(0), 0, 1, func(a []Value) Value {
		s, ok := in.contextSocket(arg(a, 0))
		return Bool(ok && s.Connected)
	})
	query("is_open", Int(0), 0, 1, func(a []Value) Value {
		_, ok := in.contextSocket(arg(a, 0))
		return Bool(ok)
	})
	query("nactive", Int(0), 0, 1, func(a []Value) Value {
		if w := arg(a, 0); w != "" {
			s, _ := in.socket(w)
			return Int(int64(s.Unseen))
		}
		n := 0
		for _, s := range in.sockets() {
			if s.Unseen > 0 {
				n++
			}
		}
		return Int(int64(n))
	})
	query("sidle", seconds(0), 0, 1, func(a []Value) Value {
		s, ok := in.contextSocket(arg(a, 0))
		if !ok || !s.Sent {
			return seconds(0)
		}
		return seconds(s.SendIdle)
	})
	in.gated("input", seconds(0), "idle", 0, 1, func(c *Call, a []Value) (Value, error) {
		if w := arg(a, 0); w != "" {
			if in.Policy.CheckWorld(c.f.who, w) == nil {
				if s, ok := in.socket(w); ok {
					return seconds(s.Idle), nil
				}
			}
			return seconds(0), nil
		}
		if h, ok := in.Host.(KeyIdler); ok {
			return seconds(h.KeyIdle()), nil
		}
		return seconds(0), nil
	})
	query("control", Str(""), 0, 1, func(a []Value) Value {
		if h, ok := in.Host.(ControlHost); ok {
			label, _ := h.Control(arg(a, 0))
			return Str(label)
		}
		return Str("")
	})
	query("control_mine", Int(0), 0, 1, func(a []Value) Value {
		if h, ok := in.Host.(ControlHost); ok {
			_, mine := h.Control(arg(a, 0))
			return Bool(mine)
		}
		return Int(1)
	})
}

// worldInfo is world_info(world, field), and ${world_<field>} for the run
// context's world.
func (in *Interp) worldInfo(who *perm.Principal, world, field string) Value {
	if world == "" {
		world = in.Here()
	}
	if err := in.Policy.CheckWorld(who, world); err != nil {
		return Str("")
	}
	if !strings.EqualFold(world, in.Here()) {
		if err := in.Policy.Check(who, "worlds:read"); err != nil {
			return Str("")
		}
	}
	w, ok := in.findWorld(world)
	var v string
	switch field {
	case "name":
		v = w.Name
	case "type":
		v = w.Type
	case "character":
		v = w.Character
	case "password":
		if !who.Restricted() {
			v = w.Password // user and above only (LANE-57)
		}
	case "host":
		v = w.Host
	case "port":
		v = w.Port
	case "mfile":
		v = w.File
	case "src":
		v = w.SrcHost
	case "login", "proxy":
		v = "0"
	case "cipher":
	default:
		in.reportIn("world_info", "illegal field name '%s'", field)
		return Str("")
	}
	if !ok {
		// A host without a list still names the current world.
		if field == "name" && world != "" && strings.EqualFold(world, in.Here()) {
			return Str(in.Here())
		}
		return Str("")
	}
	return Str(v)
}
