package perm

import (
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
)

// memFS is a fake file system; anything not listed is missing.
type memFS map[string]memNode
type memNode struct {
	n    Node
	data string
}
type memFile struct {
	io.Reader
	n Node
}

func (memFile) Close() error          { return nil }
func (f memFile) Stat() (Node, error) { return f.n, nil }
func (m memFS) Lstat(p string) (Node, error) {
	x, ok := m[p]
	if !ok {
		return Node{}, fs.ErrNotExist
	}
	return x.n, nil
}
func (m memFS) Open(p string) (File, error) {
	x, ok := m[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return memFile{strings.NewReader(x.data), x.n}, nil
}
func dir(w int) memNode                { return memNode{n: Node{Dir: true, Writers: w}} }
func file(w int, d string) memNode     { return memNode{Node{Writers: w}, d} }
func symlink(w int, to string) memNode { return memNode{n: Node{Link: to, Writers: w}} }

func testFS() memFS {
	return memFS{
		"/":                  dir(100),
		"/etc":               dir(100),
		"/etc/app":           dir(100),
		"/etc/app/common.rc": file(100, "admin"),
		"/etc/app/open.rc":   file(0, "evil"),
		"/etc/app/link.rc":   symlink(100, "/home/u/x.tf"),
		"/etc/app/site.tf":   file(100, "adminsite"),
		"/home":              dir(100),
		"/home/u":            dir(20),
		"/home/u/x.tf":       file(20, "x"),
		"/home/u/site.tf":    file(20, "usersite"),
		"/home/u/in":         symlink(20, "/etc/app/common.rc"),
		"/home/u/dir":        dir(20),
		"/home/u/dir/out":    symlink(20, "/home/u/.tfrc"), // dangling
		"/home/u/dir/up":     symlink(20, ".."),
		"/tmp":               dir(0),
		"/tmp/.tfrc":         file(0, "planted"),
		"/tmp/l":             symlink(0, "/etc/app/common.rc"),
	}
}

type gate struct {
	allow map[string]bool
	ask   []string
	def   Decision
}

func (g *gate) Check(k GrantKey, c string) Decision {
	if k.LoaderGranted {
		return Allow
	}
	if g.allow[k.Origin+" "+c] {
		return Allow
	}
	return g.def
}
func (g *gate) Request(k GrantKey, c string) { g.ask = append(g.ask, c) }

type env struct {
	*Policy
	g                               *gate
	sys, adm, user, typed, bad, lnk *Principal
}

func newEnv() env {
	pol := New()
	g := &gate{allow: map[string]bool{}}
	pol.Gate, pol.FS, pol.Home = g, testFS(), "/home/u"
	return env{pol, g,
		pol.Enter(Source{Channel: SystemFile}),
		pol.Enter(Source{Channel: AdminFile}),
		pol.Enter(Source{Channel: UserFile}),
		pol.Enter(Source{Channel: Typed, Typed: true}),
		pol.Enter(Source{Channel: Peer, Origin: "peer:phone"}),
		pol.Enter(Source{Channel: Link}),
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("unexpected refusal: %v", err)
	}
}
func no(t *testing.T, err error) {
	t.Helper()
	var r *Refusal
	if !errors.As(err, &r) {
		t.Errorf("want refusal, got %v", err)
	}
}

func TestLANE01_Lanes(t *testing.T) {
	e := newEnv()
	if e.laneIndex("userland") != e.laneIndex("user") || e.sys.Rank() != 100 || e.adm.Rank() != 80 || e.user.Rank() != 20 || e.bad.Rank() != 0 {
		t.Fatal("ranks")
	}
}

func TestLANE02_DefinitionKeepsAuthority(t *testing.T) {
	e := newEnv()
	trig := e.bad.Stored()
	no(t, e.Check(Call(e.user, trig), "process"))
	no(t, e.Check(trig, "process"))
}

func TestLANE03_UnknownSourceUntrusted(t *testing.T) {
	e := newEnv()
	for _, p := range []*Principal{nil, e.Enter(Source{}), e.Enter(Source{Channel: 999, Typed: true}), e.Enter(Source{Typed: true, Channel: Paste})} {
		if p.IsTyped() {
			t.Error("typed")
		}
	}
	no(t, e.Check(nil, "send"))
	no(t, e.Check(e.Enter(Source{Channel: 999}), "send"))
	no(t, e.Define(e.bad, LaneSpec{Name: "x", Rank: 5}))
}

func TestLANE04_ChainTakesLowest(t *testing.T) {
	e := newEnv()
	p := Call(e.user, e.bad)
	no(t, e.Check(p, "process"))
	no(t, e.Check(Call(p, e.sys), "process")) // escape: calling back up
	no(t, e.Define(Call(e.bad, e.adm), LaneSpec{Name: "x", Rank: 1}))
	no(t, e.Define(Call(e.user, e.adm), LaneSpec{Name: "x", Rank: 1}))
}

func TestLANE10_LANE14_DeclareAndSeal(t *testing.T) {
	e := newEnv()
	no(t, e.Define(e.user, LaneSpec{Name: "me", Rank: 100}))
	no(t, e.Define(e.typed, LaneSpec{Name: "me", Rank: 10}))
	no(t, e.Seal(e.user))
	no(t, e.Define(e.adm, LaneSpec{Name: "me", Rank: 100}))
	no(t, e.Define(e.adm, LaneSpec{Name: "admin", Rank: 20}))
	no(t, e.Define(e.adm, LaneSpec{Name: "up", Rank: 80, Sources: []Channel{Peer}}))
	ok(t, e.Define(e.adm, LaneSpec{Name: "peer", Rank: 10, Sources: []Channel{Peer, Paste}}))
	if e.Enter(Source{Channel: Paste}).Rank() != 10 {
		t.Error("source assignment")
	}
	ok(t, e.Seal(e.adm))
	no(t, e.Define(e.sys, LaneSpec{Name: "y", Rank: 5}))
	ok(t, e.Deny(e.adm, "user", "process"))
}

func TestLANE12_Typed(t *testing.T) {
	e := newEnv()
	if !e.typed.UseTyped() || e.typed.UseTyped() {
		t.Error("one use")
	}
	p := e.Enter(Source{Channel: Typed, Typed: true})
	if p.Stored().IsTyped() || Call(p, p.Stored()).IsTyped() || Call(p, e.user).IsTyped() {
		t.Error("typed leaked into a body")
	}
}

func TestLANE13_TrustedResolution(t *testing.T) {
	e := newEnv()
	if Resolves(e.adm, RankUser) || !Resolves(e.adm, RankSystem) || !Resolves(e.sys, RankAdmin) || !Resolves(e.user, 0) {
		t.Error("resolution")
	}
	l, err := e.LoadFirst(LoadRequest{Caller: e.adm}, []string{"/home/u/site.tf", "/etc/app/site.tf"})
	if err != nil || string(l.Data) != "adminsite" {
		t.Fatal(err)
	}
}

func TestLANE15_Globs(t *testing.T) {
	e := newEnv()
	ok(t, e.Define(e.sys, LaneSpec{Name: "admin", Rank: 80, Globs: []string{"/etc/*", "/home/*"}}))
	ok(t, e.Define(e.sys, LaneSpec{Name: "user", Rank: 20, Globs: []string{"/home/*"}}))
	l, err := e.Load(LoadRequest{Channel: AdminFile, Path: "/home/u/x.tf"})
	if err != nil || l.Principal.Rank() != RankUser {
		t.Fatal("lowest glob wins", err)
	}
}

func TestLANE16_NoRules(t *testing.T) {
	e := newEnv()
	for _, c := range []string{"process", "send", "fs:write:/home/u/a", "define"} {
		ok(t, e.Check(e.typed, c))
		no(t, e.Check(e.bad, c))
		no(t, e.Check(e.lnk, c))
	}
}

func TestLANE20_to_24_FileChecks(t *testing.T) {
	e := newEnv()
	l, err := e.Load(LoadRequest{Channel: AdminFile, Path: "/etc/app/common.rc"})
	if err != nil || l.Principal.Rank() != RankAdmin || string(l.Data) != "admin" {
		t.Fatal(err)
	}
	ok(t, e.Define(l.Principal, LaneSpec{Name: "z", Rank: 1}))
	for _, p := range []string{
		"/etc/app/open.rc",                  // writable file
		"/etc/app/link.rc",                  // link to a user file
		"/home/u/in",                        // link held in a user directory
		"/tmp/l",                            // link held in a world-writable directory
		"/home/u/dir/up/x.tf",               // link chain
		"/etc/app/../../home/u/x.tf",        // dot-dot
		"/home/u/dir/up/../etc/app/open.rc", // dot-dot after a link
	} {
		if _, err := e.Load(LoadRequest{Channel: AdminFile, Path: p}); err == nil {
			t.Errorf("%s ran as admin", p)
		}
	}
	if len(e.Skipped()) == 0 {
		t.Error("skips not recorded")
	}
	e.FS.(memFS)["/etc/app"] = dir(0)
	_, err = e.Load(LoadRequest{Channel: AdminFile, Path: "/etc/app/common.rc"})
	no(t, err)
}

func TestLANE25_CwdFile(t *testing.T) {
	e := newEnv()
	l, err := e.Load(LoadRequest{Channel: UserFile, Path: "/tmp/.tfrc", OwnerOnly: true})
	if err != nil || l.Principal.Rank() != RankUntrusted {
		t.Fatal(err)
	}
}

func TestLANE26_LoadNeverRaises(t *testing.T) {
	e := newEnv()
	for _, c := range []*Principal{e.user, e.bad} {
		l, err := e.Load(LoadRequest{Caller: c, Path: "/etc/app/common.rc"})
		if err != nil || l.Principal.Rank() != c.Rank() {
			t.Fatal(err)
		}
		no(t, e.Define(l.Principal, LaneSpec{Name: "z", Rank: 1}))
	}
	// Admin code loading a user file does not run it as admin.
	_, err := e.Load(LoadRequest{Caller: e.adm, Path: "/home/u/x.tf"})
	no(t, err)
}

func TestLANE30_to_39_SourceTable(t *testing.T) {
	e := newEnv()
	want := map[Channel]int{Builtin: 100, PolicyRules: 80, Typed: 20, Paste: 20, Upload: 20, Editor: 20, Console: 20,
		PageOwn: 20, Menu: 0, Package: 0, Download: 0, Link: 0, Page: 0, Server: 0, Peer: 0, Remote: 0, Restore: 0, Import: 0, Sync: 0}
	for c, r := range want {
		if got := e.Enter(Source{Channel: c}).Rank(); got != r {
			t.Errorf("%s: %d", c, got)
		}
	}
	if e.Enter(Source{Channel: Restore, Recorded: "system"}).Rank() != RankUser { // LANE-83
		t.Error("restore raised")
	}
	if e.Enter(Source{Channel: Menu, From: e.bad}).Rank() != 0 {
		t.Error("menu")
	}
}

func TestLANE40_Exported(t *testing.T) {
	e := newEnv()
	ok(t, e.Deny(e.adm, "user", "fs:write"))
	p, err := e.CallExported(e.typed, e.adm, "save")
	ok(t, err)
	ok(t, e.Check(p, "fs:write:/etc/app/log"))
	if p.CallerLane() != "user" || !p.IsTyped() || p.Stored().CallerLane() != "" {
		t.Error("caller info")
	}
	jp, _, _ := e.NewJail(e.user, e.user, JailSpec{World: "w"})
	_, err = e.CallExported(jp, e.adm, "save")
	no(t, err)
}

func TestLANE41_to_43_Coverage(t *testing.T) {
	e := newEnv()
	ok(t, e.Deny(e.adm, "untrusted", "net"))
	no(t, e.Check(e.bad, "session:connect:a.com:23"))
	ok(t, e.Deny(e.adm, "user", "process", "net:*.evil.com", "gmcp:Char"))
	no(t, e.Check(e.user, "process"))
	no(t, e.Check(e.user, "exec:/bin/sh"))
	no(t, e.Check(e.user, "net:A.Evil.com.:80"))
	no(t, e.Check(e.user, "session:connect:x.evil.com"))
	ok(t, e.Check(e.user, "net:notevil.com"))
	no(t, e.Check(e.user, "gmcp:char.vitals"))
	ok(t, e.Check(e.user, "gmcp:Charm"))
	no(t, e.Deny(e.adm, "user", "proces")) // typo must not pass silently
}

func TestLANE43_PathEscapes(t *testing.T) {
	e := newEnv()
	ok(t, e.Deny(e.adm, "user", "fs:write"))
	ok(t, e.Allow(e.adm, "user", "fs:write:~/dir"))
	ok(t, e.Check(e.user, "fs:write:/home/u/dir/a"))
	for _, p := range []string{"/home/u/dir/../x", "/home/u/dir/out", "/home/u/dir/up/x.tf", "/home/u/dirx", "dir/a", ""} {
		no(t, e.Check(e.user, "fs:write:"+p))
	}
}

func TestLANE44_WhoMakesRules(t *testing.T) {
	e := newEnv()
	no(t, e.Allow(e.user, "user", "process"))
	no(t, e.Allow(e.user, "untrusted", "process")) // LANE-10
	no(t, e.Allow(e.adm, "admin", "process"))
	no(t, e.Deny(e.user, "admin", "process"))
	no(t, e.Allow(Call(e.bad, e.adm), "untrusted", "process"))
	no(t, e.Deny(Call(e.bad, e.user), "user", "send"))
	ok(t, e.Deny(e.user, "user", "process"))
	no(t, e.Check(e.user, "process"))
}

func TestLANE45_Precedence(t *testing.T) {
	e := newEnv()
	ok(t, e.Allow(e.sys, "user", "send"))
	ok(t, e.Deny(e.adm, "user", "send"))
	ok(t, e.Check(e.user, "send")) // higher setter
	ok(t, e.Allow(e.adm, "user", "timer"))
	ok(t, e.Deny(e.adm, "user", "timer"))
	no(t, e.Check(e.user, "timer")) // tie
	ok(t, e.Deny(e.adm, "user", "fs:read"))
	ok(t, e.Allow(e.adm, "user", "fs:write:/home/u/dir"))
	ok(t, e.Check(e.user, "fs:read:/home/u/dir/a"))
	no(t, e.Check(e.user, "fs:read:/home/u/x.tf"))
}

func TestLANE46_NoBorrowing(t *testing.T) {
	e := newEnv()
	ok(t, e.Deny(e.adm, "user", "send"))
	no(t, e.Check(Call(e.user, e.adm), "send"))
	ok(t, e.Allow(e.adm, "untrusted", "send"))
	no(t, e.Check(e.bad, "send")) // never past user
}

func TestLANE47_Commands(t *testing.T) {
	e := newEnv()
	ok(t, e.DenyCommand(e.adm, "user", "connect"))
	no(t, e.CheckCommand(e.typed, "connect"))
	ok(t, e.CheckCommand(e.adm, "connect"))
}

func TestLANE50_to_54_Protection(t *testing.T) {
	e := newEnv()
	ok(t, e.Protect(e.adm, Lock, "", Target{Lib: "gtflib"}))
	ok(t, e.Protect(e.adm, Open, "", Target{Lib: "gtflib", Name: "connect"}))
	no(t, e.CheckModify(e.user, Def{Name: "world", Lib: "gtflib"}))
	no(t, e.CheckShadow(e.user, Def{Name: "world", Lib: "gtflib"}))
	ok(t, e.CheckModify(e.user, Def{Name: "connect", Lib: "gtflib"}))
	ok(t, e.CheckModify(e.adm, Def{Name: "world", Lib: "gtflib"}))
	ok(t, e.Protect(e.adm, Hook, "", Target{Core: true}))
	ok(t, e.CheckShadow(e.user, Def{Name: "send", Core: true}))
	no(t, e.CheckModify(e.user, Def{Name: "send", Core: true}))
	ok(t, e.Protect(e.adm, Private, "", Target{Name: "_*"}))
	no(t, e.CheckCall(e.user, Def{Name: "_key"}))
	ok(t, e.CheckCall(Call(e.user, e.adm), Def{Name: "_key"})) // library's own body
	// Escape: a lower lane cannot loosen a higher rule, for itself or below.
	ok(t, e.Protect(e.user, Open, "", Target{Lib: "gtflib", Name: "world"}))
	no(t, e.CheckModify(e.user, Def{Name: "world", Lib: "gtflib"}))
	no(t, e.CheckModify(e.bad, Def{Name: "world", Lib: "gtflib"}))
}

func TestLANE50_DefaultGuardAgainstUntrusted(t *testing.T) {
	e := newEnv()
	mine := Def{Name: "greet", OwnerRank: RankUser}
	core := Def{Name: "connect", Core: true}
	for _, p := range []*Principal{e.bad, e.lnk, nil, Call(e.user, e.bad), Call(e.bad, e.sys)} {
		for _, d := range []Def{mine, core} {
			no(t, e.CheckModify(p, d))
			no(t, e.CheckShadow(p, d))
		}
	}
	// Own lane and new names are untouched.
	ok(t, e.CheckModify(e.bad, Def{Name: "theirs", OwnerRank: RankUntrusted}))
	ok(t, e.CheckShadow(e.bad, Def{Name: "new"}))
	// User code replaces built-ins and library names as in tf.
	ok(t, e.CheckModify(e.typed, core))
	ok(t, e.CheckShadow(e.user, core))
	// A declared library counts even if the engine passes no owner rank.
	_, err := e.DeclareLib(e.adm, "gtflib")
	ok(t, err)
	no(t, e.CheckModify(e.bad, Def{Name: "w", Lib: "gtflib"}))
	// Jail definitions do not replace outside names.
	p, _, err := e.NewJail(e.user, e.bad, JailSpec{World: "w"})
	ok(t, err)
	ok(t, e.CheckShadow(p, core))
	no(t, e.CheckModify(p, core))
	// Only the owner or higher can open a name to untrusted code.
	ok(t, e.Protect(e.user, Open, "", Target{Name: "connect"}))
	no(t, e.CheckModify(e.bad, core))
	ok(t, e.Protect(e.user, Open, "", Target{Name: "greet"}))
	ok(t, e.CheckModify(e.bad, mine))
}

func TestLANE55_Lockset(t *testing.T) {
	e := newEnv()
	ok(t, e.Lockset(e.adm, "TFLIBDIR", false))
	no(t, e.CheckSet(e.user, "TFLIBDIR", "/x", "y", false))
	no(t, e.Lockset(e.user, "TFLIBDIR", true))
	e.TightenOrder("lvl", "none", "shell", "file")
	ok(t, e.Lockset(e.adm, "lvl", true))
	ok(t, e.CheckSet(e.user, "lvl", "shell", "file", false))
	no(t, e.CheckSet(e.user, "lvl", "shell", "none", false))
	no(t, e.CheckSet(e.user, "lvl", "shell", "bogus", false))
	no(t, e.CheckSet(e.user, "lvl", "shell", "", true))
}

func TestLANE58_LANE68_LibraryNames(t *testing.T) {
	e := newEnv()
	_, err := e.DeclareLib(e.user, "gtflib")
	ok(t, err)
	dropped, err := e.DeclareLib(e.adm, "gtflib")
	ok(t, err)
	if !dropped {
		t.Error("claim not dropped")
	}
	_, err = e.DeclareLib(e.user, "gtflib")
	no(t, err)
}

func TestLANE59_LANE65_to_69_LoadProtect(t *testing.T) {
	e := newEnv()
	no(t, e.LoadProtect(e.user, "tf", "lock:admin"))
	no(t, e.Protect(e.user, Lock, "", Target{Name: "x", OwnerRank: RankAdmin}))
	ok(t, e.LoadProtect(e.user, "tf", "lock"))
	ok(t, e.CheckModify(e.user, Def{Name: "a", Lib: "tf"}))
	no(t, e.CheckModify(e.bad, Def{Name: "a", Lib: "tf"}))
}

func TestLANE70_Wording(t *testing.T) {
	e := newEnv()
	var logged error
	e.OnRefuse = func(_ *Principal, err error) { logged = err }
	err := e.Check(e.bad, "process")
	if err.Error() != `permission denied: peer:phone needs the "process" permission, which it does not have` || logged == nil {
		t.Error(err)
	}
	err = e.Check(e.Enter(Source{Channel: Peer, Origin: "a\nfake\x1b[2J"}), "send")
	if strings.ContainsAny(err.Error(), "\n\x1b") {
		t.Error("message injection")
	}
}

func TestLANE82_StartFiles(t *testing.T) {
	e := newEnv()
	e.Autoload("~/.tfrc", "user")
	no(t, e.Check(e.bad, "fs:write:/home/u/.tfrc"))
	ok(t, e.Allow(e.adm, "untrusted", "fs:write"))
	no(t, e.Check(e.bad, "fs:write:/home/u/dir/out")) // link to .tfrc
	no(t, e.Check(e.bad, "fs:write:/home/u/dir/up/.tfrc"))
	ok(t, e.Check(e.typed, "fs:write:/home/u/.tfrc"))
}

func TestLANE81_GRANT04_AskAndRevoke(t *testing.T) {
	e := newEnv()
	u := &Unit{Origin: "pkg:a", Package: true, World: "w"}
	p := e.Enter(Source{Channel: Package, Unit: u})
	e.g.def = Ask
	no(t, e.Check(p, "send"))
	no(t, e.Check(p, "send"))
	if len(e.g.ask) != 1 {
		t.Error("asked", e.g.ask)
	}
	e.g.def, e.g.allow["pkg:a send"] = Deny, true
	ok(t, e.Check(p, "send"))
	delete(e.g.allow, "pkg:a send")
	no(t, e.Check(p, "send"))
	e.Gate = nil
	no(t, e.Check(p, "send"))
}

func TestGRANT05_GRANT06_Packages(t *testing.T) {
	e := newEnv()
	u := &Unit{Origin: "pkg:a", Package: true, World: "w", WorldPackage: true}
	p := e.Enter(Source{Channel: Package, Unit: u})
	ok(t, e.Check(p, "send"))
	ok(t, e.Check(p, "gmcp:Char"))
	no(t, e.Check(p, "gmcp:send:Char.Login"))
	e.g.def = Allow
	ok(t, e.Allow(e.adm, "untrusted", "process", "worlds:all"))
	no(t, e.Check(p, "process"))
	no(t, e.Check(p, "exec:/bin/sh"))
	no(t, e.Check(p, "worlds:all"))
	no(t, e.CheckWorld(p, "other"))
	// A peer cannot borrow a package's grants.
	no(t, e.Check(Call(e.lnk, p), "send"))
}

func TestJAIL01_to_07_Confinement(t *testing.T) {
	e := newEnv()
	_, _, err := e.NewJail(e.user, e.user, JailSpec{})
	no(t, err)
	p, j, err := e.NewJail(e.adm, e.adm, JailSpec{World: "w", Grants: []string{"send", "worlds:all"}, Expose: []string{"borg"}})
	ok(t, err)
	if p.Rank() != RankAdmin || !j.Exposed("borg") || j.Exposed("x") {
		t.Error("lane or expose")
	}
	ok(t, e.Check(p, "send"))
	for _, c := range []string{"process", "worlds:all", "var.write:borg", "fs:read:/etc"} {
		no(t, e.Check(p, c))
	}
	ok(t, e.CheckWorld(p, "w"))
	no(t, e.CheckWorld(p, "other"))
	no(t, e.Define(p, LaneSpec{Name: "z", Rank: 1}))
	no(t, e.Allow(p, "user", "send"))
	// JAIL-05: eval, delayed work and library calls stay inside.
	lib := Call(p, e.user)
	ok(t, e.Check(lib, "send"))
	no(t, e.Check(lib, "process"))
	no(t, e.CheckWorld(lib, "other"))
}

func TestJAIL08_JAIL14_Privacy(t *testing.T) {
	e := newEnv()
	p, _, _ := e.NewJail(e.user, e.user, JailSpec{World: "w"})
	if CanCall(e.user, p, false, false) || !CanCall(e.user, p, false, true) {
		t.Error("export")
	}
	if CanCall(p, e.user, false, false) || !CanCall(p, e.user, true, false) || !CanCall(p, p, false, false) {
		t.Error("inside")
	}
	if SameSelection(p, e.user) { // JAIL-09
		t.Error("selection")
	}
}

func TestJAIL14_LibraryRunsAsJailCode(t *testing.T) {
	e := newEnv()
	p, j, _ := e.NewJail(e.user, e.user, JailSpec{World: "w"})
	lib := Call(p, e.adm)
	if lib.Jail() != j || CanCall(lib, e.user, false, false) {
		t.Error("library escaped the jail")
	}
	no(t, e.Check(lib, "send"))
	no(t, e.CheckWorld(lib, "other"))
	no(t, e.Define(lib, LaneSpec{Name: "z", Rank: 1}))
}

func TestLANE40_ExportAuthority(t *testing.T) {
	e := newEnv()
	no(t, e.CheckExport(e.user, e.adm, "f"))
	no(t, e.CheckExport(Call(e.bad, e.adm), e.adm, "f"))
	ok(t, e.CheckExport(e.adm, e.adm, "f"))
}

func TestJAIL11_GRANT03_Narrower(t *testing.T) {
	e := newEnv()
	p, _, err := e.NewJail(e.user, e.user, JailSpec{World: "w", Grants: []string{"send", "define"}})
	ok(t, err)
	_, _, err = e.NewJail(p, p, JailSpec{World: "w", Grants: []string{"process"}})
	no(t, err)
	_, _, err = e.NewJail(p, p, JailSpec{World: "other"})
	no(t, err)
	_, _, err = e.NewJail(e.bad, e.bad, JailSpec{World: "w", Grants: []string{"process"}})
	no(t, err)
	n, _, err := e.NewJail(p, p, JailSpec{World: "w", Grants: []string{"send"}})
	ok(t, err)
	ok(t, e.Check(n, "send"))
	no(t, e.Check(n, "define"))
}

func TestJAIL12_Unload(t *testing.T) {
	e := newEnv()
	p, j, _ := e.NewJail(e.user, e.user, JailSpec{World: "w", Grants: []string{"send", "timer"}})
	n, _, _ := e.NewJail(p, p, JailSpec{World: "w", Grants: []string{"send"}})
	j.Unload()
	no(t, e.Check(p, "send"))
	no(t, e.Check(n, "send"))
	no(t, e.CheckWorld(n, "w"))
}

func TestLANE15_LANE82_GlobGuardsWrites(t *testing.T) {
	e := newEnv()
	e.FS.(memFS)["/cfg"] = symlink(100, "/etc/app")
	ok(t, e.Define(e.sys, LaneSpec{Name: "admin", Rank: 80, Globs: []string{"/cfg/*"}}))
	no(t, e.Check(e.typed, "fs:write:/etc/app/new.rc"))
	no(t, e.Check(e.typed, "fs:write:/cfg/new.rc"))
	ok(t, e.Check(e.adm, "fs:write:/cfg/new.rc"))
}

func TestLANE60_Restrict(t *testing.T) {
	if !RestrictDenies(1, "process") || RestrictDenies(1, "fs:read:/a") || !RestrictDenies(2, "log") || !RestrictDenies(3, "session:connect:h") {
		t.Error("levels")
	}
}

func TestNoRulesNoAllocation(t *testing.T) {
	e := newEnv()
	def := e.user.Stored()
	n := testing.AllocsPerRun(100, func() {
		p := Call(e.user, def)
		_ = e.Check(p, "send")
		_ = e.CheckWorld(p, "x")
		_ = e.CheckCall(p, Def{Name: "a"})
	})
	if n != 0 {
		t.Error("allocations:", n)
	}
}

func BenchmarkNoRules(b *testing.B) {
	e := newEnv()
	for i := 0; i < b.N; i++ {
		_ = e.Check(Call(e.user, e.user), "send")
	}
}
