# Capability needed by each built-in and host call

IDs `CAP-*`. Names and rules: `security-lanes.md`. Test for every row: with that capability denied (`/deny`, or a jail without the grant), each listed item is refused with LANE-70 wording and has no effect; `none` items still work.

Rules:
- CAP-R1: when an item needs several, all are required. Test: `/log` with `log` but no `fs:write` -> refused.
- CAP-R2: the capability is checked when the action happens, with the authority of the code doing it, not when the macro was defined. Test: revoke, then fire an existing trigger.
- CAP-R3: in a jail, "own world" limits (JAIL-03, JAIL-04) apply to every row, also `none` rows. Test: `world_info("other","host")` -> "".
- CAP-R4: a macro over a built-in's name does not inherit the built-in's authority. Test: user `/def sh=...` called by a jail runs with the jail's authority.
- CAP-R5: listing and removing commands act only on items the caller may see and change (lane, jail, protection). Test: `/purge` leaves protected and other jails' macros.

## Commands

| ID | Capability | Commands |
|---|---|---|
| CAP-01 | none (own items, local computation and output) | `/break /eval /exit /let /result /return /set /shift /test /unset /listvar /features /version /help /ps /kill /list /listworlds /listsockets /liststreams` |
| CAP-02 | `define` | `/def /edit /undef /undefn /purge` (plain macros) |
| CAP-03 | `define` + `lines` | `/trigger /trigpc /gag /hilite /watchdog /watchname`, and `/def -t -a -P -A` |
| CAP-04 | `define` + `hook` | `/hook`, and `/def -h` |
| CAP-05 | `define` + `bind` + `input` | `/bind /unbind`, and `/def -b -B` |
| CAP-06 | `timer` | `/repeat` (also `-P`) |
| CAP-07 | `timer` + source: `'` `fs:read`; `!` `process`; `#` `history`; backquote none | `/quote` (plus `send` when lines are sent, `eval` when executed) |
| CAP-08 | `eval` | `/eval` of text containing data, `/quote -dexec` |
| CAP-09 | `send` | `/send` |
| CAP-10 | `world.define` | `/addworld /unworld /renameworld`; `/saveworld` also needs `fs:write` |
| CAP-11 | `worlds:connect` for a defined world; `session:connect:<host>` for an address | `/connect` |
| CAP-12 | own world: `send`; other worlds: `worlds:all` | `/dc /fg /localecho` |
| CAP-13 | `fs:read` | `/load /lcd` (`/load` also `define`; `-protect` per LANE-67) |
| CAP-14 | `fs:write` | `/save` |
| CAP-15 | `process` | `/sh`, `/python /python_call /python_load /python_kill` |
| CAP-16 | `log` + `fs:write` | `/log` |
| CAP-17 | `history` | `/recall /recordline /histsize` (world lines also `lines`, input history `input`) |
| CAP-18 | `input` | `/dokey /input` |
| CAP-19 | `ui:world` (own world); `ui:all` for client-wide | `/limit /relimit /unlimit /status_add /status_edit /status_rm /status_clear` |
| CAP-20 | `notify` | `/beep` |
| CAP-21 | `client.control` | `/quit /suspend /reboot /core /restrict` (raising own restriction is always allowed) |
| CAP-22 | `env.read` to read the environment; `process` to affect children | `/setenv /export` |
| CAP-23 | `script.lua` | `/calllua /loadlua /purgelua` (`/loadlua` also `fs:read`) |
| CAP-24 | `worlds:read` for other worlds, else none | `/control` |
| CAP-25 | `remote.control` + `listen` | `/squat` |
| CAP-26 | the authority rules of `security-lanes.md`, no capability | `/lane /deny /allow /protect /lockset` |

## Functions

| ID | Capability | Functions |
|---|---|---|
| CAP-40 | none | `abs acos ascii asin atan char cos exp ln log log10 mod pow rand sin sqrt tan trunc`, `strcat strchr strcmp strcmpattr strlen strncmp strrchr strrep strstr substr pad tolower toupper replace`, `decode_ansi decode_attr encode_ansi encode_attr strip_attr`, `regmatch getopts test whatis time ftime mktime cputime systype columns lines winlines isatty current_origin macro_origin filename status_fields status_width keycode`, `echo tfwrite tfread tfreadable tfflush tfclose` (on own queues, pipes input and screen), `tfopen("q")` |
| CAP-41 | `eval` | `eval` |
| CAP-42 | `send` | `send prompt gmcp atcp msdp option102` (`gmcp` also `gmcp:send:<msg>`) |
| CAP-43 | `lines` | `substitute fake_recv` |
| CAP-44 | `input` | `kbcharback kbcharfwd kbdel kbgoto kbhead kblen kbmatch kbpoint kbtail kbwordleft kbwordright read nread idle` |
| CAP-45 | own world none; other worlds `worlds:read` | `world_info fg_world is_connected is_open nactive sidle control control_mine morepaused moresize` |
| CAP-46 | `ui:world` | `morescroll` |
| CAP-47 | `world.define` | `addworld` |
| CAP-48 | `fs:read` / `fs:write` by mode | `tfopen` with `r` / `w a` |
| CAP-49 | `process` | `tfopen` with `p P` |
| CAP-50 | `fs:write` | `fwrite`, `file_mkdir(path)` (makes the directory and missing parents, owner-only; 1, or 0 if it cannot; no shell) |
| CAP-51 | `log` | `nlog` |
| CAP-52 | `fs:read` | `nmail` |
| CAP-53 | `env.read` | `getpid gethostname`, and reading imported environment variables |
| CAP-54 | `script.lua` | `calllua` |
| CAP-55 | `process` | `python` |

## Variables

| ID | Capability | Item |
|---|---|---|
| CAP-60 | `var.write:<name>` | changing a global the caller did not create, including specials. Held by user and above by default; never by jails (JAIL-07) |

## Host calls (what the engine asks a host to do)

| ID | Host call | Capability |
|---|---|---|
| CAP-70 | send a line, set prompt | `send` |
| CAP-71 | open a file for reading / writing; list a directory; change directory | `fs:read` / `fs:write` / `fs:read` |
| CAP-72 | start a program or shell | `process` (`exec:<path>` for one program) |
| CAP-73 | connect / disconnect / switch foreground | CAP-11, CAP-12 |
| CAP-74 | define or remove a world | `world.define` |
| CAP-75 | bell, notification; clipboard | `notify`; `clipboard:read`, `clipboard:write` |
| CAP-76 | fetch from or listen on the network | `net:<host>`; `listen` |
| CAP-77 | edit input line; scroll, limit, status, panels | `input`; `ui:*` |
| CAP-78 | quit, restart, suspend, help | `client.control` (help: none) |
| CAP-79 | install or manage packages | `packages:install`, `packages:manage` |
| CAP-79 | translation (`op_translate`) | `translate` |
| CAP-80 | host-registered command or function | as declared at registration; undeclared: denied to jailed and untrusted code (CLI-05) |
