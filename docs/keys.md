# Default keys

The library's defaults, tf's Esc keys among them. All of tf's bindings are one command away: `/require kb-tf.tf`, typed or in your
startup file. A `/def -b` of your own, and your own `key_<name>` macros, always stand.

| Key | Does | If your terminal cannot send it |
|---|---|---|
| Left, Right | move the cursor | |
| Up, Down | move between rows of a long line; past its ends, history | |
| Ctrl+Up, Ctrl+Down | history, without moving between rows | Up, Down |
| Ctrl+R | search history back for what is before the cursor | |
| Alt/Option+Left, Right; Ctrl+Left, Right | word left, right | macOS takes Ctrl+arrows (Mission Control): use Option. Option+arrows as `Esc b` / `Esc f` works too |
| Home, End; Ctrl+A, Ctrl+E | start, end of line | macOS Terminal scrolls itself on Home/End: use Ctrl+A/E |
| Ctrl+Home, Ctrl+End | oldest, newest history | |
| Backspace, Delete; Ctrl+D | delete back, forward | |
| Ctrl+W, Alt+Backspace | delete word back | Alt+Backspace needs Option as Meta on macOS: use Ctrl+W (a browser closes the tab on it) |
| Ctrl+Delete, Alt+Delete | delete word forward | |
| Ctrl+U, Ctrl+K | delete to start, to end of line | |
| Insert | insert or overwrite | `/test insert := !insert` |
| PgUp, PgDn | scroll back, forward; page at "More" | macOS Terminal keeps them: Shift+Fn+Up/Down; Tab pages at "More" |
| Tab | page at "More"; else complete when `/completions on` | |
| Esc Tab | complete | |
| Ctrl+PgUp, Ctrl+PgDn; Alt+Up, Alt+Down | previous, next connected world | GNOME Terminal, Konsole and browsers use Ctrl+PgUp/PgDn for tabs: use Alt+Up/Down. macOS Terminal sends neither: Alt+1..9, or `/fg -<`, `/fg ->` |
| Alt+1 .. Alt+9 | the 1st .. 9th connected world (`/listsockets` order) | on macOS turn on "Use Option as Meta key" (Terminal) or "Esc+" (iTerm2); else `/fg <world>` |
| Ctrl+L | redraw | |
| F1 | `/help` | `/help` |

tf's Esc keys (press Esc, then the key; Alt+key where the terminal sends it that way):

| Keys | Does |
|---|---|
| Esc c, l, u, d | capitalize, lower, upper case, delete word |
| Esc Space, `=`, `.` or `_` | collapse spaces, matching bracket, last argument |
| Esc `<`, `>`; Esc p, n | oldest, newest history; search back, forward |
| Esc v; Esc Ctrl+E | insert or overwrite; expand the line |
| Esc h, j, J, L | half page, flush, selective flush, toggle limit |
| Esc Ctrl+L, Ctrl+N, Ctrl+P | clear the screen, scroll a line forward, back |
| Esc `{`, `}`; Esc w | previous, next world; the next world with unseen lines |
| Esc `;` `i` `/` `@` `%` `$`, Esc Ctrl+W | complete one kind of word, when `/completions on` |

tf's count keys, Esc 0..9 and Esc -, are not among them: Alt+digit chooses a world. tf itself binds nothing to
Esc r.

Every other named key (F2..F20, the keypad, Shift and Meta forms) does nothing until you define it:
`/def key_f5 = /who`.

An application that edits its own input line gets only F1, PgUp, PgDn, the world keys and the Esc keys that
scroll (h, j, J, L, Ctrl+L, Ctrl+N, Ctrl+P). Without a
keyboard nothing is bound. `/defaultkeys on|off|auto` overrides.

## With `/require kb-tf.tf`

Restores all of tf's bindings. Those that differ from the tables above, or are not in them:

| Keys | tf |
|---|---|
| Ctrl+B, Ctrl+F; Ctrl+N, Ctrl+P | cursor left, right; history next, previous |
| Ctrl+G, Ctrl+Q, Ctrl+S, Ctrl+T, Ctrl+V, Ctrl+] | beep, literal next, pause, transpose, literal next, `/bg` |
| Ctrl+R | refresh the line (not history search) |
| Ctrl+X Ctrl+R, Ctrl+X Ctrl+V, Ctrl+X Backspace | reload `~/.tfrc`, `/version`, delete to start |
| Ctrl+X `[` `]` `{` `}` | half page and page back, forward |
| Esc Left, Esc Right (Alt+arrows of the `Esc Esc` kind) | previous, next world |
| Ctrl+PgDn; Ctrl+PgUp | flush output; nothing |
| Esc 0..9, Esc - | numeric count (so Alt+digit no longer changes world) |

## Other key sets

Optional, over the library's own keys. Bindings of your own stay. `/require kb-tf.tf` above is the
classic set.

| File | Adds |
|---|---|
| `/require kb-bash.tf` | Ctrl+B F P N (move, history), Ctrl+T transpose, Ctrl+V and Ctrl+Q literal next, Ctrl+S pause, Ctrl+G beep, Esc c l u d (case, delete word), Esc `.` `_` last argument, Esc `<` `>` oldest and newest history, Esc n p history search, Esc Space, `=`, Ctrl+E, Ctrl+X Ctrl+R, Ctrl+X Ctrl+V, Ctrl+X Backspace |
| `/require kb-emacs.tf` | Ctrl+B F P N (move; rows, then history), Ctrl+A E, Esc b f (words); Ctrl+D K, Esc d, Esc Backspace (delete and kill), Ctrl+Y yank; Ctrl+@ mark, Ctrl+W cut (word back with no mark), Esc w copy; Ctrl+X h mark all, Ctrl+X Ctrl+U / Ctrl+L upper, lower region, Ctrl+X Backspace delete to start; Esc u l c (case), Ctrl+T transpose, Esc Space one space, Esc `.` `_` last argument; Esc `<` `>` oldest, newest history, Ctrl+R S and Esc p n search; Ctrl+V, Esc v, Ctrl+X `]` `[` page forward, back; Ctrl+L redraw, Ctrl+Q literal next, Ctrl+G abort (beep) |

Alt+1..9 stay world keys in all of them. An application that edits its own input line gets only the world keys.
