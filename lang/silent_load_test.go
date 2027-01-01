package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

// /load -s drops the notices of redefinition and conflict, and only those,
// for the file and what it loads.
func TestSilentLoad(t *testing.T) {
	noisy := "/def a = 1\n/def a = 2\n/def ps = /:\n/undef ps\n/def -b'q' k = 1\n/def -b'q' j = 2\n"
	files := memFS{
		"noisy.tf": noisy,
		"outer.tf": "/load -q noisy.tf\n/undef a\n" + noisy + "/nosuch\n",
		"bad.tf":   "/def a = 1\n/def a = 3\nnot a command\n",
		"self.tf":  ";;; /load -s\n" + noisy,
		"ends.tf":  ";;; /load -s\n/def b = 1\n/def b = 2\n;;; /load -s end\n/def b = 3\n",
		"end.tf":   "/load -q ends.tf\n",
		"loud.tf":  "/def c = 1\n/def c = 2\n",
		"req.tf":   "/require -q -s noisy.tf\n",
		"hook.tf":  "/def -hREDEF h = /echo hooked %*\n/load -q -s noisy.tf\n",
	}
	for _, c := range []struct {
		run, want, not string
	}{
		{"/load -q noisy.tf", "Redefined macro a|conflicts|Redefined binding", ""},
		{"/load -q -s noisy.tf", "", "Redefined|conflicts"},
		{"/load -s -q -lib x noisy.tf", "", "Redefined|conflicts"},
		{"/load -q -s outer.tf", "nosuch", "Redefined|conflicts"},
		{"/load -q self.tf", "", "Redefined|conflicts"},
		{"/require -q self.tf", "", "Redefined|conflicts"},
		{"/load -q req.tf", "", "Redefined|conflicts"},
		{"/load -q ends.tf", "Redefined macro b", ""},
		// The end line restores what the loader asked.
		{"/load -q -s end.tf", "", "Redefined"},
		{"/load -q -s bad.tf", "Invalid command", "Redefined"},
		// Hooks still hear the event.
		{"/load -q hook.tf", "hooked macro a", "! DEF: Redefined"},
	} {
		t.Run(c.run, func(t *testing.T) {
			in, h := newTest(files)
			in.Run(c.run)
			got := strings.Join(h.out, "\n")
			for _, w := range strings.Split(c.want, "|") {
				if !strings.Contains(got, w) {
					t.Errorf("want %q in:\n%s", w, got)
				}
			}
			for _, n := range strings.Split(c.not, "|") {
				if n != "" && strings.Contains(got, n) {
					t.Errorf("want no %q in:\n%s", n, got)
				}
			}
			h.out = nil
			in.Run("/undef -q c")
			in.Run("/load -q loud.tf")
			if got := strings.Join(h.out, "\n"); !strings.Contains(got, "Redefined macro c") {
				t.Errorf("afterwards: %q", got)
			}
		})
	}
}

// The ";;; /load -s" lines work in a compiled file as in its source.
func TestSilentLoadCompiled(t *testing.T) {
	const twice = "/def a = 1\n/def a = 2\n"
	files := map[string][]byte{
		"all.tf":  []byte(";;; /load -s\n" + twice),
		"ends.tf": []byte(";;; /load -s\n/def b = 1\n/def b = 2\n;;; /load -s end\n/def b = 3\n"),
	}
	data, _, _, err := Compile(bundle.Manifest{Name: "lib", Entry: "all.tf"}, files, CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	in, h := newTest(nil)
	if _, err := in.MountBundle(b, perm.Source{Channel: perm.SystemFile}, false); err != nil {
		t.Fatal(err)
	}
	in.Run("/load -q lib:all.tf")
	if got := strings.Join(h.out, "\n"); strings.Contains(got, "Redefined") {
		t.Errorf("silent file: %q", got)
	}
	h.out = nil
	in.Run("/load -q lib:ends.tf")
	if got := strings.Join(h.out, "\n"); strings.Count(got, "Redefined macro b") != 1 {
		t.Errorf("after the end line: %q", got)
	}
}
