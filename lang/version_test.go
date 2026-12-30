package lang

import (
	"cmp"
	"runtime/debug"
	"testing"
)

func TestVersionLines(t *testing.T) {
	in, h := newTest(nil)
	defer func(b, c string) { Branch, Commit = b, c }(Branch, Commit)
	for _, x := range []struct {
		branch, commit string
		id             Identity
		want           string
	}{
		{"", "", Identity{},
			"% gtfparser2 version 1.0.\n% Copyright (C) 2026 Rick Bird.\n% Engine: gtfparser2-1.0"},
		{"main", "d3434", Identity{Name: "Example App", Version: "0.4.7-beta.4", Variant: "desktop", Branch: "main", Commit: "9a79e3f",
			Year: 2026, Holder: "Rick Bird", Engine: "host", EngineVersion: "0.1.0", EngineBranch: "main", EngineCommit: "d718d05"},
			"% Example App version 0.4.7-beta.4 [main:9a79e3f] (desktop).\n% Copyright (C) 2026 Rick Bird.\n" +
				"% Engine: host-0.1.0 [main:d718d05], gtfparser2-1.0 [main:d3434]"},
		{"", "d3434", Identity{Name: "X", Commit: "abc"},
			"% X [abc].\n% Engine: gtfparser2-1.0 [d3434]"},
		{"main", "", Identity{Holder: "H", Engine: "e", EngineCommit: "1"},
			"% gtfparser2 version 1.0 [main].\n% Copyright (C) H.\n% Engine: e [1], gtfparser2-1.0 [main]"},
		{"", "", Identity{Name: "X", Version: "2", Year: 2027, EngineVersion: "9"},
			"% X version 2.\n% Copyright (C) 2027.\n% Engine: gtfparser2-1.0"},
	} {
		Branch, Commit = x.branch, x.commit
		in.SetIdentity(x.id)
		if got := runLines(in, h, "/version"); got != x.want {
			t.Errorf("%+v:\n%s\nwant:\n%s", x.id, got, x.want)
		}
		if got := runLines(in, h, "/ver"); got != cmp.Or(x.id.Version, "1.0") {
			t.Errorf("/ver %+v: %q", x.id, got)
		}
	}
}

// An application's own /version leaves /ver alone, and its own /ver wins.
func TestVersionReplaced(t *testing.T) {
	in, h := newTest(nil)
	in.RegisterCommand("version", func(in *Interp, _ string) Value { in.Run("/echo app"); return Int(1) })
	if got := runLines(in, h, "/version\n/ver"); got != "app\n1.0" {
		t.Errorf("got %q", got)
	}
	in.RegisterCommand("ver", func(in *Interp, _ string) Value { in.Run("/echo short"); return Int(1) })
	if got := runLines(in, h, "/version\n/ver"); got != "app\nshort" {
		t.Errorf("got %q", got)
	}
}

func TestBuildCommit(t *testing.T) {
	dep := func(v string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Path: "app"}, Deps: []*debug.Module{{Path: modulePath, Version: v}},
			Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "ffffffffffff"}}}
	}
	own := dep("")
	own.Main.Path = modulePath
	for info, want := range map[*debug.BuildInfo]string{
		own: "fffffff",
		dep("v0.0.0-20261229101112-0123456789ab"): "0123456",
		dep("v1.0.0"):  "",
		dep("(devel)"): "",
	} {
		if got := buildCommit(info); got != want {
			t.Errorf("%+v: %q, want %q", info.Deps[0], got, want)
		}
	}
}
