# Built-in functions: worlds, screen, input line, output, protocol

IDs `FN-*`. World argument as CONN-01. Without host support: the stated fallback.

## Worlds and connections

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-addworld | addworld(name,type[,host,port,char,password,mfile,flags,src]) | WORLD-01..03; flags `x p f 0 e` (`o n 1` ignored); warns `Redefined world X`; 1/0 | `addworld("w","tiny","h",23)` -> 1 |
| FN-world_info | world_info([[world,]field]) | field `name type character password host port mfile login proxy src cipher`; "" unknown world; bad field warns (LANE-57) | then `world_info("w","port")` -> 23 |
| FN-fg_world | fg_world() | foreground name or `name#N`, else "" | none -> "" |
| FN-is_connected | is_connected([w]) | fully connected | unknown -> 0 |
| FN-is_open | is_open([w]) | connected, or open without connection | unknown -> 0 |
| FN-nactive | nactive([w]) | worlds with unseen text, or unseen lines of w | none -> 0 |
| FN-idle | idle([w]) | time since last keystroke, or since last receive; unsupported warns, 0 | unknown world -> 0.0 |
| FN-sidle | sidle([w]) | time since last send, 0.0 if never | unknown -> 0.0 |
| FN-send | send(text[,world[,flags]]) | send a line; flag `h` lets `SEND` hooks take it (then 1, nothing sent); 0 if not connected (warns) or paused (silent) | no connection -> 0 |
| FN-fake_recv | fake_recv(text[,world[,flags]]) | treat as received in world (default foreground, must be open: `no open world X`); flag `r` splits lines, leftover becomes prompt | matching trigger fires |
| FN-prompt | prompt(text) | set foreground prompt; wakes prompt processes; 0 with no foreground | no world -> 0 |
| FN-control | control([w]) | controller label or "" | no control support -> "" |
| FN-control_mine | control_mine([w]) | 1 if this client controls | no support -> 1 |

## Screen and paging

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-columns | columns() | width, default 80 | headless -> 80 |
| FN-lines | lines() | height, default 24 | headless -> 24 |
| FN-winlines | winlines() | output window height | headless -> 23 |
| FN-isatty | isatty() | terminal? | headless -> 0 |
| FN-morepaused | morepaused([w]) | paused? | -> 0 |
| FN-moresize | moresize([flags[,w]]) | lines below the window; flags `n` new, `l` limited, `a` include no-activity; bad flag warns | nothing -> 0 |
| FN-morescroll | morescroll(n) | scroll while paused, or back; lines moved | not paused, `morescroll(1)` -> 0 |
| FN-status_fields | status_fields([row]) | row definitions in `/status_add` syntax | `status_fields(9)` -> "" |
| FN-status_width | status_width(field) | laid-out columns; missing warns, 0 | literal `"ab"` present -> 2 |
| FN-keycode | keycode(name) | bytes for `Backspace`, `Clear EOL`, `Clear EOS`, `Clear Screen`, `Delete`, `Delete Line`, `Up Down Left Right`, `F0-F19`, `Home`, `Home Down`, `Insert`, `Insert Line`, `KP1-KP5`, `PgUp PgDn`, `Scroll Up`, `Scroll Down`; unknown warns, "" | `keycode("nope")` -> "" |

## Input line (byte offsets)

Examples: input `ab cd`, cursor at end.

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-kbhead | kbhead() | text before cursor | `ab cd` |
| FN-kbtail | kbtail() | text from cursor | "" |
| FN-kbpoint | kbpoint() | cursor | 5 |
| FN-kblen | kblen() | length | 5 |
| FN-kbgoto | kbgoto(p) | move, clamped; returns position; no move bells | `kbgoto(99)` -> 5 |
| FN-kbdel | kbdel(p) | delete between cursor and p; returns cursor | `kbdel(3)` -> 3, buffer `ab ` |
| FN-kbcharback | kbcharback(n) | offset n characters back, no move | `kbcharback(2)` -> 3 |
| FN-kbcharfwd | kbcharfwd(n) | offset forward | `kbcharfwd(1)` -> 5 |
| FN-kbwordleft | kbwordleft([p]) | word start | 3 |
| FN-kbwordright | kbwordright([p]) | end of word after p | `kbwordright(0)` -> 2 |
| FN-kbmatch | kbmatch([p]) | partner of the next `()[]{}` at or right of p, else -1 | -1 |
| FN-nread | nread() | nested keyboard reads | 0 |
| FN-read | read() | deprecated: warns, "" | "" |

## Output and attributes

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-echo | echo(text[,attrs[,inline[,dest]]]) | one output line (captured by pipes); dest `o e a r w<world>`; attrs `n x g G L A u r f d i B b h E W I C<c> Cbg<c>`; 1/0 | `echo("x")` prints `x`, 1 |
| FN-decode_attr | decode_attr(s[,attrs[,inline]]) | `@{..}` codes become attributes; `@@` -> `@`; bad code warns, "" | `strlen(decode_attr("@{B}hi"))` -> 2 |
| FN-encode_attr | encode_attr(s) | inverse; `@` doubled | `encode_attr("a@b")` -> `a@@b` |
| FN-decode_ansi | decode_ansi(s) | ANSI escapes to attributes; drop other controls except tab; non-ASCII preserved | `decode_ansi("é")` -> `é` |
| FN-encode_ansi | encode_ansi(s) | attributes to ANSI codes | plain text unchanged |
| FN-strip_attr | strip_attr(s) | remove attributes, keep text | plain text unchanged |
| FN-strcmpattr | strcmpattr(a,b) | -1, 0, 1 comparing text and attributes | `strcmpattr("a","b")` -> -1 |


## Protocol and scripting (host supplied; STUB-01)

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-gmcp | gmcp(msg[,w]) | send GMCP; 1/0 | plain engine: warns, 0 |
| FN-atcp | atcp(msg[,w]) | send ATCP | same |
| FN-msdp | msdp(data[,w]) | send MSDP (`{a b}` = list) | same |
| FN-option102 | option102(data[,w]) | send option 102 | same |
| FN-calllua | calllua(name,args...) | call a Lua function | same |
| FN-python | python(expr) | evaluate Python | same |
