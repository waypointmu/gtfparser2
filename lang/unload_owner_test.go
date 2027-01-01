package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

type allowGate struct{}

func (allowGate) Check(perm.GrantKey, string) perm.Decision { return perm.Allow }
func (allowGate) Request(perm.GrantKey, string)             {}

// At equal rank a package takes away only what is its own, even when the file
// made no macro.
func TestUnloadOtherPackage(t *testing.T) {
	in := New(nullHost{})
	in.FS = memFS{"p.tf": "/test tfopen('', 'q')\n/loaded p-mark\n"}
	in.Policy.Gate = allowGate{}
	unit := func(name string) perm.Source {
		return perm.Source{Channel: perm.Package, Origin: name, Unit: &perm.Unit{Origin: name, Package: true}}
	}
	one, two := unit("one"), unit("two")
	in.Do(one, func() {
		if err := in.LoadFile("p.tf"); err != nil {
			t.Fatal(err)
		}
	})
	if len(in.streams) != 1 {
		t.Fatalf("%d streams", len(in.streams))
	}
	in.Do(two, func() {
		if _, err := in.Unload("p.tf"); err == nil || !strings.Contains(err.Error(), "other code") {
			t.Errorf("another package unloaded it: %v", err)
		}
	})
	if len(in.streams) != 1 {
		t.Fatal("stream closed")
	}
	in.Do(one, func() {
		if _, err := in.Unload("p.tf"); err != nil {
			t.Error(err)
		}
	})
	if len(in.streams) != 0 {
		t.Error("stream left")
	}
}
