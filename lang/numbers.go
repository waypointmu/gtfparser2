package lang

// Permanent numbers of the built-in commands and functions, used by compiled
// code in place of their names. The lists are append-only: a number is never
// changed or given to another name, even if its built-in goes away. The table
// is also kept in testdata/builtin_numbers.txt, and a test fails when the two
// differ or a built-in has no number.

var commandNumbers = []string{
	":", "break", "def", "echo", "eval", "exit", "false", "features", "gag", "hilite",
	"hook", "kill", "let", "list", "load", "ps", "purge", "quote", "repeat", "result",
	"return", "send", "set", "setenv", "shift", "status_add", "status_clear", "status_edit", "status_rm", "test",
	"trigger", "trigpc", "true", "undef", "undefn", "unset", "version", "whence", "addworld", "dc",
	"sys",
	"save", "edit", "bind", "unbind", "dokey", "input", "recall", "recordline",
	"histsize", "limit", "relimit", "unlimit", "log", "unworld", "renameworld", "saveworld",
	"listworlds", "connect", "fg", "listsockets", "liststreams", "prompt", "substitute", "calllua",
	"loadlua", "purgelua", "python", "python_call", "python_kill", "python_load", "control", "squat",
	"listvar", "export", "require", "loaded", "quit", "suspend", "reboot", "core",
	"help", "restrict", "lcd", "sh", "beep", "localecho", "watchdog", "watchname",
	"interop", "offer",
	"throw", "await", "async", "on", "emit", "unoffer",
	"lane", "deny", "allow", "protect", "lockset", "grant",
	"ver", "seams",
	"ondone", "unload",
	"for_range", "script", "profile",
	"loadcall",
	"color_on", "color_off",
	"ref",
	"~yield_to_host",
}

var functionNumbers = []string{
	"abs", "acos", "asin", "atan", "char", "cos", "echo", "eval", "exp", "features",
	"filename", "fwrite", "getopts", "keycode", "ln", "log10", "mod", "pow", "regmatch", "replace",
	"send", "sin", "sqrt", "status_fields", "status_width", "strcat", "strlen", "strrep", "strstr", "substitute",
	"substr", "systype", "tan", "test", "tfclose", "tfflush", "tfopen", "tfread", "tfreadable", "tfwrite",
	"time", "tolower", "toupper", "trunc", "whatis", "moresize",
	"addworld",
	"strchr", "strrchr", "strcmp", "strncmp", "pad", "ascii", "rand", "getpid",
	"gethostname", "macro_origin", "current_origin", "ftime", "mktime", "cputime", "decode_attr", "encode_attr",
	"decode_ansi", "encode_ansi", "strip_attr", "strcmpattr", "columns", "lines", "winlines", "isatty",
	"morepaused", "morescroll", "atcp", "calllua", "gmcp", "msdp", "option102", "python",
	"kbhead", "kbtail", "kbpoint", "kblen", "kbgoto", "kbdel", "kbcharback", "kbcharfwd",
	"kbwordleft", "kbwordright", "kbmatch", "nread", "read", "nlog", "nmail", "prompt",
	"fake_recv", "world_info", "fg_world", "is_connected", "is_open", "nactive", "sidle", "idle",
	"control", "control_mine", "recall", "strwidth",
	"file_private", "macro_enable", "export_call", "profile_data", "test_mode",
	"file_mkdir",
}

var commandNumber, functionNumber = numberOf(commandNumbers), numberOf(functionNumbers)

func numberOf(names []string) map[string]int {
	m := make(map[string]int, len(names))
	for i, n := range names {
		m[n] = i
	}
	return m
}
