# Built-ins: variables, control, evaluation, loading, processes

IDs `VARC-* CTL-* LOAD-* PROC-*`. Grammar, `/if`, `/while`, substitution and scoping: `../language/`.

## Variables

| ID | Rule | Example -> expected |
|---|---|---|
| VARC-01 | `/set name=value` keeps value verbatim; `/set name value` drops leading blanks only. Names `[A-Za-z_][A-Za-z0-9_]*`, else `illegal variable name: X`, 0. Writes the global. | `/set a= x `, `strlen(a)` -> 3 |
| VARC-02 | `/set name` prints `% name=value` or `% name not set globally`; returns 1/0. `/set` alone prints nothing, returns 0. | `/set nosuch` -> 0 |
| VARC-03 | `/set name =v` warns `Warning: '=' following space is part of value.` | value is `=v` |
| VARC-04 | Special variables reject bad values and keep the old one (VAR-K rules). | `/set borg=maybe` -> error, unchanged |
| VARC-05 | `/setenv` = `/set` plus mark exported. `/export name` marks an existing global (`<name> not defined.`). Exported values reach shell children. | `/setenv X=1`, `/sh echo $X` -> `1` |
| VARC-06 | `/let` sets a local in the current call scope (top level: until the line ends). Shadowing a global raises `SHADOW`. Special values are not validated. `/let name` prints `% name=value` or `% name not set locally`. | in a macro `/let v=1`; after return `%{v}` empty |
| VARC-07 | `/unset name` (whole argument is one name): 1 if a global existed. Positive-integer specials: `<name> must be a positive integer, so can not be unset.` The export mark survives. | `/unset histsize` -> error, 0 |
| VARC-08 | `/listvar [-s] [glob]`: sorted globals as `/set name=value` (names only with `-s`); returns count. | `/set zz=1`, `/listvar zz` -> `/set zz=1`, 1 |
| VARC-09 | `/shift [n]` (default 1) drops positional parameters; 0 if n<0 (no change) or n exceeds the count (all dropped). | args `a b c`, `/shift` -> `%*` = `b c` |

## Control and evaluation

| ID | Rule | Example -> expected |
|---|---|---|
| CTL-01 | `/test expr` returns the value. A run-time error (e.g. unknown function) warns and abandons the macro body containing it; the caller goes on. A syntax error or wrong argument count warns and the body continues (language 11-errors). | `/test 2+3` -> `%?` = 5 |
| CTL-02 | `/return [expr]` ends the macro (or `/eval`, or the current top-level or file line) with the value, default 0. `/result` also prints it when the macro was not called as `name()`. | `/def f=/result 7`, `/f` prints 7; `f()+1` -> 8, no print |
| CTL-03 | `/break [n]` leaves n loops (default 1); more than exist ends the macro. It does not cross `/eval`. A `/break` outside any loop affects only its own line. | top-level `/break`, then `/echo x` -> `x` |
| CTL-04 | `/eval [-s<level>] text` runs text as a body with the caller's arguments and captures and a new local scope; `-s0`, `-soff`, `-sliteral` disable substitution. Result is the last statement's. | `/eval /result 4` -> 4 |
| CTL-05 | `/exit` abandons running macros back to the innermost `/load` (that file stops; its caller continues); outside a load does nothing, as tf does. Does not quit. | file: `/exit` then `/set x=1` -> `x` unset |
| CTL-06 | `/quit` asks the host to quit; the script continues until the host acts. | host sees quit requested |
| CTL-07 | `/:` does nothing and succeeds; `/true` succeeds; `/false` fails. Available before any library. | new engine `/false` -> `%?` = 0 |

## Loading files

| ID | Rule | Example -> expected |
|---|---|---|
| LOAD-01 | `/load [-q] [-o] [-s] file`. A name starting `/`, `.` or `~` is used as is; otherwise searched in the current directory then library directories (lanes: LANE-13). **EXTENSION**: asked from a file of a library directory (its commands and its macros), the library directories come first, so that a file in the current directory does not replace a library file. 1/0. Unknown flag: 0 silently; `LOAD: missing filename`. A failure prints `% LOAD: <name>: <reason>` (also for `/require`, also with `-q`). | `/load nosuch` -> `% LOAD: nosuch: No such file or directory`, 0 |
| LOAD-02 | `/load` says `% Loading commands from <file>.` (a `LOAD` hook may gag it); `-q` hides it, also nested; `%quiet` does not. A host load is silent about its own file. `-o` skips, successfully, a file already loaded (same resolved path, links followed, however it was loaded) and records the path once in `%_loaded_libs`. `/require` also skips a loaded library file or one recorded there: no `/loaded` line is needed (ENH-04). `loaded_files()` is the native list of every file loaded, first load first; a user macro of that name wins; a jailed script gets an empty list (ENH-05). | `/load -o f` twice -> one execution |
| LOAD-03 | Sets `%TFLIBDIR`, raises `LOAD`. A failing command does not stop the file. | command after an error still runs |
| LOAD-04 | Format: CR trimmed; `;` or `#` in column 1 is a comment (also inside a continuation); blank lines skipped; leading blanks removed; trailing `\` joins unless preceded by `%`; every command starts `/`, else `Invalid command. Aborting.` and the rest is not run. Warnings: `whitespace following final '\'`, `possibly missing trailing \`, `last command is incomplete because of trailing \`. | file with line `hello` -> returns 0 |
| LOAD-05 | Each command runs as a top-level line (no substitution of its text). `;;; -i<id>` gives the next world that id. | `/set a=%{b}` in a file stores literal `%{b}` |
| LOAD-06 | A nesting limit (default 32) stops self-loading with an error. | self-loading file -> error, engine usable |
| LOAD-07 | `/loaded token` records token. If it was already recorded and this file is being loaded by `/require`, the rest of the file is skipped silently; under `/load` the file runs again. `/require [-q] file` loads the file that way. Library behaviour: `../library/10-base.md` BAS-10, BAS-11. | file starting `/loaded T` then `/echo in`: `/load` twice prints `in` twice; a following `/require` prints nothing |
| LOAD-08 | `/load -s` (silent) drops the notices `Redefined macro <name>`, `Redefined binding <keys>` and `macro "<name>" conflicts with the builtin command` while the file runs, and in everything it loads or calls. Errors and other warnings still print, `LOAD`, `REDEF` and `CONFLICT` hooks still run, and `-q` is separate (it hides `Loading commands from`). It ends with the file, however the load ends. `/require -s` does the same. A line `;;; /load -s` in a file does this for that file, however it is loaded; a later `;;; /load -s end` returns to what the loader asked. Other hosts of `tf` scripts read both as comments. | `/load -s f` where `f` redefines a macro -> nothing; then `/load f` -> `Redefined macro` |

## Processes

| ID | Rule | Example -> expected |
|---|---|---|
| PROC-01 | `/repeat` and `/quote` create processes with PIDs from 1, never reused, run by the host loop under the creator's authority. Delay is measured from the scheduled time (late ones catch up); delay <= 0 means about 1 ms. | second PID is greater |
| PROC-02 | `/repeat [-w<world>] [-n] [-S] [-P] [-<delay>] count command`. Delay seconds or `h:m[:s]`, default `%ptime`; count positive or `i`. `-n` first run now; `-S` all runs now (no process; returns last result); `-w` world for sent text; `-P` run on prompts. Command gets full substitution each time. | `/repeat -S 3 /test ++n` -> `n` = 3 |
| PROC-03 | Errors: `invalid repeat count (..)`, `integer value too large`, `repeat count followed by garbage (..)`, `missing command`, `-S i would cause an infinite busy loop.` | `/repeat -S i /echo` -> last message |
| PROC-04 | `/quote [-d<disp>] [-w<world>] [-S] [-P] [-s<x>] [-<delay>] [pre]<c>source`; `<c>` first unescaped of `'` file, `!` shell output, backquote command output, `#` recall. `pre` loses backslashes; source trimmed, surrounding `"` removed. Each line is sent or executed as `pre`+line. disp `echo`, `exec`, `send`; default send if `pre` blank, else exec. | `/quote -S -decho pre:'f` with f = `a` -> `pre:a` |
| PROC-05 | `/quote` returns a PID, or with `-S` 1 (`!`: exit status). Asynchronous: one line per delay, first after one delay. `%qecho` shows each line. Errors `missing command character`, restricted, file not found. | `/quote x` -> missing command character |
| PROC-06 | `%lpquote` on makes every process prompt-driven. | no prompt -> no step |
| PROC-07 | `/kill pid...`: 1 if all killed; `no process <n>` and continue; non-numeric stops with 0; no args 1. | `/kill 999` -> 0 |
| PROC-08 | `/ps [-s] [-r] [-q]`: header `    PID     NEXT T D WORLD       PTIME COUNT COMMAND`, then one row per process in PID order, columns aligned under the header: PID and NEXT right-aligned, T `r` repeat or `q` quote, D blank or `e` (quote with `-decho`), WORLD, PTIME (interval), COUNT (runs left, `i` = no limit), command (a quote shows prefix, quote character and source). Times of a minute or more are `h:mm:ss`, shorter ones seconds with three decimals. `-s` PIDs only, one per line; `-r` repeats only; `-q` quotes only. | `/repeat -100 3 /echo aa`, `/ps` -> `      1  0:01:39 r             0:01:40     3 /echo aa` |
| PROC-09 | Sends from processes of a world whose automation is paused are dropped. Deleting a world kills its `-w` processes; renaming moves them. | unworld -> gone from `/ps` |
