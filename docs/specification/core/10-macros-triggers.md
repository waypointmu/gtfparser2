# Built-ins: macros and triggers

IDs `MAC-*`, `TRG-*`. Conventions: `INDEX.md`. Pattern syntax, attribute rendering and substitution: `../language/`.

## Macro model

| ID | Rule | Example -> expected |
|---|---|---|
| MAC-01 | A macro has a number (ascending, never reused), optional name, body, and any of: trigger, hook events + pattern, world type, world, condition, key, priority, probability, shot count, fall-through, quiet, invisible, attributes, required line attributes, partial highlights, match style, use counts, owner (file, lane, origin). | `/test /def a=x`, `/undef a`, `/test /def b=y` -> second number is larger |
| MAC-02 | Names are unique ignoring case. Unnamed macros accumulate even when identical. | `/def Foo=1`, `/def foo=2`, `/list foo` -> one line, body `2` |
| MAC-03 | A new engine has three invisible unnamed bindings, numbers 1-3: `^W` word delete, `^R` refresh, `^V` literal next. | `/list -i -b` on a new engine -> 3 entries |
| MAC-04 | A user macro with a built-in command's name replaces it for every caller, including other built-ins that use that name. `/@name` runs the built-in; `/!name` negates the result. Built-in functions cannot be replaced (FN-C02). | `/def beep=/echo mine`, `/beep` -> `mine`; `/@beep` -> a beep |
| MAC-05 | `/@name` where name is not a built-in command warns `not a builtin command` and rejects the whole body containing it (language LMAC-19). | `/def t = /echo a%;/@zz`, `/t` -> only the warning |

## /def

`/def [options] [name] [= body]`

| ID | Rule | Example -> expected |
|---|---|---|
| MAC-10 | Option arguments are attached to the letter. Quotes `'` `"` backquote delimit; inside them `\<quote>` and `\\` are escapes and other backslashes stay. Flags may cluster. `-` or `--` ends options. | `/def -t'a b' x` -> trigger `a b` |
| MAC-11 | Name is the text before the first `=`, trailing blanks trimmed; body is after it, leading blanks trimmed. No `=` gives an empty body. | `/def  n  =   b ` -> name `n`, body `b ` |
| MAC-12 | Returns the macro number; 0 on failure or a blank line. Redefinition identical in every field returns the old number and does nothing. | define `/def a=1` twice -> same number |
| MAC-13 | `-p` priority (default 1), `-c` percent chance (default 100, 0 never), `-n` shots (0 unlimited), `-1` = `-n1`. Numbers are integer expressions; negative means default. | `/def -c0 -t"x" n=/echo y`, `/trigger x` -> nothing |
| MAC-14 | `-F` fall-through, `-i`/`-I` invisible, `-q` quiet (runs do not count as a match). | `/def -i h=1`, `/list` -> `h` absent |
| MAC-15 | `-t` trigger pattern; `-T` world-type pattern; `-w` world (empty or `+` = current world, `-` = none; unknown world warns `No world NAME` and nothing is defined). | `/def -wnosuch -t"a" t=1` -> warning, result 0 |
| MAC-16 | `-h'EVENT[|EVENT] [pattern]'`: hooks. `*` or empty = all events. See `11-hooks.md`. | `/def -h'CONNECT|DISCONNECT' h=1` -> fires on both |
| MAC-17 | `-E` condition, checked at definition for syntax, evaluated at match time without positional arguments, with the macro's own authority. | `/def -E'ok' -t"z" c=/echo hit`, `/set ok=0`, `/trigger z` -> nothing |
| MAC-18 | `-b` key sequence; `-B` key name (deprecated, warns unless `%warn_def_B` is off). With both, `-b` is dropped. | `/def -B'Up' u=1` -> deprecation warning |
| MAC-19 | `-a`/`-f` display attributes (repeats add; `h` expands to `%hiliteattr`, `E W I` to the error, warning, info styles). `-A` line attributes that must match exactly. | `/def -t"a" -aB -aCred t` -> line bold and red |
| MAC-20 | `-P[n]attrs[;...]` highlights regexp group n (none = whole match); forces regexp; once per macro; group number must exist. | `/def -P1B -t"(a)b" p` -> only `a` bold |
| MAC-21 | `-m` match style `simple|glob|regexp|substr` or 0-3, or a host style; default `%matching`; conflicts with an earlier `-m` or with `-P`. | `/def -mregexp -P1B -mglob -t"a" x` -> error, result 0 |
| MAC-22 | Errors define nothing: unknown option (also prints option summary; `-?` prints only that), bad number/quote/pattern/attribute, unknown hook or key. | `/def -Z x=1` -> `invalid option`, no `x` |
| MAC-23 | Illegal names: starting `# @ ! /` or containing a blank; reserved: `break do done else elseif endif exit if let result return set setenv test then while eval`. | `/def if=1` -> error |
| MAC-24 | A binding that is a proper prefix of an existing one, or has one as prefix, is refused. | bind `^X`, then `^Xa` -> error |
| MAC-25 | With `%redef` on, redefining a name or key removes the old macro, gives a new number and raises `REDEF`. With it off the definition fails: `macro NAME already exists`. | `/set redef=off`, `/def a=1`, `/def a=2` -> error, body still `1` |
| MAC-26 | A name equal to a built-in command raises `CONFLICT`; the definition still happens. Library macro names do not. | `/def send=1` -> conflict warning |
| MAC-27 | With `%pedantic` on, a new unnamed permanent trigger or hook warns. | `/set pedantic=on`, `/def -t"q"` -> warning |

## Removing, editing, listing, saving

| ID | Syntax and rule | Example -> expected |
|---|---|---|
| MAC-30 | `/undef name|#n ...` returns the count removed; each missing item warns `Macro "X" was not defined.` and the rest continue. | `/def a=1`, `/undef a b` -> 1, one warning |
| MAC-31 | `/undefn n ...` removes by number; bad items warn. | `/undefn 99999` -> `no macro with number 99999` |
| MAC-32 | Selection (used by `/purge` `/list` `/save`): `/def` options plus `[name] [= body]`; all criteria must hold. Invisible macros excluded unless `-i`; `-I` selects only invisible. `-p -c -n` equal; `-F` requires fall-through; `-q` ignored; `-a` any listed attribute (`-an` none); `-w` empty = any restricted, `-` = unrestricted, else that world; `-t -T -b -B -E` empty = has one, else pattern over the text; `-h` shares an event (`-h0` = not a hook); name/body are patterns, `#n` = number. Style `-m` or `%matching`. | `/def -t"abc" t1=x`, `/list -t"a*"` -> lists `t1` |
| MAC-33 | `/purge [selection]` removes all selected (none given: all visible macros); returns count. | two visible macros, `/purge` -> 2; `/list -i` still shows the 3 default bindings |
| MAC-34 | `/list [-s] [-S] [-u] [selection]`: long line `% <n>: /def <options> <name> = <body>`; option order `-i -p(-F) -c -a -A -P -n -w -T -E (-m) -t -h -b -q`; `-` precedes a name starting with `-`; `\` and `'` escaped inside quotes. Returns number of the last one, 0 if none. | `/def -p3 -t"a" m=b`, `/list m` -> `% N: /def -p3 -t'a' m = b` (with `-m` shown if the style differs from the default) |
| MAC-35 | `-s` short form: number, `(nohistory)`/`(nolog)`, `(gag)`/attributes/`(partial)`/`(trig)`, quoted trigger, `(bind) 'seq'`, `(hook) EVENTS`, name; `-u` adds counts; `-S` sorts by name. | `/list -s m` -> one line containing `(trig)` `'a'` `m` |
| MAC-36 | `/save [-a] file [selection]` writes long-form `/def` lines; prints `% Writing macros to PATH` (`Appending`). Reloading the file recreates the macros. Refused by restriction, host policy or lanes. | save, `/purge`, `/load` -> same `/list` output except numbers |
| MAC-37 | `/edit [def options] name [= body]` changes only the given parts and keeps the number. A change of body or condition takes the editor's authority (LANE-02). | `/def a=1`, `/edit a=2` -> same number, body `2` |

## Quick trigger commands

| ID | Rule | Example -> expected |
|---|---|---|
| MAC-40 | `/gag` alone sets `%gag` on, prints `% Gags enabled.`, returns 0. `/gag pat [= body]` adds an unnamed gag trigger, priority `%gpri`; returns its number. | `/gag spam*`, feed `spam` -> not shown |
| MAC-41 | `/hilite` likewise: `%hilite`, `% Hilites enabled.`, priority `%hpri`, attribute `h`. | `/hilite hi*` -> matching lines bold by default |
| MAC-42 | `/trigpc priority chance pattern [= body]`: unnamed trigger; non-numbers: `invalid or missing numeric argument`. | `/trigpc x 1 a` -> error, 0 |
| MAC-43 | `/gag /hilite /trigpc /hook` split at the first `=`, so their pattern cannot contain `=`. | `/gag a=b` -> pattern `a`, body `b` |

## Trigger processing

| ID | Rule | Example -> expected |
|---|---|---|
| TRG-01 | A pass runs for every received world line, `fake_recv()` and `/trigger`. Candidates: global macros plus those for the line's world (no current world: global macros only; `/trigger -w<name>`: that world's only). Order: priority high first; at equal priority fall-through first; then newest first. | two `-F` triggers on `a` -> newer runs first |
| TRG-02 | A candidate is considered only if it can do something (chance > 0 with `%borg` on, or attributes with `%hilite` on, or gag with `%gag` on) and world, `-T`, `-E`, `-A` and pattern all pass. | `/set borg=off`: `-ag` trigger still gags |
| TRG-03 | All matching fall-through macros run. The first matching non-fall-through fixes the floor priority; fall-through at that priority still run; one of the matching non-fall-through at that priority is chosen at random; nothing lower runs. The chosen one runs last. | priorities 2 (non-F) and 1 -> only priority 2 |
| TRG-04 | Attributes are applied even if the macro then loses its chance roll, is rate limited or `%borg` is off. `x` clears earlier ones; a later colour wins. `-P` styles every match on the line. | `-c0 -ag` trigger still gags |
| TRG-05 | With `%borg` on: rate check, chance, consume a shot (removal at 0 happens before the body runs), `%mecho` trace, run. | `/def -1 -t"a" o=/list o` -> body lists nothing |
| TRG-06 | In the body the line's words are the arguments, `%*` the whole line; regexp triggers set `%P0..`, `%PL`, `%PR`. `substitute()` changes the shown line; later fall-through candidates match the new text. | `/def -F -p2 -t"a" =/test substitute("b")`, `/def -t"b" =/echo got` -> feed `a`: `got` |
| TRG-07 | The result of a pass: shown text and attributes; gag, nolog, nohistory, noactivity, bell; count of non-quiet non-empty bodies run (count > 0 in a background world raises `BGTRIG`). | `-q` trigger in background -> no `BGTRIG` |
| TRG-08 | More than about `%max_trig` runs within about 10 s warns `Trigger rate exceeded %max_trig (N) in less than 10s.  Setting %borg off.` and sets `%borg` off; 0 = no limit. The exact boundary may differ by one (language LTRG-19). | `/set max_trig=3`, 10 matches in a row -> warning, `%borg` off |
| TRG-09 | A macro removed during a pass is skipped from then on; a macro may remove itself. | trigger that `/undef`s a lower one on the same line -> lower does not run |
| TRG-10 | `/trigger [-g] [-w[world]] [-h<event>] [-n|-l] text` runs the pass on text (no display effect); returns bodies run, or matches with `-n`/`-l` (which run nothing). `-g` global only; `-w` that world only. 0 if `%borg` off. `-h` matches hooks of the event and shows no default message. | `/def -t"q" t=/echo z`, `/trigger -n q` -> lists `t`, no `z` |
| TRG-11 | Listing text: `% All of the following macros would be applied:` / `% One of the following macros would [also ]be applied:` / `% The following matching macros would not be applied:`; rows `% <F| > <priority in 10 columns> <name>`; end `% Text would have triggered N macro[s].` (`Event would have hooked`). | as TRG-10 -> `% Text would have triggered 1 macro.` |
