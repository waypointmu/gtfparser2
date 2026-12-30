package main

// Normalisation and comparison. Everything that is changed or ignored is
// listed here and in README.md; nothing else is.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Places holds the run-dependent strings of one case run.
type Places struct{ Dir, Lib, Port, Peer string }

// normalize replaces the run-dependent strings:
//
//	N1 the case's temporary directory  -> <dir>
//	N2 the script library directory    -> <lib>
//	N3 the fake game server's port     -> <port>
func normalize(r *Result, p Places) {
	var pairs []string
	for _, x := range [][2]string{{p.Dir, "<dir>"}, {p.Lib, "<lib>"}, {p.Port, "<port>"}, {p.Peer, "<port2>"}} {
		if x[0] != "" {
			pairs = append(pairs, x[0], x[1])
		}
	}
	rep := strings.NewReplacer(pairs...)
	for i := range r.Shown {
		r.Shown[i] = rep.Replace(r.Shown[i])
	}
	for i := range r.Sent {
		r.Sent[i] = rep.Replace(r.Sent[i])
	}
}

// sortWorlds puts the lines sent to the second world ("v> ...") after those of
// the first: the order between two connections is not observable.
func sortWorlds(r *Result) {
	slices.SortStableFunc(r.Sent, func(a, b string) int {
		x, y := strings.HasPrefix(a, "v> "), strings.HasPrefix(b, "v> ")
		switch {
		case x == y:
			return 0
		case y:
			return -1
		}
		return 1
	})
}

// dropScreen removes what two-world cases do not compare: connecting, and tf
// replaying a world's screen when /fg returns to it, are the host's business.
func dropScreen(r *Result) {
	r.Shown = slices.DeleteFunc(r.Shown, func(l string) bool {
		return strings.HasPrefix(l, "@@CONN") || strings.HasPrefix(l, "% Trying to connect to ") ||
			strings.HasPrefix(l, "% Connected to ") || strings.TrimSpace(l) == ""
	})
}

// splitMessages separates diagnostics ("% ...") from other shown lines.
// Spec rule ERR-10: tests must not depend on the order between the two.
func splitMessages(lines []string) (out, msg []string) {
	for _, l := range lines {
		if strings.HasPrefix(l, "% ") {
			msg = append(msg, l)
		} else {
			out = append(out, l)
		}
	}
	return
}

func diff(want, got *Result) []string {
	var d []string
	add := func(name string, w, g []string) {
		if !slices.Equal(w, g) {
			d = append(d, fmt.Sprintf("%s: want %q", name, w), fmt.Sprintf("%s:  got %q", name, g))
		}
	}
	wo, wm := splitMessages(want.Shown)
	gop, gm := splitMessages(got.Shown)
	add("output", wo, gop)
	add("messages", wm, gm)
	add("sent", want.Sent, got.Sent)
	if want.Status != got.Status {
		d = append(d, fmt.Sprintf("status: want %q got %q", want.Status, got.Status))
	}
	return d
}

// Allowed is one listed difference. Shown, Sent and Status pin what the
// engine must produce instead; any other result is still a mismatch.
type Allowed struct {
	Case   string   `json:"case"`
	Engine string   `json:"engine"` // engine name given with -name, or "*"
	Reason string   `json:"reason"`
	Shown  []string `json:"shown"`
	Sent   []string `json:"sent"`
	Status string   `json:"status"`
}

func loadAllowed(path string) ([]Allowed, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a []Allowed
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, e := range a {
		if e.Case == "" || e.Engine == "" || strings.TrimSpace(e.Reason) == "" {
			return nil, fmt.Errorf("%s: every entry needs case, engine and reason", path)
		}
	}
	return a, nil
}

// forbidden reports why a reference result must not be recorded: a crash or
// an internal error is a tf defect, never expected behaviour (ERR-9).
func forbidden(r *Result) string {
	for _, l := range r.Shown {
		low := strings.ToLower(l)
		for _, s := range []string{"internal error", "core dumped", "segmentation", "sigsegv", "sigbus", "sigabrt", "sigfpe", "please report", "tf crashed"} {
			if strings.Contains(low, s) {
				return "tf printed " + fmt.Sprintf("%q", l)
			}
		}
	}
	return ""
}
