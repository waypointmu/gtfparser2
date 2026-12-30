# Built-ins: hooks

IDs `HOOK-*`. Host side: `../host-contract.md`.

## Common rules

| ID | Rule | Example -> expected |
|---|---|---|
| HOOK-01 | An event has a name and argument words. Hook patterns match the words joined by single spaces. In the body `%*` is that text, `%1..` the words, `%#` their count; regexp hooks set `%P0..`. | `/def -h'CONNECT w*' h=/echo %1`, raise CONNECT for `w1` -> `w1` |
| HOOK-02 | Selection is as for triggers (TRG-03), with `-w -T -E -c -n`. No pattern = every firing. The event's world is the event's `world` argument, else the current world. | two equal-priority non-`-F` hooks -> exactly one runs |
| HOOK-03 | Order: hook attributes applied to the default message, message shown, then bodies. Hooks run synchronously. | body output appears after the message |
| HOOK-04 | An event with a default message shows it even with no hook. A matching `-ag` hook suppresses it (needs `%gag`); other attributes style it (needs `%hilite`). This works with `%hook` off; bodies need `%hook` on. A gag hook competes with other non-`-F` hooks of equal priority. | `/def -ag -h'LOAD'` -> no "Loading commands" line |
| HOOK-05 | Count = non-quiet bodies run. `SEND` and `PROMPT` act on it. | quiet `SEND` hook: body runs, text still sent |
| HOOK-06 | More than `%max_hook` runs in about 10 s warns and sets `%hook` off. | a hook re-raising itself stops with a warning |
| HOOK-07 | Names ignore case; `BACKGROUND` means `BGTRIG`; `CONNETFAIL` errors with a hint `see "/help /connect"`. | `/def -h'background' x` accepted |
| HOOK-08 | Optional events exist only once the host enables them; before that `-hNAME` errors `invalid hook event "NAME"` and raising is refused. | not enabled: `/def -hGMCP x` -> that error |
| HOOK-09 | `/hook` prints `% Hooks enabled` or `disabled`; `/hook on|off` sets `%hook`; `/hook EVENT[|EVENT] [pattern] [= body]` adds an unnamed hook at priority 0 and returns its number. | `/hook off`, `/hook` -> `% Hooks disabled` |

## Catalogue

Test for every row: `/def -h'NAME' t=/echo got %*`, then `/trigger -hNAME a b` -> `got a b` (optional events after enabling). `-` = no default message.

| ID | Event | Args | Raised by | When | Default message |
|---|---|---|---|---|---|
| HOOK-ACTIVITY | ACTIVITY | world | host | first unseen line of a background world | `% Activity in world <w>` |
| HOOK-PREACTIVITY | PREACTIVITY | world | host | just before that line is shown | - |
| HOOK-BGTEXT | BGTEXT | world | host | each line in a background world | - |
| HOOK-BGTRIG | BGTRIG | world, line | host | counted trigger on a background line | `% Trigger in world <w>` |
| HOOK-WORLD | WORLD | world or none | host | foreground switch | host supplies `---- World X ----`, `(dead)`, `---- No world ----` |
| HOOK-CONNECT | CONNECT | world [cipher] | host | connected | `% Connected to <w>[ using cipher <c>].` |
| HOOK-DISCONNECT | DISCONNECT | world [reason] | host | remote close (not `/dc`) | `% Connection to <w> closed by foreign host.` or `... closed: <reason>.` |
| HOOK-CONFAIL | CONFAIL | world, `addr:`, reason (or host, `port:`, reason) | host | connection failed | `% Connection to <w> failed: ...`; lookup failure `% Unable to connect to <w>: <host> <port>: <reason>` |
| HOOK-ICONFAIL | ICONFAIL | world, `addr:`, reason | host | one address failed, more remain | `% Intermediate connection to <w> failed: ...` |
| HOOK-PENDING | PENDING | world [address] | host | lookup or attempt | `% Hostname lookup for <w> in progress.` / `% Trying to connect to <w>: <addr>.` |
| HOOK-LOGIN | LOGIN | world, character, password | host | automatic login due; if any hook ran the default login is not sent | - |
| HOOK-PROMPT | PROMPT | prompt text | host, `fake_recv` | unterminated server line; a counted hook consumes it; prompts run no triggers | - |
| HOOK-SEND | SEND | text | engine | a macro or typed text line, or `send()` with flag `h`, is about to be sent; a counted hook stops the send | - |
| HOOK-NOMACRO | NOMACRO | name | engine | unknown `/name` (not `/@name`) | `<name>: no such command or macro` |
| HOOK-REDEF | REDEF | `macro`, `binding` or `world`; name | engine | redefinition; `/load -s` hides only the message (macro and binding) | `Redefined <type> <name>` |
| HOOK-CONFLICT | CONFLICT | name | engine | macro takes a built-in command's name; `/load -s` hides only the message | `warning: macro "<name>" conflicts with the builtin command.` |
| HOOK-SHADOW | SHADOW | variable | engine | `/let` hides a global | `Warning:  Local variable "<name>" overshadows global variable of same name.` |
| HOOK-LOAD | LOAD | path | engine | file starts loading; `/load -q` hides only the message | `% Loading commands from <path>.` |
| HOOK-LOADFAIL | LOADFAIL | name, reason | engine | load failed | `<name>: <reason>` |
| HOOK-LOG | LOG | file | engine | log opens | `% Logging to file <file>` |
| HOOK-MORE | MORE | - | engine, host | output paused | - |
| HOOK-RESIZE | RESIZE | columns, lines (two words) | host | screen size changed | - |
| HOOK-KILL | KILL | pid | engine | a `/repeat` or `/quote` process has ended (after its last step) or been killed; also `-S` ones. Not for `/unload` or at exit | - |
| HOOK-PROCESS | PROCESS | pid | engine | a process was made, before its first step; `/ps` in the hook lists it | - |
| HOOK-SHELL | SHELL | type, command | engine | `/sh` without `-q` is about to run; `/quote !` and `/sys` do not. Type `command` (interactive `shell` is not supported). A gag hides the message only | `% Executing command: <command>` |
| HOOK-MAIL | MAIL | file | host | declared | `% You have new mail in <file>` |
| HOOK-BAMF | BAMF | world | host | declared | `% Bamfing to <w>` |
| HOOK-PROXY | PROXY | world | host | proxy connection made | - |
| HOOK-KEYBOARD | KEYBOARD | `attached` or `detached` | engine | `SetPlatform` changes `Platform.NoKeyboard` | - |
| HOOK-SIGHUP | SIGHUP | - | host | process signal | - |
| HOOK-SIGTERM | SIGTERM | - | host | process signal | - |
| HOOK-SIGUSR1 | SIGUSR1 | - | host | process signal | - |
| HOOK-SIGUSR2 | SIGUSR2 | - | host | process signal | - |

## Optional events (host enabled)

| ID | Event | Args | Notes |
|---|---|---|---|
| HOOK-ATCP | ATCP | text | no current client enables it |
| HOOK-OPTION102 | OPTION102 | text | same |
| HOOK-GMCP | GMCP | `Package.Message [json]` (one string) | all clients |
| HOOK-MSDP | MSDP | `VARIABLE=value` | all clients |
| HOOK-GMCP_LOGIN | GMCP_LOGIN | world | the engine never raises it; a host may |
| HOOK-VARCHANGE | VARCHANGE | name, new value | on `/set` or `/unset` only when the value changes; nesting limit 8, then `VARCHANGE: <name> keeps changing inside its own hooks; not run again` |
| HOOK-WORLD_RENAMED | WORLD_RENAMED | old, new | engine |
| HOOK-WORLD_READY | WORLD_READY | world | after CONNECT, when world scripts are attached |
| HOOK-BOOT | GTF_BOOT_DONE | - | end of start-up; other names: SEAM-APP-84 |
| HOOK-CONTROL | CONTROL | controller, previous, reason | only from host state, never game text |
| HOOK-PANEL | PANEL_FOCUS, PANEL_OPEN, PANEL_CLOSE, PANEL_ATTENTION | panel, previous / by / level | terminal client |
| HOOK-SQUAT | SQUAT_CONNECT, SQUAT_DISCONNECT, SQUAT_PAIR | device, role | relay peers |
