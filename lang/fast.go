package lang

// Integer fast paths. Most arithmetic and tests in scripts are on small
// integers; these work in place on the value stack. Anything else, and any
// overflow, takes the general operators, which give the same results.

// fastInt is the value as an integer, if it is exactly one.
func fastInt(v *Value) (int64, bool) {
	if v.kind == kRef {
		v = v.cell().value()
	}
	switch v.kind {
	case KInt:
		return v.n, true
	case KString, KEnum:
		if v.cache == ncNone {
			v.num()
		}
		return v.n, v.cache == ncInt
	}
	return 0, false
}

// small reports that sums and differences of a and b cannot overflow.
func small(a, b int64) bool {
	const lim = 1 << 61
	return a < lim && a > -lim && b < lim && b > -lim
}

func boolInt(b bool) Value {
	if b {
		return Value{kind: KInt, n: 1, s: "1"}
	}
	return Value{kind: KInt, s: "0"}
}

func fastBinary(op int32, a, b *Value) bool {
	x, ok := fastInt(a)
	if !ok {
		return false
	}
	y, ok := fastInt(b)
	if !ok {
		return false
	}
	var r Value
	switch op {
	case binAdd, binSub:
		if !small(x, y) {
			return false
		}
		if op == binSub {
			y = -y
		}
		r = Value{kind: KInt, n: x + y}
	case binEQ:
		r = boolInt(x == y)
	case binNE:
		r = boolInt(x != y)
	case binLT:
		r = boolInt(x < y)
	case binLE:
		r = boolInt(x <= y)
	case binGT:
		r = boolInt(x > y)
	case binGE:
		r = boolInt(x >= y)
	case binMul:
		const lim = 1 << 31
		if x >= lim || x <= -lim || y >= lim || y <= -lim {
			return false
		}
		r = Value{kind: KInt, n: x * y}
	default:
		return false
	}
	*a = r
	return true
}
