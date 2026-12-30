# 03. Expressions and values

Expressions occur in `$[...]`, `/( ... )`, `/test`, `/return`, `/result`, `/if (...)`, `/while (...)`, `/def -E`.
`/test echo(X)` is used below to show the value of X.

## Types

**EXP-1** Types and their `whatis()` names: `int`, `decimal` (fixed point, 6 fraction digits; also
durations), `atime` (clock time), `float`, `string`, `enum` (word-list special variable). `whatis()`
of a bare variable gives `id:` plus the type, `id:` alone if unset.
`whatis(1) whatis(1.5) whatis(0:01) whatis(time()) whatis(1e3) whatis("s")` =>
`int decimal decimal atime float string`; after `x:=2` and `/set y=2`: `id:int id:string`,
`x+y` is `4` (int), `whatis(borg)` is `id:enum`.

**EXP-2** Integer literals are digit strings; a leading 0 is not octal and there is no hex.
`010+1` => `11`; `"0x10"+0` => `0`

**EXP-3** Integer range. `tf` keeps large literals but does arithmetic in a narrower
range: `2000000000+2000000000` => `4000000000.` (float), `100000000000+1` => `1215752193`,
`9223372036854775807+0` => `-1`. Here integers are 64 bits.

**EXP-4** `h:mm` and `h:mm:ss[.f]` literals are durations in seconds, type `decimal`.
`1:30` => `5400.0`; `0:10 - 0:00:30` => `570.0`; `0:01:01.5` => `61.5`; `-0:02` => `-120.0`

**EXP-5** String literals use `"`, `'` or a backquote. Only `\` before the same quote or before `\`
is an escape; any other backslash is kept. Nothing is substituted inside a string by the expression
itself (the body's own substitution has already happened).
`"a\nb \" q \\ z"` => `a\nb " q \ z`; `'it\'s'` => `it's`

## Conversions

**EXP-6** A string used as a number: skip blanks, optional sign, take the longest numeric prefix
(int, decimal, exponent form or `h:mm`); no prefix means 0.
`"abc"+1` `"12abc"+0` `"1:30"+0` `-"abc"` => `1 12 5400.0 0`; `"5"+"6"` => `11`; `"1e3"+0` =>
`1000.`; `""+0` => `0`; `".5"+0` => `0.5`

**EXP-7** `" -1.5x"+0` gives `-0.5` in `tf` and `-1.5` here; `"-1.5"+0` and `v+0` after `/set v=-1.5` give `-1.5` in both. `"."+0` is `0.0` against `0`.


**EXP-8** Truth: a value is true when its number is not 0. `!"abc"` => `1`

## Operators

Highest first. Binary operators group left to right unless said.

| Level | Operators |
|---|---|
| 1 | `(...)`, `name(args)` |
| 2 | prefix `!` `+` `-` `++` `--` |
| 3 | `*` `/` |
| 4 | `+` `-` |
| 5 | `=` `==` `!=` `<` `<=` `>` `>=` `=~` `!~` `=/` `!/` |
| 6 | `&` |
| 7 | `\|` |
| 8 | `? :` (right to left) |
| 9 | `:=` `+=` `-=` `*=` `/=` (right to left) |
| 10 | `,` |

**EXP-9** There are no `&&`, `||`, `%`, `**`, `^`, `<<`, `~` or postfix `++`: each is a syntax error.
`1 && 2` => `expression syntax error: expected operand, found '&'.`
Such an error in `/test` does not stop the body around it (11-errors).

**EXP-10** `1+2*3` => `7`; `10-3-2` => `5`; `3>2>1` => `0`

**EXP-11** Comparisons other than `=~ !~ =/ !/` compare numbers. `=` is the same as `==`.
`"a"=="b"` => `1`; `"10"<"9"` => `0`; `2=2` => `1`

**EXP-12** `=~` and `!~` are exact, case-sensitive string (in)equality (not regexp).
`"a"=~"a"` `"a"=~"A"` `"a"!~"b"` => `1 0 1`

**EXP-13** `s =/ g` / `s !/ g` test the glob g against s (PAT-4). An invalid glob warns and both give 0.
`"Hello"=/"h*o"` => `1`; `"x"=/"["` => `0` plus `glob error: unmatched '['`

**EXP-14** `a & b` yields a if a is false, else b; `a | b` yields a if true, else b. The result is
the operand itself, and the other side is not evaluated when not needed.
`3 & "y"`, `"x" & 1`, `0 | "z"`, `5 | 9` => `y x z 5`; after `a:=0 & (b:=1)`, `b` is unset.

**EXP-15** `c ? a : b`; `a` may be omitted and then c itself is the value. `7 ?: 3`, `0 ?: 3` => `7 3`.
`1 ? 2:3` is a syntax error because `2:3` reads as a time.

**EXP-16** Arithmetic result: int with int gives int (division truncates toward zero: `7/2` `-7/2`
=> `3 -3`). `+ -` with a decimal gives decimal (`1.5+1.5` => `3.0`). `*` and `/` with a decimal or
float operand give float (`1.5*2` => `3.`, `2.0*1` => `2.`, `7/2.0` => `3.5`, `5/0.5` => `10.`).


**EXP-17** Errors: division by zero gives `division by zero`; a float result out of range gives
`* operator: arithmetic overflow` (or the other operator's symbol). [literal]

**EXP-18** Assignment needs a bare name on the left, else `illegal object of assignment` [literal].
`:=` keeps the value's type; compound forms and prefix `++ --` return the new value.
`x:=5, x+=2, x-=1, x*=3, x/=4, ++x, --x` => `5 7 6 18 4 5 4`; `(1,2,3)` => `3`
Integers are 64 bits: `+` past the range gives a float, while `++`/`--` past it is the error
`integer overflow` and leaves the variable alone.

**EXP-19** A bare variable operand is read when its operator is applied, after the other side ran:
with `y:=5`, `y - --y` => `0`

## Operands inside expressions

**EXP-20** A bare identifier is a variable; unset is the empty string. No `true`/`false` constants.
`pi` and `e` are predefined variables.

**EXP-21** `{sel}` and `{sel-default}` give the same values as `%{...}` as operands.
Called as `/t a b c`: `{1}` => `a`; `strcat({*},"|",{#},"|",{-1},"|",{9-dflt},"|",{L})` =>
`a b c|3|b c|dflt|c`

**EXP-22** `%x`, `$[..]`, `$(..)`, `${..}` are also accepted, with a warning for `%` and `$[`:
`Warning: "%{v}" substitution in expression is legal, but can be confusing.  Try using "{v}" instead.`
`Warning: $[...] substitution in expression is legal, but redundant.  Try using (...) instead.` [literal]
Each of the two warnings (one for `%` forms, one for `$[`) is printed at most once while the program
runs, whatever macro or line triggers it again.
With `v`=`1+2`, `%{v}` as an operand is the string `1+2`, not 3.

## Function calls

**EXP-23** Order of lookup: built-in function (case-sensitive name), user macro (any case), built-in
command used as a function. So a macro replaces a command also when called as a function
(`/def version = /result 7`: `version()` => `7`) but never replaces a built-in function; it
can still be run as a command (`/def strlen = /result 99`: `strlen("ab")` => `2`, `/strlen` => `99`
). `@name(...)` is a syntax error.
Exception: a function this engine adds beyond `tf` gives way to a user macro of that name, so
existing scripts keep their meaning (core PROP-00).

**EXP-24** A user macro called as a function gets each argument as exactly one parameter, blanks and
empty strings included; `%*` is them joined by single spaces.
`/def p = /echo %# [%1] [%2] [%*] [%0]`, `p("a b","","c")` => `3 [a b] [] [a b  c] [p]`

**EXP-25** Its value is that of `/return` or `/result` (type kept), otherwise the value of the last
command that produced one; `/set` and `/let` produce none (empty string). `/result` does not print
in this form. Printed output of the body is shown normally, not captured.
`add = /result {1}+{2}`: `add(2,3)` => `5`, `whatis` `int`; `stat = /test 1+1` => `2`;
`/set z=1` only => empty.

## Number formatting

**EXP-26** int: digits. decimal: trailing zeros removed, at least one fraction digit (`1.50` =>
`1.5`, `100.000000` => `100.0`). atime: seconds with fraction. float: at most `%sigfigs` (default 15)
significant digits, exponent form when very large or small; a `.` is appended when a non-negative
result would otherwise look like an integer.
A number written with at most 6 fraction digits is a decimal; with more, or beyond the range of a
64-bit integer part, it is a float. A decimal keeps its integer part exactly (signed 64-bit) and six
fraction digits, so the whole 64-bit range keeps all six. `whatis(0.123456)` => `decimal`,
`whatis(0.1234567)` => `float`, `12345678901234567.0` => `12345678901234567.0`,
`123456789012345.123456+0` => `123456789012345.123456`, `99999999999999999999.0` => `1e+20`.
`0.1234567+0` => `0.1234567` (not cut to 6 places).

| Expression | Printed |
|---|---|
| `2/3.0` | `0.666666666666667` |
| `1e20`, `1e-7` | `1e+20`, `1e-07` |
| `1e3` | `1000.` |
| `1234567.0*1` | `1234567.` |
| `-2.0*1` | `-2` |
| `sqrt(16)` | `4.` |
| `1.0/3*3` | `1.` |
| `0.1+0.2` | `0.3` |
| `7.000001` | `7.000001` |



**EXP-27** `%sigfigs` affects floats only. With `/set sigfigs=3`: `1234567.0*1`, `1.0/3`,
`1234567`, `1234567.123` => `1.23e+06 0.333 1234567 1234567.123`

**EXP-28** The same forms are used when a value is substituted or stored:
`/set r=$[2.0*3]`, `s=$[1.5+1.5]`, `u=$[10/4]`, `w=$[0.1+0.2]` store `6.`, `3.0`, `2`, `0.3`, as
strings; `$[r+1]` => `7.0`, `$[s+1]` => `4.0` (they are re-read as decimals).
