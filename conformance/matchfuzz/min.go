package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// minimize shrinks some of the differences by removing characters from the
// quoted strings of a case while the same pairs of engines still differ, then
// lists the distinct results.
func minimize(cases []Case, all map[string][]Out, out string) {
	type found struct {
		count int
		text  string
	}
	distinct := map[string]*found{}
	perKey := map[string]int{}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, c := range cases {
		sig := signature(all["tf"][i], all["old"][i], all["new"][i])
		if sig == "" {
			continue
		}
		key := c.Kind + " " + sig + " " + shape(all["tf"][i])
		perKey[key]++
		if perKey[key] > 2 {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			m, outs := shrink(c, sig)
			mu.Lock()
			defer mu.Unlock()
			var b strings.Builder
			fmt.Fprintf(&b, "[%s] %s\n%s\n", sig, m.Kind, m.script())
			for k, e := range engines {
				fmt.Fprintf(&b, "  %-3s %q\n", e, outs[k].lines)
			}
			id := sig + m.script()
			if distinct[id] == nil {
				distinct[id] = &found{text: b.String()}
			}
			distinct[id].count++
		}()
	}
	wg.Wait()
	var ids []string
	for id := range distinct {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return len(ids[i]) < len(ids[j]) })
	var b strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&b, "%d× %s\n", distinct[id].count, distinct[id].text)
	}
	os.WriteFile(filepath.Join(out, "minimized.txt"), []byte(b.String()), 0o644)
}

func signature(tf, old, new Out) string {
	var s []string
	if d := differ(new, tf); d != "" {
		s = append(s, "new≠tf:"+d)
	}
	if d := differ(old, tf); d != "" {
		s = append(s, "old≠tf:"+d)
	}
	if d := differ(new, old); d != "" {
		s = append(s, "new≠old:"+d)
	}
	return strings.Join(s, " ")
}

// shape is a rough description of the reference's answer, to sample widely.
func shape(o Out) string {
	r, m := split(o)
	s := ""
	if len(r) > 0 {
		s = r[0]
		if len(s) > 3 {
			s = s[:3]
		}
	}
	return fmt.Sprint(s, len(m))
}

var quotedRe = regexp.MustCompile(`"(?:\\.|[^"\\])*"`)

func variants(c Case) (out []Case) {
	with := func(i int, line string) Case {
		b := slices.Clone(c.Body)
		b[i] = line
		return Case{c.Kind, b}
	}
	if len(c.Body) > 1 {
		for i, l := range c.Body {
			if strings.HasPrefix(l, "/test T") || strings.HasPrefix(l, "/def xt") || l == "/xt" {
				continue
			}
			b := slices.Delete(slices.Clone(c.Body), i, i+1)
			out = append(out, Case{c.Kind, b})
		}
	}
	for i, l := range c.Body {
		for _, loc := range quotedRe.FindAllStringIndex(l, -1) {
			in := l[loc[0]+1 : loc[1]-1]
			if in == "~" || in == "g=" || strings.HasPrefix(in, "@@@") {
				continue
			}
			// units: an escape pair or one character
			var u []string
			for k := 0; k < len(in); {
				w := 1
				if in[k] == '\\' && k+1 < len(in) {
					_, n := utf8.DecodeRuneInString(in[k+1:])
					w = 1 + n
				} else {
					_, w = utf8.DecodeRuneInString(in[k:])
				}
				u = append(u, in[k:k+w])
				k += w
			}
			for size := len(u) / 2; size >= 1; size /= 2 {
				for k := 0; k+size <= len(u); k += size {
					rest := strings.Join(u[:k], "") + strings.Join(u[k+size:], "")
					out = append(out, with(i, l[:loc[0]+1]+rest+l[loc[1]-1:]))
				}
			}
		}
		// a strcat argument
		for _, loc := range regexp.MustCompile(`char\(\d+\),|,char\(\d+\)`).FindAllStringIndex(l, -1) {
			out = append(out, with(i, l[:loc[0]]+l[loc[1]:]))
		}
	}
	return
}

func shrink(c Case, sig string) (Case, []Out) {
	eval := func(cs []Case) map[string][]Out {
		res := map[string][]Out{}
		for _, e := range engines {
			res[e] = batch(e, cs)
		}
		return res
	}
	r := eval([]Case{c})
	outs := []Out{r["tf"][0], r["old"][0], r["new"][0]}
	if signature(outs[0], outs[1], outs[2]) != sig {
		c.Kind += " (ONLY IN A BATCH, not alone)"
		return c, outs
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		v := variants(c)
		if len(v) == 0 {
			break
		}
		r := eval(v)
		ok := false
		for i := range v {
			if signature(r["tf"][i], r["old"][i], r["new"][i]) == sig {
				c, outs, ok = v[i], []Out{r["tf"][i], r["old"][i], r["new"][i]}, true
				break
			}
		}
		if !ok {
			break
		}
	}
	return c, outs
}
