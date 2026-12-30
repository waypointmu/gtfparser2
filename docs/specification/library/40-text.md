# lists, text encoding, filters, timing (`TXT-*`)

Script names: `lisp.tf`, `textencode.tf`, `tr.tf`, `textutil.tf`, `at.tf`. See `00-conventions.md`.
**Protection**: default open; lockable `hook`. `/mapcar`, `/maplist`, `/at` run their command with the
caller's lane, also when it fires later. `/readfile`, `/writefile`, `/copyio` need `fs:read` / `fs:write`.
**Private helpers**: the shared filter helper. **Override points**: every command.
Words are space-separated; 

## Lists
| ID | Command | Result | Example -> expected |
|---|---|---|---|
| TXT-01 | `/car /cadr /caddr` | 1st, 2nd, 3rd word | `/cadr a b c` -> `b` |
| TXT-02 | `/cdr /cddr /cdddr` | rest after 1, 2, 3 | `/cdr a` -> empty |
| TXT-03 | `/length w...`, `/reverse w...` | count; reversed | `/length` -> `0`; `/reverse a b c` -> `c b a` |
| TXT-04 | `/remove <word> w...` | without exact matches (case-sensitive, no wildcards) | `/remove b a b c b` -> ` a c` (leading space) |
| TXT-05 | `/unique w...` | first occurrences, trailing space | `/unique a b a c b a` -> `a b c ` |
| TXT-06 | `/mapcar <cmd> w...` | run `<cmd> <word>` per word; none: no runs | `/mapcar /echo a b` -> `a`,`b` |
| TXT-07 | `/maplist <cmd> w...` | run `<cmd>` with each tail | `a b c` -> `a b c`, `b c`, `c` |

## Encoding and translation
| ID | Rule | Example -> expected |
|---|---|---|
| TXT-10 | `/textencode <text>` (command or function): each character other than ASCII letter or digit becomes `_<code>_`. | `a_b` -> `a_95_b`; `Hello World!` -> `Hello_32_World_33_` |
| TXT-11 | `/textdecode <text>`: each `_<digits>_` becomes that character; all else unchanged. | `_65__66_` -> `AB`; `a_b` -> `a_b` |
| TXT-12 | **DIFFERENCE**: non-ASCII encodes as its code point and round-trips (`tf` keeps only the first byte). | `é` -> `_233_` -> `é` |
| TXT-13 | `/tr <from> <to> <string>`: map characters by position; no partner in `to`: delete. Case-sensitive; spacing of the string kept. | `/tr abc xyz aabbccdd` -> `xxyyzzdd`; `/tr ab x abab` -> `xx` |

## Pipe filters (`textutil.tf`, load on request)
Read `tfin`, write `tfout`; `/producer %| /filter`. Without a pipe: the engine's keyboard-read error.
Status = number of matched lines.
| ID | Command | Behavior | Example (input `alpha one`,`Beta two`) |
|---|---|---|---|
| TXT-20 | `/fgrep [-cvi] <s>` | literal substring; `-c` count only, `-v` invert, `-i` ignore case | `-i beta` -> `Beta two` |
| TXT-21 | `/grep [-cvi] <glob>` | whole-line glob (already case-insensitive) | `*two*` -> `Beta two` |
| TXT-22 | `/egrep [-cvi] <re>` | regexp; `-i` lowercases line and pattern | `-i ^BETA` -> `Beta two` |
| TXT-23 | `/head [-n<count>] [<handle>]` | first 10 (`-n0` none) | `-n1` -> `alpha one` |
| TXT-24 | `/wc [-lwc] [<handle>]` | lines, words, characters without newlines; unused columns leave their spaces | -> `2 4 17` |
| TXT-25 | `/fmt` | join adjacent non-empty lines by spaces; empty line ends a paragraph and stays | -> `alpha one Beta two` |
| TXT-26 | `/uniq` | drop a line equal to the previous | `a a b` -> `a b` |
| TXT-27 | `/randline [<handle>]` **DIFFERENCE**: one uniformly random input line (`tf` returns its arguments) | -> one of the two |
| TXT-28 | `/copyio [<in> [<out>]]`, `/tee <handle>` | copy between streams; `tee` also to `tfout` | - |
| TXT-29 | `/readfile <file>`, `/writefile [-a] <file>` | file to `tfout`; `tfin` to file, `-a` appends; open failure: engine error, 0 | `/readfile nosuch` -> 0 |
| TXT-30 | Loading over `grep.tf` warns `% Warning: textutil.tf and grep.tf have conflicting defintions.` `[literal]`, later wins. Kept only where both exist. | - |

## `/at`
| ID | Rule | Example -> expected |
|---|---|---|
| TXT-40 | `/at [-v] [<date>] <time> <cmd>`: run once at that time; listed by `/ps`; status the process id. Date `[yyyy-]mm-dd` or `mm/dd` (`-` or `/`), time `h:mm` or `hh:mm[:ss[.uuuuuu]]`. | `/at 0:00 /echo x` -> next midnight |
| TXT-41 | Past time without date: tomorrow; date without year already past: next year; explicit past year: `% /at: date and time must be in the future.` `[literal]`, 0. | `/at 2000-01-01 1:00 /:` -> that message |
| TXT-42 | Bad or missing time: `% Usage: /at [-v] [[yyyy-]mm-dd] hh:mm[:ss[.uuuuuu]] command` `[literal]`, 0. `-v` prints `% /at: <YYYY-MM-DD HH:MM:SS.uuuuuu>`. | `/at x /:` -> usage |
| TXT-43 | **DIFFERENCE**: a two-digit year means 20yy (`tf` gives 30yy). | `/at -v 30-01-02 1:00 /:` -> `2030-01-02 ...` |
