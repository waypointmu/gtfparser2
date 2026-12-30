# completion (`CMP-*`)

Script names: `complete.tf` (the completers), `completions.tf` (`/completions`, `/complete`, `key_esc_tab`);
both on the autoload table. The keys are bound with the others (`kbbind.tf`). See `00-conventions.md`. `tf`'s completion could not be observed (it
crashed), so these rules are not compared with it.
**Protection**: default open. Candidate lists show only names the caller may see (private macros and
variables, other worlds under a jail, unreadable directories are absent).
**Private helpers**: history word collection.
**Override points**: `complete`, `complete_<kind>` (add a kind by defining one), `_complete_from_list`
(public), `completion_list`, `_completion_suffix`, `_need_unique`, `key_esc_tab`.

**DIFFERENCE**: the keys `^[;` `^[i` `^[/` `^[@` `^[%` `^[$` `^[^W` are bound only by `kb-tf.tf`
(`20-keys.md`, SKY-70). Tab and `ESC` Tab are the default keys that complete.

## Interface
| ID | Rule | Example -> expected |
|---|---|---|
| CMP-01 | `/complete [<kind>]` runs `/complete_<kind>` (default `context`) with one argument: the last word before the cursor. | `/def complete_x=/_complete_from_list %1 zed`; `z` + `/complete x` -> `zed ` |
| CMP-02 | Keys: ESC TAB context (`key_esc_tab`); `^[;` user_defined; `^[i` input_history; `^[/` filename; `^[@` hostname; `^[%` variable; `^[$` macroname; `^[^W` worldname. | - |
| CMP-03 | `/_complete_from_list <partial> <candidates...>`: match by case-sensitive prefix; with `_need_unique` true, duplicates are removed first. None: beep, unchanged. | list `zebra zeta`, `q` -> beep |
| CMP-04 | Several: beep, extend to the longest common prefix. If the same match set was also the previous ambiguous result, print the matches. | `say ze` twice -> second time lists `zebra zeta` |
| CMP-05 | One: finish the word, append `_completion_suffix` if set, then a space if the result ends in a letter, digit or `_`. Both interface variables are cleared afterwards. | `zeb` -> `zebra ` |
| CMP-06 | `/common_prefix <min> <word>...`: longest common prefix, the first `min` characters taken as matching. | `0 abcde abcxx abq` -> `ab`; `3 foo` -> `foo` |

## Whether it is there
| ID | Rule | Example -> expected |
|---|---|---|
| CMP-30 | Completion is **off** until `/completions on` (`%gtf_completions` is `on`). `/completions` shows the state; `off` turns it off. It may be set from the person's own files. | `/completions` -> `% Completion is off.` |
| CMP-31 | Off: `complete.tf` is not loaded by any key; `/complete` and its keys, Esc Tab included, print `% Completion is off; /completions on to enable.`; Tab only pages. | - |
| CMP-32 | On: loaded on first use. Tab pages when output is paused at "More", otherwise completes; Esc Tab completes. A person's own Tab binding or `key_tab` stands. | - |
| CMP-33 | `%gtf_platform` `web` or `mobile`, keyboard or not: the completers are not on the autoload table and never loaded by a key; `/completions on` and `/complete` say completion is not available there; Tab only pages. | - |

## Completers
| ID | Command | Candidates | Example -> expected |
|---|---|---|---|
| CMP-10 | `complete_user_defined` | `completion_list` | `Haw` with `Hawkeye` -> `Hawkeye ` |
| CMP-11 | `complete_input_history` | distinct words of earlier input lines | after `say banana`, `ban` -> `banana ` |
| CMP-12 | `complete_dynamic` | the two above | - |
| CMP-13 | `complete_filename` | files starting with the path, `~` expanded; directories end `/` | `./abc_d` -> `./abc_dir/` |
| CMP-14 | `complete_hostname` | names in `/etc/hosts`, `~/etc/hosts`, after any `@` | - |
| CMP-15 | `complete_variable` | variables, after the last `%`; `%{` gets `}` | `say %{wordv` -> `say %{wordvar}` |
| CMP-16 | `complete_macroname` | macros incl. invisible; after `$`, `${` (adds `}`) or leading `/` | `/wordm` with `wordmacro`,`wordmacro2` -> `/wordmacro`, beep |
| CMP-17 | `complete_worldname`, `complete_sockname` | worlds; open connections | `/world alphaw` -> `/world alphaworld ` |

## Context choice (first that applies)
| ID | Condition -> kind | Example |
|---|---|---|
| CMP-20 | word has `@` -> hostname; `%` -> variable; `$` -> macroname | `say ${wordm` -> macro |
| CMP-21 | line is one `/word` -> macroname | `/wordmacro2` -> `/wordmacro2 ` |
| CMP-22 | line ends in `-w<text>` -> worldname of that text | `/foo -walphaw` |
| CMP-23 | `/set /let /setenv /unset /listvar /edvar` + one word -> variable | `/set wordv` |
| CMP-24 | `/load* /save* /lcd /cd /log` + word -> filename | `/load abc_fi` |
| CMP-25 | `/def /edit /edmac /reedit /undef /list` + words -> macroname | `/undef wordm` |
| CMP-26 | `/quote` with `'` or `'"` -> filename (closing `"` added); with backquote -> macroname; with `!` -> filename | - |
| CMP-27 | `/world /connect /edworld` + word -> worldname; `/fg` -> sockname; `/telnet` -> hostname | - |
| CMP-28 | line starts `/@test` or `/expr` -> variable | - |
| CMP-29 | a single word containing `/`, or starting `.` or `tiny.` -> filename; else dynamic | `tiny.` -> files |
