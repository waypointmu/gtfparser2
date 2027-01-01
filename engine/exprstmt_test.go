package engine_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// "/( ... )" is /test of what the parentheses enclose (ENH-24).
func TestExpressionStatement(t *testing.T) {
	run := func(lines ...string) []string {
		a := &worldApp{}
		e, err := engine.Open(engine.Seams{Display: a, Network: a})
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			e.Type(l)
		}
		var out []string
		for _, s := range a.out {
			out = append(out, strings.TrimPrefix(s, "|"))
		}
		return out
	}
	for _, c := range []struct {
		lines []string
		want  []string
	}{
		{[]string{"/(echo('a'), echo('b'))", "/test echo({?})"}, []string{"a", "b", "1"}},
		{[]string{"/def m = /(x := 1, y := x + 1)%; /echo %x %y %?%; /( 0 )%; /echo %?", "/m"}, []string{"1 2 2", "0"}},
		{[]string{"/def m = /if (1) /(echo(')'), echo(\"(\"))%; /endif", "/m"}, []string{")", "("}},
		{[]string{"/def m = /(echo(strcat({1}, \"%%\")))", "/m z"}, []string{"z%"}},
		{[]string{"/def m = /echo $(/(echo('in')))!", "/m"}, []string{"in!"}},
		{[]string{"/def m = /( (1 + 2) * 3 )%; /echo %?", "/m"}, []string{"9"}},
		{[]string{"/def m = /(echo(strcat(\"a%%;b\", \"$(/echo c%; /echo d)\")))%; /echo end", "/m"}, []string{"a%;bc d", "end"}},
		{[]string{"/set sub=off", "/(echo('literal'))"}, []string{"literal"}},
	} {
		if got := run(c.lines...); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.lines, got, c.want)
		}
	}
	for _, bad := range []string{"/(echo('a')", "/(echo('a%;b'))", "/(1) 2", "/(1))"} {
		got := run("/def m = "+bad, "/m")
		if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "/( syntax error") || strings.Contains(s, "unmatched") }) {
			t.Errorf("%q: %q", bad, got)
		}
	}
}

func TestOutputCaptured(t *testing.T) {
	a := &worldApp{}
	e, err := engine.Open(engine.Seams{Display: a, Network: a})
	if err != nil {
		t.Fatal(err)
	}
	e.Type("/def c = /(echo(output_captured()))")
	e.Type("/c")
	e.Type("/test echo(strcat('sub ', $(/c)))")
	if want := []string{"|0", "|sub 1"}; !slices.Equal(a.out, want) {
		t.Errorf("out %q", a.out)
	}
}
