# definitions: trigger shorthands, listing, removing, saving, settings (`DEF-*`)

Script names: `stdlib.tf`. See `00-conventions.md`; selection rules are core `MAC-32`.
**Protection**: default open. Purge, untrig and save commands skip definitions the caller may not change or
read (lanes: `/purge` skips protected ones; a `private` body is not saved).
**Private helpers**: generators of the save/load commands, the page and whisper trigger definitions.
**Override points**: `trig` (used by `/act`), `*FILE` value macros, `hpri`, any command.

## Trigger shorthands
| ID | Rule | Example -> expected |
|---|---|---|
| DEF-01 | `/trig <pat> = <body>` priority 0; `/trigp <pri> <pat> = <body>`; `/trigc <chance> <pat> = <body>`. Pattern is all text before `=`, literal quotes and backslashes; default matching. No `=`: empty body. | `/trig foo bar = /echo hit` lists as `/def -p0 -mglob -t'foo bar' = /echo hit` |
| DEF-02 | A non-number priority or chance is the engine's "invalid or missing numeric argument". | `/trigp "" x = y` -> error |
| DEF-03 | `/partial <regexp>`: unnamed fall-through trigger hiliting only the match, priority `%hpri` or 0. | lists as `/def -Fp0 -P0h -t'some text'` |
| DEF-04 | `/act <args>` = `/trig <args>`, using the user's `/trig` if replaced. | `/act a = b` -> a trigger on `a` |

## Removing by trigger or hook (exact text, invisible included)
| ID | Rule | Example -> expected |
|---|---|---|
| DEF-10 | `/untrig [-a<attr>] <pat>`: delete every macro whose trigger text is exactly `<pat>`, `-a` restricting. Status 0 either way (as `tf`). None: `% No trigger on <pat>.` `[literal]`. | `/untrig gl?b` keeps trigger `gl*b`; `/untrig gl*b` removes it |
| DEF-11 | `/undeft <pat>`: the same for all attributes. | plain and gag trigger on `und` -> both gone |
| DEF-12 | `/nogag <pat>` / `/nohilite <pat>`: only gag / highlighting triggers on exactly `<pat>`. | `/nogag g` keeps the plain trigger on `g` |
| DEF-13 | Without pattern: set `gag` / `hilite` off and print `% Gags disabled.` / `% Hilites disabled.` `[literal]`. | `/nogag` -> message, `gag` off |
| DEF-14 | `/unhook <event> [<pat>]`: delete hooks with exactly that event and pattern. None: `% No hook on <text>.` `[literal]`; bad event also gives the engine error. Status 0. | `/unhook SEND foo *` leaves a plain `-hSEND` hook |

## Tests
| ID | Rule | Example -> expected |
|---|---|---|
| DEF-20 | `/ismacro <list args>`: silent; non-zero (a matching macro's number) if any matches, invisible included, else 0; no argument 0. | `mm` defined: `/ismacro m*` -> >0; `/ismacro -t"foo*"` finds by trigger |
| DEF-21 | `/isvar <name>`: 1 if a global or environment variable has exactly that name. A variable the caller may not read counts as absent. | `vv=1`: `/isvar vv` -> 1; `/isvar v*` -> 0; `/isvar HOME` -> 1 |

## Listing, purging
Patterns are globs; absent = any; visible macros only; output is the engine's `/list` format. "Plain" means
no hook and no key.
| ID | Command | Selects | Example -> expected |
|---|---|---|---|
| DEF-30 | `/listdef [list args]` | as `/list` | same output |
| DEF-31 | `/listtrig [pat]` | plain triggers without a whole-line attribute (partial hilites in) | gags and full hilites absent |
| DEF-32 | `/listgag [pat]` | plain gag triggers | only gags |
| DEF-33 | `/listfullhilite [pat]` | plain full-line hilite triggers | `/listfullhilite a*b` shows `a*b` and `axxb` |
| DEF-34 | `/listpartial [pat]` **DIFFERENCE**: list partial hilites (`tf` only errors) | partial hilite triggers | after `/partial zz` -> listed |
| DEF-35 | `/listhilite [pat]` = DEF-33 then DEF-34; **DIFFERENCE**: the pattern applies | both | `/listhilite z*` -> only `z...` |
| DEF-36 | `/listbind [keys]`, `/listhook [event [pat]]` | bindings, hooks | `/listhook SEND a*` works; `/listhook SEND*` -> invalid event |
| DEF-40 | `/purgedef [name glob]` | named plain macros, **with triggers too**; default all named | named trigger removed |
| DEF-41 | `/purgehilite`, `/purgegag`, `/purgetrig [pat]` | as DEF-33, 32, 31 (partial hilites go with `/purgetrig`) | each leaves the others |
| DEF-42 | `/purgedeft [pat]` | named macros with a matching trigger | unnamed stay |
| DEF-43 | `/purgebind [keys]`, `/purgehook [event [pat]]` | bindings, hooks | - |

## Saving and loading
| ID | Rule | Example -> expected |
|---|---|---|
| DEF-50 | `/savedef`, `/savegag`, `/savetrig`, `/savebind`, `/savehook [<file>]`: replace the file (default `MACROFILE`, `GAGFILE`, `TRIGFILE`, `BINDFILE`, `HOOKFILE`) with the `/def` lines of: named macros without trigger/hook/key; gags; triggers without whole-line attribute; bindings; hooks. Prints the engine's `% Writing macros to <file>`. | `/savegag f` -> only gags |
| DEF-51 | `/savehilite [<file>]`: full hilites then partial hilites. **DIFFERENCE**: partial ones are written (`tf` errors). | both reload |
| DEF-52 | `/loaddef`, `/loadhilite`, `/loadgag`, `/loadtrig`, `/loadbind`, `/loadhook`, `/loadworld [<file>]`: `/load` the file or the `*FILE` value; extra arguments ignored; missing file: engine error, 0. | `/loaddef nosuch` -> error, 0 |

## Page and whisper highlighting (game formats)
| ID | Rule | Example -> expected |
|---|---|---|
| DEF-60 | `/hilite_whisper` (hilite, priority 2): a line of one word, ` whispers`, optional `,`, a space, `"..."`, a space, then nothing or `to <word>`. | `Bob whispers, "hi" to Al.` hilited |
| DEF-61 | **DIFFERENCE**: also matches with no space after the closing quote. | `Bob whispers "hi"` hilited |
| DEF-62 | `/hilite_page` (priority 2), any of: `<word> pages from <text>` + `,` or `:` + space; `You sense that <word> is looking for you in <text>`; starts `The message was: `; `<word> pages,` or `pages:` + space; starts `In a page-pose`. Case-insensitive. | `Ann pages, "yo"` yes; `Ann pages you.` no |
| DEF-63 | `/nohilite_whisper`, `/nohilite_page` remove them; repeating a hilite command replaces, never duplicates. | `/hilite_page` twice then `/nohilite_page` -> none left |

## Settings shorthands
| ID | Rule | Example -> expected |
|---|---|---|
| DEF-70 | `/background /bamf /borg /clearfull /cleardone /insert /login /lp /lpquote /quiet /quitdone /redef /shpause /sockmload /sub /visual /gpri /hpri /isize /ptime /wrapspace [v]` = `/set <same name> [v]`; `/reply` sets `borg`. | `/lp on` -> `%lp` on; `/lp` alone -> invalid-value message as `tf` |
| DEF-71 | `/nolog` = `/log off`; `/nowrap`, `/nologin`, `/noquiet` turn `wrap`, `login`, `quiet` off. | `/nowrap` -> wrap off |
| DEF-72 | `/wrap [on\|off\|<width>]`: a leading digit sets `wrapsize` and `wrap` on; else sets `wrap`. | `/wrap 40` -> on, 40; `/wrap off` keeps 40 |
| DEF-73 | `/more [v]` sets `more`; if `v` is `on` or `1` and TAB still runs the default tab action that pages, first print `% "More" paging enabled.  Use TAB to scroll.` `[literal]`. | default keys: `/more on` -> message |
