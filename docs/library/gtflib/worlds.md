# Going to worlds, login and retry (`worlds.tf`)

**Loaded at start.** Defining and connecting are [built in](../builtin/worlds.md); this file adds
the convenient parts.

- [/world](#world), [/telnet](#telnet), [/purgeworld](#purgeworld)
- [/addtiny and friends](#addtiny), [/loadworld](#loadworld)
- [Automatic login](#automatic-login), [proxies](#proxies)
- [/retry](#retry)

## /world

```text
/world [-nlqxfb] [name | host port]
```

Switches to a world, connecting first if needed. With no name, the first world. A `host port` makes
a temporary world. `-l` no login, `-q` quiet, `-x` TLS, `-f` in front, `-b` behind, `-n` no
connection text.

```session
> /world mud
> /world nosuch
% CONNECT: nosuch: no such world
```

## /telnet

```text
/telnet host [port]
```

Defines a `telnet` world named `host,port` (port 23) and connects.

## /purgeworld

```text
/purgeworld pattern ...
```

Removes every world that matches.

```tf
/def demo = /addworld t1 h 1%; /addworld t2 h 1%; /purgeworld t*%; /listworlds -s
```

```session
> /demo
mud
```

<a id="addtiny"></a><a id="addlp"></a><a id="addlpp"></a><a id="adddiku"></a><a id="addtelnet"></a>

## /addtiny, /addlp, /addlpp, /adddiku, /addtelnet

```text
/addtiny ... /addlp ... /addlpp ... /adddiku ... /addtelnet ...
```

[`/addworld`](../builtin/worlds.md#addworld) with the type already set.

```tf
/def demo = /addlp home example.org 4000%; /listworlds home
```

```session
> /demo
NAME TYPE HOST        PORT
home lp   example.org 4000
```

## /loadworld

```text
/loadworld [file]
```

Loads world definitions, by default from `WORLDFILE` (`~/tiny.world`). Write them with
[`/saveworld`](../builtin/worlds.md#saveworld).

## Automatic login

When a world with a character connects and login is on (`%login`), the library sends it, according
to the world's type:

| Type | What is sent |
|---|---|
| none, `tiny` | `connect <char> <pass>` |
| `lp`, `diku`, `aber`, `lpp` | the character, then the password |
| `telnet` | each at the `login:` and `password:` prompt |
| `prompt` | nothing |

An untyped world whose first prompt looks like `login:` is redefined as `telnet`; one ending in `?`
or `:` as `prompt`. To change what happens, redefine `~default_login_hook`, or
`~login_hook_<type>` and `~world_hook_<type>`, or add your own `LOGIN`
[hook](../builtin/hooks.md). A password with a space is sent in quotes.

<a id="proxy_command"></a><a id="proxy_connect"></a>

## Proxies

Set `proxy_host` and `proxy_port`; the library sends the line from `proxy_connect`
(`telnet <host> <port>`) to the proxy, then logs in. Redefine `proxy_command` or `proxy_connect` to
use another kind.

<a id="retry"></a><a id="retry_off"></a>

## /retry, /retry_off

```text
/retry world [seconds]
/retry_off [world]
```

Keeps trying to connect (every 60 seconds by default) until it succeeds. `/retry_off` gives up.

## Further reading

- [hooks](../../guides/tfscripting.md#hooks)
