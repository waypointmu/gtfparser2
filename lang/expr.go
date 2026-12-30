package lang

import "strings"

// Operators.
const (
	binAdd = iota + 1
	binSub
	binMul
	binDiv
	binEQ
	binNE
	binLT
	binLE
	binGT
	binGE
	binStrEQ
	binStrNE
	binGlob
	binNotGlob
	unNot
	unPlus
	unMinus
)

var opNames = map[int32]string{binAdd: "+", binSub: "-", binMul: "*", binDiv: "/"}

// Where an expression ends, for error messages.
type exprEnd uint8

const (
	endText  exprEnd = iota // end of the string
	endParen                // condition: )
	endBrack                // $[ ... ]
)

// compileExpr compiles a whole string as an expression.
func (in *Interp) compileExpr(src string, smap SourceMap) (*Proto, error) {
	return in.newCompiler(src, smap, mode{backslash: true}).expression()
}

func (c *compiler) expression() (p *Proto, err error) {
	defer catch(&err)
	c.blanks()
	if c.i >= len(c.s) {
		return c.finish() // an empty expression has no code
	}
	c.stmt(0)
	c.comma()
	c.blanks()
	if c.i < len(c.s) {
		c.expected("end of expression")
	}
	c.emit(opDeref, 0)
	return c.finish()
}

func (c *compiler) parenExpression() {
	c.comma()
	c.blanks()
	if c.i >= len(c.s) || c.s[c.i] != ')' {
		c.expected("')' after '(...'")
	}
	c.i++
	c.emit(opDeref, 0)
}

func (c *compiler) bracketExpression() {
	c.blanks()
	if c.i >= len(c.s) {
		c.fail("unmatched $[")
	}
	c.comma()
	c.blanks()
	if c.i >= len(c.s) {
		c.fail("unmatched $[")
	}
	if c.s[c.i] != ']' {
		c.expected("end of expression")
	}
	c.i++
	c.emit(opDeref, 0)
	c.emit(opToText, 0)
}

func (c *compiler) blanks() {
	for c.i < len(c.s) && (c.s[c.i] == ' ' || c.s[c.i] == '\t' || c.s[c.i] == '\n' || c.s[c.i] == '\r') {
		c.i++
	}
}

// twoByte reports whether a and b are one token.
func twoByte(a, b byte) bool {
	switch b {
	case '=':
		switch a {
		case ':', '+', '-', '*', '/', '=', '!', '<', '>':
			return true
		}
		return false
	case '~', '/':
		return a == '=' || a == '!'
	case '+', '-':
		return a == b
	case ':':
		return a == '?'
	}
	return false
}

// peek returns the next token without consuming it. Each level of the grammar
// asks, so the last answer is kept.
func (c *compiler) peek() string {
	if c.peeked != c.i+1 {
		c.blanks()
		c.token, c.peeked = c.scanToken(), c.i+1
	}
	return c.token
}

func (c *compiler) scanToken() string {
	s := c.s[c.i:]
	if s == "" {
		return ""
	}
	if isDigit(s[0]) || s[0] == '.' {
		if _, n := scanNumber(s); n > 0 {
			return s[:n]
		}
	}
	if isIdent(s[0]) {
		j := 1
		for j < len(s) && isIdent(s[j]) {
			j++
		}
		return s[:j]
	}
	if len(s) > 1 && twoByte(s[0], s[1]) {
		return s[:2]
	}
	return s[:1]
}

func (c *compiler) take(tok string) bool {
	if c.peek() == tok {
		c.i += len(tok)
		return true
	}
	return false
}

func (c *compiler) expected(what string) {
	found := "end of body"
	t := c.peek()
	// There is no x++ : tf reads it as x plus a sign with nothing after it.
	if (t == "++" || t == "--") && strings.TrimSpace(c.s[c.i+2:]) == "" {
		what, t = "operand", ""
	}
	if t != "" {
		found = "'" + t + "'"
	}
	c.fail("expression syntax error: expected %s, found %s.", what, found)
}

func (c *compiler) comma() {
	c.assign()
	for c.take(",") {
		c.emit(opPop, 0)
		c.assign()
	}
}

// The operator tables are switches: every level of every expression asks.
func assignOp(t string) (int32, bool) {
	switch t {
	case ":=":
		return 0, true
	case "+=":
		return binAdd, true
	case "-=":
		return binSub, true
	case "*=":
		return binMul, true
	case "/=":
		return binDiv, true
	}
	return 0, false
}

// bare reports that the code from mark is one variable reference.
func (c *compiler) bare(mark int) bool {
	return len(c.p.code) == mark+1 && c.p.code[mark].op() == opRef
}

func (c *compiler) assign() {
	mark := len(c.p.code)
	c.ternary()
	t := c.peek()
	op, ok := assignOp(t)
	if !ok {
		return
	}
	if !c.bare(mark) {
		c.fail("illegal object of assignment")
	}
	c.i += len(t)
	c.assign()
	c.emit(opAssign, op)
}

func (c *compiler) ternary() {
	c.or()
	switch {
	case c.take("?:"):
		jump := c.emit(opElvis, 0)
		c.ternary()
		c.patch(jump)
		c.emit(opDeref, 0)
	case c.take("?"):
		if c.take(":") { // "? :" with a blank
			jump := c.emit(opElvis, 0)
			c.ternary()
			c.patch(jump)
			c.emit(opDeref, 0)
			return
		}
		no := c.emit(opJumpFalse, 0)
		c.comma()
		if !c.take(":") {
			c.expected("':' after '?...'")
		}
		end := c.emit(opJump, 0)
		c.patch(no)
		c.ternary()
		c.patch(end)
		c.emit(opDeref, 0)
	}
}

func (c *compiler) or() {
	c.and()
	for c.take("|") {
		jump := c.emit(opOr, 0)
		c.and()
		c.patch(jump)
		c.emit(opDeref, 0)
	}
}

func (c *compiler) and() {
	c.relation()
	for c.take("&") {
		jump := c.emit(opAnd, 0)
		c.relation()
		c.patch(jump)
		c.emit(opDeref, 0)
	}
}

func relOp(t string) (int32, bool) {
	switch t {
	case "=", "==":
		return binEQ, true
	case "!=":
		return binNE, true
	case "<":
		return binLT, true
	case "<=":
		return binLE, true
	case ">":
		return binGT, true
	case ">=":
		return binGE, true
	case "=~":
		return binStrEQ, true
	case "!~":
		return binStrNE, true
	case "=/":
		return binGlob, true
	case "!/":
		return binNotGlob, true
	}
	return 0, false
}

func addOp(t string) (int32, bool) {
	switch t {
	case "+":
		return binAdd, true
	case "-":
		return binSub, true
	}
	return 0, false
}

func mulOp(t string) (int32, bool) {
	switch t {
	case "*":
		return binMul, true
	case "/":
		return binDiv, true
	}
	return 0, false
}

func (c *compiler) binary(ops func(string) (int32, bool), next func()) {
	next()
	for {
		t := c.peek()
		op, ok := ops(t)
		if !ok {
			return
		}
		c.i += len(t)
		next()
		c.emit(opBinary, op)
	}
}

func (c *compiler) relation() { c.binary(relOp, c.additive) }
func (c *compiler) additive() { c.binary(addOp, c.multiplicative) }
func (c *compiler) multiplicative() {
	c.binary(mulOp, c.unary)
}

func (c *compiler) unary() {
	switch t := c.peek(); t {
	case "!", "+", "-":
		c.i++
		c.unary()
		c.emit(opUnary, map[string]int32{"!": unNot, "+": unPlus, "-": unMinus}[t])
	case "!=", "!~", "!/": // "!" followed by an operand starting with = ~ /
		c.i++
		c.unary()
		c.emit(opUnary, unNot)
	case "++", "--":
		c.i += 2
		mark := len(c.p.code)
		c.unary()
		if !c.bare(mark) {
			c.fail("illegal object of assignment")
		}
		d := int32(1)
		if t == "--" {
			d = -1
		}
		c.emit(opPreIncr, d)
	default:
		c.primary()
	}
}

func (c *compiler) primary() {
	c.blanks()
	s := c.s
	if c.i >= len(s) {
		c.expected("operand")
	}
	ch := s[c.i]
	switch {
	case isDigit(ch) || ch == '.' && c.i+1 < len(s) && isDigit(s[c.i+1]):
		x, n := scanNumber(s[c.i:])
		c.i += n
		switch x.kind {
		case KInt:
			c.emitConst(Int(x.n))
		case KDecimal:
			c.emitConst(fixed(KDecimal, x.n, x.frac))
		default:
			c.emitConst(floatValue(x.f, c.in.sigfigs()))
		}
	case ch == '"' || ch == '\'' || ch == '`':
		c.quoted(ch)
	case ch == '(':
		c.i++
		c.comma()
		if !c.take(")") {
			c.expected("')' after '(...'")
		}
	case ch == '{':
		c.i++
		c.braced()
	case ch == '%':
		c.percentOperand()
	case ch == '$':
		c.dollarOperand()
	case isAlpha(ch):
		c.identifier()
	default:
		c.expected("operand")
	}
}

// quoted reads a string literal (EXP-5).
func (c *compiler) quoted(q byte) {
	var b strings.Builder
	s := c.s
	i := c.i + 1
	for {
		if i >= len(s) {
			c.fail("unmatched %c in string literal", q)
		}
		if s[i] == q {
			break
		}
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == q || s[i+1] == '\\') {
			i++
		}
		b.WriteByte(s[i])
		i++
	}
	c.i = i + 1
	c.emitConst(Str(b.String()))
}

// Kinds of EXP-22 warning; each is printed once per engine.
const (
	warnPercent = iota
	warnBracket
)

func (c *compiler) percentOperand() {
	start := c.i
	c.i++
	for c.i < len(c.s) && c.s[c.i] == '%' {
		c.i++
	}
	at := c.emit(opWarnPercent, 0)
	if c.i < len(c.s) && c.s[c.i] == '{' {
		c.i++
		c.braced()
	} else {
		c.operandSelector()
	}
	c.setA(at, int(c.str("Warning: \""+c.s[start:c.i]+"\" substitution in expression is legal, but can be confusing.  Try using \"{"+
		strings.Trim(c.s[start:c.i], "%{}")+"}\" instead.")))
}

func (c *compiler) dollarOperand() {
	s := c.s
	if c.i+1 < len(s) {
		switch s[c.i+1] {
		case '[':
			c.i += 2
			c.emit(opWarnBracket, c.str("Warning: $[...] substitution in expression is legal, but redundant.  Try using (...) instead."))
			c.bracketExpression()
			return
		case '(':
			c.i += 2
			saved := c.mode.literal
			c.mode.literal = false
			c.capture()
			c.mode.literal = saved
			return
		case '{':
			c.i += 2
			c.bodyOf()
			return
		}
	}
	c.expected("operand")
}

// identifier is a variable or a function call.
func (c *compiler) identifier() {
	s := c.s
	j := c.i
	for j < len(s) && isIdent(s[j]) {
		j++
	}
	name := s[c.i:j]
	c.i = j
	if !c.take("(") {
		c.emit(opRef, c.variable(name))
		return
	}
	n := 0
	if !c.take(")") {
		for {
			c.assign()
			n++
			if c.take(")") {
				break
			}
			if !c.take(",") {
				c.expected("',' or ')' after function argument")
			}
		}
	}
	c.p.calls = append(c.p.calls, c.ref(name, functionNumber, 0))
	c.emitWide(opCall, int32(len(c.p.calls)-1), int32(n))
}
