package lang

// The world database's rules that hold whoever keeps the records: stable ids
// (WORLD-05) and the keys of further sockets of a world, "name#2" (CONN-01).

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
)

// The ways a change to the world database is refused, besides ErrWorldName,
// ErrWorldAddress and ErrWorldInUse.
var (
	ErrWorldNotFound = errors.New("no such world")
	ErrWorldExists   = errors.New("a world of that name already exists")
	ErrWorldID       = errors.New("a world id cannot change and must be unique")
)

// SessionKey names socket n of a world: the world's name for the first, and
// "name#n" for the others.
func SessionKey(world string, n int) string {
	if n <= 1 {
		return world
	}
	return world + "#" + strconv.Itoa(n)
}

// SplitSession reads a socket key. "name#2" and "name (2)" are socket 2 of
// name; anything else is socket 1 of the whole text.
func SplitSession(key string) (world string, n int) {
	rest, sep := key, "#"
	if strings.HasSuffix(key, ")") {
		rest, sep = key[:len(key)-1], " ("
	}
	i := strings.LastIndex(rest, sep)
	if i <= 0 {
		return key, 1
	}
	n, err := strconv.Atoi(rest[i+len(sep):])
	if err != nil || n < 2 {
		return key, 1
	}
	return rest[:i], n
}

// sameWorld reports that something limited to the world want applies in the
// context of key, which may be one of want's further sockets.
func sameWorld(want, key string) bool {
	if strings.EqualFold(want, key) {
		return true
	}
	base, n := SplitSession(key)
	return n > 1 && strings.EqualFold(want, base)
}

// EnableWorldIDs gives every world defined from now on a stable id, and those
// already kept one if the host's store takes it.
func (in *Interp) EnableWorldIDs(on bool) {
	in.worldIDs = on
	h, ok := in.Host.(WorldAdder)
	if !on || !ok {
		return
	}
	for _, w := range in.worldList() {
		if w.ID == "" && !isDefault(w) {
			w.ID = in.newWorldID()
			h.AddWorld(w)
		}
	}
}

// WorldIDsEnabled reports whether worlds get ids.
func (in *Interp) WorldIDsEnabled() bool { return in.worldIDs }

func (in *Interp) newWorldID() string {
	const letters = "0123456789abcdefghijklmnopqrstuvwxyz"
	for {
		b := []byte("w_000000000000")
		for i := 2; i < len(b); i++ {
			b[i] = letters[rand.IntN(len(letters))]
		}
		if in.worldByID(string(b)) == "" {
			return string(b)
		}
	}
}

// worldByID is the name of the world with the id, or "".
func (in *Interp) worldByID(id string) string {
	for _, w := range in.worldList() {
		if w.ID == id {
			return w.Name
		}
	}
	return ""
}

// identify settles the id of a definition about to be stored.
func (in *Interp) identify(w *WorldDef) error {
	old, had := in.findWorld(w.Name)
	had = had && strings.EqualFold(old.Name, w.Name)
	if had && old.ID != "" {
		if w.ID != "" && w.ID != old.ID {
			return fmt.Errorf("%w: %s", ErrWorldID, w.ID)
		}
		w.ID = old.ID
		return nil
	}
	if w.ID != "" {
		if n := in.worldByID(w.ID); n != "" && !strings.EqualFold(n, w.Name) {
			return fmt.Errorf("%w: %s", ErrWorldID, w.ID)
		}
		return nil
	}
	if in.worldIDs && !isDefault(*w) {
		w.ID = in.newWorldID()
	}
	return nil
}

// PutWorld adds or changes a definition for the application, and gives the
// stored record. A change is as MergeWorld: an empty field leaves what is there.
func (in *Interp) PutWorld(w WorldDef) (WorldDef, error) {
	full := in.redefinition(w)
	if !full.Temporary {
		if err := checkRedefinition(w, full); err != nil {
			return w, err
		}
	}
	w = full
	h, ok := in.Host.(WorldAdder)
	if !ok {
		return w, ErrUnsupported
	}
	if err := in.identify(&w); err != nil {
		return w, err
	}
	if _, err := h.AddWorld(w); err != nil {
		return w, err
	}
	if stored, ok := in.findWorld(w.Name); ok {
		return stored, nil
	}
	return w, nil
}

// WorldByName is the definition of a world; a socket key gives its world's.
func (in *Interp) WorldByName(name string) (WorldDef, bool) { return in.findWorld(name) }

// WorldDefs are the definitions, in the order they were made.
func (in *Interp) WorldDefs() []WorldDef { return append([]WorldDef(nil), in.worldList()...) }

// WorldDefinitions is the lines of a world file that make the worlds again, the
// default world first and no temporary ones.
func (in *Interp) WorldDefinitions() []string {
	var first, rest []string
	for _, d := range in.worldList() {
		if d.Temporary {
			continue
		}
		lines := strings.Split(saveExtras(d)+saveLine(d), "\n")
		if isDefault(d) {
			first = append(first, lines...)
		} else {
			rest = append(rest, lines...)
		}
	}
	return append(first, rest...)
}

// MergeWorld is the record a redefinition of old by w gives (WORLD-03): only
// non-empty fields change, and flags only add. A temporary world for an
// address, "(...)", stays temporary, as in tf.
func MergeWorld(old, w WorldDef) WorldDef {
	keep := func(into *string, from string) {
		if from != "" {
			*into = from
		}
	}
	out := old
	out.Name = w.Name
	keep(&out.Type, w.Type)
	keep(&out.Character, w.Character)
	keep(&out.Password, w.Password)
	keep(&out.Host, w.Host)
	keep(&out.Port, w.Port)
	keep(&out.File, w.File)
	keep(&out.SrcHost, w.SrcHost)
	keep(&out.ID, w.ID)
	keep(&out.DisplayName, w.DisplayName)
	keep(&out.Game, w.Game)
	keep(&out.Link, w.Link)
	// A defaulted charset does not replace one that was named.
	named := func(d WorldDef) bool { return d.Charset != "" && d.Charset != d.DefaultedCharset }
	if w.Charset != "" && (named(w) || !named(old)) {
		out.Charset, out.DefaultedCharset = w.Charset, w.DefaultedCharset
	}
	out.NoProxy = old.NoProxy || w.NoProxy
	out.TLS = old.TLS || w.TLS
	out.Echo = old.Echo || w.Echo
	out.Temporary = old.Temporary && (w.Temporary || strings.HasPrefix(old.Name, "("))
	if len(w.Options) > 0 {
		out.Options = map[string]string{}
		for _, m := range []map[string]string{old.Options, w.Options} {
			for k, v := range m {
				out.Options[k] = v
			}
		}
	}
	return out
}

// redefinition is the record to store for w: merged with the world of that
// name if there is one, so that a host is never handed a partial record that
// would blank what it holds.
func (in *Interp) redefinition(w WorldDef) WorldDef {
	if old, ok := in.findWorld(w.Name); ok && strings.EqualFold(old.Name, w.Name) {
		return MergeWorld(old, w)
	}
	return w
}

// checkRedefinition is CheckWorldDef for the change w, which gives the record
// full: the name is judged with the address as given, so that a "(...)" world
// can have its type set, and the address as it will be.
func checkRedefinition(w, full WorldDef) error {
	if err := CheckWorldDef(w); errors.Is(err, ErrWorldName) {
		return err
	}
	if (full.Host == "") != (full.Port == "") {
		return fmt.Errorf("world %s: %w.", full.Name, ErrWorldAddress)
	}
	return nil
}
