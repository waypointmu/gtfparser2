package lang

// The terminal color variables (spec 32-color): start_color_*, start_color_bg*
// and end_color, ordinary variables that scripts set and unset. There are some
// 525 of them and most runs read none, so one is made with its default when
// its name is first looked up, and all of them when the variables are listed.
// /color_off and /color_on unset and restore them; a macro of either name
// takes the command's place.

import (
	"strconv"
	"strings"
)

var (
	basicColors  = [...]string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}
	brightColors = basicColors[1:] // bright black is "gray"
)

// colors is what the defaults depend on, taken when the first one is made and
// again by /color_on.
type colors struct {
	taken, listed bool
	cube, aixterm bool
}

// colorName reports a name that may be a color variable's.
func colorName(name string) bool {
	return name == "end_color" || strings.HasPrefix(name, "start_color_")
}

func (in *Interp) takeColors() {
	in.colors.taken = true
	in.colors.cube = in.feature("256colors")
	term := in.vars["TERM"]
	in.colors.aixterm = term != nil && term.isSet && strings.Contains(term.global.String(), "aixterm")
}

// colorDefault is the value the variable starts with, if it is a color
// variable under the present conditions.
func (in *Interp) colorDefault(name string) (string, bool) {
	if !colorName(name) {
		return "", false
	}
	if !in.colors.taken {
		in.takeColors()
	}
	sgr := func(n int) (string, bool) { return "\x1b[" + strconv.Itoa(n) + "m", true }
	if name == "end_color" {
		if in.colors.aixterm {
			return "\x1b[97;40;0m", true
		}
		return "\x1b[39;49;0m", true
	}
	s := name[len("start_color_"):]
	s, bg := strings.CutPrefix(s, "bg")
	back := 0
	if bg {
		back = 10
	}
	for i, c := range basicColors {
		if s == c {
			if c == "white" && in.colors.aixterm {
				return sgr(97 + back)
			}
			return sgr(30 + i + back)
		}
	}
	if s == "gray" {
		return sgr(90 + back)
	}
	if c, ok := strings.CutPrefix(s, "bright"); ok {
		for i, name := range brightColors {
			if c == name {
				return sgr(91 + i + back)
			}
		}
		return "", false
	}
	if !in.colors.cube {
		return "", false
	}
	index := -1
	if n, ok := strings.CutPrefix(s, "gray"); ok {
		if i, err := strconv.Atoi(n); err == nil && i >= 0 && i < 24 && strconv.Itoa(i) == n {
			index = 232 + i
		}
	} else if d, ok := strings.CutPrefix(s, "rgb"); ok && (len(d) == 1 || len(d) == 3) && strings.Trim(d, "012345") == "" {
		// One digit is the red level alone.
		if len(d) == 1 {
			d += "00"
		}
		index = 16 + 36*int(d[0]-'0') + 6*int(d[1]-'0') + int(d[2]-'0')
	}
	if index < 0 {
		return "", false
	}
	return "\x1b[" + strconv.Itoa(38+back) + ";5;" + strconv.Itoa(index) + "m", true
}

// colorNames lists the color variables under the present conditions.
func (in *Interp) colorNames() []string {
	if !in.colors.taken {
		in.takeColors()
	}
	names := []string{"end_color"}
	add := func(s string) { names = append(names, "start_color_"+s, "start_color_bg"+s) }
	for _, c := range basicColors {
		add(c)
	}
	add("gray")
	for _, c := range brightColors {
		add("bright" + c)
	}
	if !in.colors.cube {
		return names
	}
	for i := range 24 {
		add("gray" + strconv.Itoa(i))
	}
	for i := range 216 {
		add("rgb" + strconv.Itoa(i/36) + strconv.Itoa(i/6%6) + strconv.Itoa(i%6))
	}
	for i := range 6 {
		add("rgb" + strconv.Itoa(i))
	}
	return names
}

// lookupVar is in.vars[name], making a color variable that was not looked up
// before. Every lookup of a name a script or host gives goes through it.
func (in *Interp) lookupVar(name string) *VarCell {
	if c := in.vars[name]; c != nil || !colorName(name) {
		return c
	}
	if _, ok := in.colorDefault(name); !ok {
		return nil
	}
	return in.varCell(name)
}

// allColors makes the color variables that are not there, before the
// variables are listed.
func (in *Interp) allColors() {
	if in.colors.listed {
		return
	}
	in.colors.listed = true
	for _, name := range in.colorNames() {
		in.varCell(name)
	}
}

// colorCommand is /color_on or /color_off.
func (in *Interp) colorCommand(on bool) func(*Call) Value {
	return func(c *Call) Value {
		// Those not looked at yet are made as they were, so that hooks hear
		// of each change.
		in.allColors()
		if on {
			in.takeColors()
		}
		for _, name := range in.colorNames() {
			cell := in.varCell(name)
			var err error
			if on {
				v, _ := in.colorDefault(name)
				err = in.setGlobal(c.f.who, cell, Str(v), in.site())
			} else {
				_, err = in.unset(c.f.who, cell)
			}
			if err != nil {
				return c.err("%s", err)
			}
		}
		args := c.Args
		c.Args = "redraw"
		v := in.cmds["dokey"].builtin.fn(c)
		c.Args = args
		return v
	}
}
