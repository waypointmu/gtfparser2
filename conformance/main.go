// Command conformance records expected results from a real tf and checks
// engines against them. See README.md.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
)

// The reference binary and its script library come from the environment, or
// from -tf and -lib.
var (
	defaultTF  = cmp.Or(os.Getenv("TF"), "tf")
	defaultLib = os.Getenv("TFLIBDIR")
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage (from the conformance directory):
  go run . record      [-tf PATH] [-lib DIR] [-j N] [filter...]
  go run . run         -engine "CMD ARGS" [-name NAME] [-stdlib] [-lib DIR] [-v] [filter...]
  go run . stdlib-load -engine "CMD ARGS" [-lib DIR]
  go run . bench       [-engine "CMD ARGS"] [-scale F] [-count N] [-dump DIR] [id prefix...]
A filter is a substring of a case id or rule id.`)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	mode := os.Args[1]
	fl := flag.NewFlagSet(mode, flag.ExitOnError)
	tf := fl.String("tf", defaultTF, "reference binary")
	lib := fl.String("lib", defaultLib, "script library directory (read, never copied)")
	engine := fl.String("engine", "", "adapter command")
	name := fl.String("name", "engine", "engine name used in allowed.json")
	stdlib := fl.Bool("stdlib", false, "have the engine load the script library before each case")
	jobs := fl.Int("j", 6, "cases run at once")
	verbose := fl.Bool("v", false, "show differences")
	root := fl.String("root", ".", "conformance directory")
	scale := fl.Float64("scale", 1, "bench: size of the workloads")
	count := fl.Int("count", 3, "bench: runs of each workload")
	dump := fl.String("dump", "", "bench: write the workloads to this directory instead of running them")
	fl.Parse(os.Args[2:])
	argv := strings.Fields(*engine)

	if *lib == "" && (mode == "record" || mode == "stdlib-load" || *stdlib || mode == "bench" && len(argv) == 0) {
		fmt.Fprintln(os.Stderr, "name the reference script library with -lib or $TFLIBDIR")
		os.Exit(2)
	}

	var err error
	switch mode {
	case "record":
		err = record(*root, *tf, *lib, *jobs, fl.Args())
	case "run":
		if len(argv) == 0 {
			usage()
		}
		l := ""
		if *stdlib {
			l = *lib
		}
		err = run(*root, argv, *name, l, *jobs, *verbose, fl.Args())
	case "bench":
		err = bench(argv, *tf, *lib, *stdlib, *scale, *count, *dump, fl.Args())
	case "stdlib-load":
		if len(argv) == 0 {
			usage()
		}
		err = stdlibLoad(argv, *lib)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func selected(c *Case, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, f := range filters {
		if strings.Contains(c.ID, f) || slices.Contains(c.Rules, f) {
			return true
		}
	}
	return false
}

func parallel(cases []*Case, jobs int, f func(*Case) (*Result, error)) (res []*Result, errs []error) {
	res, errs = make([]*Result, len(cases)), make([]error, len(cases))
	sem := make(chan struct{}, max(jobs, 1))
	var wg sync.WaitGroup
	for i, c := range cases {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			res[i], errs[i] = f(c)
			<-sem
		}()
	}
	wg.Wait()
	return
}

// record runs every selected case twice on tf and stores results that agree.
// A case that fails, crashes tf or differs between the runs keeps no
// expected result.
func record(root, tf, lib string, jobs int, filters []string) error {
	all, err := loadCases(root)
	if err != nil {
		return err
	}
	var sel []*Case
	for _, c := range all {
		if selected(c, filters) {
			sel = append(sel, c)
		}
	}
	res, errs := parallel(sel, jobs, func(c *Case) (*Result, error) {
		a, err := runTF(c, tf, lib)
		if err != nil {
			return nil, err
		}
		b, err := runTF(c, tf, lib)
		if err != nil {
			return nil, err
		}
		if d := diff(a, b); d != nil {
			return nil, fmt.Errorf("not deterministic: %s", strings.Join(d, "; "))
		}
		return a, nil
	})
	got := map[string]*Result{}
	bad := map[string]bool{}
	for i, c := range sel {
		if errs[i] != nil {
			bad[c.ID] = true
			fmt.Printf("NOT RECORDED %s: %v\n", c.ID, errs[i])
		} else {
			got[c.ID] = res[i]
		}
	}
	files := map[string][]string{}
	for _, c := range all {
		files[c.File] = append(files[c.File], c.ID)
	}
	for rel, ids := range files {
		p := expectedPath(root, rel)
		old, err := readExpected(p)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if old == nil {
			old = map[string]*Result{}
		}
		for _, id := range ids {
			if r := got[id]; r != nil {
				old[id] = r
			}
			if bad[id] {
				delete(old, id)
			}
		}
		if err := writeExpected(p, ids, old); err != nil {
			return err
		}
	}
	fmt.Printf("%d cases, %d recorded, %d not recorded\n", len(sel), len(got), len(bad))
	if len(bad) > 0 {
		return errors.New("some cases were not recorded")
	}
	return nil
}

func run(root string, argv []string, name, lib string, jobs int, verbose bool, filters []string) error {
	all, err := loadCases(root)
	if err != nil {
		return err
	}
	allowed, err := loadAllowed(root + "/allowed.json")
	if err != nil {
		return err
	}
	want := map[string]*Result{}
	read := map[string]bool{}
	var sel []*Case
	missing := 0
	for _, c := range all {
		if !selected(c, filters) {
			continue
		}
		if !read[c.File] {
			read[c.File] = true
			m, err := readExpected(expectedPath(root, c.File))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			for k, v := range m {
				want[k] = v
			}
		}
		if want[c.ID] == nil {
			fmt.Println("NO EXPECTED", c.ID)
			missing++
			continue
		}
		sel = append(sel, c)
	}
	res, errs := parallel(sel, jobs, func(c *Case) (*Result, error) { return runEngine(c, argv, lib) })
	pass, fail, allow := 0, 0, 0
	for i, c := range sel {
		var entry *Allowed
		for j := range allowed {
			if a := &allowed[j]; a.Case == c.ID && (a.Engine == "*" || a.Engine == name) {
				entry = a
			}
		}
		var d []string
		if errs[i] != nil {
			d = []string{"engine failure: " + errs[i].Error()}
		} else {
			d = diff(want[c.ID], res[i])
		}
		switch {
		case d == nil && entry == nil:
			pass++
			continue
		case d == nil:
			d = []string{"stale allowed.json entry: the engine now matches tf"}
		case entry != nil && errs[i] == nil && diff(&Result{entry.Shown, entry.Sent, entry.Status}, res[i]) == nil:
			allow++
			fmt.Printf("allowed %s: %s\n", c.ID, entry.Reason)
			continue
		}
		fail++
		fmt.Printf("FAIL %s [%s]\n", c.ID, strings.Join(c.Rules, " "))
		if verbose {
			for _, l := range d {
				fmt.Println("    " + l)
			}
		}
	}
	fmt.Printf("%d passed, %d failed, %d allowed, %d without expected result\n", pass, fail, allow, missing)
	if fail > 0 || missing > 0 {
		return errors.New("conformance failed")
	}
	return nil
}

// stdlibLoad loads the reference library's stdlib.tf into an engine. It
// passes when the engine survives, prints no diagnostic and still runs a
// command. The output can quote library text.
func stdlibLoad(argv []string, lib string) error {
	dir, err := tempDir()
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	a, err := startAdapter(argv, dir)
	if err != nil {
		return err
	}
	defer a.close()
	r, probe := &Result{}, &Result{}
	if err := a.call(request{Op: "library", LibDir: lib}, r); err != nil {
		return fmt.Errorf("FAIL: %w", err)
	}
	if err := a.call(request{Op: "type", Text: "/echo @@ALIVE"}, probe); err != nil {
		return fmt.Errorf("FAIL: %w", err)
	}
	_, msg := splitMessages(r.Shown)
	msg = slices.DeleteFunc(msg, func(l string) bool { return strings.HasPrefix(l, "% Loading commands from ") })
	for i, l := range msg {
		if i == 20 {
			fmt.Printf("  ... %d more\n", len(msg)-20)
			break
		}
		fmt.Println("  " + l)
	}
	if len(msg) > 0 || !slices.Contains(probe.Shown, "@@ALIVE") {
		return fmt.Errorf("FAIL: stdlib load: %d diagnostics, alive=%v", len(msg), slices.Contains(probe.Shown, "@@ALIVE"))
	}
	fmt.Println("PASS: stdlib.tf loaded with no diagnostics")
	return nil
}
