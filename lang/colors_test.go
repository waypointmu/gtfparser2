package lang

import "testing"

// Spec 32-color: the engine's color variables, made as they are looked up.
func TestColorVariables(t *testing.T) {
	in := New(nil)
	value := func(name string) string {
		v, _ := in.Var(name)
		return v.String()
	}
	if len(in.vars) == 0 || in.vars["start_color_red"] != nil {
		t.Fatal("made before use")
	}
	for name, want := range map[string]string{
		"start_color_red": "\x1b[31m", "start_color_bgbrightwhite": "\x1b[107m", "end_color": "\x1b[39;49;0m",
		"start_color_gray0": "\x1b[38;5;232m", "start_color_rgb123": "\x1b[38;5;67m", "start_color_bgrgb5": "\x1b[48;5;196m",
		"start_color_brightblack": "", "start_color_gray24": "", "start_color_rgb6": "", "start_color_gray07": "",
	} {
		if got := value(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	n := 0
	for _, name := range in.VarNames() {
		if colorName(name) {
			n++
		}
	}
	if n != 525 {
		t.Errorf("%d color variables", n)
	}

	// What a person set or unset before looking stays.
	in = New(nil)
	in.Type("/set start_color_red=x")
	in.Type("/unset start_color_blue")
	in.VarNames()
	if value("start_color_red") != "x" || value("start_color_blue") != "" {
		t.Errorf("red %q, blue %q", value("start_color_red"), value("start_color_blue"))
	}
	in.Type("/color_off")
	if value("start_color_red") != "" || value("start_color_rgb555") != "" || value("end_color") != "" {
		t.Error("/color_off left some")
	}
	in.Type("/color_on")
	if value("start_color_red") != "\x1b[31m" || value("start_color_blue") != "\x1b[34m" {
		t.Error("/color_on did not restore")
	}

	// Without 256 colors there are no more than the basic ones.
	in = New(nil)
	in.SetFeature("256colors", false)
	if value("start_color_gray1") != "" || value("start_color_gray") == "" {
		t.Error("256colors is not heeded")
	}

	// A macro of the name takes the command's place.
	in = New(nil)
	in.Type("/def color_off = /set mine=1")
	in.Type("/color_off")
	if value("mine") != "1" || value("start_color_red") == "" {
		t.Error("the person's /color_off did not run")
	}
}
