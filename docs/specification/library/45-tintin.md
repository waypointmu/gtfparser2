# tintin: a few TinTin++ commands (`TIN-*`)

`gtflib/tintin.tf` (script), loaded only by `/require tintin.tf`. Enough for a basic TinTin++ user to
feel at home; not a full set. Behaviour follows TinTin++ as publicly documented; no code from it.
Tests: `gtflib/tests/tintin_test.go`.

## Lines
| ID | Behaviour |
|---|---|
| TIN-01 | Nothing changes until the file is loaded. |
| TIN-02 | A typed line starting `#` that names no command below goes to the game unchanged, as does a line starting `;` and a bare `#123`. |
| TIN-03 | `;` outside braces separates commands; `\;` is a plain `;`. Unlike `tf`, this also splits ordinary typed lines. |
| TIN-04 | Only typed lines are read. A line sent by a script, a trigger or a button (not in the input history) goes on unchanged. |
| TIN-05 | What is sent still passes other SEND hooks (`/mark` records it). |
| TIN-06 | `$name` and `${name}` become the variable's value; unknown names stay. |

## Commands
Names ignore case and may be shortened (`#act`, `#al`, `#sub`; `#h` is `#help`, `#un` is `#unaction`).
Braces are optional for one word; the last argument takes the rest of the line. With no argument a
command lists its entries; with one (a name or `*` glob) the matching ones. `#un...` takes the exact
entry, else a `*` glob.

| ID | Form | Notes |
|---|---|---|
| TIN-10 | `#alias {name} {commands}`, `#unalias` | Matches the first word, case as typed |
| TIN-11 | | `%0` all arguments, `%1`-`%9` words or `{groups}` |
| TIN-12 | | With no `%n`, arguments are added to the end. An alias is not expanded inside itself |
| TIN-20 | `#variable {name} {value}`, `#unvariable` | Session only |
| TIN-30 | `#action {pattern} {commands} {priority}`, `#unaction` | Priority 0-9.9, lower first, default 5; one action per line |
| TIN-31 | | Text captured from the game is data: never a separator, brace, variable or command |
| TIN-32 | patterns | `^`, `$`, `%1`-`%99`, `%*` and `*`, `%%`; case matters; anything else is literal |
| TIN-40 | `#gag {pattern}`, `#ungag` | Whole line |
| TIN-41 | `#highlight {pattern} {colour}`, `#unhighlight` | The matched text. black red green yellow blue magenta cyan white, `light`/`bold`, `b` (background), underscore, reverse, blink, dim, orange pink azure jade violet, `<abc>` (a-f) |
| TIN-42 | `#substitute {pattern} {new}`, `#unsubstitute` | Every match in the line; `%n` and `$name` in the new text |
| TIN-50 | `#3 {commands}` | At most 100 times |
| TIN-51 | `#delay {seconds} {commands}` | |
| TIN-52 | `#ticker {name} {commands} {seconds}`, `#unticker` | |
| TIN-53 | `#showme {text}`, `#nop`, `#help` | |
| TIN-60 | `#read {file}` | Runs the file's `#` commands. A command goes on to the next line starting `#`; `/* */` comment lines are skipped; other text before the first command is reported |
| TIN-70 | the `/` names (`/action`, `/math`, `/session`, ...) | As before; the old `#N command` repeat is TIN-50 |

## Not covered
`#if`, `#else`, `#math`, `#format`, `#regexp`, `#foreach`, `#loop`, `#while`, `#switch`, `#function`,
`#event`, `#macro`, `#class`, `#session`, `#zap`, `#write`, `#log`, `#map`, `#path`, `#split`, `#tab`,
`#prompt`, `#list`, `#config`, `#send`, `#all`, `#system`, `#script`, and the rest of TinTin++. Also: `{regex}` and `%w %d %s` in patterns, patterns in alias
names, `%n` above 9 in captures, `$variables` inside patterns, `<f..>` colour codes in text, nested
tables `$a[b]`, named `#delay`.

## Limits
- `/load` treats lines starting `#` as comments (LEX-2), so a `.tf` file cannot hold these commands:
  put them in a file for `#read`. Changing that needs the engine.
- A substituted line loses the colours the game sent; with two substitutes on one line, one wins.
- Entries are not saved on exit.
