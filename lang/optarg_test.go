package lang

import "testing"

func TestQuotedOptionArguments(t *testing.T) {
	in, h := newTest(nil)
	runLines(in, h, `/def g = /if (!getopts("w:a:n#q", "")) /return 0%%; /endif%%; /echo [%%{opt_w}][%%{opt_a}][%%{opt_n}][%%{opt_q}][%%*]`)
	for _, c := range []struct{ line, want string }{
		{`/g -w"a b" -a'c d' -n"1+2" rest`, "[a b][c d][3][][rest]"},
		{`/g -qw"a b" -a` + "`x`" + ` r`, "[a b][x][][1][r]"},
		{`/g -w"ab"q r`, "[ab][][][1][r]"},
		{`/g -wbob's r`, "[bob's][][][][r]"},
		{`/g -w"ab r`, `! g -w: unmatched "`},
		{`/echo -a"B" hi`, "hi"},
		{`/echo -w"w hi`, `! ECHO -w: unmatched "`},
	} {
		if got := runLines(in, h, c.line); got != c.want {
			t.Errorf("%s: got %q, want %q", c.line, got, c.want)
		}
	}
	for _, c := range []struct{ s, word, rest string }{
		{`-w"my world" text`, "-wmy world", "text"},
		{`-nw'v' - text`, "-nwv", "- text"},
		{`-w"v"n text`, "-wv", "-n text"},
		{`-"wv" x`, `-"wv"`, "x"},
		{`-w"a\"b\\c\n"`, `-wa"b\c\n`, ""},
	} {
		if word, rest, err := cutOption(c.s, "w"); word != c.word || rest != c.rest || err != nil {
			t.Errorf("%s: got %q %q %v", c.s, word, rest, err)
		}
	}
}
