# Sending, pasting and small commands (`io.tf`)

**Loaded at start.**

- [/_echo](#_echo), [/time](#time), [/rand](#rand), [/runtime](#runtime), [vercmp](#vercmp)
- [/cd and /pwd](#cd), [/man and /bg](#man), [/grab](#grab)
- [/paste](#paste), [/cat](#cat), [/psh](#psh)
- [/kecho, /mecho, /qecho](#kecho)
- [Output markers: /pfxon, /pfxoff, /pfcmd, /pcmd, /pfxgen](#pfxon)
- [lua and js](#lua-and-js)

`/echo`, `/send`, `/prompt` and `/substitute` themselves are [built in](../builtin/output.md).

## /_echo

```text
/_echo text
```

Prints the text exactly, reading no options.

```session
> /_echo -p @{B} stays as typed
-p @{B} stays as typed
```

## /time

```text
/time [format]
```

Prints the time (default `%time_format`) using
[`ftime` codes](../builtin/functions-files.md#ftime).

```session
> /set TZ=UTC
> /time %Y-%m-%d %H:%M
2030-01-01 12:00
```

## /rand

```text
/rand [a [b]]
```

Prints a random number, one below `a`, or one from `a` to `b`.

```session
> /rand 5 5
5
> /rand 1 2 3
% rand: too many arguments
```

## /runtime

```text
/runtime command
```

Runs a command and reports how long it took, as `real=<seconds> cpu=<seconds>`.

## vercmp

```text
vercmp(a, b)
```

Compares version strings `major.minor level revision`, where level is `alpha`, `beta`, `gamma` or
`stable`; the dotted form `1.2.3` works too. Negative, 0 or positive. `/ver` prints the version.

```session
> /eval /echo -- $[vercmp("5.0 beta 7", "5.0 beta 8")]
-1
> /eval /echo $[vercmp("1.2.3", "1.2.3")]
0
```

<a id="cd"></a><a id="pwd"></a>

## /cd, /pwd

```text
/cd [directory]
/pwd
```

Change directory (to your home if none is given), and print it. See
[`/lcd`](../builtin/files.md#lcd).

```session
> /pwd
/scripts
```

<a id="man"></a><a id="bg"></a>

## /man, /bg

```text
/man [topic]
/bg
```

`/man` is [`/help`](../builtin/system.md#help). `/bg` is `/fg -n`: put no world in front.

## /grab

```text
/grab text
```

Replaces the input line with `text`. Needs an input line.

## /paste

```text
/paste [-w<world>] [-n] [-s] [-p] [-t] [-x] [-q] [-h] [-e<end>] [-a<abort>] [prefix]
```

Sends each following typed line with a prefix (default `%paste_prefix`, else `:|`) until you type
`.` or `/endpaste`; `/abort` stops.

| Option | Meaning |
|---|---|
| `-n` | no prefix |
| `-s` | keep trailing spaces |
| `-p` | join lines into paragraphs |
| `-t` | rejoin text that was wrapped with indents |
| `-x` | run each line as a command |
| `-q` | no banner |
| `-h` | let `SEND` hooks see each line |
| `-e`, `-a` | other end and abort words |

It reads from the keyboard, so it works only when you type it in a client that supports it.

## /cat

```text
/cat [%]
```

Collects typed lines until `.` and then runs them as one command line; with `%`, each as its own
command. Keyboard only, like [`/paste`](#paste).

## /psh

```text
/psh command
```

Like [`/quote`](../builtin/processes.md#quote) with `!`: send the output of a shell command. Needs a
shell.

<a id="kecho"></a><a id="mecho"></a><a id="qecho"></a>

## /kecho, /mecho, /qecho

```text
/kecho [on | off | prefix]
/mecho [on | off | all | prefix]
/qecho [on | off | prefix]
```

Show typed lines, macros as they run, and lines `/quote` produces. Other text sets the prefix and
turns it on. See [debugging](../../guides/debugging.md).

While `mecho` is on, each command is shown before it runs, including some of the library's own:

```text
> /mecho on
> /hi
+ USER: /hi
++ /hi: /echo hi
hi
```

<a id="pfxon"></a><a id="pfxoff"></a><a id="pfcmd"></a><a id="pcmd"></a><a id="pfxgen"></a>

## /pfxon, /pfxoff, /pfcmd, /pcmd, /pfxgen

```text
/pfxon [[-w]world]
/pfxoff [[-w]world]
/pfcmd command world
/pcmd [-w<world>] command ...
/pfxgen
```

For scripts that need to find a command's reply. `%outputprefix` and `%outputsuffix` hold two
markers; `/pfcmd` and `/pcmd` ask the game (`OUTPUTPREFIX`) to put them around the reply, send the
command, then make new markers. Set your triggers on the markers first. `/require pcmd.tf` is
accepted and only loads this file.

<a id="lua"></a><a id="js"></a><a id="lua-and-js"></a>

## lua and js

```text
lua(code)    /lua code
js(code)     /js code
```

Run Lua or JavaScript. `lua()` and `js()` are macros of this file; `/lua` and `/js` run them.
They work only if the application has the language. An application that has its own `/lua` or `/js`
command gets that one instead.

```session
> /lua return 1
% lua: interop: no interpreter for lua
```

## Further reading

- [substitution](../../guides/tfscripting.md#substitution)
- [watch what runs](../../guides/tips-and-tricks.md#watch-what-runs)
