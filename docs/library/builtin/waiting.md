# Waiting for things: /await and /async

A script can stop in the middle, wait for a delay, a reply or a web request, and carry on, without
freezing anything else. Built in; TinyFugue does not have it.

- [/await](#await), [/async](#async)
- [Operations](#operations), [/capture](#capture)

Guide: [waiting](../../guides/tfscripting.md#waiting),
[while you wait, things change](../../guides/tfscripting.md#while-you-wait-things-change).

## /await

```text
/await [-t<seconds>] [-d] [name :=] operation
```

Waits until the operation ends. `name` receives a map: `ok` (1 or 0), `reason` (empty, `timeout`,
`cancelled`, `disconnected`, `refused` or `error`) and `result`. `%?` is `ok`. `-t` sets a time limit,
`-d` cancels if the world disconnects.

```tf
/def bake = \
    /echo in the oven%; \
    /await op_sleep(60)%; \
    /echo ready
```

```session
> /bake
in the oven
~ 61s
ready
```

```tf
/def late = /await -t1 r := op_sleep(5)%; /echo $[map_get(r, "ok")] $[map_get(r, "reason")]
```

```session
> /late
~ 2s
0 timeout
```

Locals, arguments and captures are kept while waiting. Globals, the current world and the screen may
have changed, so look again. `/await` is refused (`cannot wait here`) inside a function call,
`$(...)`, a pipe, and a trigger that gags or rewrites its line; use [`/async`](#async) there.

## /async

```text
/async [-t<seconds>] [-d] [-o] macro operation
```

Starts the operation and returns at once. When it ends, `macro` runs with `%1` = `ok` and
[`event_data()`](functions-script.md#event_data) = the result map. `-o` keeps the answers in the
order the requests were made.

```tf
/def report = /echo finished, ok=%1
/def go = /async report op_sleep(5)%; /echo waiting
```

```session
> /go
waiting
~ 6s
finished, ok=1
```

## Operations

| Function | Waits for | Result |
|---|---|---|
| [`op_sleep(seconds)`](functions-script.md#op_sleep) | time | empty |
| [`op_capture(commands[, options])`](functions-script.md#op_capture) | the game's reply to commands | list of lines |
| [`op_http(url[, options])`](functions-script.md#op_http) | a web request | map `status`, `headers`, `body` |
| [`op_call([lang,] "module#name", args...)`](functions-script.md#op_call) | a Lua or JavaScript function | its return value |
| [`op_eval(lang, code)`](functions-script.md#op_eval) | Lua or JavaScript code | its value |

All but `op_sleep` need the application's help and stop after 30 seconds by default.
[`op_cancel(handle)`](functions-script.md#op_cancel) ends one.

## /capture

```text
capture(commands, macro[, options])
```

Sends commands, collects the reply without showing it or letting triggers see it, then runs `macro`
with the result as in [`/async`](#async). It needs an application that supports capturing.

```tf
/def got = /echo ok=%1 $[map_get(event_data(), "reason")]
/def ask = /test capture("who", "got")
```

```session
> /ask
~ 1s
ok=0 error
```

(This example runs where the application cannot capture, so the operation fails.)

## See also

[Processes](processes.md), [try and catch](control.md#try), [events](hooks.md#on).
