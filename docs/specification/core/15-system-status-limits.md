# Built-ins: system, status line, restriction, limits, host stubs

IDs `SYS-* STAT-* RES-* STUB-*`.

## System

| ID | Rule | Example -> expected |
|---|---|---|
| SYS-01 | `/version`: `% <client identity>.` (or `% <engine> vX`), a copyright line, `% Engine: [..] vX.`; returns 1. | three lines |
| SYS-02 | `/features [name]`: no name prints `+f` or `-f` for `256colors core float ftime history IPv6 locale MCCPv1 MCCPv2 process SOCKS ssl subsecond TZ`; with a name 1/0. Hosts switch features. | `/features float` -> 1 |
| SYS-03 | `/help [topic]`, `/core [text]`, `/reboot [-y]`, `/suspend`: passed to the host; unsupported -> 0. | headless `/help` -> 0 |
| SYS-04 | `/beep [n|on|off]`: default 3; only while `%beep`; negative -> 0; no host bell warns but returns 1. | `/beep -1` -> 0 |
| SYS-05 | `/localecho [on|off]`: no argument returns current state (1 default); on/off asks the host to negotiate echo. | `/localecho` -> 1 |
| SYS-06 | `/sh command`: run by the system shell, output echoed line by line, no terminal; returns exit status (-1 killed or not runnable); no command: not supported. Raises `SHELL` (HOOK-SHELL) unless given `-q`. | `/sh exit 3` -> 3 |
| SYS-07 | `/lcd [dir]`: none prints `% Current directory is DIR`; else change directory for this engine only. 1/0, `/lcd: DIR: <reason>`. | second engine unaffected |
| SYS-08 | `/watchdog [on|off|n m]` (default 2 of 5), `/watchname` (4 of 5): none prints `% watchdog enabled.` or `disabled.`; setting prints `... enabled, searching for n out of m lines`; non-number errors. While `%gag`: watchdog hides a line already seen n times among the previous m of that world; watchname gags `{word}*` once a word starts n of m lines (`% Watchname: gagging "{word}*"`). | `/watchdog 1 5`, feed a line twice -> second hidden |

## Status line

| ID | Rule | Example -> expected |
|---|---|---|
| STAT-01 | Up to 6 rows (first `%status_height` shown) of fields `[name][:[-]width][:attrs]`; name is a quoted literal, `@more @world @read @active @log @mail @clock`, a variable, or empty (padding). `-` right-justifies; width 0 on a variable or internal field takes the rest (one per row). | `/status_add -c "ab"` -> width 2 |
| STAT-02 | Internal field text: host value else `%status_int_<name>` expression. Variable field: `%status_var_<name>` expression else the value. Styles `%status_attr`, field attrs, `%status_attr_int_<name>`, `%status_attr_var_<name>`; pad with `%status_pad`. A failing expression warns once. `%status_fields` mirrors row 0. | changing fields updates `%status_fields` |
| STAT-03 | `/status_add [-A[f]|-B[f]] [-s<n>] [-r<row>] [-x] [-c] field...`: after or before a field (default end), padding `-s` (1), `-x` skip existing, `-c` replace row. Errors `no such field`, `row <n> is out of range (0..5)`, `Only one variable width status field is allowed.` | `/status_add "hi"` -> `status_fields()` contains `"hi"` |
| STAT-04 | `/status_edit [-r<row>] field` replaces the first same-named field. `/status_rm` removes it plus one adjacent padding (`no such field[ in row n]`). `/status_clear -r<row>` empties a row (0 without `-r`). Bad option letter: `invalid option 'c'`. | `/status_clear` -> 0 |

## Restriction and limits

| ID | Rule | Example -> expected |
|---|---|---|
| RES-01 | `/restrict` prints `% restriction level: <none|shell|file|world>` and returns 0-3; `/restrict level` (name or number) only raises (`restriction level cannot be lowered`); bad: `invalid level "X" (...)`. | `/restrict file`, `/restrict none` -> error |
| RES-02 | shell: `/sh`, `/quote !`, pipes. file (+shell): load, save, world files, logs, `/lcd`, `/quote '`, file `tfopen`, `fwrite` (memory queues allowed). world (+file): defining worlds, connecting to host/port or URL (defined worlds allowed). Message `<command>: restricted`, result 0. | at file level `/load x` -> restricted |
| RES-03 | A host may run code under an origin with its own level; everything that code creates keeps the origin; effective level = strictest of all active. `/restrict` there raises only the origin's level. Relation to lanes: LANE-60. | a timer made by a restricted origin stays restricted |
| RES-04 | A host policy may refuse shell, file read, file write, directory change, new world; shown `<command>: <reason>`. | |
| RES-05 | Limits: `%max_recur` (100) nesting -> `recursion count exceeded %max_recur (n)`, that call returns 0; `%max_instr` (1,000,000) statements -> `instruction count exceeded %max_instr (n).`, execution aborts; string size 16 MiB; host ceilings cannot be raised by scripts. | endless recursion -> first message |
| RES-06 | A host stop request aborts the running script with `Interrupted`; the engine stays usable. | next command runs |

## Host-supplied commands (the core knows the name; the host implements)

| ID | Rule | Example -> expected |
|---|---|---|
| STUB-01 | `/calllua /loadlua /purgelua /python /python_call /python_kill /python_load /control /squat` and functions `calllua() python() gmcp() atcp() msdp() option102()` warn `not supported by this client` and return 0 unless the host supplies them. | plain engine `/python x` -> warning |
| STUB-02 | A host may replace, wrap or disable any built-in (`/name: disabled`, 0). A macro of the same name still wins. | disabled `/sh` -> message |
