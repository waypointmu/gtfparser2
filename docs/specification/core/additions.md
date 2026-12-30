# Additions beyond `tf`

Language features that TinyFugue does not have. IDs `PROP-*`.

## Additivity (all additions)

| ID | Rule | Test |
|---|---|---|
| PROP-00 | Existing scripts keep their meaning. A new command or function name never wins over a user macro of that name, and raises no `CONFLICT`; `/@name` reaches a new built-in command. | `/def list_len=/result 9`, `list_len(x)` -> 9 |
| PROP-01 | No new punctuation or literal syntax in substitution or expressions. New behaviour appears only through new names, option letters that are errors today, or block forms needing their own closing word. | a script using `[` or `{` literally is unchanged |

## Lists and maps

Lists and maps are specified in `20-data-structures.md` (`DATA-*`).

Asynchronous operations and `/await`: `21-async.md` (`ASYNC-*`). PROP-43 and PROP-51 are its
callback forms.

## /try

`/try %; ... %; /catch [var] %; ... %; /endtry`

| ID | Rule | Test |
|---|---|---|
| PROP-20 | A block only when the body has the matching `/endtry`; otherwise `/try` is an ordinary command name. | a macro `try` without `/endtry` behaves as before |
| PROP-21 | Catches expression errors, unknown command or function, permission or restriction refusal, `/throw text`. `var` (local) is a map `{message, kind, file, line}`. A failing status (0) is not an error. | `/try %; /throw boom %; /catch e %; /echo %{e} %; /endtry` -> a map containing `boom` |
| PROP-22 | Not catchable: stop request, budget aborts. | stop inside `/try` stops |
| PROP-23 | Without `/catch`, errors are suppressed on screen but logged. | |

## Events with data

| ID | Rule | Test |
|---|---|---|
| PROP-30 | `/on [def options] name [pattern] = body` handles an event; `/emit [-w<world>] name [data]` and `emit(name[,data])` raise it with any value. `/on` is shorthand for `/def [def options] -h'user:name [pattern]'`, which `/def` and `/hook` accept too. A user's own macro named `on` or `emit` wins (PROP-00). | emit -> handler runs once |
| PROP-31 | `%*` is the text form; `event_data()` the value; `event_lane()` and `event_source()` say who emitted it. All matching handlers run in priority order (no random pick); errors are isolated. | two equal handlers -> both run |
| PROP-32 | Returns the number of handlers run; recursion limit 8. | self-emitting handler stops |
| PROP-33 | Data only: a higher handler runs at its own lane and treats data as untrusted. `/protect` may restrict who can emit a name. Jailed events stay in the jail unless exported. | low-lane emit of a locked name -> refused |
| PROP-34 | Public names are shared with Lua and JS events; package-private channels stay private. | Lua emit reaches the TF handler |

## Completion callbacks

| ID | Rule | Test |
|---|---|---|
| PROP-40 | `/ondone -p<pid>|-c<world>|-h<handle> = body`: process ends or is killed; that connect attempt succeeds or fails; stream closes. Runs once, then removed. | register on a 2-run repeat -> runs after the second |
| PROP-41 | `event_data()` gives `{ok, reason, result}`; runs with the registrant's lane, jail, grants. Unload removes pending callbacks. | killed process -> `ok` 0 |
| PROP-42 | Registering for something already finished runs on the next turn, never synchronously. | |
| PROP-43 | `capture(commands, macro[, options])`: send commands, collect output between markers without showing or triggering it, call macro with `{ok, lines, reason}`. Needs `send` and `lines`. Mirrors Lua/JS session capture. | captured lines fire no triggers |

## Calls into Lua and JS exports

| ID | Rule | Test |
|---|---|---|
| PROP-50 | `export_call("module#name", args...)` calls a named export of a running Lua or JS module; arguments and result are JSON data. | export returning `{a:1}` -> `map_get(r,"a")` = 1 |
| PROP-51 | An export that waits needs `export_call_async(target, macro, args...)` (result as PROP-41); the synchronous form then errors. | |
| PROP-52 | Needs `script.lua` or `script.js`, and `call:<pkg>/<name>` across packages; lane, jail and grants are carried (LANE-80). Errors are catchable. | denied -> refusal |
| PROP-53 | `export_exists(target)` returns 1/0 without calling. | unknown -> 0 |
| PROP-54 | A TF macro is callable from Lua or JS as an export only after `/offer name` (native maps and lists both ways). `/calllua` and `calllua()` keep their meaning. | un-offered macro -> error |

## Per-module storage

| ID | Rule | Test |
|---|---|---|
| PROP-60 | `store_get(key[,default])`, `store_set(key,value)`, `store_delete(key)`, `store_keys([prefix])`: persistent JSON values. Capability `store`. | set, restart, get -> same |
| PROP-61 | Scope: the module (library or package id, else the script file) and the current world; `store_set(key,value,"global")` for all worlds (not in a jail). | two modules, same key, independent |
| PROP-62 | A package's TF, Lua and JS see the same key/value store Lua and JS packages already have. Browser `localStorage` entries are not listed. No SQL (none in the browser). | Lua sets, TF reads |
| PROP-63 | Only the module itself or a higher lane reads it. Quota 5 MiB per module by default; over quota fails and keeps the old value. | another module's key -> "" |

## Primitives for script libraries

| ID | Rule | Test |
|---|---|---|
| PROP-70 | `macro_query(filter)` returns a list of maps; filter keys name, trigger, hook, bind, attrs, invisible, world, lane, source; `macro_delete(ids)`. No escaped patterns needed. Each map also has `id`, `priority` and `line` (the `/def` command that makes the macro, as `/list` writes it). A filter with `id`, `name` or `trigger` is answered from an index, without looking at every macro. | a name containing `*` matched literally |
| PROP-74 | `bind_unbound(keys, command)` is `/def -i -b'keys' = command` if no binding the caller can see is for the same input, begins it or is begun by it, and the caller may bind: 1 if bound, else 0 with no message. The library binds its default keys with it. | a sequence that begins an existing binding: 0, nothing shown |
| PROP-76 | `bind_keynames(level[, names])`: a key with no binding that is a named key runs a `key_<name>` macro that exists. `level` 0 off, 1 all, 2 function and paging keys only; `names` are left to their bindings. Needs `bind`. | `/def key_f5=/:`, F5 runs it |
| PROP-71 | `var_exists(name)` 1/0 without printing. | `/set a=` then 1 |
| PROP-72 | `names(kind[,prefix])` for `macro variable world socket inputword command function`. | |
| PROP-73 | `dir_list(path)` through the host file layer (`fs:read`). A directory's name ends in `/`; an application's file system (`ListFS`) returns names that way. | works with no shell |
| PROP-74 | True-colour names `Cr,g,b` and `Cbg#rrggbb` wherever colours are accepted. | |
| PROP-75 | `caller_lane()`, `typed()`, `test_mode()`. | typed line `typed()` = 1; in a trigger 0 |
