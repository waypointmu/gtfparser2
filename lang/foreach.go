package lang

// /foreach name[,value] in expr %; ... %; /done (DATA-55).

import (
	"fmt"
	"slices"
	"strings"
)

// iteration is one running /foreach of a frame. The elements are a copy made
// when it started: changing the variable in the loop changes nothing here.
type iteration struct {
	block, i int
	kind     Kind
	items    []entry
}

// forHead reads "name[,value] in " at i and returns where the expression
// starts.
func forHead(s string, i int) (name, second string, expr int, ok bool) {
	word := func() string {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		j := i
		for i < len(s) && isIdent(s[i]) {
			i++
		}
		return s[j:i]
	}
	if name = word(); !validName(name) {
		return
	}
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i < len(s) && s[i] == ',' {
		i++
		if second = word(); !validName(second) {
			return
		}
	}
	if !strings.EqualFold(word(), "in") || i >= len(s) || s[i] != ' ' && s[i] != '\t' && s[i] != '(' {
		return
	}
	return name, second, i, true
}

// opensForeach reports that the /foreach whose arguments start at i is a
// block: it has the shape, and a /done of its own that no /while around it
// needs. So a user's foreach inside a /while stays a command.
func (c *compiler) opensForeach(i int) bool {
	if _, _, _, ok := forHead(c.s, i); !ok {
		return false
	}
	depth, spare, found := 1, 0, false
	for ; ; i++ {
		var word string
		switch word, i = statementWord(c.s, i); word {
		case "":
			return found && spare >= len(c.loops)
		case "while":
			depth++
		case "foreach":
			if _, _, _, ok := forHead(c.s, i+len("/foreach")); ok {
				depth++
			}
		case "done":
			switch depth--; {
			case depth == 0:
				found = true
			case depth < 0:
				spare++
				depth = 0
			}
		}
	}
}

// statementEnd is where the statement going on at i ends: the next separator
// outside quotes and brackets.
func statementEnd(s string, i int) int {
	depth, quote := 0, byte(0)
	for ; i < len(s); i++ {
		switch ch := s[i]; {
		case quote != 0:
			if ch == '\\' {
				i++
			} else if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'' || ch == '`':
			quote = ch
		case ch == '(' || ch == '[' || ch == '{':
			depth++
		case ch == ')' || ch == ']' || ch == '}':
			if depth == 0 {
				return i // the end of $()
			}
			depth--
		case ch == '%' && i+1 < len(s) && (s[i+1] == ';' || s[i+1] == '|' || s[i+1] == '\\') && depth == 0:
			return i
		}
	}
	return len(s)
}

// foreachStatement compiles a loop; c.i is at its /foreach.
func (c *compiler) foreachStatement(start int) {
	_, end, at := c.markerAt(c.i)
	n := c.newBlock(at)
	name, second, expr, _ := forHead(c.s, end)
	c.p.blocks[n].name = int(c.str(name))
	if second != "" {
		c.p.blocks[n].name2 = int(c.str(second))
	}
	ref := c.commandRef("foreach")
	c.p.blocks[n].cmds[0] = ref
	args := c.skipBlanks(end)

	c.stmt(start)
	guard := c.emit(opForGuard, int32(n))
	stop := statementEnd(c.s, expr)
	whole := c.s
	c.s, c.i = whole[:stop], expr
	c.blanks()
	if c.i >= len(c.s) {
		c.fail("/FOREACH: missing expression")
	}
	c.comma()
	c.blanks()
	if c.i < len(c.s) {
		c.expected("end of expression")
	}
	c.s = whole
	c.emit(opDeref, 0)
	c.emit(opForInit, int32(n))
	over := c.emit(opJump, 0)

	// As the command of a macro that has the name.
	c.p.blocks[n].start = guard
	c.p.blocks[n].other = len(c.p.code)
	nwarn := len(c.p.warns)
	c.i = args
	c.template(tmplStatement)
	c.p.warns = c.p.warns[:nwarn]
	c.emit(opCmd, ref)
	c.patch(over)
	c.endMarker()

	top := len(c.p.code)
	c.emit(opForNext, int32(n))
	loop := len(c.p.loops)
	c.p.loops = append(c.p.loops, 0)
	c.loops = append(c.loops, loop)
	c.block("done", "done")
	c.loops = c.loops[:len(c.loops)-1]
	c.stmt(c.i - len("/done")) // counted, so that it can be stopped
	c.emit(opForBack, int32(n))
	c.p.blocks[n].body = top
	c.p.blocks[n].end = len(c.p.code)
	c.p.loops[loop] = len(c.p.code)
}

func (f *frame) iteration(n int) int {
	return slices.IndexFunc(f.more().iters, func(it iteration) bool { return it.block == n })
}

func (in *Interp) forOp(f *frame, o op, n int, b *block) {
	k := f.iteration(n)
	switch o {
	case opForGuard:
		if k >= 0 { // left by /break
			f.ext.iters = slices.Delete(f.ext.iters, k, k+1)
		}
		if in.shadowed(f, b) {
			f.pc = b.other
		}
	case opForInit:
		v := in.deref(in.ex.pop())
		if !v.isData() {
			in.fail("/FOREACH: not a list, map, set, queue or table")
			return
		}
		keyed := v.kind == KMap || v.kind == KTable || v.kind == KPatset
		if b.name2 >= 0 && !keyed {
			in.fail("/FOREACH: a %s has no keys", containerName(v.kind))
			return
		}
		f.ext.iters = append(f.ext.iters, iteration{block: n, kind: v.kind, items: v.obj().Read().Entries()})
	case opForNext:
		if k < 0 {
			return // the body runs once, after a user's foreach
		}
		it := &f.ext.iters[k]
		if it.i >= len(it.items) {
			f.ext.iters = slices.Delete(f.ext.iters, k, k+1)
			f.pc = b.end
			return
		}
		e := &it.items[it.i]
		it.i++
		first, second := e.Val, e.Val
		if it.kind == KMap || it.kind == KTable || it.kind == KPatset {
			first = Str(e.Key)
		}
		in.loopVar(f, b.name, first)
		if b.name2 >= 0 {
			in.loopVar(f, b.name2, second)
		}
	case opForBack:
		if k >= 0 {
			f.pc = b.body
		}
	}
}

// loopVar gives a loop variable its value, local to the body as with /let.
func (in *Interp) loopVar(f *frame, name int, v Value) {
	v.share()
	in.letVar(f, in.varCell(f.p.strs[name]), f.scope, v)
}

func containerName(k Kind) string { return fmt.Sprint(k) }
