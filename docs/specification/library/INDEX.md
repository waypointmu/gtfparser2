# gtflib: the script library

Read `00-conventions.md` first.

| File | Module | IDs |
|---|---|---|
| `10-base.md` | loading, constants, logic, words, strings | BAS |
| `11-io.md` | output, send, paste, shell, small commands | IO |
| `12-worlds.md` | worlds, login, proxy, retry | WLD |
| `13-macros.md` | trigger shorthands, list/purge/save/load, settings | DEF |
| `20-keys.md` | default bindings, editing commands | SKY |
| `21-completion.md` | completion | CMP |
| `30-status.md` | status bar, clock | STA |
| `31-activity.md` | stacks, queues, active worlds | ACT |
| `32-color.md` | color variables | COL |
| `40-text.md` | lists, encoding, pipe filters, `/at` | TXT |
| `41-tools.md` | edit helpers, markers, quoting, watch, alias | TOL |
| `42-movement.md` | map, speedwalk, tick | MOV |
| `43-history.md` | relog | HIS |
| `44-autoload.md` | loading a file on first use | AUL |
| `51-charset.md` | character set menus | CHS |

## Where the library differs from `tf`

Behaviour of `tf`'s library that looks like a defect and is not copied:

| In `tf` | Clause |
|---|---|
| bare `/not` sends an empty line | BAS-22 |
| `/paste -t` last line lacks a space | IO-38 |
| `/purgeworld a b` removes nothing | WLD-13 |
| `/listpartial` always errors | DEF-34 |
| `/listhilite` ignores its pattern | DEF-35 |
| `/savehilite` omits partial hilites | DEF-51 |
| whisper needs a trailing space | DEF-61 |
| ctrl-PgUp runs a nonexistent command | SKY-18 |
| down key recalls history from an upper row | SKY-62 |
| color cube variables mostly missing | COL-05 |
| `textencode` loses non-ASCII | TXT-12 |
| `/randline` returns its arguments | TXT-27 |
| two-digit year in `/at` becomes 30yy | TXT-43 |
| `/watch al` matches `alice` | TOL-34 |
| `ticksize` <= 10 gives a bad warning delay | MOV-23 |
