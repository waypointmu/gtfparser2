package gtflibtest

import (
	"fmt"
	"testing"
)

// SKY-76: the Emacs key set.
func TestEmacsKeys(t *testing.T) {
	e, k := typing(t, "kb-emacs.tf")
	for _, x := range []struct {
		before, want string
		keys         []string
	}{
		{"ab|c", "a|bc", []string{"^B"}},
		{"a|bc", "ab|c", []string{"^F"}},
		{"ab|c", "|abc", []string{"^A"}},
		{"a|bc", "abc|", []string{"^E"}},
		{"one two|", "one |two", []string{"^[b"}},
		{"|one two", "one| two", []string{"^[f"}},
		{"a|bc", "a|c", []string{"^D"}},
		{"one |two three", "one | three", []string{"^[d"}},
		{"one two| x", "one | x", []string{"^[^?"}},
		{"one two|", "one |", []string{"^[^H"}},
		{"one two|", "one |", []string{"^W"}},
		{"one| two", "one|", []string{"^K"}},
		{"one| two", "one two|", []string{"^K", "^Y"}},
		// Kills in a row are one piece of text, in either direction.
		{"one two three|", "one two three|", []string{"^[^?", "^[^?", "^Y"}},
		{"|one two three", "one two| three", []string{"^[d", "^[d", "^Y"}},
		{"ab|cd", "|cd", []string{"^@", "^A", "^W"}},
		{"ab |cd", "ab cdab |", []string{"^@", "^A", "^[w", "^E", "^Y"}},
		{"ab|cd", "|", []string{"^Xh", "^W"}},
		{"ab|cd", "ABCD|", []string{"^Xh", "^X^U"}},
		{"AB|CD", "abcd|", []string{"^Xh", "^X^L"}},
		{"ab cd|", "|", []string{"^X^?"}},
		{"|abc def", "ABC| def", []string{"^[u"}},
		{"|ABC def", "abc| def", []string{"^[l"}},
		{"|aBC def", "Abc| def", []string{"^[c"}},
		{"ab|", "ba|", []string{"^T"}},
		{"a|bc", "ba|c", []string{"^T"}},
		{"a   |  b", "a| b", []string{"^[ "}},
		{"é|à", "|éà", []string{"^B"}},
	} {
		e.Run("/set gtf_emacs_killed=", admin)
		press(t, e, k, "SKY-76 "+fmt.Sprint(x.keys), x.before, x.want, x.keys...)
	}
	complaints(t, "SKY-76", k.shown)
}

func TestEmacsKeysHost(t *testing.T) {
	p := &pad{}
	e := plain(t, p)
	e.Type("/require kb-emacs.tf")
	e.RunDue()
	for seq, want := range map[string]string{
		"^P": "RECALLB", "^N": "RECALLF", "^[<": "RECALLBEG", "^[>": "RECALLEND",
		"^R": "SEARCHB", "^S": "SEARCHF", "^[p": "SEARCHB", "^[n": "SEARCHF",
		"^L": "REDRAW", "^Q": "LNEXT", "^G": "bell",
		"^V": "scroll 20", "^[v": "scroll -20", "^X]": "scroll 20", "^X[": "scroll -20",
	} {
		if got := p.did(t, e, seq); got != want {
			t.Errorf("SKY-76 %q: %q, want %q", seq, got, want)
		}
	}
}
