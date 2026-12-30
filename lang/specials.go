package lang

// The special variables and their defaults, as `/listvar -s` and `/set` show
// them on a bare tf. Defaults that tf takes from its terminal (wrapsize,
// isize, visual) are those of an 80-column terminal without a visual screen; a
// host changes them with SetVar or DefineSpecial.

var (
	onOff    = []string{"off", "on"}
	offOnAll = []string{"off", "on", "all"}
	blocking = []string{"blocking", "nonblocking"}
)

// The on/off settings, by their default.
var switchesOn = []string{"background", "backslash", "beep", "bg_output", "borg", "expand_tabs", "gag",
	"hilite", "hook", "insert", "keepalive", "login", "mccp", "oldslash", "optimize", "redef", "shpause",
	"ssl_continue", "ssl_verbose", "virtscreen", "warn_5keys", "warn_curly_re", "warn_def_B",
	"warn_status", "wrap"}

// gmcp, atcp, msdp and option102 can be turned on, which tf refuses: hosts
// implement those protocols.
var switchesOff = []string{"ansi_log", "atcp", "cleardone", "clearfull", "defcompile", "expnonvis", "gmcp",
	"interactive", "istrip", "kecho", "keypad", "lp", "lpquote", "more", "msdp", "option102", "pedantic",
	"qecho", "quiet", "quitdone", "scroll", "secho", "snarf", "sockmload", "ssl_insecure", "telopt", "visual",
	"watchdog", "watchname", "wraplog"}

// coreSpecials are the special variables of a new interpreter. Other packages
// add theirs with DefineSpecial.
var coreSpecials = func() []Special {
	var out []Special
	add := func(kind SpecialKind, pairs ...string) {
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, Special{Name: pairs[i], Kind: kind, Default: pairs[i+1]})
		}
	}
	enum := func(words []string, def string, names ...string) {
		for _, n := range names {
			out = append(out, Special{Name: n, Kind: SpecialEnum, Default: def, Words: words})
		}
	}
	enum(onOff, "on", switchesOn...)
	enum(onOff, "off", switchesOff...)
	enum(offOnAll, "off", "cecho", "iecho", "mecho")
	enum(blocking, "nonblocking", "connect", "gethostbyname")
	enum([]string{"off", "on", "old"}, "off", "bamf")
	enum([]string{"LF", "CR", "CRLF"}, "LF", "binary_eol")
	enum([]string{"raw", "print", "ansi_strip", "ansi_attr", "debug"}, "ansi_attr", "emulation")
	enum([]string{"simple", "glob", "regexp", "substr"}, "glob", "matching")
	enum([]string{"off", "on", "nonprint"}, "nonprint", "meta_esc")
	enum([]string{"off", "on", "full"}, "off", "sub")
	enum([]string{"off", "on", "always", "clear"}, "on", "textdiv")

	// max_iter is ours; tf has no such setting.
	add(SpecialInt, "gpri", "0", "hpri", "0", "max_hook", "1000", "max_instr", "1000000", "max_iter", "100",
		"max_kbnum", "999", "max_recur", "100", "max_trig", "1000", "refreshtime", "100000", "sigfigs", "15",
		"ssl_depth", "10", "wrappunct", "10", "wrapsize", "79", "wrapspace", "4")
	add(SpecialPositive, "histsize", "1000", "isize", "3", "sidescroll", "999999", "status_height", "1",
		"tabsize", "8")
	add(SpecialDuration, "alert_time", "5.0", "maildelay", "0:01", "prompt_wait", "0.25", "ptime", "1.0")
	add(SpecialAttr, "alert_attr", "Br", "cecho_attr", "Cgreen", "hiliteattr", "B", "iecho_attr", "Cred")
	add(SpecialString, "default_charset", "UTF-8", "log_prefix", "%t # ", "log_time_format", "%H:%M:%S",
		"mprefix", "+", "proxy_port", "23", "status_pad", "_", "textdiv_str", "=====", "time_format", "%H:%M",
		"wordpunct", "_")
	return out
}()

// badAttr gives the character at which s stops being an attribute list.
func badAttr(s string) (byte, bool) {
	if _, ok := parseAttrs(s, ""); ok {
		return 0, false
	}
	for i := 1; i <= len(s); i++ {
		if c := s[i-1]; c != 'C' && c != '@' {
			if _, ok := parseAttrs(s[:i], ""); !ok {
				return c, true
			}
		}
	}
	return s[len(s)-1], true
}
