//go:build !js

package match_test

import (
	"context"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

// TestAgainstTF compares random patterns with a running tf. It is skipped
// unless GTFP_TF names the binary:
//
//	GTFP_TF=$HOME/bin/tf GTFP_N=20000 GTFP_SEED=1 go test -run AgainstTF -v ./match
//
// tf is given an empty script library, so only built-ins are used.
func TestAgainstTF(t *testing.T) {
	tf := os.Getenv("GTFP_TF")
	if tf == "" {
		t.Skip("GTFP_TF not set")
	}
	n, _ := strconv.Atoi(os.Getenv("GTFP_N"))
	if n <= 0 {
		n = 3000
	}
	seed, _ := strconv.ParseUint(os.Getenv("GTFP_SEED"), 10, 64)
	r := rand.New(rand.NewPCG(seed, 1))
	gen := func(atoms []string, max int) string {
		var b strings.Builder
		for range r.IntN(max + 1) {
			b.WriteString(atoms[r.IntN(len(atoms))])
		}
		return b.String()
	}
	// ~T and ~N stand for tab and newline, which tf's tfread() would alter.
	decode := strings.NewReplacer("~T", "\t", "~N", "\n").Replace
	globAtoms := []string{"a", "b", "A", " ", "*", "?", "{", "}", "|", "[", "]", "^", "-", `\`, "é", "~T", "~N", "{a|b}", "{*}", "*", " "}
	globText := []string{"a", "b", "A", " ", " ", "|", "}", "{", "]", "[", "-", "^", `\`, "é", "~T", "~N", "*", "?"}
	reAtoms := []string{"a", "b", "A", "k", ".", "*", "+", "?", "|", "(", ")", "[", "]", "^", "-", `\`, "d", "w", "{", "}", "2", ",", "(?:", "(?i)", " ", "é"}
	reText := []string{"a", "b", "A", "K", "k", " ", "2", "-", "é", "É", ".", "x", "{", "}", ","}

	for _, style := range []match.Style{match.Glob, match.Regexp} {
		atoms, text, expr := globAtoms, globText, `t =/ p`
		if style == match.Regexp {
			atoms, text = reAtoms, reText
			expr = `strcat(regmatch(p,t), "~", {P0}, "~", {P1}, "~", {P2}, "~", {PL}, "~", {PR})`
		}
		var pairs [][2]string
		for len(pairs) < n {
			pairs = append(pairs, [2]string{gen(atoms, 7), gen(text, 6)})
		}
		got := runTF(t, tf, pairs, expr)
		bad, compiled, known := 0, 0, 0
		for i, pair := range pairs {
			p, s := decode(pair[0]), decode(pair[1])
			pat, err := match.Compile(style, p)
			want := got[i]
			var mine string
			switch {
			case err != nil:
				mine = "error"
				if strings.Contains(want.message, " error: ") {
					want.result = "error"
					// Glob messages are literal; regexp ones are not compared.
					if style == match.Glob && !strings.Contains(plain(want.message), plain(err.Error())) {
						mine = err.Error()
					}
				}
			case style == match.Glob:
				compiled++
				mine = "0"
				if pat.Match(s) {
					mine = "1"
				}
			default:
				compiled++
				c, _ := pat.Find(s)
				mine = strings.Join([]string{strconv.Itoa(c.Count()), c.Group(0), c.Group(1), c.Group(2), c.Left(), c.Right()}, "~")
			}
			if mine != want.result && style == match.Glob && err == nil && knownDefect(pat, p, s, mine) {
				known++
			} else if mine != want.result {
				if bad++; bad <= 25 {
					t.Errorf("%s %q on %q: got %q, tf %q %s", style, p, s, mine, want.result, want.message)
				}
			}
		}
		t.Logf("%s: %d pairs, %d compiled, %d differ, %d known tf defects (seed %d)", style, len(pairs), compiled, bad, known, seed)
	}
}

// starWide is a '*' followed by a non-ASCII literal.
var starWide = regexp.MustCompile(`\*[?*]*\\?[^\x00-\x7f]`)

// knownDefect recognises the differences of TestPAT20_ReferenceDefectsNotCopied.
func knownDefect(pat *match.Pattern, p, s, mine string) bool {
	if mine == "1" { // tf never finds a non-ASCII literal after '*'
		return starWide.MatchString(p)
	}
	// tf lets a negated set match the end of the text.
	// A space stands in for the end where a brace word would swallow a NUL.
	return strings.Contains(p, "[^") && (pat.Match(s+"\x00") || pat.Match(s+"\x00\x00") || pat.Match(s+" "))
}

// tf names a non-ASCII character next to a brace by one of its bytes, which is
// not copied. plain masks that character and undoes tf's line wrapping.
var wideChar = regexp.MustCompile(`'[^\x00-\x7f]*' (before|after)`)

func plain(msg string) string {
	return wideChar.ReplaceAllString(strings.Join(strings.Fields(msg), " "), "'?' $1")
}

type tfResult struct{ result, message string }

func runTF(t *testing.T, tf string, pairs [][2]string, expr string) []tfResult {
	t.Helper()
	dir := t.TempDir()
	write := func(name, data string) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var in strings.Builder
	for _, p := range pairs {
		in.WriteString(p[0] + "\n" + p[1] + "\n")
	}
	data := write("in.txt", in.String())
	write("lib/stdlib.tf", "")
	dec := func(v string) string {
		return `/test ` + v + ` := replace("~T",char(9),replace("~N",char(10),` + v + `))%; `
	}
	script := write("run.tf", "/set wrap=off\n/set more=off\n/set warn_curly_re=off\n"+
		`/def run = /let h=$[tfopen("`+data+`","r")]%; /let p=%; /let t=%; `+
		`/while (tfread(h,p) >= 0 & tfread(h,t) >= 0) /test echo("@@@")%; `+dec("p")+dec("t")+
		`/test echo(strcat("@@", `+expr+`, "@@"))%; /done`+"\n/run\n"+`/test echo("@@@")`+"\n/quit\n")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, tf, "-L"+filepath.Join(dir, "lib"), "-n", "-f"+script)
	cmd.Env = []string{"TERM=dumb", "HOME=" + dir, "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8", "COLUMNS=200", "LINES=24"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("tf: %v", err)
	}
	var lines []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimRight(l, "\r")
		lines = append(lines, l[strings.LastIndexByte(l, '\r')+1:])
	}
	var res []tfResult
	blocks := strings.Split(strings.Join(lines, "\n"), "\n@@@\n")
	if len(blocks) != len(pairs)+2 {
		t.Fatalf("tf gave %d blocks for %d pairs", len(blocks), len(pairs))
	}
	for _, b := range blocks[1 : len(blocks)-1] {
		msg, rest, ok := strings.Cut(b, "@@")
		if !ok {
			t.Fatalf("no result in %q", b)
		}
		res = append(res, tfResult{result: strings.TrimSuffix(rest, "@@"), message: strings.TrimSpace(msg)})
	}
	return res
}
