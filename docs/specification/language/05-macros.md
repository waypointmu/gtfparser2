# 05. Macro definition and invocation

The full option tables of `/def`, `/list`, `/purge` and the rest belong to the core specs. This file
fixes what the language depends on.

## Definition

**LMAC-1** `/def [options] [name] [= body]`. The name is what precedes the first `=`, trimmed; the
body is what follows, with leading blanks removed. Trailing blanks of the body are kept.
`/def a =    /echo [x]     ` lists as `/def a = /echo [x]     `; `/def c=nospace` lists as
`/def c = nospace`; `/def b = ` and `/def d2` list as `/def b ` and `/def d2 `.

**LMAC-2** `-` or `--` ends the options, so a name may begin with `-`.
`/def -- -dash = /echo dash` then `/-dash` => `dash`

**LMAC-3** An option's argument is attached to its letter and may be quoted with `'`, `"` or a
backquote; flags may be grouped. `-p`, `-c`, `-n` take expressions: `-p"1+2"` gives priority 3.


**LMAC-4** Illegal names: starting with `#`, `@`, `!`, `/`, or containing a blank:
`illegal macro name "x y".` Reserved: `break do done else elseif endif exit if let result return set
setenv test then while eval`: `"if" is a reserved word.` [literal] Nothing is defined.

**LMAC-5** A named macro replaces one of the same name (any case) and warns `Redefined macro a`
[literal] (hook REDEF); with `%redef` off it fails with `macro a already exists` and the old body
stays.

**LMAC-6** An identical redefinition is silent and keeps the number.
`/def a = x` twice, then `/list a` => one entry with the first number, no message.

**LMAC-7** A macro named like a built-in command is allowed and takes over `/name`; defining it warns
`warning: macro "version" conflicts with the builtin command.` [literal] (hook CONFLICT).

**LMAC-8** Unnamed definitions (no name) accumulate; each gets a number. Numbers only increase.

**LMAC-9** A bad option, pattern, expression or attribute defines nothing.
`/def -z a = 1` => `invalid option` and a summary; `-t"unclosed` => `unmatched "`;
`-E"1+"` => `expression syntax error: ...`; `-w"nosuch"` => `No world nosuch`.

**LMAC-10** A top-level `/def` stores the body unsubstituted. A `/def` inside a body is substituted
like any statement first, which is why nested definitions write `%%;` and `%%{1}`.

## Invocation

**LMAC-11** `/name args` looks for a user macro (any case; `#n` by number), then a built-in command,
then fails with `name: no such command or macro` [literal] (hook NOMACRO); `%?` is left unchanged.
`/M   hello   ` runs `m`, `%0` is `m`, `%*` is `hello`

**LMAC-12** A call opens a new scope with its own parameters. Its status is that of `/return` or
`/result`, otherwise of the last statement. An empty body behaves as one empty statement: it sends an
empty line to the current world (status 1; not connected: the usual warning, status 0), also when
called as a function. `/def e =`, connected, `/e` => the server receives an empty line. (The old
engine sends nothing.)

**LMAC-13** `name(args)` calls it as a function (EXP-23 to EXP-25).
`add = /result {1}+{2}`: `add(2,3)` => `5`

**LMAC-14** `/@name` runs the built-in even when a macro has that name. `/!name` runs `name` and then
negates `%?` (if the name is unknown, the unchanged `%?` is negated). `/@` and `/!` do not apply to
control keywords; with both, `!` comes first.
`/@test echo("at ok")` => `at ok`; `/!r%;/echo [%?]` where r returns 5 => `[0]`;
`/!set x=1%;/echo [%?]` => `[0]`
`/!test`, `/!result` and `/!return` do not find the command: `test: no such command or macro`;
`/!@test 0` gives `test: not a builtin command`.

**LMAC-19** `/@name` where `name` is not a built-in command rejects the whole body it appears in, even
in a branch that would not run: it prints `name: not a builtin command` [literal] and nothing in that
body runs; the caller goes on. `/def t = /echo a%;/if (0) /@zz%;/endif%;/echo b`, `/t` => only the
message.

**LMAC-15** `//text`. In `tf` a statement `//echo hi` printed `hi` and `//who`
reported `who: no such command or macro`, so the extra slash is ignored. To send a line starting with `/`, scripts can use `/send` or substitution
(SUB-21).

**LMAC-16** A statement not starting with `/` is substituted and sent to the current world; status 1
if sent, 0 otherwise. Unconnected it warns `Not connected.` [literal]. With `%hook` on, a SEND hook
may take it (HK-9).

**LMAC-17** A macro replaces a built-in command of the same name, also when other code calls that
name (lanes and `/protect` permitting); `/@name` reaches the built-in. A user `/connect` can wrap
`/@connect`. Built-in functions cannot be replaced (EXP-23).
`/echo`, `/send`, `/prompt`, `/substitute` and `/addworld` are built-ins here; in `tf` they
are library macros, so `/@echo` there reports `echo: not a builtin command`.

## Recursion

**LMAC-18** Nesting is limited by `%max_recur` (default 100): at most `%max_recur` - 1 nested macro
invocations, the typed one included. With `/set max_recur=5`, typed
`/def q = /test echo({1})%;/q $[{1}+1]` and `/q 1` prints `1` to `4`; the fifth call does nothing and
warns `q: recursion count exceeded %max_recur (5)` [literal]; callers continue. A `/load` in progress
takes one level (the same call from a file prints `1` to `3`). Built-in commands take none; in
`tf` `/echo` is a library macro and takes one, but here it is built in. Nesting through `eval`
counts too, even with no macro involved: `eval: recursion count exceeded %max_recur (100)`.