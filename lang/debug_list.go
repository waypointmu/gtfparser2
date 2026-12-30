package lang

// What a debugger lists and controls: sources, definitions, scripts and tasks
// (SEAM-DT-50 to -56). Results are copies, filtered by the viewer.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// statementsOf is the statement positions of a loaded file, read from its
// text: each logical line, and the statements of a /def body written there.
// Bodies nested further are found when they run.
func (in *Interp) statementsOf(id FileID) []Position {
	src := &Source{Name: in.reg.files[id].Name, File: id}
	text, ok := in.textOf(id)
	if u := in.compiledFiles[id]; u != nil && !ok {
		// Without the source, the symbol file has them.
		var out []Position
		if f := u.symbols(); f != nil {
			for _, p := range f.statements {
				out = append(out, Position{src, p.line, p.col})
			}
		}
		return out
	}
	return in.statementsIn(src, text)
}

// statementsIn is the statement positions of a text.
func (in *Interp) statementsIn(src *Source, content string) []Position {
	r := newLineReader(src, content, func(int, string) {})
	var out []Position
	for {
		l, _, ok := r.read()
		if !ok {
			break
		}
		start := len(l.text) - len(strings.TrimLeft(l.text, " \t"))
		if start >= len(l.text) {
			continue
		}
		out = append(out, l.smap.Position(start))
		off := defBody(l.text)
		if off < 0 {
			continue
		}
		out = in.bodyStatements(out, l.text[off:], l.smap.Slice(off), 0)
	}
	slices.SortStableFunc(out, func(a, b Position) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Column - b.Column
	})
	return out
}

// defBody is where the body starts in "/def [options] name = body", or -1.
func defBody(s string) int {
	i := 0
	blanks := func() {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
	}
	blanks()
	if !strings.HasPrefix(s[i:], "/def") || i+4 >= len(s) || s[i+4] != ' ' && s[i+4] != '\t' {
		return -1
	}
	i += 4
	for blanks(); i < len(s) && s[i] == '-'; blanks() {
		var quote byte
		for ; i < len(s); i++ {
			switch c := s[i]; {
			case c == '\\':
				i++
				continue
			case quote != 0:
				if c == quote {
					quote = 0
				}
				continue
			case c == '"' || c == '\'' || c == '`':
				quote = c
				continue
			case c != ' ' && c != '\t':
				continue
			}
			break
		}
	}
	for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '=' {
		i++
	}
	if blanks(); i >= len(s) || s[i] != '=' {
		return -1
	}
	i++
	blanks()
	return i
}

func (d *Debugger) fileHidden(id FileID) bool {
	return d.in.add.fileRanks[id] > d.rank && d.ruled()
}

// Script is one loaded file.
type Script struct {
	File     string `json:"file"`
	Lane     string `json:"lane,omitempty"`
	Loads    int    `json:"loads"`
	Macros   int    `json:"macros"`
	Triggers int    `json:"triggers"`
	Hooks    int    `json:"hooks"`
	Timers   int    `json:"timers"`
	Hidden   bool   `json:"hidden,omitempty"` // its text is not shown
}

// Scripts lists the loaded files and what each still owns.
func (d *Debugger) Scripts() []Script {
	in := d.in
	out := []Script{}
	for _, f := range in.reg.files[1:] {
		if _, loaded := in.add.parents[f.ID]; !loaded || f.Loads == 0 {
			continue
		}
		s := Script{File: f.Name, Lane: f.Lane, Loads: f.Loads, Hidden: d.fileHidden(f.ID)}
		for _, m := range in.numbered {
			if m.Site == 0 || in.reg.sites[m.Site].file != f.ID || d.private(m.def()) {
				continue
			}
			s.Macros++
			if m.isTrigger() {
				s.Triggers++
			}
			if m.spec.events != 0 || m.spec.user != "" {
				s.Hooks++
			}
		}
		for _, p := range in.procs {
			if p.Site != 0 && in.reg.sites[p.Site].file == f.ID {
				s.Timers++
			}
		}
		out = append(out, s)
	}
	return out
}

// SourceText is a file as it was loaded.
func (d *Debugger) SourceText(file string) (string, error) {
	id := d.in.fileNamed(file)
	text, ok := d.in.textOf(id)
	switch {
	case !ok && d.in.compiledFiles[id] != nil:
		return "", fmt.Errorf("%s: compiled; no source that matches was found", file)
	case !ok:
		return "", fmt.Errorf("%s: not loaded", file)
	case d.fileHidden(id):
		return "", errors.New("that file is above the viewer's lane")
	}
	return d.redact(text), nil
}

// Statements is where the statements of a loaded file are.
func (d *Debugger) Statements(file string) ([]Location, error) {
	id := d.in.fileNamed(file)
	if d.in.compiledFiles[id] == nil || d.fileHidden(id) {
		if _, err := d.SourceText(file); err != nil {
			return nil, err
		}
	}
	var out []Location
	for _, p := range d.in.statementsOf(d.in.fileNamed(file)) {
		out = append(out, Location{File: p.Source.Name, Line: p.Line})
	}
	return out, nil
}

// Definition is a macro, trigger or hook as it stands.
type Definition struct {
	Num      int      `json:"num"`
	Name     string   `json:"name,omitempty"`
	Kinds    []string `json:"kinds,omitempty"`
	Body     string   `json:"body,omitempty"`
	Options  []string `json:"options,omitempty"`
	World    string   `json:"world,omitempty"`
	Priority int      `json:"priority,omitempty"`
	Chance   int      `json:"chance,omitempty"`
	Shots    int      `json:"shots,omitempty"`
	Fall     bool     `json:"fall,omitempty"`
	Quiet    bool     `json:"quiet,omitempty"`
	Lane     string   `json:"lane,omitempty"`
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Hidden   bool     `json:"hidden,omitempty"`
	Enabled  bool     `json:"enabled"` // false: SetEnabled or macro_enable stopped it
	// Runs counts runs by name, trigger, hook and key.
	Runs [4]int `json:"runs"`
}

// Definitions lists what the viewer may see, by number.
func (d *Debugger) Definitions() []Definition {
	out := []Definition{}
	for _, m := range d.in.Macros() {
		v := d.macroVisibility(m)
		if v == absent {
			continue
		}
		e := Definition{Num: m.Num, Name: m.Name, Lane: d.in.Policy.SelfLane(m.Principal), Enabled: !m.disabled}
		if v == nameOnly {
			e.Hidden = true
			out = append(out, e)
			continue
		}
		at := d.in.Location(m.Site)
		e.Runs = m.used
		e.Kinds, e.Body, e.File, e.Line = m.kinds(), d.redact(cut(m.Body)), at.File, at.Line
		for _, o := range m.Options {
			e.Options = append(e.Options, "-"+string(o.Letter)+o.Arg)
		}
		s := m.spec
		e.World, e.Priority, e.Chance, e.Shots, e.Fall, e.Quiet = s.world, s.priority, s.chance, s.shots, s.fall, s.quiet
		out = append(out, e)
	}
	return out
}

// DebugTask is a timer, a quote or a script that waits.
type DebugTask struct {
	ID      int    `json:"id"` // as /ps and /kill have it
	Kind    string `json:"kind"`
	State   string `json:"state"`
	World   string `json:"world,omitempty"`
	Lane    string `json:"lane,omitempty"`
	Command string `json:"command,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	NextMS  int64  `json:"nextMs,omitempty"` // until it is due
	Left    int    `json:"left,omitempty"`   // -1: no limit
}

// Tasks lists timers, quotes and waiting scripts of the viewer's lane or lower.
func (d *Debugger) Tasks() []DebugTask {
	in := d.in
	who := d.principal()
	out := []DebugTask{}
	for _, p := range in.procs {
		if d.ruled() && !in.mayControl(who, p) {
			continue
		}
		at := in.Location(p.Site)
		t := DebugTask{ID: p.PID, Kind: "repeat", State: "waiting", World: p.World, Lane: in.Policy.SelfLane(p.who),
			Command: d.redact(cut(p.Command)), File: at.File, Line: at.Line, Left: p.Left}
		if p.Quote {
			t.Kind = "quote"
		}
		if !p.OnPrompt {
			t.NextMS = p.Next.Sub(in.Now()).Milliseconds()
		}
		out = append(out, t)
	}
	if a := in.async; a != nil {
		for _, w := range a.tasks {
			if w.dead || d.ruled() && !may(who, w.who) {
				continue
			}
			at := in.Location(w.at)
			t := DebugTask{ID: w.pid, Kind: "wait", State: "waiting", World: w.world.String(),
				Lane: in.Policy.SelfLane(w.who), File: at.File, Line: at.Line}
			if w.op != nil {
				t.Command = w.op.kind
			}
			out = append(out, t)
		}
	}
	return out
}

// Kill stops a timer, quote or waiting script, under /kill's lane rules.
func (d *Debugger) Kill(id int) error {
	in := d.in
	if p := in.process(id); p != nil {
		if d.ruled() && !in.mayControl(d.principal(), p) {
			return errors.New("permission denied")
		}
		in.endProcess(p)
		return nil
	}
	if t := in.taskByPID(id); t != nil && !t.dead {
		if d.ruled() && !may(d.principal(), t.who) {
			return errors.New("permission denied")
		}
		in.cancel(t)
		return nil
	}
	return fmt.Errorf("no task %d", id)
}

// Unload removes what a file created, with the viewer's authority. A paused
// run that is in the file finishes unless stopRunning is set.
func (d *Debugger) Unload(file string, stopRunning bool) (UnloadReport, error) {
	in := d.in
	var files []string
	for _, f := range d.stack() {
		if listed(f) {
			at := f.position()
			files = append(files, in.sourceFile(at.Source))
		}
	}
	r, err := in.unload(d.principal(), file)
	if err != nil {
		return r, err
	}
	for _, id := range r.Files {
		if stopRunning && slices.Contains(files, id) && d.Paused() {
			d.Abort()
			break
		}
	}
	return r, nil
}

// SecretInput reports that what is typed for world is not to be shown.
func (d *Debugger) SecretInput(world string) bool {
	w := d.in.spaces[strings.ToLower(world)]
	return w != nil && w.secret
}
