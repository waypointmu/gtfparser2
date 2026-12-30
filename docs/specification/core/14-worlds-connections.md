# Built-ins: worlds, sending, connections, streams

IDs `WORLD-* CONN-*`. File and socket contracts: `34-world-files.md`. Sockets belong to the host; without the needed host support a command warns `not supported by this client` and returns 0.

## World records

| ID | Rule | Example -> expected |
|---|---|---|
| WORLD-01 | Fields: name, type, host, port, character, password, mfile, source address, charset (`%default_charset` at definition), flags (no-proxy `p f 0`, TLS `x`, echo `e`), temporary, optional stable id, host link, option map, history. | `world_info(w,"mfile")` returns what was defined |
| WORLD-02 | Names ignore case; no spaces; not empty; starting `(` with host and port is reserved for temporary worlds. `default` is a pseudo-world of defaults, not connectable. | `addworld("a b","tiny")` -> 0 |
| WORLD-03 | Redefining changes only non-empty fields; flags only add. A new world needs host and port both set or both empty. Redefinition raises `REDEF world`. | redefine with only a password -> host kept |
| WORLD-04 | Removing a world closes its log and removes its world-restricted macros and processes. | `/unworld w` removes `-ww` triggers |
| WORLD-05 | Ids are off unless enabled: `w_` + 12 of `[0-9a-z]`, unique, immutable. | enabled: two worlds get different ids |
| WORLD-06 | The current world sets `%world_name world_type world_character world_password world_host world_port world_mfile world_login world_proxy world_src world_cipher` (unset with none); `${world_<field>}` reads the same. | no world -> `%{world_name}` empty |
| WORLD-07 | Defining a password while loading a group- or other-readable file warns once per file. | warning appears once |

## Commands

| ID | Rule | Example -> expected |
|---|---|---|
| WORLD-10 | Built-in. `/addworld [-T<type>] [-pxe] [-s<src>] [-i<id>] [-n<name>] [-g<game>] [-o<k>=<v>] name [char pass] host port [file]` or `default [char [pass [file]]]`. Words are separated by blanks; quotes are ordinary characters (checked with `tf`). 3-4 positionals = name host port [file]; 5-6 include char and pass. Further library-visible behaviour: `../library/12-worlds.md` WLD-01. | `/addworld q "h 1" 23` -> host `"h`, port `1"` |
| WORLD-11 | `host port` may be a URL: `telnet://` (23), `telnets|tls|ssl://` (992, TLS), `ws|http://` (80), `wss|https://` (443, TLS); WebSocket URLs keep the URL as host, http becomes ws, user info removed. | `/addworld w wss://h/x` -> 443, TLS |
| WORLD-12 | Returns 1/0. Errors `unbalanced quotes`, usage, `illegal world name: X`, `world X: host and port must be both blank or both non-blank.`, id errors; restricted at world level; unknown switches warn and are ignored. | `/addworld w h` -> error |
| WORLD-13 | `/unworld name...`: count removed (`default` removable, uncounted); `No world <n>`; `<n> is in use.` | `/unworld nosuch` -> 0 |
| WORLD-14 | `/renameworld [old] new` (one argument = foreground): `% World renamed.`; keeps connection, history, macros; temporary becomes permanent; raises `WORLD_RENAMED` if enabled. Errors: usage, `no such world`, `illegal world name`, `a world named <n> already exists`. | rename, `-w` macros follow |
| WORLD-15 | `/listworlds [-u] [-s] [-c] [-T<pat>] [-m<style>] [-S<field>] [pattern]`: table `NAME TYPE HOST PORT`; `-u` include temporary; `-s` names; `-c` save form; `-S` name (default), type, host, port, character, `-S-` definition order. Returns count. Errors `LISTWORLDS -S: invalid sort criterion`, invalid `-m`. | `/listworlds -s w*` |
| WORLD-16 | `/saveworld [-a] [file]` (default: body of macro `WORLDFILE`): prints `% Writing world definitions to <file>` (`Appending`); writes `default` first then definition order, no temporaries, one `/test addworld("name", "type"[, "host", "port"[, "char", "pass"[, "mfile"[, "flags"[, "src"]]]]])` per line, flags ordered `p x e`, `\` and `"` escaped, `;;; -i<id>` before when ids are on. New files owner-only. Link and options are not saved. Returns count. | save, clear, `/load` -> same worlds |

## Sending and connections

| ID | Rule | Example -> expected |
|---|---|---|
| CONN-01 | World argument: `name` = first socket; `name#N`, socket label or `name (N)` for more; omitted = current socket. | |
| CONN-02 | `/send [-n] [-h] [-W] [-T<type>] [-w[<world>]] text`: options as `../library/11-io.md` IO-10, IO-11. Sends one line (empty allowed); no `SEND` hook without `-h`; `%secho` shows `%sprefix` + line. 1 if accepted; view-only world warns; not connected is silent. Paused automation drops triggered sends. | `/send hi` -> game gets `hi` |
| CONN-03 | `/connect [-lqxfba] [name | host port | URL]`: `-l` no login, `-q` quiet (`%quiet`), `-x` TLS, `-f`/`-b` foreground/background, `-a` additional socket. No argument = first world. `host port` makes a temporary `(unnamedN)` world, removed on failure. Returns 1 if started. Errors: `<name>: no such world`, restricted `arbitrary connections restricted`, host error. | `/connect nosuch` -> 0 |
| CONN-04 | `/dc [world|-all]`: `no current socket`, `Not connected to <w>`; 1/0. | |
| CONN-05 | `/fg [-n] [-s] [-q] [-l] [-<] [->] [-c<n>] [world]`: `-n` no world; `-<`, `->`, `-c` cycle; `-q` quiet; `-s` no error. Returns 1 switched, 2 already there, 0 failed (`no socket named 'n'`). | `/fg` to current -> 2 |
| CONN-06 | `/listsockets [-s] [-n] [-m<style>] [-T<pat>] [-S<field>] [pattern]`: columns `LINES IDLE TYPE NAME HOST PORT`; `*` current; state `?` pending, `C` connected, `X` TLS, `S` subnegotiating, `O` open, `!` dead, `P` proxy. Returns rows; none: `Not connected to any sockets.` | none open -> 0 |
| CONN-07 | `/liststreams`: `% No open streams.` or `HANDLE MODE FLUSH NAME` rows; returns count. | after `tfopen("q")` -> 1 row |
| CONN-08 | Telnet negotiation, login, prompts and compression are the host's job; scripts see hooks, socket state, `/localecho` and variables. | |
| CONN-09 | `/echo`, `/send`, `/prompt`, `/substitute`, `/addworld` are built in (they work with no library loaded), with the behaviour of the `tf` library commands in `../library/11-io.md` and `12-worlds.md`. | engine without a library: `/echo hi` -> `hi` |
