package match_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/internal/match"
)

const benchLine = "[chat] Zaphod Beeblebrox tells you, 'meet me at the Restaurant at the End of the Universe'"

func benchOne(b *testing.B, s match.Style, pattern, text string, want bool) {
	p, err := match.Compile(s, pattern)
	if err != nil {
		b.Fatal(err)
	}
	if p.Match(text) != want {
		b.Fatal("unexpected result")
	}
	b.ReportAllocs()
	for b.Loop() {
		p.Match(text)
	}
}

func BenchmarkSimpleMiss(b *testing.B) {
	benchOne(b, match.Simple, "You are hungry.", benchLine, false)
}
func BenchmarkSubstrHit(b *testing.B) { benchOne(b, match.Substr, "Restaurant", benchLine, true) }
func BenchmarkGlobMiss(b *testing.B) {
	benchOne(b, match.Glob, "* whispers to you, '*'", benchLine, false)
}
func BenchmarkGlobHit(b *testing.B) { benchOne(b, match.Glob, "* tells you, '*'", benchLine, true) }
func BenchmarkGlobBraces(b *testing.B) {
	benchOne(b, match.Glob, "*{tells|asks} you*", benchLine, true)
}
func BenchmarkRegexpMissPrefiltered(b *testing.B) {
	benchOne(b, match.Regexp, `(\w+) whispers, '(.*)'`, benchLine, false)
}
func BenchmarkRegexpMissAnchoredNoLiteral(b *testing.B) {
	benchOne(b, match.Regexp, `^\d+ \d+`, benchLine, false)
}
func BenchmarkRegexpMissUnanchoredNoLiteral(b *testing.B) {
	benchOne(b, match.Regexp, `\d\d`, benchLine, false)
}
func BenchmarkRegexpHit(b *testing.B) {
	benchOne(b, match.Regexp, `(\w+) tells you, '(.*)'$`, benchLine, true)
}
func BenchmarkRegexpLimit(b *testing.B) {
	benchOne(b, match.Regexp, `^(a|aa)+$`, strings.Repeat("a", 100)+"!", false)
}

func BenchmarkFindCaptures(b *testing.B) {
	p, _ := match.Compile(match.Regexp, `(\w+) tells you, '(.*)'$`)
	b.ReportAllocs()
	for b.Loop() {
		c, _ := p.Find(benchLine)
		_ = c.Group(1)
	}
}

func BenchmarkCompileGlob(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		match.Compile(match.Glob, "*{tells|asks} you, '*'")
	}
}

func BenchmarkCompileRegexp(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		match.Compile(match.Regexp, `(\w+) tells you, '(.*)'$`)
	}
}

func BenchmarkCacheHit(b *testing.B) {
	c := match.NewCache(100)
	b.ReportAllocs()
	for b.Loop() {
		c.Compile(match.Glob, "* tells you, '*'")
	}
}

// The floor a trigger index has to beat: every pattern tried on a line that
// none matches.
func BenchmarkLinear(b *testing.B) {
	for _, s := range []match.Style{match.Glob, match.Regexp} {
		for _, n := range []int{10, 100, 500} {
			ps := make([]*match.Pattern, n)
			for i := range ps {
				src := fmt.Sprintf("* attacks Target%d *", i)
				if s == match.Regexp {
					src = fmt.Sprintf(`(\w+) attacks Target%d (\w+)`, i)
				}
				p, err := match.Compile(s, src)
				if err != nil {
					b.Fatal(err)
				}
				ps[i] = p
			}
			b.Run(fmt.Sprintf("%s/%d", s, n), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					for _, p := range ps {
						p.Match(benchLine)
					}
				}
			})
		}
	}
}
