# System, scripts and security

All built in.

- About the client: [/version](#version), [/features](#features), [/help](#help)
- The program: [/quit, /suspend, /reboot, /core](#quit)
- Shell: [/sh and /sys](#sh)
- Loaded scripts: [/script](#script), [/profile](#profile)
- Security: [overview](#security), [/restrict](#restrict), [/lane](#lane), [/allow and /deny](#allow), [/protect](#protect), [/grant and /export for jails](#grant)
- Other languages: [/offer, /unoffer](#offer), [/interop](#interop)
- [Commands the application supplies](#commands-the-application-supplies)
- Small ones: [/whence](#whence), [/seams](#seams), [/loadcall](#loadcall)

Guide: [running other people's scripts](../../guides/tfscripting.md#running-other-peoples-scripts),
[debugging](../../guides/debugging.md).

## /version

```text
/version
```

The application, copyright and engine. `/ver` (from the library) gives the number alone.

```session
> /version
% gtfparser2 version 1.0.
% Copyright (C) 2026 Rick Bird.
% Engine: gtfparser2-1.0
```

## /ver

```text
/ver
```

Prints just the version number.

```session
> /ver
1.0
```

## /features

```text
/features [name]
```

Lists what the engine has (`+`) or has not (`-`). With a name the status is 1 or 0.

```session
> /features
+256colors -core +float +ftime +history -IPv6 +locale -MCCPv1 -MCCPv2 -process -SOCKS -ssl +subsecond +TZ
```

## /help

```text
/help [topic]
```

Passed to the application, which has the help text.

```session
> /help def
% HELP: not supported by this client
```

<a id="quit"></a><a id="suspend"></a><a id="reboot"></a><a id="core"></a>

## /quit, /suspend, /reboot, /core

```text
/quit
/suspend
/reboot [-y]
/core [text]
```

Ask the application to leave, suspend, restart or dump core. A script keeps running until the
application acts.

```session
> /quit
% QUIT: not supported by this client
```

<a id="sh"></a><a id="sys"></a>

## /sh, /sys

```text
/sh [-q] command
/sys command
```

Runs a shell command and prints its output; returns the exit status. `/sys` prefixes each line with
`!`. Needs an application with a shell, and the right to use it. Never build the command from game
text; [`shell_quote()`](functions-strings.md#shell_quote) protects a value you must pass.

```session
> /sh ls
% Executing command: ls
% SH: not supported by this client
```

<a id="squat"></a><a id="control"></a>

## /squat, /control

```text
/control
/squat
```

Remote control of the client. They, and the `control()` and `control_mine()` functions, need an
application that provides it; otherwise:

```session
> /control
% control: not supported by this client
```

<a id="calllua"></a><a id="loadlua"></a><a id="purgelua"></a><a id="python"></a><a id="python_call"></a><a id="python_load"></a><a id="python_kill"></a>

## /calllua, /loadlua, /purgelua, /python

```text
/loadlua file          /calllua function [args]     /purgelua
/python expression     /python_call module.function [args]
/python_load module    /python_kill
```

TinyFugue's Lua and Python commands. They work only if the application provides them; otherwise
each says `not supported by this client`. For Lua and JavaScript see also
[`/interop`](#interop) and [`/lua`](../gtflib/io.md#lua-and-js).

```session
> /python 1
% python: not supported by this client
```

## /script

```text
/script [list]
/script info|stop|resume|unload|reload|safe|budget name
```

Each loaded file is a script. `list` shows each with its rank, state, and how many macros,
triggers, timers and errors it has. `stop` and `resume` switch one off and on, `unload` removes it,
`reload` loads it again, `budget` limits what it may use. The name is the file's full path as shown
by `list`.

```session
> /script info nosuch
% SCRIPT: nosuch: not loaded
```

## /profile

```text
/profile [on | off | reset | report]
```

Measures where time goes. Turn it on, use your scripts, then ask for the report: calls, time,
statements, and for triggers how often they were tried and matched.

```tf
/def w = /test 1+1
```

```session
> /profile on
> /w
> /profile report
% kind       calls   total ms     own ms statements    tries  matches  name
% script         1      0.000      0.000          1        0        0  /scripts/example.tf
% macro          1      0.000      0.000          1        0        0  w
```

## Security

Every piece of script runs with a **rank**: `system`, `admin`, `user` or `untrusted`. What you type
and your own files are `user`. A lower rank cannot change or see what a higher one protected, and
may be refused the shell, files or the network. A downloaded script can also be loaded **jailed**
(`/load -jail`), where it gets only what you grant. The full rules are in
[security lanes](../../specification/core/security-lanes.md).

## /restrict

```text
/restrict [shell | file | world]
```

Gives up rights for the rest of the session; it can only be raised. `shell`: no shell commands.
`file`: also no files. `world`: also no new worlds or free connections.

```session
> /restrict
% restriction level: none
> /restrict file
> /log /scripts/x.log
% LOG: restricted
> /restrict none
% Restriction level can not be lowered.
```

## /lane

```text
/lane
/lane -r<rank> [-p'<glob>'] [-source=a,b] name
```

Lists the ranks, or defines one (needs authority).

```session
> /lane
% system rank 100
% admin rank 80
% user rank 20
% untrusted rank 0
```

<a id="allow"></a><a id="deny"></a>

## /allow, /deny

```text
/allow lane permission...
/deny lane permission...
```

Change what a rank may do. Only policy, `system` and `admin` can.

## /protect

```text
/protect -l level[:lane] [-core] [-lib name] [-export] [name...]
```

Sets what ranks below the one in the rule may do with a name, whether it is a macro or a variable.
`:lane` names the highest rank the rule applies to; without it, every rank below yours.

| Level | Lower ranks |
|---|---|
| `open` | may do anything (those below `user` still cannot replace a higher rank's name) |
| `hook` | may add their own definition for their own use, not change yours |
| `lock` | may use it, not change it |
| `private` | do not see it: it behaves as not defined |

`-core` means every built-in, `-lib name` everything in a library, and `-export name` lets lower
ranks call a macro with your rights. Lines marked `admin>` below run with an administrator's rights.

```session
admin> /def secret=/echo 42
admin> /protect -l private secret
> /secret
% secret: no such command or macro
> /list secret
admin> /def motto=/echo be kind
admin> /protect -l lock motto
> /motto
be kind
> /def motto=/echo be rude
% DEF: permission denied: motto is protected by admin (lock)
```

For variables, with what a private variable does and does not hide, see
[hiding and locking a variable](variables.md#hiding-and-locking-a-variable). Note the warning there
about `var_alias()`.

<a id="grant"></a><a id="export"></a>

## /grant, /export

```text
/grant [-d] [-w<world>] script permission...
/export name
```

`/grant` gives a right to a jailed script (`-d` takes it back). Inside a jail, `/export` makes a
name visible outside; typed by you, it marks a
[variable for shell commands](variables.md#export).

<a id="offer"></a><a id="unoffer"></a>

## /offer, /unoffer

```text
/offer name...
/unoffer name...
```

Lets Lua or JavaScript call a macro. Redefining the macro withdraws the offer.

```tf
/def add = /return {1} + {2}
```

```session
> /offer add
> /unoffer add
```

## /interop

```text
/interop [-v<var>] language code
```

Runs code in another language the application has registered; `-v` stores the result. The library's
`/lua` and `/js` are shorter forms.

```session
> /interop lua return 1
% INTEROP: no interpreter for lua
```

## Commands the application supplies

`/calllua`, `/loadlua`, `/purgelua`, `/python`, `/python_call`, `/python_load`, `/python_kill`,
`/control` and `/squat` only do something when the application provides them.

```session
> /python 1+1
% python: not supported by this client
```

## /whence

```text
/whence name
```

Says where a macro was defined.

```tf
/def q = /:
```

```session
> /whence q
% macro q: /scripts/example.tf:1
```

## /seams

```text
/seams
```

Lists what the application connects to the engine (screen, network, files, shell and so on) and
which parts are missing. It explains most `not supported by this client` messages.

## /loadcall

```text
/loadcall file
```

Used by the library's [load-on-first-use](../gtflib/autoload.md) stand-ins. You do not need it.

## See also

[Files](files.md), [`/loaded`](files.md#loaded), [`/beep`](output.md#beep).

## Further reading

- [watch what runs](../../guides/tips-and-tricks.md#watch-what-runs)
- [when something is silent](../../guides/tips-and-tricks.md#when-something-is-silent)
