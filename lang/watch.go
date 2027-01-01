package lang

// /watchdog and /watchname (SYS-08): repeated lines from a world are hidden
// while %gag is on.

import (
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// maxWatched bounds the lines remembered for each world.
const maxWatched = 10000

// watchLine sets res.Gag for a line the watchers hide. The lines counted are
// the m before the one just before this one, as the reference does it.
func (in *Interp) watchLine(world string, res *LineResult) {
	dog, name := in.ext.watch[0], in.ext.watch[1]
	dogOn := in.enumOn(in.varCell("watchdog"))
	nameOn := in.enumOn(in.varCell("watchname"))
	if !dogOn && !nameOn {
		in.watched = nil
		return
	}
	key := strings.ToLower(world)
	past := in.watched[key]
	// The m lines that count end before the previous one.
	count := func(m int, same func(string) bool) (n int) {
		for i := len(past) - 2; i >= 0 && i >= len(past)-1-m; i-- {
			if same(past[i]) {
				n++
			}
		}
		return n
	}
	gag := in.enumOn(in.vGag)
	if dogOn && gag && count(dog.m, func(s string) bool { return s == res.Text }) >= dog.n {
		res.Gag = true
	}
	if word, _, _ := strings.Cut(res.Text, " "); nameOn && gag && !res.Gag && word != "" &&
		1+count(name.m, func(s string) bool { w, _, _ := strings.Cut(s, " "); return w == word }) >= name.n {
		in.watchGag(word)
		res.Gag = true
	}
	if in.watched == nil {
		in.watched = map[string][]string{}
	}
	past = append(past, res.Text)
	if keep := min(max(dog.m, name.m), maxWatched) + 1; len(past) > keep {
		past = past[len(past)-keep:]
	}
	in.watched[key] = past
}

// watchGag says so and defines the gag, for whoever turned /watchname on.
func (in *Interp) watchGag(word string) {
	who := in.watcher
	if who == nil {
		who = in.Policy.Enter(perm.Source{})
	}
	in.show("% Watchname: gagging " + strconv.Quote("{"+word+"}*"))
	pattern := "{" + strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `{`, `\{`, `}`, `\}`).Replace(word) + "}*"
	in.entry(who, func() {
		in.define(&Macro{Options: []DefOption{{'a', "g"}, {'t', pattern}}, smap: in.typed(), Site: in.hostSite()}, who)
	})
}
