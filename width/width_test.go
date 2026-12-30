package width

import "testing"

func TestString(t *testing.T) {
	for s, want := range map[string]int{
		"abc": 3, "中文": 4, "ｆｕｌｌ": 8, "한글": 4, "かな": 4, "，。": 4, "é": 1, "e\u0301": 1,
		"👍": 2, "👍🏽": 2, "👨‍👩‍👧": 2, "🇨🇳": 2, "❤\uFE0F": 2, "a\u200Bb": 2, "é中e": 4, "": 0,
	} {
		if got := String(s); got != want {
			t.Errorf("%q: %d, want %d", s, got, want)
		}
	}
}

func TestCutPad(t *testing.T) {
	var m Measure
	if head, n := m.Cut("中文字", 5); head != "中文" || n != 4 {
		t.Error(head, n)
	}
	if got := m.Pad("中", -4) + "|" + m.Pad("中", 3); got != "中  | 中" {
		t.Errorf("%q", got)
	}
	if Prev("ae\u0301") != 3 || Prev("a中") != 3 || Prev("") != 0 {
		t.Error("Prev")
	}
	narrow := Measure(func(string) int { return 1 })
	if narrow.String("中文") != 2 {
		t.Error("host measure")
	}
}
