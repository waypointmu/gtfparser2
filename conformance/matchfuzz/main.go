// Command matchfuzz compares wildcard and regexp matching of engines with each
// other and with tf, through black boxes only. Cases are small script snippets
// run in batches; the lines each one prints are compared.
//
//	go run . -old PATH -new PATH [-tf PATH] [-seed N] [-scale F] [-kind a,b] [-out DIR]
//	go run . -old PATH -new PATH -patho      # hang and timing checks, one process each
//
// Minimized differences are kept as ordinary cases under cases/; run them with
// "go run . run -root matchfuzz -engine CMD" from conformance/.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

var engines = []string{"tf", "old", "new"}

var paths = map[string]*string{}

var workDir string

// header starts every script. The reference has no /echo without its script
// library, so cases print with echo().
const header = "/set wrap=off\n/set more=off\n/set warn_curly_re=off\n/set max_trig=100000000\n/set max_hook=100000000\n"

type Case struct {
	Kind string
	Body []string // script lines
}

func (c Case) script() string { return strings.Join(c.Body, "\n") }

type Out struct {
	lines []string
	fail  string // hang or crash
}

// ---- running ----

var atPrefix = regexp.MustCompile(`^% (?:\S*\.tf, lines? [\d-]+: )`)
var listNum = regexp.MustCompile(`^% \d+: `)

func clean(l string) string {
	if strings.TrimLeft(l, " ") == "" {
		return ""
	}
	l = atPrefix.ReplaceAllString(l, "% ")
	return listNum.ReplaceAllString(l, "% N: ")
}

// run runs a whole script on one engine and returns its output lines, whether
// it ended normally, and why not.
func run(engine, script string, limit time.Duration) ([]string, string) {
	dir, err := os.MkdirTemp(workDir, "r-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s.tf")
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	var lines []string
	if engine == "tf" {
		os.MkdirAll(filepath.Join(dir, "lib"), 0o755)
		os.WriteFile(filepath.Join(dir, "lib", "stdlib.tf"), nil, 0o644)
		os.WriteFile(path, []byte(header+script+"\n/test echo(\"@@@end\")\n/quit\n"), 0o644)
		cmd := exec.CommandContext(ctx, *paths["tf"], "-L"+filepath.Join(dir, "lib"), "-n", "-f"+path)
		cmd.Dir = dir
		cmd.Env = []string{"TERM=dumb", "HOME=" + dir, "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8", "COLUMNS=4000", "LINES=24"}
		cmd.WaitDelay = time.Second
		out, err := cmd.Output()
		for _, l := range strings.Split(string(out), "\n") {
			l = strings.TrimRight(l, "\r")
			lines = append(lines, l[strings.LastIndexByte(l, '\r')+1:])
		}
		if ctx.Err() != nil {
			return lines, "timeout"
		}
		if !slices.Contains(lines, "@@@end") {
			return lines, fmt.Sprint("died: ", err)
		}
		return lines, ""
	}
	os.WriteFile(path, []byte(header+script+"\n/test echo(\"@@@end\")\n"), 0o644)
	cmd := exec.CommandContext(ctx, *paths[engine])
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	q, _ := json.Marshal(map[string]string{"op": "load", "path": path})
	cmd.Stdin = strings.NewReader(string(q) + "\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		panic(err)
	}
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	rd := bufio.NewReader(pipe)
	done := false
	for {
		b, err := rd.ReadBytes('\n')
		var e struct{ Ev, Text string }
		if len(b) > 0 && json.Unmarshal(b, &e) == nil {
			switch e.Ev {
			case "show":
				lines = append(lines, strings.Split(e.Text, "\n")...)
			case "done":
				done = true
			case "error":
				lines = append(lines, "engine error: "+e.Text)
			}
		}
		if err != nil {
			if err != io.EOF && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, err)
			}
			break
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return lines, "timeout"
	}
	if !done || !slices.Contains(lines, "@@@end") {
		s := stderr.String()
		if len(s) > 300 {
			s = s[:300]
		}
		return lines, fmt.Sprint("died: ", err, " ", s)
	}
	return lines, ""
}

// batch runs cases on one engine. An adapter writes its output only when a
// request ends, so a batch that hangs or dies is split until the case that did
// it is alone.
func batch(engine string, cases []Case) []Out {
	res := make([]Out, len(cases))
	var b strings.Builder
	for i := range cases {
		fmt.Fprintf(&b, "/test echo(\"@@@%d\")\n%s\n", i, cases[i].script())
	}
	lines, fail := run(engine, b.String(), 30*time.Second)
	if fail != "" && len(cases) > 1 {
		h := len(cases) / 2
		return append(batch(engine, cases[:h]), batch(engine, cases[h:])...)
	}
	cur := -1
	for _, l := range lines {
		if strings.HasPrefix(l, "@@@") {
			if l == "@@@end" {
				cur = -1
				continue
			}
			var n int
			if _, err := fmt.Sscanf(l, "@@@%d", &n); err == nil && n >= 0 && n < len(cases) {
				cur = n
				continue
			}
		}
		if cur >= 0 {
			res[cur].lines = append(res[cur].lines, clean(l))
		}
	}
	if fail != "" {
		res[0].fail = fail
		fmt.Fprintf(os.Stderr, "%s: %s on %.200q\n", engine, strings.SplitN(fail, ":", 2)[0], cases[0].script())
	}
	return res
}

const batchSize = 400

func runAll(cases []Case, names []string) map[string][]Out {
	all := map[string][]Out{}
	for _, e := range names {
		all[e] = make([]Out, len(cases))
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for from, to := 0, 0; from < len(cases); from = to {
		to = min(from+batchSize, len(cases))
		// long strings and patterns run alone
		for k := from; k < to; k++ {
			if cases[k].Kind == "long" {
				to = max(k, from+1)
				break
			}
		}
		from, to := from, to
		for _, e := range names {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				copy(all[e][from:to], batch(e, cases[from:to]))
				<-sem
			}()
		}
	}
	wg.Wait()
	return all
}

// ---- comparing ----

func split(o Out) (res, msg []string) {
	for _, l := range o.lines {
		if strings.HasPrefix(l, "% ") {
			msg = append(msg, l)
		} else {
			res = append(res, l)
		}
	}
	if o.fail != "" {
		res = append(res, "FAIL "+strings.SplitN(o.fail, ":", 2)[0])
	}
	return
}

var regexpMsg = regexp.MustCompile(`regexp error: .*`)

// differ says how two outputs differ: "result", "message" or "".
func differ(a, b Out) string {
	ar, am := split(a)
	br, bm := split(b)
	if !slices.Equal(ar, br) {
		return "result"
	}
	norm := func(m []string) []string {
		out := []string{}
		for _, l := range m {
			out = append(out, regexpMsg.ReplaceAllString(l, "regexp error"))
		}
		return out
	}
	if !slices.Equal(norm(am), norm(bm)) {
		return "message"
	}
	return ""
}

var relations = [][2]string{{"new", "tf"}, {"old", "tf"}, {"new", "old"}}

func main() {
	paths["tf"] = flag.String("tf", "tf", "reference")
	paths["old"] = flag.String("old", "", "old adapter")
	paths["new"] = flag.String("new", "", "new adapter")
	seed := flag.Uint64("seed", 1, "random seed")
	scale := flag.Float64("scale", 1, "size of the random sets")
	kinds := flag.String("kind", "", "only these generators (comma separated)")
	out := flag.String("out", "", "write differences here")
	work := flag.String("work", "", "directory for temporary files")
	patho := flag.Bool("patho", false, "run the hang and timing checks")
	file := flag.String("file", "", "run cases from this file (blank line separated)")
	flag.Parse()
	workDir = *work
	for _, p := range paths {
		if *p != "" {
			abs, err := filepath.Abs(*p)
			if err == nil {
				*p = abs
			}
		}
	}
	if *patho {
		pathological()
		return
	}
	if *file != "" {
		data, err := os.ReadFile(*file)
		if err != nil {
			panic(err)
		}
		var cs []Case
		for _, block := range strings.Split(strings.TrimSpace(string(data)), "\n\n") {
			cs = append(cs, Case{"file", strings.Split(block, "\n")})
		}
		all := runAll(cs, engines)
		for i, c := range cs {
			fmt.Println("---", c.script())
			for _, e := range engines {
				fmt.Printf("  %-3s %q %s\n", e, all[e][i].lines, all[e][i].fail)
			}
		}
		return
	}
	var cases []Case
	for _, g := range generators {
		if *kinds != "" && !slices.Contains(strings.Split(*kinds, ","), g.name) {
			continue
		}
		cases = append(cases, g.gen(*seed, *scale)...)
	}
	start := time.Now()
	all := runAll(cases, engines)
	count := map[string]int{}
	for _, c := range cases {
		count[c.Kind]++
	}
	var names []string
	for k := range count {
		names = append(names, k)
	}
	sort.Strings(names)
	fmt.Printf("%d cases, seed %d, %v\n", len(cases), *seed, time.Since(start).Round(time.Second))
	// how many cases printed a positive result: guards against vacuous sets
	for _, k := range names {
		tally := map[string]int{}
		for i, c := range cases {
			if c.Kind != k {
				continue
			}
			for _, rel := range relations {
				if d := differ(all[rel[0]][i], all[rel[1]][i]); d != "" {
					tally[rel[0]+"-vs-"+rel[1]+" "+d]++
				}
			}
		}
		fmt.Printf("  %-12s %7d %v\n", k, count[k], tally)
	}
	if *out == "" {
		return
	}
	os.MkdirAll(*out, 0o755)
	files := map[string]*strings.Builder{}
	for i, c := range cases {
		var tag []string
		for _, rel := range relations {
			if d := differ(all[rel[0]][i], all[rel[1]][i]); d != "" {
				tag = append(tag, rel[0]+"≠"+rel[1]+":"+d)
			}
		}
		if tag == nil {
			continue
		}
		b := files[c.Kind]
		if b == nil {
			b = &strings.Builder{}
			files[c.Kind] = b
		}
		fmt.Fprintf(b, "--- %s\n%s\n", strings.Join(tag, " "), c.script())
		for _, e := range engines {
			fmt.Fprintf(b, "  %-3s %q\n", e, all[e][i].lines)
		}
	}
	for k, b := range files {
		os.WriteFile(filepath.Join(*out, k+".diff"), []byte(b.String()), 0o644)
	}
	minimize(cases, all, *out)
}
