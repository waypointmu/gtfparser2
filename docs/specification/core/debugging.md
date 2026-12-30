# Debugging, execution control, profiling, script control

IDs `DBG-*`. The engine supplies data and controls. It has no debugger window: the application provides one, or
none. The application's side is in `../host-contract.md` and `../../debugging.md`. Script-level command names added
here are additive (PROP-00).

## 1. Provenance

| ID | Rule | Test |
|---|---|---|
| DBG-01 | Every macro, trigger, hook, timer, process, binding, event handler, callback, open stream and log records: script (file or source channel), line, lane, jail, origin, creator. Things created later by a script's code belong to that script. | trigger created by a timer of `a.tf` shows `a.tf` |
| DBG-02 | Every statement has a source file and line, also with line continuation, inside `/def` bodies and `/eval` (the calling statement). This holds however the engine prepares or caches scripts: positions always refer to the original file. | breakpoint on the second statement of a continued `/def` stops there, also on a second start |

## 2. Inspection

| ID | Rule | Test |
|---|---|---|
| DBG-10 | List and read macros, triggers, hooks, variables, timers and processes, bindings, events, streams, worlds, loaded scripts, each with provenance, protection, enabled state, use counts. | after `/def -t"a" x` it appears with its source |
| DBG-11 | Inspection has no effect on execution: no hooks, no shots used, no counts or captures changed. | inspecting a 1-shot trigger leaves it |
| DBG-12 | A person sees and changes only what their lane may. Private names are absent; higher-lane items are read-only or hidden. | user cannot edit an admin macro |
| DBG-13 | Passwords and no-echo input never appear in inspection, traces or profiles. | |
| DBG-14 | Change notifications keep a panel current without polling everything. | defining a macro notifies once |

## 3. Following a line

| ID | Rule | Test |
|---|---|---|
| DBG-20 | For a typed line or game line, a trace gives the text after each substitution step; each candidate trigger or hook with matched or the reason not (pattern, world, type, condition, attributes, priority floor, lost random pick, chance, disabled, `%borg` or `%hook`); what ran, was sent, was shown. | two equal-priority triggers: one "ran", one "lost random pick" |
| DBG-21 | Feed a line without a connection (test mode): triggers and hooks run, nothing is sent to any game, each would-be send is listed; `test_mode()` tells the script. A dry run only matches. | test feed to a sending trigger -> game receives nothing |
| DBG-22 | Disable and enable one trigger or macro without removing it. | disabled trigger does not fire |

## 4. Execution control

| ID | Rule | Test |
|---|---|---|
| DBG-30 | States: running, frozen (all script execution paused), stopped at a breakpoint (frozen with a stack). Controls: freeze, resume, stop. | freeze, `/repeat` due -> does not run |
| DBG-31 | While frozen, game lines are received, shown and queued for triggers; on resume they are processed in order. Gag, attributes and substitute then apply to history and logs not yet written, not to the screen already drawn. | 3 lines during freeze -> 3 runs after resume, in order |
| DBG-32 | The queue is bounded (default 10,000 lines); overflow drops the oldest from trigger processing only and reports the count. | |
| DBG-33 | Timers do not pile up: each repeating timer or process due during a freeze runs once on resume, then continues; finite counts are not consumed while frozen. | 1 s `/repeat i` frozen 10 s -> one run on resume |
| DBG-34 | While frozen the player can still type to the game, disconnect, quit and stop. Typed `/` commands are queued, except debugger commands. | typed text reaches the game |
| DBG-35 | Stop ends the current run (`Interrupted`); it removes no definitions; effects already made stay. | stop `/while 1` -> prompt usable |
| DBG-36 | Stop and freeze work in the single-threaded browser build: a running script gives the host a chance to act at least every 50 ms. | endless loop in the web client can be stopped |

## 5. Breakpoints and stepping

| ID | Rule | Test |
|---|---|---|
| DBG-40 | Break on file:line; macro, trigger or hook by name, number or event; variable change; command or function call; error or refusal. Each may have a condition, a hit count, or be a log point that prints and continues. A condition cannot resume or change execution. | `break a.tf:3 if n>2` stops only then |
| DBG-41 | A breakpoint stops before the statement runs. | variable set on that line has the old value |
| DBG-42 | Step into (enters called macros), next (over calls, including triggers they fire synchronously), out (until the current frame returns), continue. | `next` on a call lands on the following statement |
| DBG-43 | While stopped: stack with per-frame macro, arguments, locals, captures, statement and line; evaluate or expand in any frame; change a variable. Such evaluation hits no breakpoints and runs with the lower of the frame's and the debugger user's lane. | frame 1 shows the caller's `%1` |
| DBG-44 | A script cannot freeze, break or step code of a higher lane or outside its jail; a higher-lane call is stepped as one step. | |
| DBG-45 | A call from TF into Lua or JS is one step unless that language's debugger is attached. | |
| DBG-46 | With no debugger and tracing off the cost is near zero (within 2% on the benchmarks of a build without it). | |

## 6. Script control 

`/script list | info f | stop f | resume f | unload f | reload f | safe | budget f key=value`

| ID | Rule | Test |
|---|---|---|
| DBG-50 | list: loaded scripts with lane, jail, counts of owned items, errors, state. | after `/load a.tf` it is listed |
| DBG-51 | stop: end its current run and suspend its timers, processes, callbacks and triggers until resume; definitions stay. | its timers no longer fire |
| DBG-52 | unload: remove everything it created (DBG-01), including logs and streams it opened. Sent lines cannot be undone. Variables it overwrote are restored if unchanged since, when previous values were saved; otherwise listed. | unload removes a trigger made by its timer |
| DBG-53 | reload: unload, then load from the same source, lane, jail and grants; if loading fails, the failure is reported and the old state is not restored. | edit file, reload -> new body |
| DBG-54 | safe start: run system and admin only, list user scripts, load none until chosen. Admin is never skipped (LANE-11). | |
| DBG-55 | Stopping or unloading another lane's script needs that lane or higher. | user cannot unload an admin file |

## 7. Budgets and watchdog

| ID | Rule | Test |
|---|---|---|
| DBG-60 | Per script and lane: wall time per run, statements per run, call depth, timers, processes, queued callbacks, memory. A script may lower its own, never exceed its lane's. | budget statements=100, loop -> abort naming script and limit |
| DBG-61 | A budget abort ends only that run; three within 60 s disable the script and say so. | third abort -> disabled |
| DBG-62 | A run longer than the soft time (default 1 s) offers stop or continue where the host can ask. Unrelated to `/watchdog`, which gags repeated lines. | |

## 8. Profiling

`/profile on|off|reset|report [-s key]`

| ID | Rule | Test |
|---|---|---|
| DBG-70 | Per macro, trigger, hook, timer and script: calls, total time, own time, statements. | a calls b: a total >= b total |
| DBG-71 | Per pattern: tries, matches, match time. | 10 non-matching lines -> tries 10, matches 0 |
| DBG-72 | Switchable at run time; off costs near zero; readable by scripts (as data) and hosts; visibility as DBG-12. | off -> report unchanged |

## 9. Trace

| ID | Rule | Test |
|---|---|---|
| DBG-80 | `%mecho` keeps its behaviour (`%mprefix` repeated by depth; invisible macros only with `all`). | output unchanged |
| DBG-81 | Structured trace by kind (macro, command, trigger match, send, variable, Lua/JS call, refusal) with time, script, line, lane; selectable and bounded. | trace sends only -> only sends |
| DBG-82 | Drawing a status row, which happens all the time, is traced only when the trace names what to look for. | trace everything, redraw -> no events; trace `gtf__more_field`, redraw -> its calls |
