package main

import (
	"fmt"
	"strings"
	"time"
)

// pathological runs each hostile case in a process of its own and reports the
// answer and the time of each engine.
func pathological() {
	re := func(p, t string) string {
		return fmt.Sprintf(`/test echo(strcat("r=", regmatch(%s, %s), " ", strlen({P0})))`, lit(p), t)
	}
	gl := func(p, t string) string { return fmt.Sprintf(`/test echo(strcat("g=", (%s) =/ %s))`, t, lit(p)) }
	as := func(n int, tail string) string { return fmt.Sprintf(`strcat(strrep("a", %d), "%s")`, n, tail) }
	cases := []struct{ name, script string }{
		{"(a+)+b 30a", re("(a+)+b", as(30, ""))},
		{"(a+)+b 30a!b", re("(a+)+b", as(30, "!b"))},
		{"(a+)+b 5000a!b", re("(a+)+b", as(5000, "!b"))},
		{"(a|a)*$ 40a!", re("^(a|a)*$", as(40, "!"))},
		{"(a|aa)*c 100a", re("^(a|aa)*c", as(100, ""))},
		{"(.*a){20} 40a!", re("^(.*a){20}$", as(40, "!"))},
		{"(a*)*$ 30a!", re("^(a*)*$", as(30, "!"))},
		{".*.*.*.*x 3000", re(".*.*.*.*x", as(3000, ""))},
		{"a*a*a*b 5000", re("a*a*a*b", as(5000, ""))},
		{"a+b 200000 no b", re("a+b", as(200000, ""))},
		{"(a)+ 200000", re("(a)+", as(200000, ""))},
		{"(?:a|b)+$ 200000", re("(?:a|b)+$", as(200000, ""))},
		{"(a|b)+$ 200000", re("(a|b)+$", as(200000, ""))},
		{"recursion ^(a(?1)?)$ 100000", re("^(a(?1)?)$", as(100000, ""))},
		{"(?R) left recursion", re("(?R)a", as(5, ""))},
		{"nested parens 20000", re(strings.Repeat("(", 20000)+"a"+strings.Repeat(")", 20000), as(1, ""))},
		{"a{65535}", re("a{65535}", as(65535, ""))},
		{"(a{1000}){1000}", re("(a{1000}){1000}", as(1000, ""))},
		{"(x*)* empty", re("(x*)*y", as(10, ""))},
		{"glob *a*a*a*a*a*a*b 100000", gl(strings.Repeat("*a", 6)+"*b", as(100000, ""))},
		{"glob (*a)x2000 on 100000", gl(strings.Repeat("*a", 2000)+"*b", as(100000, ""))},
		{"glob *{a}*{a}.. 2000 words", gl(strings.Repeat("*{a}", 30)+"*b", `strrep("a ", 2000)`)},
		{"glob *{*a*a*b}* long word", gl("*{*a*a*a*b}*", as(20000, ""))},
		{"glob *aaaa..b naive quadratic", gl("*"+strings.Repeat("a", 1000)+"b*", as(100000, ""))},
		{"glob *????..b 100000", gl("*"+strings.Repeat("?", 1000)+"b*", as(100000, ""))},
		{"glob 100000 stars", gl(strings.Repeat("*", 100000), as(10, ""))},
		{"glob 100000 [", gl(strings.Repeat("[", 100000), as(10, ""))},
		{"glob 100000 {", gl(strings.Repeat("{", 100000), as(10, ""))},
	}
	for _, c := range cases {
		fmt.Println(c.name)
		for _, e := range engines {
			start := time.Now()
			lines, fail := run(e, c.script, 25*time.Second)
			d := time.Since(start).Round(time.Millisecond)
			var got []string
			for _, l := range lines {
				if strings.HasPrefix(l, "r=") || strings.HasPrefix(l, "g=") || strings.Contains(l, "error") || strings.HasPrefix(l, "% ") {
					if len(l) > 110 {
						l = l[:110] + "..."
					}
					got = append(got, l)
				}
			}
			if len(got) > 2 {
				got = got[:2]
			}
			if len(fail) > 100 {
				fail = fail[:100]
			}
			fmt.Printf("  %-3s %8v %q %s\n", e, d, got, fail)
		}
	}
}
