package lang

import (
	"math"
	"strconv"
	"strings"
	"unsafe"
)

// Kind is the type of a Value (EXP-1).
type Kind uint8

const (
	KString Kind = iota
	KInt
	KDecimal // fixed point, 6 fraction digits; also durations
	KATime   // clock time
	KFloat
	KEnum
	kRef // internal: a variable reference on the value stack
)

var kindNames = [...]string{"string", "int", "decimal", "atime", "float", "enum", "ref",
	"list", "map", "set", "queue", "table", "patset"} // data_value.go

func (k Kind) String() string { return kindNames[k] }

// numCache records what a string parses as, so it is parsed once.
type numCache uint8

const (
	ncNone numCache = iota
	ncInt
	ncDecimal
	ncFloat
)

// Value is a script value. Text is kept exactly as written; a number parsed
// from it is cached beside it. Values are copied, never shared.
type Value struct {
	kind  Kind
	cache numCache
	frac  int32  // decimal, atime: millionths, with the sign of n; container: see own
	n     int64  // int, the integer part of a decimal or atime, or float64 bits
	s     string // string text, or the printed form of a number (may be empty until asked)
	// ref is the *VarCell of a kRef or the *version of a container; kind
	// tells which. Use cell() and obj().
	ref unsafe.Pointer
}

func (v *Value) cell() *VarCell { return (*VarCell)(v.ref) }

func (v *Value) obj() *version { return (*version)(v.ref) }

// isData reports a container.
func (v *Value) isData() bool { return v.kind > kRef }

// How a variable holds its container, kept in frac. Only a variable's own slot
// is ever marked: every copy taken from it is shared (VarCell.value).
const (
	shared int32 = iota // others may hold the version
	own                 // only this slot does: change it in place
	lent                // own, and a change is in progress
)

// share marks a container as held more than once.
func (v *Value) share() {
	if v.kind > kRef {
		v.frac = shared
	}
}

const usec = 1000000

// Str returns a string value.
func Str(s string) Value { return Value{kind: KString, s: s} }

// Int returns an integer value.
func Int(n int64) Value { return Value{kind: KInt, n: n} }

// Bool returns 1 or 0.
func Bool(b bool) Value {
	if b {
		return Value{kind: KInt, n: 1, s: "1"}
	}
	return Value{kind: KInt, n: 0, s: "0"}
}

// fixed returns a fixed-point value: a signed 64-bit integer part and
// millionths of the same sign (EXP-26).
func fixed(k Kind, whole int64, frac int32) Value {
	return Value{kind: k, n: whole, frac: frac, s: formatDecimal(whole, frac)}
}

// decimal returns a fixed-point value from microseconds.
func decimal(us int64) Value { return fixed(KDecimal, us/usec, int32(us%usec)) }

func atime(us int64) Value { return fixed(KATime, us/usec, int32(us%usec)) }

// floatValue formats at once, so that the %sigfigs in force at the time of
// computing applies (EXP-27).
func floatValue(f float64, sigfigs int) Value {
	return Value{kind: KFloat, n: int64(math.Float64bits(f)), s: formatFloat(f, sigfigs)}
}

// Kind returns the value's type.
func (v Value) Kind() Kind { return v.kind }

// String returns the text of the value.
func (v Value) String() string {
	if v.s != "" || v.kind == KString || v.kind == KEnum {
		return v.s
	}
	switch v.kind {
	case KInt:
		return strconv.FormatInt(v.n, 10)
	case KDecimal, KATime:
		return formatDecimal(v.n, v.frac)
	case KFloat:
		return formatFloat(math.Float64frombits(uint64(v.n)), 15)
	}
	if v.isData() {
		return v.jsonText()
	}
	return ""
}

func formatDecimal(whole int64, millionths int32) string {
	var b [32]byte
	out := b[:0]
	u, frac := uint64(whole), uint64(millionths)
	if whole < 0 || millionths < 0 {
		out = append(out, '-')
		u, frac = uint64(-whole), uint64(-millionths)
	}
	out = strconv.AppendUint(out, u, 10)
	out = append(out, '.')
	start := len(out)
	for d := uint64(usec / 10); d > 0; d /= 10 {
		out = append(out, byte('0'+frac/d%10))
	}
	for len(out) > start+1 && out[len(out)-1] == '0' {
		out = out[:len(out)-1]
	}
	return string(out)
}

// formatFloat prints a float as EXP-26 describes.
func formatFloat(f float64, sigfigs int) string {
	if sigfigs < 1 {
		sigfigs = 1
	}
	if math.IsInf(f, 0) || math.IsNaN(f) {
		switch {
		case math.IsNaN(f):
			return "nan"
		case f > 0:
			return "inf"
		}
		return "-inf"
	}
	s := strconv.FormatFloat(f, 'g', sigfigs, 64)
	if s[0] != '-' && strings.IndexAny(s, ".e") < 0 {
		s += "."
	}
	return s
}

// number is a parsed numeric value used by the operators.
type number struct {
	kind Kind // KInt, KDecimal, KATime or KFloat
	frac int32
	n    int64
	f    float64
}

func (x number) float() float64 {
	switch x.kind {
	case KFloat:
		return x.f
	case KInt:
		return float64(x.n)
	}
	return float64(x.n) + float64(x.frac)/usec
}

func (x number) zero() bool {
	if x.kind == KFloat {
		return x.f == 0
	}
	return x.n == 0 && x.frac == 0
}

// num converts a value to a number (EXP-6). It caches the parse of a string.
// A container has no text here, so it is 0 (DATA-06).
func (v *Value) num() number {
	switch v.kind {
	case KInt, KDecimal, KATime:
		return number{kind: v.kind, n: v.n, frac: v.frac}
	case KFloat:
		return number{kind: KFloat, f: math.Float64frombits(uint64(v.n))}
	}
	switch v.cache {
	case ncInt:
		return number{kind: KInt, n: v.n}
	case ncDecimal:
		return number{kind: KDecimal, n: v.n, frac: v.frac}
	case ncFloat:
		return number{kind: KFloat, f: math.Float64frombits(uint64(v.n))}
	}
	x := parseNumber(v.s)
	switch x.kind {
	case KInt:
		v.cache, v.n = ncInt, x.n
	case KDecimal:
		v.cache, v.n, v.frac = ncDecimal, x.n, x.frac
	case KFloat:
		v.cache, v.n = ncFloat, int64(math.Float64bits(x.f))
	}
	return x
}

// Int returns the value as an integer, truncating toward zero.
func (v Value) Int() int64 {
	x := v.num()
	switch x.kind {
	case KFloat:
		if math.IsNaN(x.f) {
			return 0
		}
		if x.f >= math.MaxInt64 {
			return math.MaxInt64
		}
		if x.f <= math.MinInt64 {
			return math.MinInt64
		}
		return int64(x.f)
	}
	return x.n // fixed point truncates toward zero
}

// Float returns the value as a float.
func (v Value) Float() float64 { return v.num().float() }

// Bool is EXP-8: true when the number is not 0. A container is true when it
// is not empty (DATA-06).
func (v Value) Bool() bool {
	if v.isData() {
		return v.obj().Read().Len() > 0
	}
	x := v.num()
	return !x.zero()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// scanNumber returns the numeric value and length of the longest numeric
// prefix of s (no sign). Length 0 means none.
func scanNumber(s string) (number, int) {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	intEnd := i
	if i < len(s) && s[i] == ':' && intEnd > 0 && i+1 < len(s) && isDigit(s[i+1]) {
		return scanDuration(s, intEnd)
	}
	fracStart, fracEnd := 0, 0
	if i < len(s) && s[i] == '.' && (intEnd > 0 || i+1 < len(s) && isDigit(s[i+1])) {
		i++
		fracStart = i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		fracEnd = i
	}
	if i == 0 {
		return number{kind: KInt}, 0
	}
	hasExp := false
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if j < len(s) && isDigit(s[j]) {
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			i, hasExp = j, true
		}
	}
	if !hasExp && fracStart == 0 {
		if n, err := strconv.ParseInt(s[:i], 10, 64); err == nil {
			return number{kind: KInt, n: n}, i
		}
	}
	// A decimal has at most 6 fraction digits and a 64-bit integer part.
	if !hasExp && fracStart > 0 && fracEnd-fracStart <= 6 {
		whole := int64(0)
		ok := true
		if intEnd > 0 {
			w, err := strconv.ParseInt(s[:intEnd], 10, 64)
			if err != nil {
				ok = false
			}
			whole = w
		}
		if ok {
			frac, scale := int64(0), int64(usec/10)
			for k := fracStart; k < fracEnd; k++ {
				frac += int64(s[k]-'0') * scale
				scale /= 10
			}
			return number{kind: KDecimal, n: whole, frac: int32(frac)}, i
		}
	}
	f, _ := strconv.ParseFloat(s[:i], 64)
	return number{kind: KFloat, f: f}, i
}

// scanDuration reads h:mm or h:mm:ss[.f] (EXP-4). intEnd is the length of h.
func scanDuration(s string, intEnd int) (number, int) {
	i := 0
	field := func() int64 {
		var n int64
		for i < len(s) && isDigit(s[i]) {
			if n < 1<<31 {
				n = n*10 + int64(s[i]-'0')
			}
			i++
		}
		return n
	}
	h := field()
	i = intEnd + 1
	m := field()
	us := (h*3600 + m*60) * usec
	if i+1 < len(s) && s[i] == ':' && isDigit(s[i+1]) {
		i++
		us += field() * usec
		if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
			i++
			scale := int64(usec / 10)
			for i < len(s) && isDigit(s[i]) {
				us += int64(s[i]-'0') * scale
				scale /= 10
				i++
			}
		}
	}
	return number{kind: KDecimal, n: us / usec, frac: int32(us % usec)}, i
}

// parseNumber converts a string: blanks, optional sign, numeric prefix (EXP-6).
func parseNumber(s string) number {
	// A short run of digits is the common case.
	if n := len(s); n > 0 && n <= 18 {
		v, i := int64(0), 0
		for i < n && isDigit(s[i]) {
			v = v*10 + int64(s[i]-'0')
			i++
		}
		if i == n {
			return number{kind: KInt, n: v}
		}
	}
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		neg = s[i] == '-'
		i++
	}
	x, n := scanNumber(s[i:])
	if n == 0 {
		return number{kind: KInt}
	}
	if neg {
		x.n, x.f, x.frac = -x.n, -x.f, -x.frac
	}
	return x
}
