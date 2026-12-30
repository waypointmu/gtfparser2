# keys: default bindings and editing commands (`SKY-*`)

Script names: `kbbind.tf`, `kb-tf.tf`, `kbfunc.tf` (loaded on first use; "Which default keys" below says which keys are bound where). See `00-conventions.md`. Listing bindings needs `/list -ib`.
`^[` is ESC. `^H ^J ^M ^?` are handled by the engine.
**Protection**: default open: these are preferences. Adding bindings needs `bind`, and `input` in a jail (JAIL-10).
**Private helpers**: binding set-up.
**Override points**: every `key_<name>`; any binding (`/bind`, `/def -b`); `%kbnum`.

**DIFFERENCE**: the default bindings are the modern set of `docs/keys.md`, not `tf`'s.
`tf`'s are in `kb-tf.tf`. The rules under "tf's bindings" hold once it is required.

## Default bindings
| ID | Rule | Example -> expected |
|---|---|---|
| SKY-05 | Bound: the named keys with a macro in SKY-06; `^A` `^E` start/end; `^D` delete forward; `^K` delete to end; `^U` delete to start; `^L` redraw; `^R` history search back; `^W` delete word back, only if unbound; `^[^H` `^[^?` delete word back; `^[b` `^[f` run `key_meta_left`/`right`; `^[1`-`^[9` `/kb_world n`; `tf`'s other `ESC` keys, with `tf`'s commands: those of SKY-35 and SKY-36, the completion keys (`^[;` `^[i` `^[/` `^[@` `^[%` `^[$` `^[^W`, `/complete <kind>`), `^[w` `/to_active_or_prev_world`, `^[{` `^[}` previous/next world. Not the count keys `^[0` `^[-`, and nothing for `^[r`, which `tf` does not bind. Nothing else: no `^X`. | `^B` not bound, `^[l` lowers a word |
| SKY-06 | up, down, left, right: as SKY-10, SKY-11. ctrl_up/down: history. ctrl_left/right, meta_left/right, esc_left/right: word. ctrl_home/end: oldest/newest. ctrl_delete, meta_delete, esc_delete: delete word forward. home, end, pgup, pgdn, tab, insert, delete, f1: as SKY-13 to SKY-15. ctrl_pgup/pgdn, meta_up/down, esc_up/down: previous/next world. `key_meta_<k>` runs `key_esc_<k>`. | `^[[1;3D` -> one word left |
| SKY-07 | A named key with no default has no binding. It runs `key_<name>` (`esc_`: `key_esc_<name>`; meta_ falls back to esc_) if that macro exists, whenever it was defined (`bind_keynames()`), and `KeyBindings` lists it; `/list -ib` does not. With no macro the key does nothing (no SKY-04 message). An unbound default key stays unbound. | `/def key_f5=/who`, F5 -> `/who` |
| SKY-08 | `/kb_world n` brings the n-th connected world (`/listsockets` order) to the front; beeps when there is none. | `^[2` -> second world |
| SKY-09 | With an own editor (CKY-22): f1, pgup, pgdn, the world keys of SKY-06, `^[1`-`^[9`, and of the `ESC` keys those that do not edit: `^[w` `^[{` `^[}` `^[h` `^[j` `^[J` `^[L` `^[^L` `^[^N` `^[^P`. | `^A` not bound |

## tf's bindings (`kb-tf.tf`)
| ID | Rule | Example -> expected |
|---|---|---|
| SKY-70 | `/require kb-tf.tf` replaces the library's bindings by exactly `tf`'s (SKY-02 to SKY-04, SKY-1x, SKY-3x, the completion keys, `^[w`), and `key_` macros of the library by `tf`'s. The person's bindings and `key_` macros stay. It holds across `/defaultkeys` and a keyboard attached later. | `^[2 ^B` moves 2 |

## The Emacs key set (`/require kb-emacs.tf`)

| ID | Rule | Example -> expected |
|---|---|---|
| SKY-76 | Optional. Takes the place of the library's own binding of these keys; a person's bindings and panel keys stay; `/defaultkeys off` removes it; nothing is bound below the `full` level; keyboard styles leave it alone. Keys: `docs/keys.md`. Kills (`^K`, `^[d`, `^[DEL`) fill the region's paste buffer, `^Y` inserts it, kills in a row join. `^W` cuts the region after `^@` or `^Xh`, else deletes the word back. | `one| two`, `^K ^Y` -> `one two|` |

## Layer
| ID | Rule | Example -> expected |
|---|---|---|
| SKY-01 | Named keys are two layers: a sequence runs `/key_<name>`; the user redefines `key_<name>`. `^[` + sequence runs `/key_esc_<name>`. | `/def key_up=/echo U`, press Up -> `U` |
| SKY-02 | Sequences are those of the table below. | `^[OP` runs `key_f1` |
| SKY-03 | If the terminal database defines Up, Down, Right, Left, Insert, Delete, Home, PgDn, PgUp, F1-F19, that sequence also runs the lowercase `key_` name (no `esc_` form), silently replacing a built-in entry. | a terminal with an unusual F5 code -> `key_f5` |
| SKY-04 | A named key whose macro does not exist gives the engine's no-such-command error and `% The key "<name>" is undefined; you may use "/def key_<name> = <commands>" to define it.  See "/help keys".` `[literal]`, name bold. | press center -> message |

| name | sequences |
|---|---|
| up down right left center | `^[[A ^[OA` / `^[[B ^[OB` / `^[[C ^[OC` / `^[[D ^[OD` / `^[[E ^[OE` |
| ctrl_ / meta_ / shift_ up down right left | `^[[1;5A..D` / `^[[1;3A..D` / `^[[1;2A..D` |
| insert, delete | `^[[2~ ^[[L`, `^[[3~` |
| home, end | `^[[1~ ^[OH ^[[H`, `^[[4~ ^[OF ^[[F` |
| pgup, pgdn | `^[[5~`, `^[[6~` |
| ctrl_insert, ctrl_delete | `^[[2;5~`, `^[[3;5~` |
| ctrl_home, ctrl_end | `^[[1;5~ ^[[1;5H`, `^[[4;5~ ^[[1;5F` |
| ctrl_pgup, ctrl_pgdn | `^[[5;5~`, `^[[6;5~` |
| meta_, shift_ of the ctrl_ editor keys | same with `;3`, `;2` |
| nkpTab nkpEnt | `^[OI`, `^[OM` |
| nkp* nkp+ nkp, nkp- nkp. nkp/ | `^[Oj ^[Ok ^[Ol ^[Om ^[On ^[Oo` |
| nkp0-nkp9, nkp= | `^[Op`-`^[Oy`, `^[OX` |
| f1-f4 | `^[[11~ ^[OP ^[[224z`, `^[[12~ ^[OQ ^[[225z`, `^[[13~ ^[OR ^[[226z`, `^[[14~ ^[OS ^[[227z` |
| f5-f10 | `^[[15~ 17~ 18~ 19~ 20~ 21~` and `^[[228z`-`233z` |
| f11 f12 | `^[[23~ ^[[192z`, `^[[24~ ^[[193z` |
| f13-f20 | `^[[25~ 26~ 28~ 29~ 31~ 32~ 33~ 34~` |
| ctrl_ / meta_ / shift_ f1-f20 | the f `N~` codes as `N;5~` / `N;3~` / `N;2~`; f1-f4 also `^[O5P..S` / `^[O3P..S` / `^[O2P..S` |
| tab, shift_tab | `^I`, `^[[Z` |

## Default key macros
| ID | Macros | Action | Example -> expected |
|---|---|---|---|
| SKY-10 | `key_up`, `key_down` | `kb_up_or_recallb`, `kb_down_or_recallf` | one-row line, Up -> older history |
| SKY-11 | `key_left`, `key_right`; `key_ctrl_left`, `key_ctrl_right` | cursor; word | - |
| SKY-12 | `key_ctrl_up`, `key_ctrl_down`; `key_ctrl_home`, `key_ctrl_end` | history previous, next; oldest, newest | - |
| SKY-13 | `key_f1`; `key_insert`; `key_delete`; `key_bspc` | `/help`; toggle insert; delete forward; delete backward | Insert -> `%insert` flips |
| SKY-14 | `key_home`, `key_end`; `key_pgup`, `key_pgdn` | line start, end; page back, forward | - |
| SKY-15 | `key_ctrl_pgdn`; `key_tab` | flush pager; `kb_tab`: page when output is paused at "More", otherwise complete the word at the cursor, and only page where completion is off or absent (**DIFFERENCE**: `tf` always pages; see CMP-30) | - |
| SKY-16 | `key_esc_left`, `key_esc_right`; `key_esc_delete` | previous, next connected world; delete word back | - |
| SKY-17 | `key_meta_` insert delete home end pgup pgdn up down left right f1-f12 | run the matching `key_esc_` macro | `/def key_esc_f1=/echo m`, meta F1 -> `m` |
| SKY-18 | `key_ctrl_pgup` **DIFFERENCE**: no default macro (so SKY-04), instead of `tf`'s deliberate bad command | press -> undefined-key message |
| SKY-19 | center, shift_*, keypad, other function and `esc_` keys have no default | SKY-04 |

## Other default bindings
| ID | Keys -> action | Example -> expected |
|---|---|---|
| SKY-30 | `^[{` `^[}` previous/next world; `^[-` `kbnum`=`-`; `^[0` `+`; `^[1`-`^[9` `+1`..`+9` | `^[2 ^B` moves 2 |
| SKY-31 | `^A` `^E` start/end; `^B` `^F` cursor left/right; `^D` delete forward; `^K` delete to end; `^U` delete to start; `^T` transpose | `hello world` with cursor at w, `^U` -> `world` |
| SKY-32 | `^G` beep (ignores, so cancels, a count); `^L` redraw; `^N` `^P` history; `^Q` literal next; `^S` pause | - |
| SKY-33 | only if unbound: `^R` refresh, `^V` literal next, `^W` delete whitespace word back | a tty-supplied `^W` is kept |
| SKY-34 | `^X^R` `/load ~/.tfrc`; `^X^V` `/version`; `^X^?` delete to start; `^X[` `^X]` half page back/forward; `^X{` `^X}` page back/forward | - |
| SKY-35 | `^[^E` expand line; `^[^H` `^[^?` delete word back; `^[^L` clear; `^[^N` `^[^P` scroll line; `^[ ` collapse spaces; `^[=` matching bracket; `^[.` `^[_` last argument; `^[<` `^[>` oldest/newest history | - |
| SKY-36 | `^[J` selective flush; `^[L` toggle limit; `^[b` `^[f` word left/right; `^[c` `^[l` `^[u` capitalize/lower/upper; `^[d` delete word; `^[h` half page; `^[j` flush; `^[n` `^[p` search forward/back; `^[v` toggle insert; `^]` `/bg` | - |
| SKY-37 | The 5.0 key-change warning (`/kbwarn`, `warn_5keys`) is dropped. | `^B` prints nothing |

## `/dokey_*` (n = `kbnum`, or 1)
| ID | Commands | Effect | Example -> expected |
|---|---|---|---|
| SKY-40 | `dokey_bspc`, `dokey_dch` | delete n back / forward | - |
| SKY-41 | `dokey_bword` | delete the non-space run and trailing spaces before the cursor | `foo bar.baz  \|` -> `foo \|` |
| SKY-42 | `dokey_dword` `dokey_deol` `dokey_dline` | delete word forward (= `kb_kill_word`), to end, whole line | - |
| SKY-43 | `dokey_home end left right wleft wright up down` | move; up/down by n x `wrapsize` | - |
| SKY-44 | `dokey_socketb` `dokey_socketf` | cycle n connected worlds | - |
| SKY-45 | `dokey_page pageback hpage hpageback line lineback pgup pgdn` | scroll n windows, half windows, lines; `pgup`=`pageback`, `pgdn`=`page` | - |
| SKY-46 | `dokey_lnext newline pause recallb recallbeg recallend recallf redraw searchb searchf flush selflush` | the `/dokey` of that name | `/dokey_redraw` = `/dokey redraw` |
| SKY-47 | Redefining a `dokey_*` or `kb_*` name (not by reloading the library) warns `% Warning: redefining the <name> macro is not recommended; instead, you should probably redefine the /key_* macro that calls it.  See /help keys.` `[literal]` | `/def kb_kill_word=/:` -> warning |

## `/kb_*` (`|` is the cursor)
| ID | Command | Effect | Example -> expected |
|---|---|---|---|
| SKY-50 | `kb_backward_kill_line` | remove left of cursor | `hello \|world` -> `\|world` |
| SKY-51 | `kb_nth_word [n]` | position n words away (negative back, default 1); no move | from 0 of `aa bb` -> a position in word 1 |
| SKY-52 | `kb_kill_word`, `kb_backward_kill_word` | n words; punctuation separates | `\|one two-three four` kill twice -> `\|-three four`; `one two-three four\|` back once -> `one two-three \|` |
| SKY-53 | `kb_capitalize_word` | current or next word: first upper, rest lower; n words | `\|hELLO wORLD` -> `Hello\| wORLD` |
| SKY-54 | `kb_upcase_word`, `kb_downcase_word` | from cursor to word end; n words; overwrites whatever `insert` is, then restores it | `he\|llo world` up -> `heLLO\| world` |
| SKY-55 | `kb_transpose_chars` | at 0: beep, 0. At end: swap last two. Else swap around cursor and advance. With n the left character moves n right | `abcd\|` -> `abdc\|`; `ab\|cd` -> `acb\|d` |
| SKY-56 | `kb_last_argument` | insert last word of previous (n-th previous) input line | after `say a b`, `pose g d`: `d`; count 2: `b` |
| SKY-57 | `kb_expand_line` | replace line with its evaluated substitutions | `zz=42`: `echo %{zz} $[1+2]` -> `echo 42 3` |
| SKY-58 | `kb_goto_match` | to the partner of the bracket at or after cursor; beep if none | `\|(a[b]c)` -> on final `)` |
| SKY-59 | `kb_collapse_space` | reduce space run at cursor to one; if then on a space, also remove spaces just before | `a\|     b` -> `a\| b` |
| SKY-60 | `kb_toggle_limit` | `/unlimit` if limited, else `/relimit` | - |
| SKY-61 | `kb_up_or_recallb` | first screen row: previous history; else up a row | - |
| SKY-62 | `kb_down_or_recallf` **DIFFERENCE**: next history only when the cursor is on the last screen row; else down a row | two-row line, cursor on row 1 -> moves down |

`kb_expand_line` evaluates what is in the input line with the lane of the person at the keyboard.

## No keyboard
| ID | Rule | Example -> expected |
|---|---|---|
| CKY-20 | With `%gtf_keyboard` `0`, loading binds no keys: default keys, `kb-tf.tf`'s and `kbregion.tf`. The macros they run are still defined. | `/key_up` runs |
| CKY-21 | On `KEYBOARD attached`, or `/gtf_bind_keys` with a keyboard, they are bound once, then the key files named in `%gtf_key_parts` (another library's, `~gtf_attach_<name>`). | attach twice -> same keys |

## Which default keys
| ID | Rule | Example -> expected |
|---|---|---|
| CKY-22 | With `%gtf_own_editor` `1` (the application edits its own line) and a keyboard, only: F1, PgUp, PgDn, the world keys, `^[1`-`^[9` and the non-editing `ESC` keys (SKY-09), and a person's own `key_f*`, `key_pgup`, `key_pgdn` forms (SKY-07). With `kb-tf.tf`, `tf`'s function and paging keys, `^]` `^[{` `^[}` `^[J` `^[L` `^[h` `^[j` `^[w` `^[^L` `^[^N` `^[^P`. No cursor, word, editing, history, Tab or completion key, and `kbregion.tf` binds nothing. | `^A` not bound |
| CKY-23 | `/defaultkeys` shows `% Default keys: <gtf_defaultkeys or auto> (<full, client or none>).`; `on` binds all, `off` takes the library's bindings away and no one else's, `auto` goes by the rules above. | `/defaultkeys off` -> own `^Xq` stays |
| CKY-24 | The editing commands (`kbfunc.tf`) are loaded at the first one called; their names are on the autoload table from the start, keyboard or not. The `REDEF` warning (SKY-47) holds before and after. | - |
