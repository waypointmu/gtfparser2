# Hooks and events

A hook is a [macro](macros.md) that runs when something happens: a connection opens, you are about
to send a line, a file loads. Events are the same idea for things scripts raise themselves.

- [/def -h and /hook](#hook)
- [The events](#the-events)
- [/on](#on) and [/emit](#emit)

Guide: [hooks](../../guides/tfscripting.md#hooks), [events](../../guides/tfscripting.md#events).

## /hook

```text
/def -h'EVENT[|EVENT] [pattern]' [options] name = body
/hook EVENT[|EVENT] [pattern] [= body]
/hook [on | off]
```

`/def -h` makes a named hook with any [`/def` option](macros.md#def). `/hook` with an event adds an
unnamed one at priority 0. `/hook off` stops hook bodies running; `/hook` alone says which state
they are in. The pattern is matched against the event's words joined by spaces; `*` or nothing
matches every time. In the body `%*` is that text and `%1` ... its words.

```tf
/def -h'SEND say *' politely = /send %* please
/def -h'NOMACRO' oops = /echo There is no command %1.
```

```session
> say hello
>> say hello please
> /frob
% frob: no such command or macro
There is no command frob.
```

A `SEND` hook **replaces** the line: unless the hook is quiet (`-q`), the original is not sent.
An event with a standard message still shows it; a matching hook with `-ag` hides it:

```tf
/def -ag -h'LOADFAIL'
```

```session
> /load nofile
> /hook
% Hooks enabled
> /hook off
> /hook
% Hooks disabled
```

Hooks are chosen like [triggers](triggers.md#how-triggers-are-chosen): by priority, one ordinary
hook at random among equals unless they fall through with `-F`.

Remove one with [`/undef`](macros.md#undef) or [`/unhook`](../gtflib/definitions.md#unhook). Test
one with [`/trigger -h`](triggers.md#trigger):

```tf
/def -h'CONNECT' hi = /echo connected to %1
```

```session
> /trigger -hCONNECT mud
connected to mud
```

## The events

Which events actually happen depends on what the application does.

| Event | Words | When |
|---|---|---|
| `CONNECT`, `DISCONNECT` | world, detail | a connection opened or was closed by the other end |
| `PENDING`, `CONFAIL`, `ICONFAIL` | world, detail | trying to connect; it failed |
| `LOGIN` | world, character, password | automatic login is due |
| `PROXY` | world | a proxy connection opened |
| `PROMPT` | text | a line with no newline arrived |
| `SEND` | text | a line is about to be sent |
| `WORLD` | world | another world came to the front |
| `ACTIVITY`, `PREACTIVITY`, `BGTEXT`, `BGTRIG` | world | things happening in a world you are not looking at |
| `NOMACRO` | name | unknown `/command` |
| `REDEF`, `CONFLICT`, `SHADOW` | | a definition replaced something or hid it |
| `LOAD`, `LOADFAIL`, `LOG`, `SHELL` | | a file loads or fails, a log opens, `/sh` runs |
| `PROCESS`, `KILL` | process id | a [process](processes.md) started or ended |
| `MORE`, `RESIZE` | | output paused; the screen changed size |
| `KEYBOARD` | `attached` or `detached` | |
| `MAIL`, `BAMF`, `SIGHUP`, `SIGTERM`, `SIGUSR1`, `SIGUSR2` | | application dependent |

Some events exist only when the application turns them on; otherwise defining the hook says
`invalid hook event`: `GMCP`, `MSDP`, `ATCP`, `OPTION102`, `VARCHANGE` (name, new value),
`WORLD_RENAMED`, `WORLD_READY`, `GMCP_LOGIN`, `GTF_BOOT_DONE`, `CONTROL`, `PANEL_FOCUS`,
`PANEL_OPEN`, `PANEL_CLOSE`, `PANEL_ATTENTION`, `SQUAT_CONNECT`, `SQUAT_DISCONNECT`, `SQUAT_PAIR`.

## /on

```text
/on [def options] name [pattern] = body
```

Handles an event of your own. Unlike hooks, **every** matching handler runs, highest priority
first. In the body, [`event_data()`](functions-script.md#event_data) is the value that was sent and
`%*` its text. `/on` is short for `/def -h'user:name'`, so `/list`, `/undef` and `/purge` apply.

```tf
/on loot = /echo got: %*
/on -p5 loot = /echo first
```

```session
> /emit loot a ruby
first
got: a ruby
```

## /emit

```text
/emit [-w<world>] name [data]
```

Raises an event. The function [`emit(name[, data])`](functions-script.md#emit) can pass lists and
maps and returns how many handlers ran.

```tf
/on hp = /echo hp is $[map_get(event_data(), "hp")]
/def report = /test emit("hp", map_new("hp", 42))
```

```session
> /report
hp is 42
```

An event raised from inside its handler stops after eight levels.

## See also

[Triggers](triggers.md), [macros](macros.md), [guide: events](../../guides/tfscripting.md#events).

## Further reading

- [when something is silent](../../guides/tips-and-tricks.md#when-something-is-silent)
