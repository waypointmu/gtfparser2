package lang

// Time (core/17-functions-general.md, "Time"). Names are English.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var errTooLong = tooLong(maxString)

func tooLong(limit int) error {
	return fmt.Errorf("result would exceed the string size limit (%d bytes)", limit)
}

// location is the zone %TZ names, else the local one.
func (in *Interp) zone() *time.Location {
	tz, ok := in.Var("TZ")
	if !ok || tz.String() == "" {
		return time.Local
	}
	switch name := tz.String(); name {
	case "UTC", "GMT":
		return time.FixedZone(name, 0)
	default:
		if l, err := time.LoadLocation(name); err == nil {
			return l
		}
		return time.UTC
	}
}

// strftime formats t, given also as microseconds since the epoch.
func strftime(format string, us int64, t time.Time) (string, error) {
	var b strings.Builder
	var write func(string)
	two := func(n int) { fmt.Fprintf(&b, "%02d", n) }
	write = func(format string) {
		for i := 0; i < len(format) && b.Len() <= maxString; i++ {
			if format[i] != '%' || i+1 == len(format) {
				b.WriteByte(format[i])
				continue
			}
			i++
			yday := t.YearDay() - 1
			wday := int(t.Weekday())
			isoYear, isoWeek := t.ISOWeek()
			hour12 := (t.Hour()+11)%12 + 1
			switch c := format[i]; c {
			case 'a':
				b.WriteString(t.Format("Mon"))
			case 'A':
				b.WriteString(t.Weekday().String())
			case 'b', 'h':
				b.WriteString(t.Format("Jan"))
			case 'B':
				b.WriteString(t.Month().String())
			case 'c':
				b.WriteString(t.Format("Mon Jan _2 15:04:05 2006"))
			case 'C':
				two(t.Year() / 100)
			case 'd':
				two(t.Day())
			case 'D':
				write("%m/%d/%y")
			case 'e':
				fmt.Fprintf(&b, "%2d", t.Day())
			case 'E', 'O': // modifiers
			case 'F':
				write("%Y-%m-%d")
			case 'g':
				two(isoYear % 100)
			case 'G':
				b.WriteString(strconv.Itoa(isoYear))
			case 'H':
				two(t.Hour())
			case 'I':
				two(hour12)
			case 'j':
				fmt.Fprintf(&b, "%03d", yday+1)
			case 'k':
				fmt.Fprintf(&b, "%2d", t.Hour())
			case 'l':
				fmt.Fprintf(&b, "%2d", hour12)
			case 'm':
				two(int(t.Month()))
			case 'M':
				two(t.Minute())
			case 'n':
				b.WriteByte('\n')
			case 'p':
				b.WriteString(t.Format("PM"))
			case 'r':
				write("%I:%M:%S %p")
			case 'R':
				write("%H:%M")
			case 's':
				b.WriteString(strconv.FormatInt(t.Unix(), 10))
			case 'S':
				two(t.Second())
			case 't':
				b.WriteByte('\t')
			case 'T', 'X':
				write("%H:%M:%S")
			case 'u':
				b.WriteString(strconv.Itoa((wday+6)%7 + 1))
			case 'U':
				two((yday + 7 - wday) / 7)
			case 'V':
				two(isoWeek)
			case 'w':
				b.WriteString(strconv.Itoa(wday))
			case 'W':
				two((yday + 7 - (wday+6)%7) / 7)
			case 'x':
				write("%m/%d/%Y")
			case 'y':
				two(t.Year() % 100)
			case 'Y':
				b.WriteString(strconv.Itoa(t.Year()))
			case 'z':
				b.WriteString(t.Format("-0700"))
			case 'Z':
				b.WriteString(t.Format("MST"))
			case '@':
				b.WriteString(decimal(us).String())
			case '.':
				fmt.Fprintf(&b, "%06d", (us%usec+usec)%usec)
			default: // "%%" too
				b.WriteByte(c)
			}
		}
	}
	write(format)
	if b.Len() > maxString {
		return "", errTooLong
	}
	return b.String(), nil
}

func (in *Interp) registerTimeFuncs() {
	in.def("ftime", 0, 2, func(c *Call, a []Value) (Value, error) {
		var us int64
		if len(a) > 1 {
			x := a[1].num()
			if x.kind == KFloat {
				us = int64(x.f * usec)
			} else {
				us, _ = micro(x)
			}
		} else {
			us = in.Now().UnixMicro()
		}
		if len(a) == 0 {
			return Str(decimal(us).String()), nil
		}
		format := a[0].String()
		if format == "" {
			format = "%c"
		}
		s, err := strftime(format, us, time.UnixMicro(us).In(in.zone()))
		return Str(s), err
	})
	in.def("mktime", 1, 7, func(c *Call, a []Value) (Value, error) {
		v := [7]int64{0, 1, 1}
		for i, x := range a {
			v[i] = x.Int()
			// Far past any year, and short of overflowing the arithmetic.
			if v[i] > 1<<40 || v[i] < -(1<<40) {
				return decimal(-usec), nil
			}
		}
		if v[6] < 0 || v[6] >= usec {
			return decimal(-usec), nil
		}
		t := time.Date(int(v[0]), time.Month(v[1]), int(v[2]), int(v[3]), int(v[4]), int(v[5]), 0, in.zone())
		return atime(t.Unix()*usec + v[6]), nil
	})
	in.def("cputime", 0, 0, func(c *Call, _ []Value) (Value, error) {
		return floatValue(cpuSeconds(), in.sigfigs()), nil
	})
}
