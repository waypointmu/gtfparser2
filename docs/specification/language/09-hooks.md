# 09. Hooks

A hook is a macro run on an engine or client event: `/def -h"EVENT[|EVENT...] [pattern]" name = body`,
or `/hook EVENT pattern = body`.

**HK-1** `%*` is the event's argument string, `%1`… its words. The optional pattern is matched against
the whole string (style rules of chapter 07).
`-h'BGTEXT w*'`: `/trigger -hBGTEXT w1` => `%* %1` are `w1 w1`; `x1` does not match.

**HK-2** Event names ignore case; several may be joined with `|`. Unknown:
`invalid hook event "MYEVENT"` [literal].

**HK-3** Selection follows triggers (LTRG-2, LTRG-3): `a(-p2 -F)`, `b(-p1)`, `c(-p0 -F)` on one event
=> a, b only.

**HK-4** `/trigger -h<event> text` runs the hooks by hand. `tf` also printed `text` itself
first, even for events with no message of their own, and even with `%hook` off.
The text is not printed for BAMF, CONFAIL, CONNECT, DISCONNECT, ICONFAIL, PENDING, PROXY and WORLD,
and an empty text prints no line (a deliberate difference). `%?` is the number of non-quiet hooks that
ran, 0 with `%hook` off. (With `tf`'s library loaded it is one more for BGTEXT and WORLD: the
library has its own hooks on them, as gtflib's `world-q.tf` does.)

**HK-5** `/hook` prints `% Hooks enabled` / `% Hooks disabled` [literal]; `/hook off|on` sets
`%hook`. With `%hook` off no hook body runs.

**HK-6** Events with a default message show it whether or not a hook exists; a matching hook with
`-ag` suppresses it.
With `-ag -hLOADFAIL b = /echo quiet` and a second, non-gag LOADFAIL hook of equal priority (neither
`-F`), a failing load printed only `quiet`: no message, and by HK-3 only one body ran. The pick is
random, so the second hook could have run instead; whether the message is then still suppressed is
.

**HK-7** NOMACRO (argument: the name): the hook runs after the message
`name: no such command or macro`. The argument was the name only, not the rest of the line.

**HK-8** REDEF (`macro name`), CONFLICT (`name`), SHADOW (variable name), LOADFAIL (`file reason`)
fire on the corresponding diagnostics. `-hSHADOW` on `/let q=2` over a global q => `q`; `-hLOADFAIL`
`%1` => the file name.

**HK-9** SEND (argument: the line): fires before a body's text line is sent; if a non-quiet hook
runs, the line is not sent. A `-q` hook runs and the line is still sent.
With `-hSEND h = /echo hooked [%*]`, `/t` sending `hello` prints `hooked [hello]`; the server gets
nothing.

**HK-10** `send()` and `/send` do not offer the line to SEND hooks. With the hook above, both sent
their text without running it.

**HK-11** Connection events: CONNECT (world), DISCONNECT (world), with messages
`% Connected to w.` and `% Connection to w closed by foreign host.` [literal].
Before connecting `tf` printed `% Trying to connect to w: host port.` (PENDING).

**HK-12** The full event list, arguments and which client fires each are in the core and seam specs.


**HK-13** Too many hook runs in a short time set `%hook` off (limit `%max_hook`).
`tf` then repeats the message for every later `/trigger -h` in the period; here it is reported once
(a deliberate difference).
