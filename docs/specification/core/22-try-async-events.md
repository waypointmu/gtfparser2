# Script forms: /try, /await, events, /foreach

The rules are in `additions.md` (PROP), `21-async.md` (ASYNC) and the data spec (DATA-55). This page is
the reference for what a script writes, and for the application's side.

None of these names takes over from a script: a macro of the same name wins, also one defined after the body
that uses the word was compiled. `/@name` forces the built-in form.

## /try

    /try %;
      ... %;
    /catch e %;
      /echo $[map_get(e,'kind')]: $[map_get(e,'message')] %;
    /endtry

- A block only where the text has the matching `/endtry`. `/catch [name]` is optional.
- `name` is local and holds a map `message`, `kind` (`throw`, `expression`, `unknown`, `permission`, `load`: a file `/load` or `/require` could
  not open; the way to try one silently; `file`: `file_lines()` or `dir_list()` failed; outside a block they warn and
  give the empty value), `file`, `line`.
- `/throw text` raises an error. Outside any block it is reported and abandons the macro.
- Without `/catch` the error is not shown; it goes to the script log.
- A failing status is not an error. Stop and budget aborts are not caught. An error inside a trigger, hook or
  event handler is not caught by the code that caused the event.
- An error that only prints (a refusal, a bad expression, an unknown command) enters `/catch` before the next
  statement; one that abandons enters it at once.

## Waiting

    /await [-t<seconds>] [-d] [name :=] expression
    /async [-t<seconds>] [-d] macro expression

`expression` gives an operation handle (`op:<n>`). `name` receives the map `ok`, `reason`, `result`; `%?` is `ok`.
`reason` is empty, `timeout`, `cancelled`, `disconnected`, `refused` or `error`. `-d` cancels on disconnect.
`/async` runs `macro` later with `%1` = `ok` and `event_data()` = that map.

| Operation | Result | Capability |
|---|---|---|
| `op_sleep(seconds)` | empty | `timer` |
| `op_capture(commands[,options])` | list of lines | `send`, `lines` |
| `op_http(url[,options])` | map `status`, `headers`, `body` | `net:<host>` |
| `op_call([lang,] "module#name", args...)` | what the export returns | `script.<lang>`, `call:<pkg>/<name>` |
| `op_eval(lang, code)` | what the code returns | `script.<lang>` |

`op_cancel(handle)` returns 1 if it ended a pending operation. Shorthands: `capture(commands, macro[,options])`,
`export_call_async(target, macro, args...)`. A JSON result arrives as real lists and maps. A failed call or eval
has the error's text as its result. Sleeps have no time limit; the other operations have 30 seconds.

A waiting script keeps its locals, parameters, captures, loops, `/try` blocks, world and authority. It is in the
task list, and `/kill <number>` stops it. A repeating process does not start its next run while one waits.
`await: cannot wait here` (catchable) is reported in a macro called as a function, `$(...)`, a `%|` pipe, a
comparator, a gagging trigger or after `substitute()`, and in code a host runs synchronously.

## Events

    /on [def options] name [pattern] = body
    /emit [-w<world>] name [data]
    emit(name[, data])            returns the number of handlers run

`/on` is `/def -h'user:name [pattern]'`, so `/list`, `/undef`, `/purge` and priorities apply. Every matching
handler runs, highest priority first, newest first among equals. In a handler `%*` is the data's text,
`event_data()` the value, `event_lane()` and `event_source()` who emitted it. Events nest at most 8 deep. A lock
(`/protect`) on `user:name` keeps lower lanes from emitting `name`. A jailed script's events reach only its own
handlers.

## /foreach

    /foreach x in expression %; ... %; /done
    /foreach key,value in expression %; ... %; /done

Lists, sets and queues give elements; maps and pattern sets key and value; tables key and record. The loop goes
over the value as it was when it started. `/break` works. It is a block only where the text has this shape and a
`/done` of its own.

## The application

| Engine | Use |
|---|---|
| `Submit(Work{Emit: &Emission{Name, World, Data}})`, `Emit(name, world, json, source)`, `EmitData(name, world, data, source)` | raise an event; only a submitted one can `/await` |
| `Listen(name, fn)` | hear emitted events (`""` for all); `FromHost` marks the application's own |
| `InteropContext.Emit(name, data)` | a Lua or JS runtime raises an event, with its own authority only |
| `Operator` (`StartOp`, `CancelOp`), `CompleteOp(id, reason, json)`, `CompleteOpData(id, reason, data)` | perform `capture` and `http` |
| `ScriptLogger` | errors that are not shown on screen |
| `NextDue`, `Submit(Work{Due: true})` | resume what is ready |
| `Tasks`, `Stop`, `StopAll` | waiting scripts have kind `TaskWait` |
| `OnVarChange`, `WatchVar`, `WatchAllVars`, `PollVars` | variable changes, found when polled |
| `SetReadOnly(name)` | scripts read it; the application sets it with `SetVar` |

`Interp.CancelSource(file)` and `Interp.WorldRemoved(world)` are for a host that unloads files or removes worlds
itself.
