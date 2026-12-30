# Language specification

Observable behaviour of the script language for gtfparser2.

| File | Area | IDs |
|---|---|---|
| 01-lines.md | files, comments, continuation, statements, pipes | LEX |
| 02-substitution.md | substitution, quoting, injection | SUB |
| 03-expressions.md | types, operators, functions, number formats | EXP |
| 04-variables.md | variables and scoping | LVAR |
| 05-macros.md | definition and invocation | LMAC |
| 06-control.md | control flow, the `/( ... )` expression statement, status, limits | LCTL |
| 07-patterns.md | simple, glob, regexp, substr, captures | PAT |
| 08-triggers.md | triggers | LTRG |
| 09-hooks.md | hooks | HK |
| 10-processes.md | timers and processes | PRC |
| 11-errors.md | error behaviour | ERR |

## Conventions

- `[literal]` marks text scripts can depend on.
- `tf` means TinyFugue 5 with its stock script library. Where nothing else is said, the behaviour is the same as
  `tf`'s; differences are stated in the clause.
- `=>` separates input from printed output. `%;` examples written as `/def` lines belong in a script
  file, followed by the call.
- The cases under `conformance/cases/language/` carry these clause numbers and are compared with a running `tf`.

## Five behaviours worth knowing

| Question | Answer | Rules |
|---|---|---|
| Can substituted text create new statements? | Not in the pass that inserts it, and a substituted `/...` statement is sent, not run. `/eval` and other re-running commands do create them; `%` or `$[..]` inside an expression can change the expression. | SUB-20 to SUB-23 |
| Which match styles ignore case; what is the regexp dialect? | simple and substr are case-sensitive; glob ignores case in every alphabet (PAT-9); regexp is PCRE with smart case. | PAT-2, PAT-10 to PAT-13 |
| After a rewrite, what do later triggers match? | The new text. The rewriting body keeps the old parameters. | LTRG-15, LTRG-16 |
| How are continued lines joined? | `\` removed, next line's leading blanks removed, nothing inserted; files only. | LEX-6 to LEX-12 |
| How are computed numbers formatted? | By type: int, decimal with at least one fraction digit, float with `%sigfigs` and a trailing `.` when it looks integral. | EXP-26 to EXP-28 |

## Notes

IDs of macro, control, trigger and variable rules start with `L` so they do not collide with
`../core/`.

## Not covered here

Command option tables, built-in functions, variable list, attributes and colours, keys, worlds,
files: see `../core/`.
