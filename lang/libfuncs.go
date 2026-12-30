package lang

import (
	"errors"
	"math"
	"strings"
)

// Functions the script library needs to load.

var errDomain = errors.New("argument out of domain")

func (in *Interp) registerLibraryFunctions() {
	def := func(name string, minArgs, maxArgs int, fn func(*Call, []Value) (Value, error)) {
		in.RegisterFunction(&Function{Name: name, Min: minArgs, Max: maxArgs, Fn: fn})
	}
	for name, f := range map[string]func(float64) float64{
		"sqrt": math.Sqrt, "exp": math.Exp, "ln": math.Log, "log10": math.Log10,
		"sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
		"asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
	} {
		def(name, 1, 1, func(c *Call, a []Value) (Value, error) {
			return finite(f(a[0].Float()), c.In.sigfigs())
		})
	}
	def("pow", 2, 2, func(c *Call, a []Value) (Value, error) {
		return finite(math.Pow(a[0].Float(), a[1].Float()), c.In.sigfigs())
	})
	def("systype", 0, 0, func(*Call, []Value) (Value, error) { return Str("unix"), nil })
	def("getopts", 1, 2, func(c *Call, a []Value) (Value, error) {
		init := Str("")
		if len(a) > 1 {
			init = a[1]
		}
		return Bool(c.In.getopts(c, a[0].String(), init, len(a) > 1)), nil
	})
}

func finite(x float64, sigfigs int) (Value, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return Value{}, errDomain
	}
	return floatValue(x, sigfigs), nil
}

// getopts takes the leading options off the macro's parameters and sets the
// local opt_x of each letter in spec: "x" a flag, "x:" a string, "x#" and "x@"
// a number. A string option's value is the rest of its word.
func (in *Interp) getopts(c *Call, spec string, init Value, reset bool) bool {
	args := c.f.args
	if args == nil || args.name == "" {
		in.report("", "getopts: not in a macro")
		return false
	}
	set := func(letter byte, v Value) {
		in.letVar(c.f, in.varCell("opt_"+string(letter)), c.f.scope, v)
	}
	kinds := map[byte]byte{}
	var usage strings.Builder
	for i := 0; i < len(spec); i++ {
		letter, kind := spec[i], byte(0)
		if i+1 < len(spec) && strings.IndexByte(":#@", spec[i+1]) >= 0 {
			i++
			kind = spec[i]
		}
		kinds[letter] = kind
		// Without an initial value, what the macro set beforehand stays.
		if reset {
			set(letter, init)
		}
		usage.WriteString(" -" + string(letter))
		switch kind {
		case ':':
			usage.WriteString("<string>")
		case '#', '@':
			usage.WriteString("<integer>")
		}
	}
	for args.count() > 0 {
		w := args.word(1)
		if w == "" || w[0] != '-' {
			break
		}
		if w == "-" || w == "--" {
			args.shift(1)
			break
		}
		// A quoted value may run on into later words.
		text, from, end := args.text, args.start[args.shifted], args.end[args.shifted]
		for i := from + 1; i < end; i++ {
			letter := text[i]
			kind, ok := kinds[letter]
			if !ok {
				args.shift(1)
				in.reportIn(args.name+" -"+string(letter), "invalid option")
				in.report("", "options:%s", usage.String())
				return false
			}
			if kind == 0 {
				set(letter, Int(1))
				continue
			}
			value := text[i+1 : end]
			after := end
			if value != "" && isQuote(value[0]) {
				if value, after, ok = quotedArg(text, i+1); !ok {
					in.reportIn(args.name+" -"+string(letter), "unmatched %c", text[i+1])
					return false
				}
				for end = after; end < len(text) && text[end] != ' ' && text[end] != '\t'; end++ {
				}
			}
			if kind == ':' {
				set(letter, Str(value))
			} else {
				p, err := in.compileExpr(value, in.typed())
				if err != nil || len(p.code) == 0 {
					in.reportIn(args.name+" -"+string(letter), "expression syntax error: expected operand, found end of body.")
					return false
				}
				set(letter, in.evalSync(c.f.who, p))
			}
			i = after - 1
		}
		for args.count() > 0 && args.start[args.shifted] < end {
			args.shift(1)
		}
	}
	return true
}
