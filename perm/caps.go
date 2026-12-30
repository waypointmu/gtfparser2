package perm

import (
	"path"
	"strings"
)

// capability is a parsed name such as fs:write:/dir.
type capability struct{ base, scope string }

func (c capability) String() string {
	if c.scope == "" {
		return c.base
	}
	return c.base + ":" + c.scope
}

// Bases that take a scope, longest first.
var scoped = []string{"session:connect", "gmcp:send", "var.write", "fs:write", "fs:read", "command",
	"gmcp", "exec", "call", "net"}

var plain = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`send lines input notify media process store clipboard:read
		clipboard:write worlds:read worlds:connect worlds:all packages:install packages:manage
		ui:world ui:all ui:* define hook bind timer eval script.lua script.js world.define listen
		translate remote.control env.read log history client.control
		fs clipboard worlds packages ui script session`) {
		plain[s] = true
	}
}

func parseCap(s string) (capability, bool) {
	if plain[s] {
		return capability{base: s}, true
	}
	for _, b := range scoped {
		if s == b {
			return capability{base: b}, true
		}
		if strings.HasPrefix(s, b+":") {
			sc := s[len(b)+1:]
			return capability{b, sc}, sc != ""
		}
	}
	return capability{}, false
}

func isPath(base string) bool { return base == "fs:read" || base == "fs:write" || base == "exec" }

// normalize puts a scope in the form rules and requests are compared in.
func (pol *Policy) normalize(c capability) (capability, bool) {
	if c.scope == "" {
		return c, true
	}
	switch {
	case isPath(c.base):
		p, ok := pol.realPath(c.scope)
		c.scope = p
		return c, ok
	case c.base == "net" || c.base == "session:connect":
		c.scope = normHost(c.scope)
		return c, c.scope != ""
	case c.base == "gmcp" || c.base == "gmcp:send":
		c.scope = strings.ToLower(strings.TrimSuffix(c.scope, ".*"))
	}
	return c, true
}

func normHost(s string) string {
	h, port := splitPort(strings.ToLower(s))
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return ""
	}
	if port != "" {
		if strings.Contains(h, ":") {
			h = "[" + h + "]"
		}
		return h + ":" + port
	}
	return h
}

func splitPort(s string) (host, port string) {
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "]"); i > 0 {
			return s[1:i], strings.TrimPrefix(s[i+1:], ":")
		}
	}
	if strings.Count(s, ":") == 1 {
		host, port, _ = strings.Cut(s, ":")
		return host, port
	}
	return s, ""
}

// realPath resolves links and .. (LANE-43). ok is false if it cannot.
func (pol *Policy) realPath(p string) (string, bool) {
	if pol.Home != "" && (p == "~" || strings.HasPrefix(p, "~/")) {
		p = pol.Home + p[1:]
	}
	if !strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) {
		return "", false
	}
	if pol.FS == nil {
		return path.Clean(p), true
	}
	r, err := resolve(pol.FS, p, nil)
	return r, err == nil
}

func under(dir, p string, fold bool) bool {
	if fold {
		dir, p = strings.ToLower(dir), strings.ToLower(p)
	}
	return dir == p || dir == "/" || strings.HasPrefix(p, dir+"/")
}

func (pol *Policy) scopeCovers(base, rule, req string, deny bool) bool {
	if rule == "" {
		return true
	}
	if req == "" {
		return false
	}
	switch {
	case isPath(base):
		return under(rule, req, deny && pol.FoldCase)
	case base == "net" || base == "session:connect":
		rh, rp := splitPort(rule)
		h, p := splitPort(req)
		if rp != "" && rp != p {
			return false
		}
		if d, ok := strings.CutPrefix(rh, "*."); ok {
			return strings.HasSuffix(h, "."+d)
		}
		return rh == h
	case base == "gmcp" || base == "gmcp:send":
		return rule == req || strings.HasPrefix(req, rule+".")
	case base == "call":
		return rule == req || strings.HasPrefix(req, rule+"/")
	}
	return rule == req
}

// covers reports whether rule r applies to request q. The two directions
// differ: holding fs:write gives fs:read, but denying it does not; denying net
// stops connects, but allowing it does not grant them.
func (pol *Policy) covers(r, q capability, deny bool) bool {
	switch {
	case r.base == q.base:
		return pol.scopeCovers(q.base, r.scope, q.scope, deny)
	case r.scope == "" && strings.HasPrefix(q.base, r.base+":"):
		// bare name: fs, clipboard, worlds, ..., gmcp over gmcp:send
		return true
	case r.base == "ui:*":
		return strings.HasPrefix(q.base, "ui:")
	case r.base == "process" && q.base == "exec":
		return true
	case !deny && r.base == "fs:write" && q.base == "fs:read":
		return pol.scopeCovers(q.base, r.scope, q.scope, false)
	case deny && r.base == "net" && q.base == "session:connect":
		return pol.scopeCovers("net", r.scope, q.scope, true)
	case deny && r.base == "net" && r.scope == "" && q.base == "worlds:connect":
		return true
	}
	return false
}

// specificity orders rules that all cover one request (LANE-45).
func specificity(c capability) int {
	n := len(c.scope) * 2
	if c.scope != "" && !strings.HasPrefix(c.scope, "*.") {
		n++
	}
	return n*4 + strings.Count(c.base, ":")
}

// RestrictDenies is /restrict as capability groups (LANE-60): 1 shell, 2 file,
// 3 world. "world" also stops connecting to addresses not already defined.
func RestrictDenies(level int, capName string) bool {
	c, ok := parseCap(capName)
	if !ok {
		return level > 0
	}
	switch c.base {
	case "process", "exec":
		return level >= 1
	case "fs", "fs:read", "fs:write", "log":
		return level >= 2
	case "world.define", "session:connect":
		return level >= 3
	}
	return false
}
