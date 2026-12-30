package lang

// Per-module storage (PROP-60 to -63): store_get, store_set, store_delete and
// store_keys. A script cannot name a module: it reads and writes the store of
// the code that is running, so no other module's values are reachable.

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// StoreName says which store: a module's, for one world or for all.
type StoreName struct {
	Module string // "lib:name", "pkg:origin", "jail:origin", "file:path" or "typed"
	World  string // lower case; "" if Global or in no world
	Global bool
}

// Storage keeps the values, each as JSON text. It is called on the engine's
// goroutine. An application gives one to keep values across runs, shared with
// its Lua and JavaScript packages; without one they last as long as the engine.
type Storage interface {
	Get(n StoreName, key string) (json string, ok bool, err error)
	Set(n StoreName, key, json string) error
	Delete(n StoreName, key string) error
	Keys(n StoreName) ([]string, error)
	// Size is the bytes of keys and values a module holds, in all worlds.
	Size(module string) (int, error)
}

const defaultStoreQuota = 5 << 20

// SetStorage gives the engine its store; nil is the one in memory.
func (in *Interp) SetStorage(s Storage) { in.add.store = s }

// SetStoreQuota sets the bytes one module may hold; 0 is 5 MiB.
func (in *Interp) SetStoreQuota(n int) { in.add.quota = n }

// MemoryStorage keeps values in memory only.
type MemoryStorage map[StoreName]map[string]string

func (m MemoryStorage) Get(n StoreName, key string) (string, bool, error) {
	v, ok := m[n][key]
	return v, ok, nil
}

func (m MemoryStorage) Set(n StoreName, key, json string) error {
	if m[n] == nil {
		m[n] = map[string]string{}
	}
	m[n][key] = json
	return nil
}

func (m MemoryStorage) Delete(n StoreName, key string) error {
	delete(m[n], key)
	return nil
}

func (m MemoryStorage) Keys(n StoreName) ([]string, error) {
	return slices.Collect(maps.Keys(m[n])), nil
}

func (m MemoryStorage) Size(module string) (size int, _ error) {
	for n, entries := range m {
		if n.Module == module {
			for k, v := range entries {
				size += len(k) + len(v)
			}
		}
	}
	return size, nil
}

func (in *Interp) storage() Storage {
	if in.add.store == nil {
		in.add.store = MemoryStorage{}
	}
	return in.add.store
}

// module is the identity of the running code: its jail or package, else its
// library, else the file that holds the running statement.
func (in *Interp) module(c *Call) string {
	who := c.f.who
	unit := who.Unit()
	if j := who.Jail(); j != nil {
		if unit != nil {
			return "jail:" + unit.Origin
		}
		return "jail:" + strings.ToLower(j.World)
	}
	if unit != nil && unit.Origin != "" {
		return "pkg:" + unit.Origin
	}
	if c.f.lib != "" {
		return "lib:" + c.f.lib
	}
	at := in.Location(in.site())
	switch at.Kind {
	case FileDisk, FileBundle, FileMemory:
		return "file:" + in.fileKey(at.File)
	}
	return strings.Trim(at.File, "<>")
}

// storeName checks the capability and the scope argument, a[i], if present.
func (in *Interp) storeName(c *Call, a []Value, i int) (StoreName, bool) {
	if err := in.Policy.Check(c.f.who, "store"); err != nil {
		in.report("", "%s: %s", c.Name, err)
		return StoreName{}, false
	}
	n := StoreName{Module: in.module(c)}
	switch scope := orDefault(a, i).String(); {
	case scope == "global":
		if c.f.who.Jailed() {
			in.report("", "%s: a jail has no global store", c.Name)
			return n, false
		}
		n.Global = true
	case scope == "":
		n.World = strings.ToLower(in.Here())
	default:
		in.report("", "%s: the scope is \"global\" or nothing", c.Name)
		return n, false
	}
	return n, true
}

var errQuota = errors.New("storage quota exceeded")

func (in *Interp) storePut(n StoreName, key string, v Value) error {
	var b strings.Builder
	appendJSON(&b, v)
	s := in.storage()
	size, err := s.Size(n.Module)
	if err != nil {
		return err
	}
	old, had, err := s.Get(n, key)
	if err != nil {
		return err
	}
	if had {
		size -= len(key) + len(old)
	}
	quota := in.add.quota
	if quota <= 0 {
		quota = defaultStoreQuota
	}
	if size+len(key)+b.Len() > quota {
		return errQuota
	}
	return s.Set(n, key, b.String())
}

func (in *Interp) registerStorage() {
	// A failure of the host's store is reported and the call answers as for
	// nothing there.
	failed := func(c *Call, err error) bool {
		if err != nil {
			c.In.report("", "%s: %s", c.Name, err)
		}
		return err != nil
	}
	in.dataFn("store_get", 1, 3, func(c *Call, a []Value) (Value, error) {
		n, ok := c.In.storeName(c, a, 2)
		if !ok {
			return orDefault(a, 1), nil
		}
		text, found, err := c.In.storage().Get(n, a[0].String())
		if failed(c, err) || !found {
			return orDefault(a, 1), nil
		}
		v, err := c.In.decodeJSON(text)
		if failed(c, err) {
			return orDefault(a, 1), nil
		}
		return v, nil
	})
	in.dataFn("store_set", 2, 3, func(c *Call, a []Value) (Value, error) {
		n, ok := c.In.storeName(c, a, 2)
		return Bool(ok && !failed(c, c.In.storePut(n, a[0].String(), a[1]))), nil
	})
	in.dataFn("store_delete", 1, 2, func(c *Call, a []Value) (Value, error) {
		n, ok := c.In.storeName(c, a, 1)
		if !ok {
			return Int(0), nil
		}
		_, found, err := c.In.storage().Get(n, a[0].String())
		if failed(c, err) || !found {
			return Int(0), nil
		}
		return Bool(!failed(c, c.In.storage().Delete(n, a[0].String()))), nil
	})
	in.dataFn("store_keys", 0, 2, func(c *Call, a []Value) (Value, error) {
		var keys []string
		if n, ok := c.In.storeName(c, a, 1); ok {
			all, err := c.In.storage().Keys(n)
			if !failed(c, err) {
				prefix := orDefault(a, 0).String()
				for _, k := range all {
					if strings.HasPrefix(k, prefix) {
						keys = append(keys, k)
					}
				}
			}
		}
		slices.Sort(keys)
		return stringList(c.In, keys)
	})
}
