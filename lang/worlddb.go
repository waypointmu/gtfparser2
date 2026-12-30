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
// stored record.
func (in *Interp) PutWorld(w WorldDef) (WorldDef, error) {
	if !w.Temporary {
		if err := CheckWorldDef(w); err != nil {
			return w, err
		}
	}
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
