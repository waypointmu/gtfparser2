package lang

import "testing"

// LOAD-01: a library's files load each other ahead of a file of the same name
// in the current directory; what the person types does not change.
func TestLibraryLoadsItsOwn(t *testing.T) {
	in, h := newTest(memFS{
		"mod.tf":       "/echo stray\n",
		"/lib/main.tf": "/load -q mod.tf\n/def again = /load -q mod.tf\n/def once = /load -q %{1}\n",
		"/lib/mod.tf":  "/echo library\n",
		"own.tf":       "/echo own\n",
	})
	in.LibDirs = []string{"/lib"}
	for _, x := range [][2]string{
		{"/load -q main.tf", "library"},
		{"/again", "library"},
		{"/load -q mod.tf", "stray"},
		// A name the library was handed, and has none of, is the person's.
		{"/once own.tf", "own"},
	} {
		if got := runLines(in, h, x[0]); got != x[1] {
			t.Errorf("%s: %q, want %q", x[0], got, x[1])
		}
	}
}
