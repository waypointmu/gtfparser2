package lang

import (
	"strings"
	"unicode/utf8"
	"unsafe"
)

// Scripts walk text with substr, strstr and strlen, so what those need to know
// about a long string is remembered: they do not read it from the start at
// every call. Strings do not change, so the same start and length are the same
// text; a longer one with the same start has the same beginning.

const (
	textShort  = 64 // below this, reading it again is as cheap
	textStride = 64 // characters between remembered offsets
)

type textInfo struct {
	s            string
	chars        int
	ascii, valid bool  // valid: it is UTF-8
	idx          []int // byte offset of every textStride'th character, if not ascii
}

type textCache struct {
	e    [4]textInfo
	next int
}

// info describes s. The result is good until the next call.
func (tc *textCache) info(s string) *textInfo {
	var t *textInfo
	if len(s) >= textShort {
		for i := range tc.e {
			if e := &tc.e[i]; unsafe.StringData(e.s) == unsafe.StringData(s) && len(e.s) <= len(s) {
				if len(e.s) == len(s) {
					return e
				}
				if e.valid {
					t = e
				}
			}
		}
	}
	if t == nil {
		t = &tc.e[tc.next]
		tc.next = (tc.next + 1) % len(tc.e)
		*t = textInfo{ascii: true, valid: true, idx: t.idx[:0]}
	}
	t.add(s)
	return t
}

// add extends t to describe s, which begins with t.s.
func (t *textInfo) add(s string) {
	from := len(t.s)
	tail := s[from:]
	t.s = s
	if !t.valid || !utf8.ValidString(tail) {
		t.valid, t.ascii, t.chars = false, false, charCount(s)
		return
	}
	n := utf8.RuneCountInString(tail)
	if t.ascii && n == len(tail) {
		t.chars += n
		return
	}
	if t.ascii { // index what was ASCII until now
		t.ascii = false
		for c := 0; c < t.chars; c += textStride {
			t.idx = append(t.idx, c)
		}
	}
	for off := range tail {
		if t.chars%textStride == 0 {
			t.idx = append(t.idx, from+off)
		}
		t.chars++
	}
}

// offset is where character i of valid text begins, for 0 <= i <= chars.
func (t *textInfo) offset(i int) int {
	if t.ascii {
		return i
	}
	if i >= t.chars {
		return len(t.s)
	}
	off := t.idx[i/textStride]
	for range i % textStride {
		_, size := utf8.DecodeRuneInString(t.s[off:])
		off += size
	}
	return off
}

func (tc *textCache) substr(s string, start, length int64, hasLen bool) string {
	t := tc.info(s)
	if !t.valid {
		r := []rune(s)
		i, j := runeRange(len(r), start, length, hasLen)
		return string(r[i:j])
	}
	i, j := runeRange(t.chars, start, length, hasLen)
	return s[t.offset(i):t.offset(j)]
}

func (tc *textCache) strstr(s, sub string, from int64) int {
	t := tc.info(s)
	if !t.valid {
		r := []rune(s)
		i, _ := runeRange(len(r), from, 0, false)
		rest := string(r[i:])
		k := strings.Index(rest, sub)
		if k < 0 {
			return -1
		}
		return i + utf8.RuneCountInString(rest[:k])
	}
	i, _ := runeRange(t.chars, from, 0, false)
	rest := s[t.offset(i):]
	k := strings.Index(rest, sub)
	if k < 0 {
		return -1
	}
	if t.ascii {
		return i + k
	}
	return i + utf8.RuneCountInString(rest[:k])
}
