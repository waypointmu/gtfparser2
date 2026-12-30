# Built-ins: keys, input line, history, screen limit, logging

IDs `KEY-* HIST-* LIM-* LOG-*`.

## Keys

| ID | Rule | Example -> expected |
|---|---|---|
| KEY-01 | Sequence notation: `^X` control (`^?` = DEL); `\nnn` decimal, `\0nnn` octal, `\0x..` hex; `\c` quotes c; NUL is treated as 0x80. | bind `\65` -> typing `A` runs it |
| KEY-02 | The longest bound sequence wins. A prefix of a longer binding is held until completed or flushed (then the longest bound prefix runs, the rest is typed). | with `^Xa` bound, `^X` then flush types it |
| KEY-03 | Unbound: CR/LF submits; BS/DEL delete left; digits extend `%kbnum` when it is non-empty (cap `%max_kbnum`); other bytes are typed. | `%kbnum`=1, type `2` -> 12 |
| KEY-04 | A bound macro run with `%kbnum` set sees it as a local; the global is cleared. Several macros on one key: the highest number wins. | macro printing `%kbnum` shows the prefix |
| KEY-05 | Submit: clear buffer; `^old^new` reruns the newest history line containing `old` with the first occurrence replaced (`% No match.`); echo with `%kprefix` if `%kecho`; record; execute (`%sub` off: no substitution). | after `say ab`, submit `^a^c` -> `say cb` |
| KEY-06 | While the server has echo off (password), the line is executed but not echoed, recorded or history-substituted. | password absent from `/recall -i` |
| KEY-07 | `/bind seq [= body]`: leading `-` words ignored; replaces an identically written binding silently (no REDEF, `%redef` ignored). Returns 1 (also when the definition only warns), 0 for an empty sequence. | `/bind ^A=/echo a`, press Ctrl-A -> `a` |
| KEY-08 | `/unbind seq` compares the written text (`^[` differs from `\27`); 1 removed, else 0 with `No binding for SEQ`. | after KEY-07, `/unbind ^A` -> 1 |

## /dokey

`/dokey name` (any case). n = `%kbnum` if non-zero, else 1.

| ID | Rule | Example -> expected |
|---|---|---|
| KEY-10 | Always built in (a `dokey_<name>` macro is ignored): `CLEAR REDRAW SELFLUSH` (ask host; 1, unsupported 0), `REFRESH` (redraw input, returns cursor), `FLUSH` (end paged output), `LNEXT`, `NEWLINE` (submit; queued if inside a macro), `PAUSE` (raises MORE; 0 if paused), `RECALLB/RECALLF` (n older/newer input), `RECALLBEG/RECALLEND`, `SEARCHB/SEARCHF` (n-th older/newer line starting with and longer than the typed text). Failure: bell and 0. | empty history, `/dokey recallb` -> 0 |
| KEY-11 | For other names, a macro `dokey_<lowercase name>` is run if present and its result returned. | `/def dokey_home=/echo h`, `/dokey HOME` -> `h` |
| KEY-12 | Editing, returns cursor: `BSPC DCH` delete n left/right; `BWORD` delete to previous blank-delimited word start; `DWORD` delete to end of n-th word; `DEOL`, `DLINE`; `LEFT RIGHT`; `WLEFT WRIGHT` (word = letters, digits, non-ASCII, `%wordpunct`); `UP DOWN` move by `%wrapsize`; `HOME END`. No change: bell. | input `ab cd`, cursor at end, `/dokey bword` -> `ab ` |
| KEY-13 | Scrolling, returns lines moved: `PAGE PGDN` / `PAGEBACK PGUP` windows; `HPAGE HPAGEBACK` half windows; `LINE LINEBACK` lines. | nothing paged -> 0 |
| KEY-14 | `SOCKETF`/`SOCKETB` = `/fg -c<n>` / `/fg -c-<n>`. | one socket -> `/fg` result |
| KEY-15 | Unknown or missing name: `No editing function X`, 0. | `/dokey zap` |
| KEY-16 | `/input text` types at the cursor (insert if `%insert`, else overwrite); `%kbnum` > 1 repeats the first character. Returns 1. | `/input hi` -> buffer `hi` |

## Histories

| ID | Rule | Example -> expected |
|---|---|---|
| HIST-01 | Histories: input, local (client output), global (all world and local lines), one per world. Numbers start at 1, never reused. Capacity input 100, local 100, global 1000, world `%histsize`. Consecutive duplicate input stored once. | type `a` twice -> one entry |
| HIST-02 | The editing history used by `/dokey RECALL*` and `^old^new` is separate (capacity `%histsize`, submitted lines only). | `/recordline -i x` does not appear on up-arrow |
| HIST-03 | Selectors `-l -i -g -w -wNAME` (one only; extra warns; unknown world `No world NAME`). | `/recall -wnosuch 1` -> message |
| HIST-04 | `/recordline [sel] [-t<time>] [-a<attrs>] [-p] text`: default `-g`; time is epoch `sec[.frac]` (or `h:m[:s]` read as seconds); `-p` turns `@{..}` codes into line attributes, `@@` = `@`; no display or log; attribute `G` suppresses. 1/0. | `/recordline -l abc`, `/recall -l 1` -> `abc` |
| HIST-05 | `/recall [sel] [-t<fmt>] [-v] [-q] [-e] [-a..] [-f..] [-m style] [-A n] [-B n] [-C n] [#]range [pattern]`; default the current world, else global. `-t` alone = `[%time_format] `; `-v` inverts; gagged lines hidden while `%gag` unless `-ag`; context groups separated by `--`; `#` prefixes `<n>: `. Returns lines printed. Error messages (the engine's stderr) are stored but left out unless `-e` is given; this differs from `tf`, and the `tf` "options:" message is unchanged and does not name it. | `/recall 2 a*` -> matches within the last 2 lines |
| HIST-06 | Range: `x` last x lines (or time period), `/x` last x matching, `x-y`, `x-`, `-y` the y-th previous (write `- -y`). Errors: `missing arguments`, `syntax error in recall range`, `integer value too large`, `extra characters after recall range: X`. | `/recall /3 foo` -> up to 3 matches |
| HIST-07 | Screen output without `-q` is framed `================ Recall start ================` / `================= Recall end =================`; empty history prints nothing. | |
| HIST-08 | `/histsize [-l|-i|-g|-w] [size]`: prints `% <which> history capacity is N lines.` or `... capacity changed to N lines.`; shrinking drops oldest; returns capacity, 0 if size <= 0. | `/histsize -l 5` -> changed, 5 |

## Screen limit (needs host support)

| ID | Rule | Example -> expected |
|---|---|---|
| LIM-01 | `/limit` alone returns 1 if a limit is active. `/limit [-a] [-v] [-m style] pattern` shows only matching lines of the current screen (`-a` only attributed lines, `-v` invert). Nothing left: `No lines matched criteria.`, no limit, 0. | `/limit zzz` -> that, 0 |
| LIM-02 | `/relimit` re-applies the last filter (`No previous limit.`); `/unlimit` removes it (1 if one was active). | `/unlimit` twice -> second 0 |

## Logging

| ID | Rule | Example -> expected |
|---|---|---|
| LOG-01 | `/log` lists: `% Logging disabled.` or `% Logging <input|local output|global output|world W output> to FILE`; 1. | new engine -> disabled |
| LOG-02 | `/log [sel] OFF|ON|file`: OFF closes selected or all; ON, or a selector alone, uses macro `LOGFILE` (`missing filename, and default macro LOGFILE is not defined`, 0). A file replaces that history's log; default history global; appends; raises `LOG`. | `/log f.txt`, `/log` -> line naming `f.txt` |
| LOG-03 | Line = `%log_prefix` (`%t` uses `%log_time_format`) + text; ANSI codes if `%ansi_log`; wrapped if `%wraplog`; `L` lines omitted. Data reaches the file promptly, not only at close. | default prefix -> `HH:MM:SS # text` |
| LOG-04 | Refused by restriction level file, host policy, or lane (`log` + `fs:write`). Open failure `/log: FILE: <reason>`. | `/restrict file`, `/log x` -> restricted |
