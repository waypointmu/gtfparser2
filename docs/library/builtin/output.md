# Output, sending, history and logs

Putting text on your screen, sending text to the game, looking back and logging. All built in.

- [/echo](#echo), [/prompt](#prompt), [/beep](#beep)
- [/send](#send)
- [/recall](#recall), [/recordline](#recordline), [/histsize](#histsize)
- [/log](#log)
- [/limit, /relimit, /unlimit](#limit), [/color_on, /color_off](#color_on)
- [`/substitute`](triggers.md#substitute) rewrites a line in a trigger
- From the library: [`/paste`, `/cat`, markers](../gtflib/io.md), [`/relog`](../gtflib/history.md)

## /echo

```text
/echo [-a<attrs>] [-p] [-o | -e | -A | -r] [-w[<world>]] [--] text
```

Prints `text` on your screen. Nothing is sent.

| Option | Meaning |
|---|---|
| `-a<attrs>` | style, such as `-aB` or `-aCred` ([attributes](triggers.md#attributes)) |
| `-p` | read `@{...}` codes in the text |
| `-o`, `-e`, `-A`, `-r` | as output (default), error, alert, raw |
| `-w<world>` | on that world's screen |
| `--` | the text starts here, even if it begins with `-` |

In `-p` codes, `@{B}` starts bold, `@{n}` goes back to normal, `@{Cred}` colours, `@@` is a plain
`@`.

```tf
/def demo = /echo -p @{B}bold@{n} and plain%; /echo -- -x%; /_echo -p is shown as typed
```

```session
> /demo
bold and plain
-x
-p is shown as typed
```

`/_echo` (from the library) prints everything without reading options; use it for text you did not
write.

## /prompt

```text
/prompt [-a<attr>] [-p] text
```

Sets the current world's prompt. What it looks like depends on the application.

## /beep

```text
/beep [n | on | off]
```

Rings the bell `n` times (default 3). `off` silences it.

```session
> /beep
% BEEP: not supported by this client
```

That message appears when the application has no bell.

## /send

```text
/send [-n] [-h] [-W] [-T<type>] [-w[<world>]] [--] text
```

Sends one line to the game. Same as typing it, except that nothing reads it on the way: no aliases,
no `/` commands.

| Option | Meaning |
|---|---|
| `-w<world>` | that world |
| `-W` | every open connection |
| `-T<type>` | every open connection whose world type matches |
| `-h` | let [`SEND` hooks](hooks.md) see it |
| `-n` | no end of line |

```tf
/def -h'SEND say *' polite = /send %* please
/def demo = /send say hi%; /send -h say hi
```

```session
> /demo
>> say hi
>> say hi please
```

In a macro body, a line without `/` is sent too, and there `SEND` hooks do see it.

## /recall

```text
/recall [-w<world> | -i | -l | -g] [-t<format>] [-v] [-q] [-e] [-a<attrs>] [-f<attrs>]
        [-m<style>] [-A<n>] [-B<n>] [-C<n>] [#]range [pattern]
```

Shows earlier lines. With no source option: the current world.

| Option | Meaning |
|---|---|
| `-i` | what you typed |
| `-l` | your client's own messages |
| `-g` | everything |
| `-t` | with the time |
| `-v` | lines that do **not** match |
| `-A`, `-B`, `-C` | also lines after, before, around |
| `-q` | without the start and end banners |

The range is `n` (the last n lines), `/n` (the last n that match), `x-y`, `x-` or `-y`. A `#` before
it numbers the lines.

```tf
/def demo = /echo one%; /echo two%; /echo three%; /recall -l /1 t*
```

```session
> /demo
one
two
three
================ Recall start ================
three
================= Recall end =================
> /recall -i 2
================ Recall start ================
/demo
/recall -i 2
================= Recall end =================
```

## /recordline

```text
/recordline [-w<world> | -i | -l | -g] [-t<time>] [-a<attrs>] [-p] text
```

Adds a line to history without showing it (default: global history).

```session
> /recordline -l saved for later
> /recall -l -q 1
saved for later
```

## /histsize

```text
/histsize [-l | -i | -g | -w<world>] [size]
```

Shows or sets how many lines a history keeps.

```session
> /histsize -l 50
% local history capacity changed to 50 lines.
```

## /log

```text
/log [-w<world> | -l | -g | -i] [file | ON | OFF]
```

Appends lines to a file as they appear. With a selector or `ON` and no file, the file is the library's
`LOGFILE` (`tiny.log`). `/log` alone lists open logs; `/log OFF` closes them.

```session
> /log
% Logging disabled.
> /log /scripts/game.log
% Logging to file /scripts/game.log
<< Ann waves.
Ann waves.
> /log
% Logging global output to /scripts/game.log
> /log OFF
```

Each line is prefixed by `%log_prefix` (the time). Logs can contain whatever the game showed you.

<a id="limit"></a><a id="relimit"></a><a id="unlimit"></a>

## /limit, /relimit, /unlimit

```text
/limit [-a] [-v] [-m<style>] [pattern]
/relimit
/unlimit
```

Show only matching lines on the current screen (`-a` only styled lines, `-v` the others). `/relimit`
applies the last filter again, `/unlimit` removes it. `/limit` alone returns 1 if one is active.
Needs an application that can filter its screen.

```session
> /limit *gold*
% LIMIT: not supported by this client
```

<a id="color_on"></a><a id="color_off"></a>

## /color_on, /color_off

```text
/color_on
/color_off
```

The engine provides variables holding terminal colour codes: `start_color_red`,
`start_color_bgblue`, `start_color_brightwhite`, `end_color`, the colour cube
`start_color_rgb<r><g><b>` (digits 0 to 5) and, with 256 colours, `start_color_gray0` to `gray23`.
`/color_off` removes them, `/color_on` restores them. To colour text on your screen, use
[attributes](triggers.md#attributes) instead. Where the application cannot redraw, these two
commands say so.

```session
> /eval /echo $[strlen(start_color_red)]
5
```

## See also

[Screen and status line](screen.md), [guide: changing the
line](../../guides/tfscripting.md#changing-the-line).
