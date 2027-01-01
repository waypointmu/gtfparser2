package main

// The test host's side of the world and client built-ins. The
// reference defines world "w" before it loads any script, and is connected to
// at most that one.

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/lang"
)

var testWorld = lang.WorldDef{Name: "w", Host: "127.0.0.1", Port: "<port>"} // as the runner writes the recorded one

func (h *host) def(name string) int {
	return slices.IndexFunc(h.defs, func(w lang.WorldDef) bool { return strings.EqualFold(w.Name, name) })
}

// define keeps w; a world defined again keeps what the new one leaves blank.
func (h *host) define(w lang.WorldDef) {
	i := h.def(w.Name)
	if i < 0 {
		h.defs = append(h.defs, w)
		return
	}
	old := &h.defs[i]
	for _, f := range [][2]*string{{&old.Type, &w.Type}, {&old.Host, &w.Host}, {&old.Port, &w.Port},
		{&old.Character, &w.Character}, {&old.Password, &w.Password}, {&old.File, &w.File}, {&old.SrcHost, &w.SrcHost}} {
		if *f[1] != "" {
			*f[0] = *f[1]
		}
	}
}

func (h *host) WorldList() []lang.WorldDef { return slices.Clone(h.defs) }

func (h *host) RemoveWorld(name string) error {
	if h.connected(name) >= 0 {
		return lang.ErrWorldInUse
	}
	if i := h.def(name); i >= 0 {
		h.defs = slices.Delete(h.defs, i, i+1)
	}
	h.worlds = slices.DeleteFunc(h.worlds, func(w string) bool { return strings.EqualFold(w, name) })
	return nil
}

func (h *host) RenameWorld(old, name string) error {
	if i := h.def(old); i >= 0 {
		h.defs[i].Name = name
	}
	for i, w := range h.worlds {
		if strings.EqualFold(w, old) {
			h.worlds[i] = name
		}
	}
	for i, w := range h.open {
		if strings.EqualFold(w, old) {
			h.open[i] = name
		}
	}
	if strings.EqualFold(h.world, old) {
		h.world = name
	}
	if strings.EqualFold(h.main, old) {
		h.main = name
	}
	return nil
}

func (h *host) Sockets() ([]lang.Socket, bool) {
	var list []lang.Socket
	for _, w := range h.open {
		list = append(list, lang.Socket{World: w, Connected: true, Current: strings.EqualFold(w, h.world)})
	}
	return list, true
}

func (h *host) Foreground(world string) error {
	h.world = world
	return nil
}

func (h *host) SetPrompt(string, string) bool { return true }

func (h *host) Bell() bool { return true }

func (h *host) Client(action, _ string) error {
	if action == "localecho" {
		return nil
	}
	return lang.ErrUnsupported
}

// logFile is one open log: selector is "-l", "-i", "-g", "-w<world>" or "".
type logFile struct{ selector, path string }

func (h *host) Logs() []string {
	var out []string
	for _, l := range h.logs {
		what := "output"
		switch {
		case l.selector == "-i":
			what = "input"
		case l.selector == "-g":
			what = "global output"
		case strings.HasPrefix(l.selector, "-w"):
			what = "output from " + l.selector[2:]
		}
		out = append(out, what+" to "+l.path)
	}
	return out
}

// Log starts a log, or with no file name stops the logs of the selector, all
// of them for "".
func (h *host) Log(selector, path string) error {
	if path == "" {
		h.logs = slices.DeleteFunc(h.logs, func(l logFile) bool { return selector == "" || l.selector == selector })
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	h.logs = append(h.logs, logFile{selector, path})
	return nil
}

// log appends line to the logs that take lines of kind: "-l" local output,
// "-i" typed input or "-w" the world's lines.
func (h *host) log(kind, line string) {
	for _, l := range h.logs {
		takes := l.selector == kind || l.selector == "" && kind != "-i" || l.selector == "-g" && kind != "-i" ||
			kind == "-w" && strings.HasPrefix(l.selector, "-w")
		if !takes {
			continue
		}
		f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			_, err = fmt.Fprintln(f, line)
			err = errors.Join(err, f.Close())
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "log:", err)
		}
	}
}
