# 02. Substitution and quoting

Substitution applies to bodies (see LEX-13 for what is not substituted). Examples are run by calling
a macro defined in a file, e.g. `/def t = BODY` then `/t ARGS`.

## General

**SUB-1** Each statement is substituted once, left to right, just before it runs. Inserted text is
never scanned again in the same pass.
After `v` holds the characters `a%;/echo INJECTED`: `/echo %v` => `a%;/echo INJECTED` (one line).

**SUB-2** Quote characters have no meaning outside expressions.
`v`=`1`: `/echo '%v' "%v"` => `'1' "1"`

**SUB-3** A missing value substitutes as empty.
Called with no arguments, `[%2]` => `[]`

## Positional parameters

A call's argument text is split into words at blanks. Quotes do not group.

**SUB-4** `%1`…`%n` the nth word (all following digits belong to n); `%*` the argument text with its
inner spacing and without outer blanks; `%#` the word count; `%0` the macro's name; `%-n` the text
from word n+1 on; `%L` last word; `%Ln` nth from last; `%-L` all but the last word; `%-Ln` all but
the last n. In text run by `/eval`, `eval()` or `/repeat`, `%0` is empty. `%{}` is nothing.
`/def t = /echo [%*] [%#] [%1] [%2] [%3] [%0] [%-1] [%L] [%-L] [%L2]`, `/t   a   b  c  ` =>
`[a   b  c] [3] [a] [b] [c] [t] [b  c] [c] [a   b] [b]`

**SUB-5** `/def t = /echo [%1][%2][%3]`, `/t "a b" c` => `["a][b"][c]`

**SUB-6** `%R` is a random word.

**SUB-7** `%P0`…`%Pn`, `%PL`, `%PR` insert regexp captures (PAT-14).
`-mregexp -t"^x(\\d+)"` on `x42 rest`: `cap %P1` => `cap 42`

## Variables

**SUB-8** `%name` (longest identifier) and `%{name}` insert a variable (chapter 04). Braces allow
adjacent text.
`v`=`val`: `%v %{v} %{v}x %vx` => `val val valx ` (the last is the unset variable `vx`).

**SUB-9** `%{selector-default}`: the default is used when the value is empty or unset. It may itself
contain substitutions. Any selector of SUB-4 works except `#` and `?`.
Called with no arguments: `[%{*-none}] [%{1-a b}]` => `[none] [a b]`
`[%{1-%{2-none}}] [%{nov-$[1+1]}]` => `[none] [2]`

**SUB-10** `%name-default` without braces: the default runs to the next space, tab, `%;` or `%|`.
`[%nov-dflt rest]` => `[dflt rest]`

**SUB-11** `%%`-free literals: a `%` followed by a space, or at the end of the text, stays.
`/echo 100%` => `100%`; `/echo a % b` => `a % b`
A `%` before other punctuation is dropped and the character stays: `%.` => `.`, `%(x)` => `(x)`.

**SUB-12** `%?` inserts the status of the last statement (LCTL-20).
`/test 7%;/echo [%?]` => `[7]`

## Expressions, commands, macro bodies

**SUB-13** `$[expr]` inserts the value of an expression (chapter 03). `]` inside strings or nested
brackets does not end it.
`$[1+2] [$[strcat("]",")")]]` => `3 [])]`

**SUB-14** `$(statements)` runs a body and inserts what it printed, lines joined with one space.
Blanks inside a printed line are kept. Blanks before the closing `)` are dropped from the statements:
`[$(/echo b   )]` => `[b]`. Text sent to a world is not captured.
`<$(/echo a%;/echo   b  c)>` => `<a b  c>`; `<$(/echo a $(/echo b $[1+1]))>` => `<a b 2>`
A literal `)` is written `\)`. `<$(/echo (x) \) )>` => `<(x ) )>` in `tf`.

**SUB-15** `$(...)` has no scope of its own for variables or parameters: `/let` inside it creates or
changes the local of the surrounding macro, and `/shift` shifts the caller's parameters.
`/def t = /let a=1%;/echo $(/let a=2%;/echo x)%;/echo [%a]` => `x`, `[2]`;
`/echo $(/shift%;/echo %1) %1` in a macro called with `a b c` => `b b`.

**SUB-16** `${name}` inserts the body of macro `name`, not expanded. A missing macro prints
`% macro not defined: name` [literal], inserts nothing and execution continues.
`/def m = some %1 body $[1]`, `/echo [${m}]` => `[some %1 body $[1]]`
`${world_name}` and the other `world_` names give fields of the current world.

## Quoting and deferring

**SUB-17** A run of N ≥ 2 `%` (or `$`) characters yields N−1 literal ones and nothing is substituted
by them. This defers substitution by one level.
`%%v %%%v $$[1] $$$(x)` => `%v %%v $[1] $$(x)`

**SUB-18** A `$` not followed by `[`, `(` or `{` (and not `$$`) is `${name}` without the braces: the
name is all following characters up to a blank or the end, after escapes are processed. `$foo` inserts
the body of `foo`; `<$foo>` asks for macro `foo>` and warns `% macro not defined: foo>`; `$foo\x`
asks for `foox`; a `$` before a blank or at the end asks for the empty name
(`% macro not defined: `). Nothing is inserted for a missing macro (SUB-16).

**SUB-19** `\c` gives the character c and removes its special meaning; `\` followed by digits gives
the character with that code. There are no `\n` or `\t` escapes.
`a\%v \$[1] \\ \65 \x41 \n \101` => `a%v $[1] \ A x41 n e`
With `%backslash` off, backslashes are literal.

## Can substituted text create new statements or commands?

**SUB-20** Not in the pass that inserts it. A value containing `%;` stays one statement, through
`%var`, `%*`, `$(...)` and `/set w=%v` alike.
`v` = `a%;/echo INJECTED` (set by `/def mk = /set v=a%%;/echo INJECTED`): `/echo %v` => one line,
`a%;/echo INJECTED`

**SUB-21** A statement is treated as a command only if it is written starting with `/`. A statement
that starts with a substitution is *sent to the world* even if the result starts with `/`.
`c`=`/echo INJ3`: `/def t = %c` sends `/echo INJ3`; it does not run.
Exception, by design: `/%cmd args` takes the command name from a variable.
`/set cmd=echo%;/%cmd dyn` => `dyn`
Control keywords produced this way are not recognised: `/%{kk-if} (0) /echo x` =>
`if: no such command or macro`

**SUB-22** Commands that run text again do create statements: `/eval` (and `/repeat`, `/quote` in
`` ` `` mode, and every macro whose arguments are re-read by them).

| `v` = `a%;/echo INJECTED` | Output |
|---|---|
| `/eval /echo %v` | `a` then `INJECTED` |
| `/eval /echo %%v` | `a%;/echo INJECTED` |
| `/eval -s0 /echo %%v` | `%v` |



**SUB-23** Text substituted into an expression written with `%` or `$[...]` becomes part of that
expression's source and can change it. `{name}` and bare names are values and cannot.
`v` = `1) + (x := 9`: `/test (%v)` then `/echo x=%x` => `x=9`; `strcat("[",{v},"]")` =>
`[1) + (x := 9]`

## Errors

**SUB-24** A malformed substitution (`%{x` with no `}`, `$[` with no `]`, `$(` with no `)`,
`%{-x}`, `%-` not followed by 1–9 or L) rejects the whole body: none of its statements run, one
message is printed, and the caller continues.
`/def t = /echo a%;/echo %{x%;/echo c`, `/def u = /t%;/echo d`, `/u` => the message and `d` only.
[literal] `unmatched $[` for `$[`; for `%{x%;` `tf` says
`unmatched { or illegal character '%'`.
