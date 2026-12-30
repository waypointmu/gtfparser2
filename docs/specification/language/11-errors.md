# 11. Errors and diagnostics

**ERR-1** Errors never become script exceptions. They print one message; execution goes on unless a
rule says otherwise. `/def t = /zzz%;/echo [%?]` => the message, then the echo runs. An unknown command
leaves `%?` unchanged: `/test 7%;/zzz%;/echo [%?]` => `[7]`; after `/test 0` => `[0]`.

**ERR-2** Format [literal]: `% ` then, for code from a file, `<path>, line N: ` (or
`lines A-B: `), then the running macro's name or the command name in capitals and `: `, then the
message. `% /dir/f.tf, line 3: t: division by zero`
A failed `/load` or `/require` reads `% LOAD: <name>: <reason>` after the file and line prefix:
`% LOAD: /nope: No such file or directory`, also with `-q`, typed or
from a file. `tf` also adds `LOAD:` to errors of bare expression commands at file
level; follow it.

**ERR-3** Effect of an error:

| Kind | Effect |
|---|---|
| malformed body: control structure, substitution, `(cond)` syntax, bad pipe | nothing in the body runs; caller continues |
| run-time error while substituting or evaluating (`$[...]`, `/test`, a condition; e.g. unknown function) | earlier statements stand; the rest of this macro is abandoned; caller continues |
| expression syntax error or wrong argument count in `/test` | the message; that expression is not evaluated; the body continues (`/test 1 && 2%;/echo after` prints `after`); in an `/if` or `/while` condition a syntax error abandons the macro |
| failing command (unknown command, not connected, refused value) | status 0; the next statement runs |
| instruction limit, interrupt | the whole execution stops |

`a%;$[nofunc()]%;c` called from `u = /t%;/echo d` => `a`, message, `d`
`/test nofunc()%;/echo c` => message only. As `tf`. `/def t = /zzz%;/echo [%?]` => message, then the echo runs.

**ERR-4** A syntax error in `$[...]` found while running prints, e.g.
`expression syntax error: expected operand, found ']'.` and the caller continues;
in `tf` `a` is not printed (as if rejected before running).

**ERR-5** Expression syntax [literal]: `expression syntax error: expected WHAT, found X.`, X being a
quoted token or `end of body`.

| Source | Message |
|---|---|
| `1 +` | `expected operand, found end of body` |
| `(1` | `expected ')' after '(...', found end of body` |
| `1 ? 2` | `expected ':' after '?...', found end of body` |
| `1 2` | `expected end of expression, found '2'` |
| `2 ** 3` | `expected operand, found '*'` |
| `5 % 2` | `expected end of expression, found '%'` |

Others: `illegal object of assignment` (`3 := 4`), `unmatched " in string literal`,
`nofunc: no such function`. A wrong argument count rejects the
whole body before it runs: `/echo x%;/echo $[strlen("a","b")]` prints only
`strlen: found 2 arguments, expected 1`

**ERR-6** Control structure [literal]: `macro syntax error: expected /endif, found end of body.`
(also `/then`, `/do`, `/done`); `unexpected /ENDIF in outer block`; `macro syntax
error: expected end of statement after /endif, found '/x'.  (Possibly missing '%;')`;
`/BREAK syntax error: expected positive integer, found 'x'.`

**ERR-7** Pipe [literal]: `Piping input to a server command is not allowed.`,
`Piping output of a server command is not allowed.`, `Piping output of a special command is not
allowed.`, `'%|' must be followed by another command.`

**ERR-8** Command substitution: `unmatched (` for a missing `)`; `/RETURN may be called only directly
from a macro, not in $() command substitution.` [literal]. `[$(/return 1)]` => both messages

**ERR-9** No script makes the engine crash or print internal errors. (`tf` can do both.)

**ERR-10** Order between messages and printed output: `tf` often showed a message before
output produced earlier in the same execution. Here they stay in execution order, so conformance tests do not
depend on it.
