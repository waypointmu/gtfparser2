package lang

import (
	"errors"
	"math"
)

var errDivZero = errors.New("division by zero")

// arithmetic implements + - * / (EXP-16, EXP-17). Integers are 64 bits;
// integer overflow gives a float.
func arithmetic(op int32, a, b Value, sigfigs int) (Value, error) {
	x, y := a.num(), b.num()
	if x.kind == KInt && y.kind == KInt {
		switch op {
		case binAdd:
			if r := x.n + y.n; (r > x.n) == (y.n > 0) {
				return Int(r), nil
			}
		case binSub:
			if r := x.n - y.n; (r < x.n) == (y.n > 0) {
				return Int(r), nil
			}
		case binMul:
			r := x.n * y.n
			if x.n == 0 || r/x.n == y.n && !(x.n == -1 && y.n == math.MinInt64) {
				return Int(r), nil
			}
		case binDiv:
			if y.n == 0 {
				return Value{}, errDivZero
			}
			if !(x.n == math.MinInt64 && y.n == -1) {
				return Int(x.n / y.n), nil
			}
		}
		return float(op, x.float(), y.float(), sigfigs)
	}
	if (op == binAdd || op == binSub) && x.kind != KFloat && y.kind != KFloat {
		// Fixed point: decimal, atime and int.
		yw, yf := y.n, y.frac
		ok := true
		if op == binSub {
			yw, yf, ok = -yw, -yf, yw != math.MinInt64
		}
		if ok {
			if w, f, ok := addFixed(x.n, x.frac, yw, yf); ok {
				k := KDecimal
				if (x.kind == KATime) != (y.kind == KATime) {
					k = KATime
				}
				return fixed(k, w, f), nil
			}
		}
	}
	if op == binDiv && y.zero() {
		return Value{}, errDivZero
	}
	return float(op, x.float(), y.float(), sigfigs)
}

// addFixed adds two fixed-point numbers; ok is false on overflow.
func addFixed(aw int64, af int32, bw int64, bf int32) (int64, int32, bool) {
	w := aw + bw
	if (w > aw) != (bw > 0) && bw != 0 {
		return 0, 0, false
	}
	f := af + bf
	switch {
	case f >= usec || f > 0 && w < 0:
		if w == math.MaxInt64 {
			return 0, 0, false
		}
		return w + 1, f - usec, true
	case f <= -usec || f < 0 && w > 0:
		if w == math.MinInt64 {
			return 0, 0, false
		}
		return w - 1, f + usec, true
	}
	return w, f, true
}

// micro is a number as microseconds, if it fits.
func micro(x number) (int64, bool) {
	if x.n > math.MaxInt64/usec-1 || x.n < math.MinInt64/usec+1 {
		return 0, false
	}
	return x.n*usec + int64(x.frac), true
}

func float(op int32, a, b float64, sigfigs int) (Value, error) {
	var r float64
	switch op {
	case binAdd:
		r = a + b
	case binSub:
		r = a - b
	case binMul:
		r = a * b
	case binDiv:
		r = a / b
	}
	if math.IsInf(r, 0) && !math.IsInf(a, 0) && !math.IsInf(b, 0) {
		return Value{}, errors.New(opNames[op] + " operator: arithmetic overflow")
	}
	return floatValue(r, sigfigs), nil
}

// compare is the numeric comparison of EXP-11.
func compare(op int32, a, b Value) bool {
	x, y := a.num(), b.num()
	c := 0
	if x.kind != KFloat && y.kind != KFloat {
		switch {
		case x.n < y.n || x.n == y.n && x.frac < y.frac:
			c = -1
		case x.n > y.n || x.n == y.n && x.frac > y.frac:
			c = 1
		}
	} else {
		p, q := x.float(), y.float()
		switch {
		case p < q:
			c = -1
		case p > q:
			c = 1
		case p != q: // nan
			return op == binNE
		}
	}
	switch op {
	case binEQ:
		return c == 0
	case binNE:
		return c != 0
	case binLT:
		return c < 0
	case binLE:
		return c <= 0
	case binGT:
		return c > 0
	}
	return c >= 0
}

func negate(v Value, sigfigs int) Value {
	x := v.num()
	switch x.kind {
	case KInt:
		if x.n == math.MinInt64 {
			return floatValue(-float64(x.n), sigfigs)
		}
		return Int(-x.n)
	case KFloat:
		return floatValue(-x.f, sigfigs)
	}
	if x.n == math.MinInt64 {
		return floatValue(-x.float(), sigfigs)
	}
	return fixed(KDecimal, -x.n, -x.frac)
}
