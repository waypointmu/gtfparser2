package main

// Benchmark workloads, driven
// through the adapter contract, so any engine with an adapter can run them.
// The reference tf can run them too (-tf, without -engine). Every workload
// checks its output, so work cannot be skipped. Times include the pipe (and,
// for game lines, one JSON request per line): compare engines with each other
// and subtract the M0 / C0 base rows.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type workload struct {
	id, what string
	script   string
	steps    []Step
	ops      int      // units of work in steps, for ns/op
	connect  bool     // needs a world even without game steps
	want     []string // lines the steps must show (in this order, among others)
	sends    int      // lines the steps must send
	load     bool     // time process start and script load instead of steps
}

const benchPrelude = "/set max_trig=1000000000\n/set max_instr=0\n"

var benchWords = strings.Fields("the orc warrior hits you hard guard gives a gold coin north south " +
	"rain falls on stone road Bob says hello to everyone you feel better now exits are east west")

// corpus is n lines of 40 to 200 bytes that match no generated trigger.
func corpus(r *rand.Rand, n int) []string {
	lines := make([]string, n)
	for i := range lines {
		var b strings.Builder
		want := 40 + r.IntN(140)
		for b.Len() < want {
			b.WriteString(benchWords[r.IntN(len(benchWords))])
			b.WriteByte(' ')
		}
		lines[i] = strings.TrimSpace(b.String())
	}
	return lines
}

// matching builds a line-matching workload. def(i) defines trigger i; hit(i)
// is a line that only trigger i matches; every rate-th line is a hit.
func matching(id, what string, triggers, lines, rate int, def, hit func(i int) string) workload {
	r := rand.New(rand.NewPCG(1, uint64(triggers)))
	var s strings.Builder
	s.WriteString(benchPrelude + "/set hits=0\n")
	for i := range triggers {
		s.WriteString(def(i) + "\n")
	}
	w := workload{id: id, what: what, ops: lines, connect: true}
	hits := 0
	for i, l := range corpus(r, lines) {
		if rate > 0 && i%rate == rate-1 {
			l = hit(r.IntN(triggers))
			hits++
		}
		w.steps = append(w.steps, Step{Game: true, Text: l})
	}
	w.script = s.String()
	w.steps = append(w.steps, Step{Text: "/eval /echo hits=%hits"})
	w.want = []string{fmt.Sprintf("hits=%d", hits)}
	return w
}

// loop is a workload of one typed command that does ops units of work.
func loop(id, what, script, command string, ops int, want ...string) workload {
	return workload{id: id, what: what, script: benchPrelude + script,
		steps: []Step{{Text: command}}, ops: ops, want: want}
}

// repeat defines /go N as body run N times.
func repeat(body string) string {
	return "/def go = /let i=0%;/while (i < {1}) " + body + "%;/test ++i%; /done%;/echo done=%i\n"
}

func workloads(scale float64) []workload {
	n := func(x int) int { return max(int(float64(x)*scale), 10) }
	done := func(k int) string { return fmt.Sprintf("done=%d", k) }
	lines := n(20000)
	glob := func(i int) string {
		return fmt.Sprintf(`/def -mglob -t"*creature%dx *" t%d = /test ++hits`, i, i)
	}
	globHit := func(i int) string { return fmt.Sprintf("you see creature%dx here", i) }
	var out []workload
	add := func(w ...workload) { out = append(out, w...) }

	add(matching("M0", "base: game lines, no triggers", 0, lines, 0, nil, nil))
	for _, t := range []int{10, 100, 500, 2000} {
		add(matching(fmt.Sprintf("M1-%d", t), "glob triggers, no line matches", t, lines, 0, glob, nil))
		add(matching(fmt.Sprintf("M2-%d", t), "glob triggers, 5% of lines count", t, lines, 20, glob, globHit))
	}
	add(matching("M3", "100 regexp triggers with captures, 10% hits, body uses %P1", 100, lines, 10,
		func(i int) string {
			return fmt.Sprintf(`/def -mregexp -t"^item%dx ([0-9]+)" r%d = /set last=%%P1%%;/test ++hits`, i, i)
		},
		func(i int) string { return fmt.Sprintf("item%dx %d coins", i, i*7) }))
	add(matching("M4-noliteral", "500 glob triggers, 10% without a literal", 500, lines, 20,
		func(i int) string {
			if i%10 == 9 {
				return fmt.Sprintf(`/def -mglob -t"[0-9][0-9][0-9]*" t%d = /test ++hits`, i)
			}
			return glob(i)
		},
		func(i int) string { return globHit(i - i%10) }))
	add(matching("M4-prefix", "500 glob triggers sharing a prefix", 500, lines, 20,
		func(i int) string {
			return fmt.Sprintf(`/def -mglob -t"*the orc warrior number%dx *" t%d = /test ++hits`, i, i)
		},
		func(i int) string { return fmt.Sprintf("the orc warrior number%dx attacks", i) }))

	// M5: every 10th line arms a one-shot trigger, the next consumes it.
	m5 := matching("M5", "one-shot trigger made and used every 10 lines, 500 standing", 500, lines, 0, glob, nil)
	m5.script += "/def -msimple -t\"arm the shot\" armer = /def -n1 -msimple -t\"fire the shot\" = /test ++hits\n"
	for i := 0; i+1 < lines; i += 10 {
		m5.steps[i].Text, m5.steps[i+1].Text = "arm the shot", "fire the shot"
	}
	m5.want = []string{fmt.Sprintf("hits=%d", (lines+8)/10)}
	add(m5)

	calls := n(100000)
	call := func(id, what, defs, body string, k int) workload {
		return loop(id, what, defs+repeat(body), fmt.Sprintf("/go %d", k), k, done(k))
	}
	add(call("C0", "base: the loop with a trivial statement", "", "/test 1", calls))
	add(call("C1-empty", "call a trivial macro", "/def e0 = /test 1\n", "/e0", calls))
	add(call("C1-params", "call with 3 parameters", "/def p3 = /test {3}\n", "/p3 a b c", calls))
	var chain strings.Builder
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&chain, "/def d%d = /d%d\n", i, i+1)
	}
	chain.WriteString("/def d10 = /test 1\n")
	add(call("C1-deep", "10-deep call chain", chain.String(), "/d1", n(20000)))
	add(call("C2-builtin", "a built-in command", "", "/unset zz", calls))
	add(call("C2-override", "the same through a macro replacing it", "/def unset = /@unset %*\n", "/unset zz", calls))

	// S1: a /send built from 5 variables and 2 captures.
	s1 := workload{id: "S1", what: "/send built from 5 variables and 2 captures", connect: true, ops: lines, sends: lines,
		script: benchPrelude + "/set a=alpha\n/set b=beta\n/set c=gamma\n/set d=delta\n/set e=epsilon\n" +
			"/def -mregexp -t\"^give ([a-z]+) ([0-9]+)$\" g = /send %a %b %c %d %e %P1 %P2\n"}
	for i := range lines {
		s1.steps = append(s1.steps, Step{Game: true, Text: fmt.Sprintf("give coin %d", i)})
	}
	add(s1)

	k := n(10000)
	add(loop("S2-strcat", "accumulate with strcat", "/def go = /let s=x%;/let i=1%;/while (i < {1}) /test s := strcat(s, \"x\")%;/test ++i%; /done%;/test echo(strlen(s))\n",
		fmt.Sprintf("/go %d", k), k, fmt.Sprint(k)))
	var long []string
	for i := range 700 {
		long = append(long, fmt.Sprintf("w%d", i))
	}
	rounds := n(100)
	add(loop("S2-split", "split a 4 KB line into words",
		"/set long="+strings.Join(long, " ")+"\n/def words = /while ({#}) /test ++n%; /shift%; /done\n"+
			"/def go = /set n=0%;/let i=0%;/while (i < {1}) /eval /words %%long%;/test ++i%; /done%;/echo n=%n\n",
		fmt.Sprintf("/go %d", rounds), rounds*len(long), fmt.Sprintf("n=%d", rounds*len(long))))

	e1 := n(1000000)
	add(loop("E1", "/while loop of integer adds", "/def go = /let i=0%;/let s=0%;/while (i < {1}) /test s += 1%;/test ++i%; /done%;/echo s=%s\n",
		fmt.Sprintf("/go %d", e1), e1, fmt.Sprintf("s=%d", e1)))
	depth := 22
	if scale < 1 {
		depth = 16
	}
	a, b := 0, 1
	for range depth {
		a, b = b, a+b
	}
	// fib(n) makes 2*fib(n+1)-1 calls.
	add(loop("E2", fmt.Sprintf("fib(%d) through macro calls", depth),
		"/def fib = /if ({1} < 2) /return {1}%; /else /return fib({1} - 1) + fib({1} - 2)%; /endif\n",
		fmt.Sprintf("/test echo(fib(%d))", depth), 2*b-1, fmt.Sprint(a)))

	v := n(100000)
	vars := repeat("/set g=%i%;/let l=%g") +
		"/def deep = /if ({1} > 0) /deep $[{1} - 1] %2%; /else /go %2%; /endif\n"
	for _, d := range []int{1, 50} {
		add(loop(fmt.Sprintf("V1-depth%d", d), "global write and read, /let", vars,
			fmt.Sprintf("/deep %d %d", d, v), v, done(v)))
	}

	ev := n(1000)
	add(call("D1-distinct", "/eval of distinct texts", "", "/eval /test x := %i", ev))
	add(call("D1-same", "/eval of one text", "", "/eval /test x := 1", ev))

	var defs strings.Builder
	defs.WriteString(benchPrelude)
	for i := range 500 {
		fmt.Fprintf(&defs, "/def m%d = /if ({1} =~ \"a\") /echo %%{1} $[%d + 1]%%; /else /echo %%*%%; /endif\n", i, i)
	}
	add(workload{id: "L1", what: "start an engine and load 500 definitions", script: defs.String(), ops: 1, load: true})
	// H1 (GMCP events), T1 (timers), X1 (debugger) and X2 (Interrupt) need host
	// calls that the adapter contract does not have; measure them in Go.
	// Added: loops, expressions, strings, definitions.
	x := n(100000)
	one := func(id, what, defs, body string, ops int, want string) {
		add(loop(id, what, defs+"/def go = "+body+"\n", fmt.Sprintf("/go %d", ops), ops, want))
	}
	count := func(id, what, defs, body string) {
		add(loop(id, what, defs+"/def go = /set hits=0%; "+body+"%; /echo hits=%hits\n", fmt.Sprintf("/go %d", x), x, fmt.Sprintf("hits=%d", x)))
	}
	count("F1-for", "/for, constant body", "", "/for i 1 %{1} /test ++hits")
	count("F2-for-var", "/for using the loop variable", "", "/for i 1 %{1} /test hits := i")
	count("F3-for-nested", "/for inside /for (N/100 x 100)", "/def inner = /for j 1 100 /test ++hits\n", "/for i 1 $[{1}/100] /inner")
	count("F4-repeat", "/repeat -S", "", "/repeat -S %{1} /test ++hits")
	one("F5-while-break", "/while with /if and /break", "", "/let i=0%; /while (1) /if (++i >= {1}) /break%; /endif%; /done%; /echo done=%i", x, done(x))
	one("F6-if-chain", "/if /elseif /else in a loop", "", "/let i=0%; /while (i < {1}) /if (mod(i,3) == 0) /test 1%; /elseif (mod(i,3) == 1) /test 2%; /else /test 3%; /endif%; /test ++i%; /done%; /echo done=%i", x, done(x))
	one("X1-math", "arithmetic expression", "", repeatBody("/test (i * 7 + 3) / 2 - mod(i, 5)"), x, done(x))
	one("X2-strfn", "strlen, substr, strstr", "/set t=the quick brown fox jumps over the lazy dog\n", repeatBody("/test strlen(substr(t, strstr(t, \"fox\"), 8))"), x, done(x))
	one("X3-replace", "replace() and toupper()", "/set t=the quick brown fox\n", repeatBody("/test toupper(replace(\"o\", \"0\", t))"), x, done(x))
	one("X4-regmatch", "regmatch() with captures", "", repeatBody("/test regmatch(\"item ([0-9]+) x\", \"item 42 x\")"), x, done(x))
	one("X5-subst", "%{var} and $[] substitution", "/set a=1\n/set b=two\n", repeatBody("/unset z%{a}%{b}$[i+1]"), x, done(x))
	d := n(20000)
	one("P1-def", "/def the same macro again", "", repeatBody("/def -i m = /test 1"), d, done(d))
	one("P2-def-new", "/def a new macro, then remove it", "", repeatBody("/def m%i = /test 1%; /undef m%i"), d, done(d))
	one("P3-trig-churn", "make and remove a trigger", "", repeatBody("/def -t\"zz%i *\" tz = /test 1%; /undef tz"), d, done(d))
	return out
}

func repeatBody(body string) string {
	return "/let i=0%; /while (i < {1}) " + body + "%; /test ++i%; /done%; /echo done=%i"
}

type sample struct {
	d   time.Duration
	rss int64 // peak resident memory of the engine process, bytes
}

const benchTimeout = 5 * time.Minute

// stream writes all requests without waiting for each answer.
func (a *adapter) stream(qs []request, r *Result) error {
	go func() {
		var b bytes.Buffer
		for _, q := range qs {
			appendRequest(&b, q)
		}
		a.in.Write(b.Bytes()) // a failure shows as a missing "done"
	}()
	timer := time.NewTimer(benchTimeout)
	defer timer.Stop()
	for done := 0; done < len(qs); {
		select {
		case <-timer.C:
			return errors.New("timeout")
		case l, ok := <-a.lines:
			if !ok {
				return fmt.Errorf("engine exited: %s", firstLines(a.stderr.String(), 3))
			}
			if err := addEvent(l, r, a.attrs); err == errDone {
				done++
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}

func requests(w workload) []request {
	var qs []request
	for _, s := range w.steps {
		q := request{Op: "type", Text: s.Text}
		if s.Game {
			q.Op = "game"
		}
		qs = append(qs, q)
	}
	return qs
}

func benchEngine(w workload, argv []string, lib string) (sample, *Result, error) {
	var s sample
	dir, err := tempDir()
	if err != nil {
		return s, nil, err
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "bench.tf")
	if err := os.WriteFile(script, []byte(w.script), 0o644); err != nil {
		return s, nil, err
	}
	start := time.Now()
	a, err := startAdapter(argv, dir)
	if err != nil {
		return s, nil, err
	}
	defer a.close()
	setup := []request{{Op: "load", Path: script}}
	if lib != "" {
		setup = slices.Insert(setup, 0, request{Op: "library", LibDir: lib})
	}
	if w.connect {
		setup = append(setup, request{Op: "connect", World: "w"})
	}
	loaded := &Result{}
	if err := a.stream(setup, loaded); err != nil {
		return s, nil, err
	}
	if w.load {
		s.d = time.Since(start)
	}
	r := &Result{}
	if len(w.steps) > 0 {
		from := time.Now()
		if err := a.stream(requests(w), r); err != nil {
			return s, nil, err
		}
		s.d = time.Since(from)
	}
	if w.load {
		r.Shown = loaded.Shown
		if slices.ContainsFunc(r.Shown, func(l string) bool { return strings.HasPrefix(l, "% ") }) {
			return s, r, fmt.Errorf("diagnostics while loading: %q", tail(r.Shown))
		}
	}
	a.close()
	if st := a.cmd.ProcessState; st != nil {
		if u, ok := st.SysUsage().(*syscall.Rusage); ok {
			s.rss = u.Maxrss // bytes on darwin, KiB on linux
		}
	}
	return s, r, nil
}

// benchTF runs a workload on the reference. Its time includes drawing the
// output on a dumb terminal.
func benchTF(w workload, tf, lib string) (s sample, res *Result, err error) {
	dir, err := tempDir()
	if err != nil {
		return s, nil, err
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return s, nil, err
	}
	defer ln.Close()
	script := filepath.Join(dir, "bench.tf")
	prelude := filepath.Join(dir, "prelude.tf")
	pre := fmt.Sprintf("/set wrap=off\n/set more=off\n/addworld w 127.0.0.1 %d\n/load -q %s\n/echo @@LOADED\n",
		ln.Addr().(*net.TCPAddr).Port, script)
	for p, text := range map[string]string{script: w.script, prelude: pre} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return s, nil, err
		}
	}
	cmd := exec.Command(tf, "-L"+lib, "-n", "-f"+prelude)
	cmd.Dir = dir
	cmd.Env = []string{"TERM=dumb", "HOME=" + dir, "PATH=/usr/bin:/bin", "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8", "COLUMNS=2000", "LINES=24"}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return s, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return s, nil, err
	}
	cmd.Stderr = cmd.Stdout
	start := time.Now()
	dog, err := startGroup(cmd, benchTimeout)
	if err != nil {
		return s, nil, err
	}
	quit := make(chan struct{})
	defer func() {
		if dog.fired.Load() {
			res, err = nil, fmt.Errorf("tf killed after %v", benchTimeout)
		}
		dog.stop()
		close(quit)
		cmd.Wait()
	}()

	got := make(chan []byte, 64)
	go func() {
		for {
			b := make([]byte, 64<<10)
			n, err := stdout.Read(b)
			if n > 0 {
				select {
				case got <- b[:n]:
				case <-quit:
					return
				}
			}
			if err != nil {
				close(got)
				return
			}
		}
	}()
	var out []byte
	until := func(mark string) error {
		timer := time.NewTimer(benchTimeout)
		defer timer.Stop()
		for seen := 0; ; {
			if bytes.Contains(out[seen:], []byte(mark)) {
				return nil
			}
			seen = max(len(out)-len(mark), 0)
			select {
			case <-timer.C:
				return errors.New("timeout")
			case b, ok := <-got:
				if !ok {
					return errors.New("tf exited")
				}
				out = append(out, b...)
			}
		}
	}
	if err := until("@@LOADED"); err != nil {
		return s, nil, err
	}
	if w.load {
		s.d = time.Since(start)
		return s, &Result{}, nil
	}

	var conn net.Conn
	sent := make(chan []byte, 1)
	if w.connect {
		io.WriteString(stdin, "/connect w\n/test echo(strcat(\"@@\",\"CONN\"))\n")
		ln.(*net.TCPListener).SetDeadline(time.Now().Add(opTimeout))
		if conn, err = ln.Accept(); err != nil {
			return s, nil, err
		}
		defer conn.Close()
		if err := until("@@CONN"); err != nil {
			return s, nil, err
		}
		go func() { // read until every expected line has arrived
			var all []byte
			buf := make([]byte, 64<<10)
			for bytes.Count(stripTelnet(all), []byte("\n")) < w.sends {
				n, err := conn.Read(buf)
				all = append(all, buf[:n]...)
				if err != nil {
					break
				}
			}
			sent <- all
			io.Copy(io.Discard, conn) // tf must never block on the socket
		}()
	}
	var game, typed strings.Builder
	for _, st := range w.steps {
		if st.Game {
			game.WriteString(st.Text + "\r\n")
		} else {
			typed.WriteString(st.Text + "\n")
		}
	}
	mark := len(out)
	from := time.Now()
	// Writes run beside the reads: tf stops reading its input while its output
	// is not drained, so writing first would deadlock. A failed write shows as
	// a missing mark.
	if game.Len() > 0 { // all game lines precede the typed ones
		go io.WriteString(conn, game.String()+"@@GAMEEND\r\n")
		if err := until("@@GAMEEND"); err != nil {
			return s, nil, err
		}
	}
	go io.WriteString(stdin, typed.String()+"/test echo(strcat(\"@@\",\"END\"))\n")
	if err := until("@@END"); err != nil {
		return s, nil, err
	}
	r := &Result{}
	if w.sends > 0 {
		select {
		case all := <-sent:
			r.Sent = strings.Split(strings.TrimSuffix(string(stripTelnet(all)), "\r\n"), "\r\n")
		case <-time.After(benchTimeout):
			return s, nil, errors.New("timeout waiting for sent lines")
		}
	}
	s.d = time.Since(from)
	r.Shown = screenLines(out[mark:])
	return s, r, nil
}

func checkBench(w workload, r *Result) error {
	i := 0
	for _, l := range r.Shown {
		if i < len(w.want) && l == w.want[i] {
			i++
		}
	}
	if i < len(w.want) {
		return fmt.Errorf("output lacks %q; got %q", w.want[i], tail(r.Shown))
	}
	if len(r.Sent) != w.sends {
		return fmt.Errorf("sent %d lines, want %d", len(r.Sent), w.sends)
	}
	return nil
}

// bench runs the selected workloads count times each and prints the fastest
// and median run.
func bench(argv []string, tf, lib string, stdlib bool, scale float64, count int, dump string, filters []string) error {
	sel := func(id string) bool {
		return len(filters) == 0 || slices.ContainsFunc(filters, func(f string) bool { return strings.HasPrefix(id, f) })
	}
	if dump != "" {
		if err := os.MkdirAll(dump, 0o755); err != nil {
			return err
		}
	}
	failed := 0
	fmt.Printf("%-14s %10s %12s %12s %9s  %s\n", "ID", "ops", "ns/op min", "ns/op med", "peak MB", "workload")
	for _, w := range workloads(scale) {
		if !sel(w.id) {
			continue
		}
		if dump != "" {
			if err := writeWorkload(dump, w); err != nil {
				return err
			}
			continue
		}
		var ds []time.Duration
		var rss int64
		var err error
		for range max(count, 1) {
			var s sample
			var r *Result
			if len(argv) > 0 {
				l := ""
				if stdlib {
					l = lib
				}
				s, r, err = benchEngine(w, argv, l)
			} else {
				s, r, err = benchTF(w, tf, lib)
			}
			if err == nil && r != nil && (w.id[0] == 'X' || w.id[0] == 'P') {
				for _, l := range r.Shown {
					if strings.HasPrefix(l, "% ") {
						err = fmt.Errorf("diagnostic: %q", l)
						break
					}
				}
			}
			if err == nil {
				err = checkBench(w, r)
			}
			if err != nil {
				break
			}
			ds, rss = append(ds, s.d), max(rss, s.rss)
		}
		if err != nil {
			failed++
			msg := err.Error()
			if len(msg) > 200 {
				msg = msg[:200] + "..."
			}
			fmt.Printf("%-14s FAILED: %s\n", w.id, msg)
			continue
		}
		slices.Sort(ds)
		fmt.Printf("%-14s %10d %12.0f %12.0f %9.1f  %s\n", w.id, w.ops,
			float64(ds[0])/float64(w.ops), float64(ds[len(ds)/2])/float64(w.ops), float64(rss)/1e6, w.what)
	}
	if failed > 0 {
		return fmt.Errorf("%d workloads failed", failed)
	}
	return nil
}

// writeWorkload saves a workload in the case file format, for reading or for
// running by other means.
func writeWorkload(dir string, w workload) error {
	var b strings.Builder
	fmt.Fprintf(&b, "=== bench.%s\nrules: bench\n", w.id)
	if w.connect {
		b.WriteString("connect: yes\n")
	}
	b.WriteString("--- script\n" + w.script + "--- steps\n")
	for _, s := range w.steps {
		if s.Game {
			b.WriteString("< " + s.Text + "\n")
		} else {
			b.WriteString("> " + s.Text + "\n")
		}
	}
	return os.WriteFile(filepath.Join(dir, w.id+".case"), []byte(b.String()), 0o644)
}
