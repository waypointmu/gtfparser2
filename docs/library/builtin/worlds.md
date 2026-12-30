# Worlds and connections

A **world** is a game you can connect to: a name, a host, a port and perhaps a character. The
commands here are built in. The application makes the actual connections and may manage worlds
itself; then some commands say `not supported by this client`.

- [/addworld](#addworld), [/unworld](#unworld), [/renameworld](#renameworld), [/listworlds](#listworlds), [/saveworld](#saveworld)
- [/connect](#connect), [/fg](#fg), [/dc](#dc), [/listsockets](#listsockets), [/liststreams](#liststreams)
- [/localecho](#localecho), [/watchdog](#watchdog), [/watchname](#watchname)
- From the library: [`/world`, `/telnet`, `/retry`, `/loadworld`, `/purgeworld`](../gtflib/worlds.md)

## Working with worlds

Define a world once, then go to it by name. The **current** world (in front) receives what you type.
Triggers can be limited to one world with `/def -w`. When automatic login is on and the world has a
character, the [script library logs you in](../gtflib/worlds.md#automatic-login).

## /addworld

```text
/addworld [-T<type>] [-x] [-e] [-p] [-s<srchost>] name [char password] host port [file]
/addworld default [char [password [file]]]
```

| Option | Meaning |
|---|---|
| `-T<type>` | world type: `tiny`, `lp`, `lpp`, `diku`, `telnet`, `prompt` |
| `-x` | use TLS |
| `-e` | echo what is sent |
| `-p` | do not use the proxy |
| `-s<host>` | local address to connect from |
| `file` | loaded when the world is first connected |

`host port` may instead be a URL: `telnet://host`, `telnets://host` (TLS), `ws://`, `wss://`.
Words are split on blanks and quotes are ordinary characters; for a password with spaces use
[`addworld()`](functions-world.md#addworld). `default` sets the character used by worlds without one.
Defining a name again changes only the parts you give.

```tf
/def add = /addworld -Ttiny home ann secret example.org 4000%; /addworld safe telnets://example.net
```

```session
> /add
> /listworlds
NAME TYPE HOST            PORT
home tiny example.org     4000
mud  tiny mud.example.org 4201
safe      example.net     992
```

## /unworld

```text
/unworld name ...
```

Removes worlds, with their triggers and timers tied to them. Returns how many.

```session
> /unworld nosuch
% UNWORLD: No world nosuch
```

## /renameworld

```text
/renameworld [old] new
```

Renames a world, keeping its connection, history and macros. With one name, the current world.

```session
> /addworld spare example.org 1
> /renameworld spare other
% World renamed.
```

## /listworlds

```text
/listworlds [-u] [-s] [-c] [-T<pattern>] [-m<style>] [-S<field>] [pattern]
```

`-s` names only, `-c` as `/addworld`-style lines for saving (**passwords included**), `-u` include
temporary worlds, `-T` by type, `-S` sort by `name`, `type`, `host`, `port` or `character`.
Returns the count.

```session
> /listworlds -s m*
mud
```

## /saveworld

```text
/saveworld [-a] [file]
```

Writes your worlds to a file (default: the library's `WORLDFILE`), one `/test addworld(...)` line
each. `-a` appends. The file holds **passwords in clear text**.

```session
> /saveworld /scripts/worlds.tf
% Writing world definitions to /scripts/worlds.tf
```

## /connect

```text
/connect [-lqxfba] [name | host port | URL]
```

`-l` without logging in, `-q` quietly, `-x` with TLS, `-f` / `-b` in front / in the background,
`-a` a second connection. With no argument, the first world. A `host port` makes a temporary world.

```session
> /connect nosuch
% CONNECT: nosuch: no such world
```

## /fg

```text
/fg [-n] [-s] [-q] [-<] [->] [-c<n>] [world]
```

Brings a world to the front. `-<` previous, `->` next, `-c<n>` move `n` along, `-n` no world, `-q`
quiet. `/bg` is `/fg -n`. World names may be typed with spaces instead of `_`.

## /dc

```text
/dc [world | -all]
```

Disconnects.

## /listsockets

```text
/listsockets [-s] [-n] [-T<pattern>] [-S<field>] [pattern]
```

Open connections with their idle time. `*` marks the current one; `C` connected, `?` connecting,
`X` TLS, `!` dead, `P` through a proxy.

## /liststreams

```text
/liststreams
```

Files and queues opened with [`tfopen()`](functions-files.md#tfopen).

```session
> /liststreams
% No open streams.
```

## /localecho

```text
/localecho [on | off]
```

Whether typed text is echoed. Games turn it off for passwords. Without an argument the status is 1
when on.

## /watchdog

```text
/watchdog [on | off | n m]
```

While gags are on, hides a line that keeps repeating among the last `m` lines of a world, which
stops floods (default 2 of 5).

```tf
/def dog = /watchdog 1 5
```

```session
> /dog
% watchdog enabled, searching for 1 out of 5 lines
<< spam
spam
<< spam
spam
<< spam
<< spam
```

With `1 5` the line is shown twice before it is hidden.

## /watchname

```text
/watchname [on | off | n m]
```

Like [`/watchdog`](#watchdog) for one player: if `n` of the last `m` lines (default 4 of 5) start
with the same word, that name is gagged.

## See also

[Hooks `CONNECT`, `LOGIN`, `PROMPT`](hooks.md#the-events), [world functions](functions-world.md),
[tutorial: a telnet client](../../guides/tutorial-telnet-app.md).

## Further reading

- [other worlds and files](../../guides/tfscripting.md#8-larger-scripts)
