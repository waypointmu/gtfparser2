# 06. Control flow and status

## Structure

    /if cond body { /elseif cond body } [ /else body ] /endif
    /while cond body /done

`cond` is `(expression)`, with no `/then` or `/do` after it (LCTL-1), or a statement list followed by the
required `/then` (for `/if`) or `/do` (for `/while`).

**LCTL-1** Keywords are recognised as the first word of a statement, or directly after a condition,
`/then`, `/else` or `/do`; any case. They are recognised as written, never from substitution (SUB-21).
`/IF (1) /echo upper%; /ENDIF` => `upper`
Exception: after a parenthesized condition, `/then` or `/do` is an error
(`unexpected /THEN in IF body`, `unexpected /DO in WHILE body`); `/if (1) /then /echo a%;/endif` runs
nothing. They belong to the command form (`/if /test 1%; /then ...`).

**LCTL-2** A space is needed between `/if` or `/while` and `(`. `/if(1) /echo x%; /endif` and
`/while(0) x%;/done` are structural errors (`unexpected /ENDIF in outer block`,
`unexpected /DONE in outer block`).

**LCTL-3** The whole body is checked before anything runs; a structural error runs nothing, prints one
message, gives status 0, and the caller continues.
`t = /echo a%;/if (1) /echo b`, `u = /t%;/echo d`, `/u` =>
`macro syntax error: expected /endif, found end of body.` and `d`; no `a`.
Messages: chapter 11.

**LCTL-4** The same applies to a syntax error in a `(expression)` condition:
`/if (1 +)` => `expression syntax error: expected operand, found ')'.`

**LCTL-5** `(expression)` conditions are evaluated from the source text. `%x`, `{x}`, `$[..]` in them
are values, not pasted text (`%` forms warn, EXP-22).
With `v` = `1) /echo INJECTED%;/if (1`, `/if (%v) /echo yes%; /endif` => `yes` only.

**LCTL-6** A list condition is substituted like any statement; it is true when its last status is true.
`/if /test %1%; /then /echo yes%; /else /echo no%; /endif` with `1` => `yes`, with `0` => `no`

**LCTL-7** `%;` written directly after `(cond)` or `/else` makes an empty first statement: an empty
line is sent. Warning [literal]:
`Warning: "%;" following "/IF (...)" sends blank line to server, which is probably not what was intended.`
(likewise `WHILE`, `ELSEIF`, `ELSE`).
One-line forms that write `/while (1)%; ...` send a blank line on each pass.

**LCTL-8** A run-time error in a condition abandons the whole running macro (no `/else`, nothing after
`/endif`); the caller continues.
`/if (nofunc()) /echo yes%; /else /echo no%; /endif%;/echo after` => only
`nofunc: no such function`.

**LCTL-9** Branches: `/if (%1 > 1) /echo big%; /elseif (%1 == 1) /echo one%; /else /echo small%; /endif`
with `5`, `1`, `0` => `big`, `one`, `small`

**LCTL-10** `/while` tests before each pass.
`/let i=0%;/while (i < 3) /echo i=%i%; /test ++i%; /done` => `i=0`, `i=1`, `i=2`
`/while /test i < 2%; /do ...` behaves alike.

**LCTL-11** Control statements also work at file or typed level.
`/set n=0` then `/while (n<2) /test ++n%; /echo n%n%; /done` => `n%n` twice (bodies there are not
substituted, LEX-14).

**LCTL-12** `/break [n]` leaves n loops (default 1).
`/while (1) /while (1) /break 2%; /done%; /echo no%; /done%; /echo out2` => `out2`

**LCTL-13** `/break` outside any loop ends the current macro; the caller continues.
`b3 = /echo a%; /break%; /echo b`, `b4 = /b3%; /echo c` => `a`, `c`
At top level it has no effect: `/break` then `/echo still` => `still`.

## Leaving

**LCTL-14** `/return [expr]` ends the macro with that value (0 if omitted). `r = /return 5%;/echo no`,
`/r%;/echo [%?]` => `[5]`; `r()` => `5`.

**LCTL-15** `/result [expr]` is `/return` that also prints the value when the macro was called as a
command: `$(/q)` captures it; `q()` returns it silently.

**LCTL-16** Inside `/eval`, `/return` ends only the eval, with that status:
`/eval /return 3%;/echo after [%?]` => `after [3]`

**LCTL-17** `/return` or `/result` written directly in `$(...)` is an error that rejects the body.
`/echo [$(/return 1)]` => `/RETURN may be called only directly from a macro, not in $() command
substitution.` then `unmatched (` [literal]; nothing printed.


**LCTL-18** `/exit` abandons all running macros and stops the file being loaded (that file only).
`ex = /echo e1%;/exit%;/echo e2`, `ex2 = /ex%;/echo e3`; calling `ex2` from a file => `e1`, and
the rest of the file is not read.

**LCTL-19** An interrupt from the host or user stops the execution at the next statement.

## Expression statement `/( ... )`

A gtfparser2 addition (ENH-24); `tf` reports `no such command or macro`, so no older script uses it.

**Syntax** `/( expression [, expression ...] )`

It is a short way to write `/test`: the text between the parentheses is evaluated exactly as
`/test` would evaluate it. `/test` remains and means the same.

```
/def heal = /(hp := hp + 10, casts := casts + 1)
/def check = /if (hp < 50) /(send("rest"), resting := 1)%; /endif
/def load = \
    /(_h := tfopen(_file, "r"), \
      _lines := 0)
```

**LCTL-30** The expressions run left to right. `%?` and the value of the statement are those of
the last one, as with `/test`. Substitution, variables, errors, limits, the debugger and the
profiler treat it as `/test`. `/(1, 2)%; /echo %?` => `2`.

**LCTL-31** The `)` that matches the opening `(` ends the statement. Parentheses inside strings
(`"..."`, `'...'`, `` `...` ``) do not count. `/(echo(")"))` => `)`.

**LCTL-32** It stands wherever a command may: in a macro body between `%;`, in `/if` and `/while`
blocks, on a typed line, in a file, and inside `$(...)`. `\` continues it over lines as usual.

**LCTL-33** After the closing `)` only the end of the statement (`%;`, `%|`, the end of the body)
may follow. A missing `)`, or a `%;` before it (as in a string `"a%;b"`, which `/test` splits too;
write `%%;`), is `/( syntax error: unmatched '('.` Other text after it is
`/( syntax error: found '<text>' after the closing ')'.` The macro does not run.

**LCTL-34** Its output cannot be piped with `%|`, as for `/test`. It always means the built-in
`/test`, even if a script defines a macro of that name.

## Status `%?`

**LCTL-20** `%?` is the status left by the last statement that set one. `/test X` gives X itself (`0`,
`s`). A successful assignment by `/set name=value`, `/set name value`, `/let` or `/setenv` leaves `%?`
unchanged: `/test 7%;/set x=1%;/echo [%?]` => `[7]`, after `/test 0` => `[0]`; likewise `/let` and
`/setenv`. `/set x` showing an existing variable gives 1, a variable not set gives 0; `/unset` gives 1
if it removed a variable, else 0.
`/test 0%;/echo [%?]%;/test "s"%;/echo [%?]` => `[0]`, `[s]`

**LCTL-21** An `/if` with no branch taken, an `/if` with an empty taken branch, and a `/while` that never
runs its body leave `%?` unchanged. `/test 7%;/if (0) a%;/elseif (0) b%;/endif%;/echo [%?]` => `[7]`;
`/test 3%;/while (0) /echo%;/done%;/echo [%?]` => `[3]`.

## Limits

**LCTL-22** `%max_instr` (default 1000000) limits statements per top-level execution; past it the whole execution stops
with `instruction count exceeded %max_instr (N).` [literal]
`/set max_instr=20`, `/while (1) /test 1%;/done` => that message; later lines still run.
