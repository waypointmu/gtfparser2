# base: loading, constants, logic, loops, words, strings (`BAS-*`)

Script names: `stdlib.tf`. See `00-conventions.md`.
**Protection**: default open; lockable `hook` (or `lock` for `/require`, `/loaded`).
**Private helpers**: the record of loaded tokens; no name is promised.
**Override points**: the variables and value macros below; `local.tf`; any command by `/def`.
**Defaults**: `tick_warn`, `tick_action`, `proxy_command`, `proxy_connect`, `key_<name>`, `key_esc_tab`, `complete`,
`complete_<kind>`, `_complete_from_list` and the `*FILE` value macros are defined only where no macro of the name
exists, as variables are set; one defined before the library loads stays, silently. 
## Start-up and values
| ID | Rule | Example -> expected |
|---|---|---|
| BAS-01 | A default session has, without `/require`: the commands of this file, io, worlds, definitions, status bar, default keys, completion, stacks and queues, active-world queue, colors, `/at`, the list commands and `/textencode`. | fresh start: `/car a b` -> `a`; `/push x` works |
| BAS-02 | `%tf_stdlib_id` is a non-empty version string of this library. | `/test tf_stdlib_id !~ ""` -> 1 |
| BAS-03 | `%maxpri` = 2147483647; `%pi`, `%e` are the constants. | `/echo %pi` -> `3.14159265358979`; `/echo %e` -> `2.71828182845905` |
| BAS-04 | If `TINYPREFIX` and `TINYSUFFIX` are both empty at load: unix `~/tiny.` and empty; elsewhere `~/` and `.tf`. | unix: `/echo %TINYPREFIX` -> `~/tiny.` |
| BAS-05 | Value macros (the body is the value, read as `${NAME}`): `MACROFILE`, `HILITEFILE`, `GAGFILE`, `TRIGFILE`, `BINDFILE`, `HOOKFILE`, `WORLDFILE` = prefix + `macros`/`hilite`/`gag`/`trig`/`bind`/`hook`/`world` + suffix; `LOGFILE` = `tiny.log`. Computed once; override with `/def NAME = value`. A missing `local.tf` is silent. | unix: `${MACROFILE}` -> `~/tiny.macros`; changing `TINYPREFIX` later does not change it |
| BAS-06 | Running a value macro as a command sends its value to the current world. | no world: `/MACROFILE` -> not-connected error |

## Loading
| ID | Rule | Example -> expected |
|---|---|---|
| BAS-10 | `/loaded <token>` records the token. If it was already recorded and this file is being loaded by `/require`, the rest of the file is skipped silently; under `/load` it runs again. Each nested file follows how it was itself loaded. Library tokens are `__TFLIB__/<filename>`; scripts may test or pre-mark them. (core, FEAT-LOAD) | a file with `/loaded t` and `/echo hi`: `/require f` twice -> `hi` once; `/load f` -> `hi` again |
| BAS-11 | `/require [load options] <file>` is `/load` with that skipping; status is `/load`'s. (core) | second `/require f` -> only the loading line |
| BAS-12 | `/require_once <file>` = `/load -o`: skip a file already loaded by any means (by full path), no `/loaded` line needed (LOAD-02). **EXTENSION** | `/require_once f` after `/load f` -> not run |

## Logic
| ID | Rule | Example -> expected |
|---|---|---|
| BAS-20 | `/:` and `/true` status 1, `/false` status 0; arguments ignored. (core) | `/false x` then `/echo %?` -> `0` |
| BAS-21 | `/not <command>` runs the command as `/eval` would and returns the negation of its status; output is not suppressed. | `/not /true` -> 0; `/not /echo inner` -> prints `inner`, 0; `/not /test 5` -> 0 |
| BAS-22 | **DIFFERENCE**: `/not` with nothing does nothing and returns 1; nothing is sent. | `/not` with no world -> no error, `%?` 1 |
| BAS-23 | `/expr <expression>`: result is the value. Syntax errors (and empty input) are the engine's, naming the command: `% expr: expression syntax error: <what>` (with `LOAD: ` context at file level), then the value 0 is the result. | `/expr 1+2*3` -> `7`; `$(/expr 7/2)` -> `3` |
| BAS-24 | `/toggle <var>` sets the logical negation and returns it; unset counts as false. | `t=0`: `/toggle t` -> 1, again -> 0; `t=abc` -> 1 |

## Loop
| ID | Rule | Example -> expected |
|---|---|---|
| BAS-30 | `/for <var> <min> <max> <command...>`: bounds are numbers or variable names; `var` is local, runs from `min` in steps of 1 while `var <= max`; the whole remainder (including `%;`) is the body and is substituted on each pass. | `/for i 1 3 /echo i=%i` -> `i=1`,`i=2`,`i=3`; `/for i 3 1 /echo x` -> nothing; `n=4`, `/for i 1 n /echo %i` -> 4 lines |
| BAS-31 | The body may change the variable. | `/for i 1 2 /test ++i%;/echo j=%i` -> only `j=2` |
| BAS-32 | The variable is not visible to the caller afterwards. | after `/for i 1 2 /:`, `/echo [%i]` -> `[]` |
| BAS-33 | In nested loops the inner `%name` is substituted when the outer body is, so it is empty (as `tf`). | `/for a 0 1 /for b 0 1 /echo a=%a b=%b` -> `a=0 b=`,`a=0 b=`,`a=1 b=`,`a=1 b=` |
| BAS-34 | Status is that of the last step the loop executed; record exact values from `tf`. | `/for i 1 3 /echo x` then `/echo %?` -> as `tf` |

## Words and strings
`$(...)` captures the results.
| ID | Rule | Example -> expected |
|---|---|---|
| BAS-40 | `/first`, `/rest`, `/last`: first word; all after the first with original spacing; last word. Empty input gives empty. | `/first a b c` -> `a`; `/rest a    b     c` -> `b     c`; `/last a b c` -> `c`; `/rest "a b" c` -> `b" c` |
| BAS-41 | `/nth <n> w...`: 1-based word; empty if n <= 0, not numeric or past the end; a fraction is truncated. | `/nth 2 a b c` -> `b`; `/nth 2.5 a b c` -> `b`; `/nth x a` -> empty |
| BAS-42 | `/split <left>=<right>`: splits at the first `=`; no result of its own; the caller reads `%P1` and `%P2`, trimmed around the `=` and at the outer ends shown. | `   key  =  value  ` -> `key`,`value`; `novalue` -> `novalue`,empty; `=x` -> empty,`x`; `a = b = c` -> `a`,`b = c` |
| BAS-43 | `/escape <chars> <string>`: a backslash before every character of `<chars>` and before every backslash. | `/escape * a*b*c` -> `a\*b\*c`; `/escape * a\*b` -> `a\\\*b`; `/escape ab aabb` -> `\a\a\b\b`; `/escape x` -> empty |
| BAS-44 | `/replace <old> <new> <string>`: all occurrences, left to right, non-overlapping, case-sensitive; `old`,`new` are single words; spacing kept. Empty words need the `replace()` function. | `/replace a X banana   split` -> `bXnXnX   split`; `/replace aa b aaaaa` -> `bba` |
