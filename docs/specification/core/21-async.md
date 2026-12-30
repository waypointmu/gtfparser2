# Asynchronous operations

IDs `ASYNC-*`. Additive: no existing script waits, so none changes
meaning; a user macro named `await`, `async` or `op_*` wins (PROP-00). Host side:
`../host-contract.md`. Nothing here exists in `tf`.

## Model

| ID | Rule | Test |
|---|---|---|
| ASYNC-01 | Cooperative: exactly one script runs at a time. A script gives way only at `/await` (and by ending). Code without `/await` is never interrupted by another script. | two macros appending without `/await` never interleave |
| ASYNC-02 | An **operation** is started by a function and returns a handle `op:<n>` at once: `op_sleep(seconds)`, `op_capture(commands[,options])`, `op_http(url[,options])`, `op_call("module#name",args...)` (Lua or JS export). It runs whether or not anyone waits. | `op_sleep(1)` -> `op:1` |
| ASYNC-03 | Every operation ends exactly once with a result map `{ok, reason, result}`. `reason` is "" on success, else `timeout cancelled disconnected refused error`. | sleep -> `ok` 1 |
| ASYNC-04 | Operation results: sleep: ""; capture: list of lines (not shown, not triggering); http: `{status, headers, body}`, `ok` 1 for any response; call: the export's JSON result. | |
| ASYNC-05 | Default time limit: capture, http, call 30 s; sleep none. A host sets the maximum. A late result is discarded. | export that never returns -> `reason` `timeout` |

## /await and /async

| ID | Rule | Test |
|---|---|---|
| ASYNC-10 | `/await [-t<seconds>] [name :=] expression`: the expression gives a handle. The script is suspended until the operation ends; then `name` (local by the usual `:=` rules) gets the result map and `%?` gets `ok`. A failed operation does not abort the script. | `/await r := op_sleep(1)`, `/echo %?` -> `1`, one second later |
| ASYNC-11 | A handle already finished does not suspend. A handle can be awaited once or given one callback; a second use is an error. | |
| ASYNC-12 | `/async [-t<seconds>] macro expression` returns at once; when the operation ends, `macro` runs as new work with `event_data()` = the result and `%1` = `ok`. Never synchronously, even if already finished. | caller's next statement runs before the callback |
| ASYNC-17 | `/async -o macro expression`: the callbacks of the `-o` waits with the same macro and world run in the order they were started; a later answer is held until the earlier ones have ended or were cancelled. | three translations answered last first are sent first to last |
| ASYNC-13 | `capture(commands, macro[,options])` (PROP-43) and `export_call_async(target, macro, args...)` (PROP-51) are shorthands for `/async` of `op_capture` and `op_call`. `/ondone` keeps its own targets (processes, connects, streams). | |
| ASYNC-14 | `-t` shortens or sets the time limit; expiry ends the operation with `timeout` and the script continues. | `/await -t1 r := op_sleep(5)` -> `ok` 0 |
| ASYNC-15 | `/await` may be inside `/if`, `/while`, `/foreach`, `/try` and nested macro calls made as commands; the whole call chain waits. | loop with `/await op_sleep(1)` runs once a second |
| ASYNC-16 | An operation nobody awaits or gives a callback to is discarded when it ends; a failure is logged. | |

## What may change while waiting

| ID | Rule | Test |
|---|---|---|
| ASYNC-20 | Kept and private: locals, parameters, `%*`, captures `%P*`, loop state, `%?` (until `/await` sets it), and the world the script was running for. | captures unchanged after a trigger on another line ran |
| ASYNC-21 | May change: globals and specials, macros (names are looked up when called), worlds and connections, the foreground world, the input line, the screen. Re-check after `/await`. | another script sets `v` -> new value seen |
| ASYNC-22 | A body already running continues with its original text even if the macro is redefined or undefined while waiting. | |
| ASYNC-23 | The received line is gone: after the first wait it has been shown, `substitute()` warns it is outside a trigger and returns 0. Lines of later triggers on it did not wait for this script. | |
| ASYNC-24 | A repeating process does not start its next run while the previous one is waiting. A trigger or hook may fire again meanwhile; instances are independent. | `/repeat -1 3` with a 2 s sleep does not overlap |

## Cancellation

A cancelled script does not resume: it unwinds silently and its callbacks do not run. A timeout or a
failed operation is not cancellation: the script resumes with `ok` 0.

| ID | Cause | Effect |
|---|---|---|
| ASYNC-25 | stop from the user (`/kill` of its task, debugger stop, stop all) | cancel; operation aborted |
| ASYNC-26 | unload of the file or package that started it; removal of its jail | cancel; callbacks removed |
| ASYNC-27 | removal of its world | cancel |
| ASYNC-28 | disconnect of its world | captures end with `disconnected` and the script resumes; other operations continue; `-d` on `/await` or `/async` cancels on disconnect instead |

`op_cancel(handle)` returns 1 if it ended a pending operation; a waiter resumes with `cancelled`.
Test for the table: each cause with a pending `op_sleep`; nothing runs afterwards.

## Where waiting is impossible

| ID | Rule | Test |
|---|---|---|
| ASYNC-30 | `/await` aborts with `await: cannot wait here` (catchable) in: a macro called as a function (inside an expression or `$(...)`, `%|` pipes), a sort comparator, a nested call from Lua, JavaScript or a Go host method, a synchronous host call, and `/quit`-time or unload hooks. | `$(waiter)` -> the error |
| ASYNC-31 | It also aborts in a trigger whose definition gags the line, or once the current run has called `substitute()`, because the line is held for that decision. Use `/async` there. | `/def -ag -t"x" t=/await op_sleep(1)` -> error |
| ASYNC-32 | `/async` and starting operations work everywhere. | |

## Lanes, jails, limits

| ID | Rule | Test |
|---|---|---|
| ASYNC-40 | A continuation and a callback keep the lane, jail, grants and origin they had (LANE-81). Waiting never raises authority. A grant revoked meanwhile applies on resume. | revoke `send` during a sleep; `/send` after it is refused |
| ASYNC-41 | Capabilities are checked when the operation starts: sleep `timer`; capture `send` and `lines`; http `net:<host>` (also after redirects); call `script.lua`/`script.js` and `call:<pkg>/<name>`. Refusal gives a finished handle with `refused`. | jail without `net` -> `reason` `refused` |
| ASYNC-42 | Results are data, never read as script (LANE-05). | body `%;/sh x` echoed literally |
| ASYNC-43 | Limits per lane and jail: pending operations and waiting scripts (default 64 each), http body 5 MiB, capture 10,000 lines. Over: the operation fails with `error`. Statements count across waits; waiting time does not count as running time. | 65th pending sleep -> `ok` 0 |
| ASYNC-44 | Nothing pending survives a restart. | |

## Tasks and debugger

| ID | Rule | Test |
|---|---|---|
| ASYNC-50 | A waiting script is in the task list with state `waiting`, its operation, source position and lane; `/script list` counts it; `/ps` output is unchanged. | |
| ASYNC-51 | The debugger shows a waiting script's frames and locals. Step over or next at `/await` stops on the following statement after resume; stepping does not follow other scripts that run meanwhile. Breakpoints hit in callbacks. | |
| ASYNC-52 | While frozen, completions are held, time limits stop counting, and nothing resumes until resume. Stop cancels. | pause 60 s during `-t5` -> no timeout |

## Seam

A host drives this with `Submit`, `Pump`, `NextDue` and `CompleteOp`. A waiting run is not a
suspended run: other runs proceed. The host performs `op_http`, `op_call` and `op_capture` through the `Operations`
seam (`../host-contract.md`).
