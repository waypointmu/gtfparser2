# worlds: defining, going to, login, retry (`WLD-*`)

Script names: `stdlib.tf`. See `00-conventions.md`. `/addworld` and `/connect` are built in; an application's
own library may replace them and `/world`.
**Protection**: default open (users override `/world` and `/connect`). Lockable `hook` for the login and
proxy macros; a deployment that does must remember they send passwords. A lane may run them only for worlds
it may see; a jailed script's login handlers act only on its world.
**Private helpers**: retry, prompt-watching and telnet handlers. Exception: `/retry` shows its two hooks by
name (WLD-31).
**Override points**: `proxy_command`, `proxy_connect`; the login macros `~default_login_hook` and, for
`<type>` = tiny, prompt, lp, lpp, telnet, `~world_hook_<type>` and `~login_hook_<type>` (there is no
`~login_hook_prompt`); redefining or `/undef`ing them changes login. A user's own world type gets none.

## Defining
| ID | Rule | Example -> expected |
|---|---|---|
| WLD-01 | `/addworld [-p] [-x] [-e] [-T<type>] [-s<srchost>] args`. Args: `default <char> <pass> [<file>]` (first word any case); else up to 4: `<name> <host> <port> [<file>]`; else `<name> <char> <pass> <host> <port> [<file>]`. `-p` no proxy, `-x` SSL, `-e` echo sent text. Status 0 on bad option. | `/addworld a3 ch pw h3 3` -> fields set |
| WLD-02 | Words are not grouped by quotes; a value with spaces needs `addworld()`. | `/addworld a "b c" p h 1` -> fields shifted |
| WLD-03 | Redefining with only a name and `-T` keeps host, port, character, password. | then `/addworld -Tlp a3` -> host still `h3` |
| WLD-04 | `/addtiny`, `/addlp`, `/addlpp`, `/adddiku`, `/addtelnet` = `/addworld -T<that>`, further options allowed. | `/addtiny -x t h 1` -> type `tiny`, SSL |

## Going, removing, telnet
| ID | Rule | Example -> expected |
|---|---|---|
| WLD-10 | `/world [-nlqxfb] [<name> \| <host> <port>]`. No name: the first world of the list, the second if the first is DEFAULT. Open connection: switch (only `-n -q` apply). Otherwise connect (only `-l -q -x -f -b` apply). | two calls `/world a` -> connect, then switch |
| WLD-11 | `<host> <port>` connects a temporary world named like `(unnamed1)`. Unknown name or no worlds: the engine's "no such world". | `/world localhost 4000` -> `(unnamed1)` |
| WLD-12 | `/purgeworld <pattern>` removes matching worlds. | `/purgeworld t[34]` -> `t3`,`t4` gone |
| WLD-13 | **DIFFERENCE**: several patterns are all removed. | `/purgeworld t1 t2` -> both gone |
| WLD-15 | **EXTENSION**: a world's name may be typed with spaces in `/world`, `/connect`, `/fg`, `/dc`, `/unworld` and `world_info()`: exact first, then with space, `'` and `_` alike. A two-word `<host> <number>` is never a name; unmatched words are read as before. `/addworld` with a quoted spaced name saves it with `_` and keeps the text as its display name. Completion offers a spaced name with `_`. | world `Typhon_Accords`: `/fg typhon accords` |
| WLD-14 | `/telnet <host> [<port>]`: define `<host>,<port>` `[literal]`, type `telnet`, port 23, and connect. | `/telnet h` -> world `h,23` |

## Login
Installed at priority `maxpri`, fall-through, so user hooks also run. LOGIN is raised only with login
enabled and a character set.
| ID | World type (glob) | On becoming current | On LOGIN | Example -> expected |
|---|---|---|---|---|
| WLD-20 | empty | - | `connect <char> <pass>` | `bob`/`secret` -> `connect bob secret` |
| WLD-21 | `tiny`, `tiny.*` | `lp` off | `connect <char> <pass>` | same |
| WLD-22 | `prompt` | `lp` on | nothing | nothing sent |
| WLD-23 | `lp`,`diku`,`aber` and `.*` forms | `lp` on | `<char>`, then `<pass>` | two lines |
| WLD-24 | `lpp`, `lpp.*` | `lp` off | `<char>`, then `<pass>` | two lines |
| WLD-25 | `telnet`, `telnet.*` | `lp` on | answer prompts (WLD-27) | - |

| ID | Rule | Example -> expected |
|---|---|---|
| WLD-26 | In `connect`, a character or password containing a space is put in double quotes `[literal]`. | pass `a b` -> `connect bob "a b"` |
| WLD-27 | Telnet worlds: after LOGIN, the first prompt `login:` (trailing spaces allowed) sends the character and the first `password:` the password, once each. The first prompt after connect turns `localecho` on. | prompts `login: `, `password: ` -> `bob`, `secret` |
| WLD-28 | At every `password:` prompt of a telnet world: keep it as the prompt, `localecho` off, on again when the next line is sent. | typed password not echoed |
| WLD-29 | Untyped worlds: watch first prompts until a match, disconnect, or 5 s. `login:`: print `% This looks like a telnet world, so I'm redefining it as one.  You should explicitly set the type with the -T"telnet" option of /addworld.` `[literal]`, type `telnet`, `lp` and `localecho` on, keep the prompt. Else a prompt ending `?` or `:` with at least 3 characters before: print `% This looks like an unterminated-prompt world, so I'm redefining it as one.  You should explicitly set the type with the -T"prompt" option of /addworld.` `[literal]`, type `prompt`, `lp` on. WLD-20 has already happened. | prompt `Name? ` -> second message |

## Proxy and retry
| ID | Rule | Example -> expected |
|---|---|---|
| WLD-30 | On PROXY the library suppresses the default message and runs `/proxy_command`: send the line `/proxy_connect` produces (`telnet <host> <port>` `[literal]`) to the proxy, `localecho` on, raise CONNECT, then LOGIN if wanted. | proxy receives `telnet gamehost 4000`, `connect bob secret` |
| WLD-31 | `/retry <world> [<delay>]`: connect; after each failure try again in `delay` s (default 60) until connected; keeps normal foreground choice. Hooks `~retry_fail_<world>` and `~retry_succ_<world>` exist while active; success removes both. Worlds are independent; a later disconnect does not retry. | dead port, delay 1 -> repeated attempts; open it -> connects, hooks gone |
| WLD-32 | `/retry_off [<world>]` cancels one or all; an attempt already timed may still fire once. | after it, `/list -i ~retry*` -> none |

## Newcomer
| ID | Rule | Example -> expected |
|---|---|---|
| WLD-40 | A **typed** line `help` with no current world prints `% You are not connected to a world.` and `% Use "/help" to get help.` (our wording), then continues normally. | typed `help` -> hint; `/send help` -> no hint |
