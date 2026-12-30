package lang

// Macros as data, for an application's lists and editors.

// MacroInfo is a macro as it stands. A pattern or sequence is as written; ""
// means the macro has none.
type MacroInfo struct {
	Number     int
	Name, Body string
	At         Location // where it was defined
	World      string   // -w; "" is every world

	Trigger   string // -t
	Match     string // "simple", "glob", "regexp" or "substr"
	Hook      string // -h: events, then the pattern
	Key       string // -b: the sequence
	KeyName   string // -B: the key's name
	Attrs     string // -a
	Partial   string // -P
	Condition string // -E
	WorldType string // -T

	Priority, Chance, Shots int // Shots 0 is unlimited
	FallThrough             bool
	Quiet, Invisible        bool
	Disabled                bool // by SetEnabled
	// Used counts runs by name, trigger, hook and key.
	Used [4]int

	Lane   string // the lane it runs in
	Origin string // package or script it came from, if any
}

// KeyBinding is one bound key.
type KeyBinding struct {
	Key     string // the sequence, as written
	KeyName string // or the key's name
	Number  int    // the macro that runs
	Body    string
}

// Describe is m as data.
func (in *Interp) Describe(m *Macro) MacroInfo {
	s := &m.spec
	i := MacroInfo{Used: m.used, Number: m.Num, Name: m.Name, Body: m.Body, At: in.MacroLocation(m), World: s.world,
		Trigger: m.option('t'), Hook: m.option('h'), Key: m.option('b'), KeyName: m.option('B'),
		Attrs: m.option('a') + m.option('f'), Partial: m.option('P'), Condition: m.option('E'), WorldType: m.option('T'),
		Disabled: m.disabled, Priority: s.priority, Chance: s.chance, Shots: s.shots, FallThrough: s.fall, Quiet: s.quiet,
		Invisible: m.has('i') || m.has('I'), Lane: in.Policy.LaneName(m.Principal), Origin: m.Principal.Origin()}
	if i.Trigger != "" || i.Hook != "" {
		i.Match = in.style(m)
	}
	return i
}

// KeyBindings is what each bound key runs, oldest binding first: of two
// macros on one key only the newer is listed.
func (in *Interp) KeyBindings() []KeyBinding {
	var out []KeyBinding
	at := map[[2]string]int{}
	for _, m := range in.Macros() {
		k := [2]string{m.option('b'), m.option('B')}
		if k == ([2]string{}) {
			continue
		}
		b := KeyBinding{Key: k[0], KeyName: k[1], Number: m.Num, Body: m.Body}
		k[0] = keyBytes(k[0]) // one key however it is written
		if n, ok := at[k]; ok {
			out[n] = b
			continue
		}
		at[k] = len(out)
		out = append(out, b)
	}
	return in.namedBindings(out, func(keys string) bool {
		_, ok := at[[2]string{keys, ""}]
		return ok
	})
}
