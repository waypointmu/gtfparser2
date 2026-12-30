package lang

import (
	"slices"
	"strconv"
	"strings"
)

// What depends on the client: features and terminal keys.

// FeatureHost is a Host that says which features of /features it has; known
// is false to leave the engine's answer.
type FeatureHost interface {
	Feature(name string) (on, known bool)
}

// KeyHost is a Host with a terminal: the bytes a named key sends, or "".
type KeyHost interface{ Keycode(name string) string }

var featureNames = []string{"256colors", "core", "float", "ftime", "history", "IPv6", "locale", "MCCPv1",
	"MCCPv2", "process", "SOCKS", "ssl", "subsecond", "TZ"}

var keyNames = func() map[string]string {
	names := []string{"Backspace", "Clear EOL", "Clear EOS", "Clear Screen", "Delete", "Delete Line", "Up", "Down",
		"Left", "Right", "Home", "Home Down", "Insert", "Insert Line", "KP1", "KP2", "KP3", "KP4", "KP5", "PgUp",
		"PgDn", "Scroll Up", "Scroll Down"}
	for i := range 20 {
		names = append(names, "F"+strconv.Itoa(i))
	}
	m := map[string]string{}
	for _, n := range names {
		m[strings.ToLower(n)] = n
	}
	return m
}()

func (in *Interp) feature(name string) bool {
	i := slices.IndexFunc(featureNames, func(f string) bool { return strings.EqualFold(f, name) })
	if i < 0 {
		return false
	}
	name = featureNames[i]
	if on, set := in.features[name]; set {
		return on
	}
	if h, ok := in.Host.(FeatureHost); ok {
		if on, known := h.Feature(name); known {
			return on
		}
	}
	switch name {
	case "256colors", "float", "ftime", "history", "locale", "subsecond", "TZ":
		return true
	case "process":
		_, ok := in.Host.(ShellHost)
		return ok
	}
	return false
}

func (in *Interp) featureList() string {
	var b strings.Builder
	for i, f := range featureNames {
		if i > 0 {
			b.WriteByte(' ')
		}
		if in.feature(f) {
			b.WriteByte('+')
		} else {
			b.WriteByte('-')
		}
		b.WriteString(f)
	}
	return b.String()
}

func (in *Interp) registerSystem() {
	in.command0("features", func(c *Call) Value {
		name := strings.TrimSpace(c.Args)
		if name == "" {
			c.Out(in.featureList())
			return Int(1)
		}
		return Bool(in.feature(name))
	})
	in.RegisterFunction(&Function{Name: "features", Min: 0, Max: 1, Fn: func(c *Call, a []Value) (Value, error) {
		if len(a) == 0 {
			c.Out(in.featureList())
			return Int(1), nil
		}
		return Bool(in.feature(a[0].String())), nil
	}})
	in.RegisterFunction(&Function{Name: "keycode", Min: 1, Max: 1, Fn: func(c *Call, a []Value) (Value, error) {
		name, ok := keyNames[strings.ToLower(a[0].String())]
		if !ok {
			in.reportIn("keycode", "unknown key name %q", a[0].String())
			return Str(""), nil
		}
		if h, ok := in.Host.(KeyHost); ok {
			return Str(h.Keycode(name)), nil
		}
		return Str(""), nil
	}})
}

// SetFeature says whether features() and /features report name, over what the
// host and the engine would say. It reports whether there is such a feature.
func (in *Interp) SetFeature(name string, on bool) bool {
	i := slices.IndexFunc(featureNames, func(f string) bool { return strings.EqualFold(f, name) })
	if i < 0 {
		return false
	}
	if in.features == nil {
		in.features = map[string]bool{}
	}
	in.features[featureNames[i]] = on
	return true
}

// SetLocalEcho is the application saying local echo has changed, as when a
// server takes over echoing for a password; /localecho reports it.
func (in *Interp) SetLocalEcho(on bool) { in.ext.echoOff = !on }

// SetWorldLocalEcho is SetLocalEcho for one world's server: it lasts until the
// session ends and leaves the other worlds alone.
func (in *Interp) SetWorldLocalEcho(world string, on bool) {
	if w := in.space(world); w != nil {
		w.secret = !on
	} else {
		in.SetLocalEcho(on)
	}
}
