package lang

import (
	"strconv"
	"strings"
	"time"
)

// Go layouts for the strftime letters.
var timeLayouts = map[byte]string{
	'a': "Mon", 'A': "Monday", 'b': "Jan", 'B': "January", 'h': "Jan", 'd': "02", 'D': "01/02/06",
	'F': "2006-01-02", 'H': "15", 'I': "03", 'm': "01", 'M': "04", 'p': "PM", 'R': "15:04", 'S': "05",
	'T': "15:04:05", 'y': "06", 'Y': "2006", 'Z': "MST", 'c': "Mon Jan _2 15:04:05 2006", 'x': "01/02/06",
	'X': "15:04:05",
}

// formatTime is strftime for the letters history and logs use. Others stay as
// written.
func formatTime(format string, t time.Time) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 == len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		switch c := format[i]; c {
		case '%':
			b.WriteByte('%')
		case 'e':
			b.WriteString(t.Format("_2"))
		case 'j':
			s := strconv.Itoa(t.YearDay())
			b.WriteString("000"[len(s):] + s)
		case 's':
			b.WriteString(strconv.FormatInt(t.Unix(), 10))
		case '.':
			s := strconv.Itoa(t.Nanosecond() / 1000)
			b.WriteString("000000"[len(s):] + s)
		default:
			if layout, ok := timeLayouts[c]; ok {
				b.WriteString(t.Format(layout))
			} else {
				b.WriteByte('%')
				b.WriteByte(c)
			}
		}
	}
	return b.String()
}
