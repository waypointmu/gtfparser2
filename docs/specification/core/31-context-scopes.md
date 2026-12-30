# Contexts, streams and workspaces

IDs `CTX-*`. Companion: `../host-contract.md`.

The core has context scopes. There is a system context, and each world is a
workspace; items can be scoped to them; where input comes from and where output goes is part of the same
model. An application may call the system context "Home".

## 1. Model

### 1.1 Terms
| Term | Meaning |
|---|---|
| Context | *Where* script acts: which world bare text goes to, which view output belongs to, which workspace state is visible. |
| System context | The one context that belongs to no world. Engine boot, start files, messages with no world, the app's "Home" view. |
| World context (workspace) | One per world. Exists while the world is defined; does not depend on a connection. |
| Run context | The context of the running code. Part of the run, never a global setting. |
| Front | The world the user is looking at (`fg_world()`). Host state, separate from every run context. May be none. |
| Run | One piece of host input or deferred work and everything it calls synchronously. |

Context kinds are an open set: `system`, `world`, and reserved `session` (one socket of a world, `name#N`)
and `window` (an app view that is neither). A new kind has a parent context whose state it inherits:
session -> its world -> system. Nothing in the engine may assume there are only two kinds.

### 1.2 Context is not authority
| | Answers | Set by |
|---|---|---|
| Context | where | how the code was started (section 2) |
| Lane, jail, grants | who, and what is allowed | who wrote the code (`security-lanes.md`) |

- A context never gives or removes a capability.
- A jail is tied to one world. Jailed code's context is that world's and cannot be changed (no
  `/fg` rebinding, no `-w` elsewhere); refusals are the existing ones.
- Origin restriction limits capabilities only; the context rules below apply unchanged.
- Workspace state is visible to the context it belongs to; *another* workspace's state needs
  `worlds:read` (read) or `define` plus `CheckWorld` (write), as `world_info()` does today.

### 1.3 Identity
A context has a stable identity that survives rename. Runs, tasks, processes, operations, held runs,
histories, jails and interop contexts hold the identity, never the name. Names are looked up when shown.

## 2. Which context code runs in

| Execution | Run context |
|---|---|
| Typed line, `Work.Input` | the context the host names (the view it was typed in); unnamed = front, or system if none |
| Host `Exec`, `Run`, `Eval`, `LoadFile`, `Emit` | the context the host names; unnamed = system |
| Received line, prompt: triggers | the line's world |
| Host-raised event of a world (`CONNECT`, `DISCONNECT`, ...) | that world; the host must name it |
| Host-raised event of no world (`RESIZE`, ...) | system |
| Engine-raised event (`SEND`, `REDEF`, `LOAD`, `CONFLICT`, ...) | the raising code's context |
| Macro, function, `/eval`, `%|`, `$()`, `-E` condition | the caller's |
| `/trigger [-w<w>]`, `/trigger -h<ev> -w<w>` | the caller's. `-w` chooses which macros match, not the context **** |
| Key binding | the view the key was pressed in |
| `/repeat -S`, `/quote -S` | `-w<w>` if given (bare `-w` = the caller's), else the caller's **(as `tf`)** |
| Delayed or prompt-driven `/repeat`, `/quote` with `-w` | pinned to that world **(as `tf`)** |
| The same without `-w` | floating: the front *at the time of each run* **(as `tf`)**. Created by jailed code: pinned to the jail's world |
| `/await` continuation, `/async` callback, `/ondone` | the context at the call |
| `/try` body | the caller's; `/catch` runs in the context the `/try` statement had |
| `/emit [-w<w>]` handlers | `-w` or the emitter's; the emitter's context is back afterwards |
| Capture (`capture()`, `op_capture`), http, export | carried in the request; the result returns to the caller's context |
| Lua/JS entered from script | the context at entry, kept by every later callback from that entry |
| `/load`, `/require` | the caller's |

Rules:
- **CTX-01** Every run has a run context from the moment it is queued or created until it ends. No code
  path reads "the current world" from anywhere else. `-suspend` at every statement changes no result.
- **CTX-02** A change of front (user or app) changes no existing run's context. It affects only input
  given afterwards and floating processes.
- **CTX-03** `/fg` (or `/fg -<`, `->`, `-c`) run by script changes the front *and* rebinds the running
  run's context to the world brought forward **(as `tf`)**. The rebinding lasts until the run ends or until an
  enclosing switch (CTX-04) returns. `/fg -n` rebinds to system.
  Test: from a trigger of B: `/fg A%; x` -> `x` sent to A; then a typed `y` -> A.
- **CTX-04** Anything that switches context for a while (`-S -w`, `/emit -w`, event dispatch)
  restores it on *every* exit: normal, `/return`, `/break`, `/throw`, error, `%max_instr`, interrupt,
  abort of a suspended run.
  Test: handler of `/emit -wB` loops into `%max_instr`; the next typed line goes to A.
- **CTX-05** A dead context (world removed while its code runs): sends fail with a diagnostic, output goes
  to system, workspace writes are refused. The code goes on.
- **CTX-06** A bare line or `/send` without `-w` in the system context is not sent. It is reported in the
  system context (`Not connected.` with ENH-14 wording, `no world`). The engine never calls the host's
  send with an empty world.
  `tf` with no socket also sends nothing.

## 3. What follows the context

| Thing | Rule |
|---|---|
| Bare text, `send()`, `/send` without `-w`, `/dc` without argument | the run context **(as `tf`)** |
| `world_info()`, `${world_*}`, `%world_*`, `-w+`, `-w` without a name | the run context **[tf: world_info, -w]** |
| `is_connected()`, `is_open()`, `sidle()`, `moresize()`, `morepaused()`, `fake_recv()`, `prompt()` without a world | the run context **[tf: is_connected, fake_recv]**; `prompt` unchecked in `tf` |
| `fg_world()`, one-argument `/renameworld`, `nactive()` | the front, or all worlds; not the context |
| `/recall`, `/quote #` default history | the run context's world **(as `tf`)**; system context: global |
| `/limit`, `/relimit`, `/unlimit`, paging, input line | the run context's view |
| Output of every kind | the run context (section 4) |
| `/log -w`, per-world log | lines whose context is that world |
| Rate limits `%max_trig`, `%max_hook` | counted per context; exceeding one still sets the global variable as `tf` does (differs: `tf` counts globally) |
| `%?`, captures `%Pn`, positional parameters | per run, not per context |
| Echo-off / secret input (`/localecho`) | per world |
| Status line | shows the front; workspace variables in fields resolve in the front |

- **CTX-07** Each row holds with the front on A and the code running for B.

## 4. Streams

One model: a context supplies the default end of every stream; changing the context moves them together.

### 4.1 Streams and output kinds
| Stream | Handle | Carries | Default end | Kinds delivered to the host |
|---|---|---|---|---|
| in | `i` | lines for `tfread()` | nothing (keyboard read is an error) | - |
| out | `o` | `/echo`, `echo()`, listings, `tfwrite` | view and history of the run context | `output` |
| err | `e` | diagnostics about script or engine work done for this context, `echo -e` | view of the run context, marked as error | `error` |
| alert | `a` | `tfalert` | view of the run context, alert style | `alert` |
| system | - (`y`) | engine notices: boot, load messages, permission notices, anything with no world | system context | `notice` |
| send | - | bare text, `/send` | the context's connection | (network seam) |
| recv | - | lines from the world | the world's view and history | `world` |
| prompt | - | prompts | the world's view | `prompt` |
| echo of sent, typed, macro | - | `%secho`, `%kecho`, `%mecho`, `%qecho` | run context | `sent`, `input`, `trace` |
| event messages | - | default hook messages | the event's context | `notice` with event name |
| log | - | `/log` files | per log selector | (log seam) |
| debug | - | tracing, `LogScript`, async failures | system, off unless asked | `debug` |

`tfin`, `tfout`, `tferr`, `tfalert` mean `i o e a`, with the meanings `tf` gives them.

- **CTX-10** Every item of output carries `(context, kind)`. There is no output without them.
- **CTX-11** `$()`, `%|` and `/quote` with a backquote command take *out* only. err, alert and system pass
  to their normal end (`tf`).
- **CTX-12** An error raised by work for world W has context W and kind `error`; W's view shows it.
  Errors before there is any world, from start files run in system, and from the engine itself have
  context system.
- **CTX-13** The system can see world errors: every `error` item is also appended to the system error
  history with its world name, and the app, which receives all output with its
  context, may mirror it to Home. It is not shown twice by the engine. Secrets are redacted as for logs.
- **CTX-14** An item addressed to a context whose view the app does not have (removed world) is delivered
  with context system and the old name in the item.
- **CTX-15** Engine-wide conditions (rate limit switching `%borg` off, pending-work limits, a refused start
  file) are `notice` in system, and also `error` in the context that caused them if it is a world.

## 5. Workspace state

Plain `tf` scripts see one global space, as before. Scoping is opt-in, by new names.

| Item | Global (today, unchanged) | Workspace |
|---|---|---|
| Variables, and containers held in them | `/set`, `:=` | `/set -w[<world>] name=value` |
| Macros found by name | `/def` | - |
| Triggers, hooks, events limited to a world | | `/def -w<world>` (exists, matching only; the name stays global) |
| Timers | `/repeat` (floating) | `-w<world>` (pinned) |
| Histories, logs, limits, echo-off | | already or newly per world (section 3) |
| Special variables | global | not scopable in this version |

- **CTX-30** Reading a name: local, then the run context's workspace, then (parent contexts, then) global.
  A workspace binding exists only after `/set -w`.
- **CTX-31** `/set` always writes the global **[tf: writes the global even with a local present]**. `:=`,
  `++`, `+=` write the binding that a read finds. `/set` of a name that the workspace shadows warns once.
- **CTX-32** `-w<world>` on a definition limits what it matches; it does not change who can call it by
  name (`tf`). `/def` replaces by name regardless of `-w`.
- **CTX-33** `/purge -w` and `/list -w` keep their meaning; `/set -w` items are included when the
  world is named.
- **CTX-34** Loaded-once (ENH-04) is engine-wide, not per world. Per-world setup belongs in a `CONNECT`
  hook or `/set -w`, not in re-loading a file.
- **CTX-35** Saved definitions record the workspace (`/set -wB ...`), so `/save` then `/load` restores it.

### 5.1 Disconnect, rename, removal
| | Disconnect | Rename | Removal (`/unworld` or by the app) |
|---|---|---|---|
| Workspace variables, histories | kept | follow | destroyed (history after the app has had it) |
| `-w` macros | kept | follow | removed (WORLD-04) |
| Pinned processes | kept; sends report not connected **(as `tf`)** | follow | killed |
| Waits with `-d`, captures | cancelled / ended (ASYNC-28) | follow | cancelled (ASYNC-27) |
| Other waits and callbacks | kept | follow | cancelled |
| Running or suspended run | goes on | follows | CTX-05 |
| Jail | per lanes spec | follows | dies |
| Echo-off, paging | cleared | follow (ENH-11) | gone |
| Front | unchanged | follows | none |

- **CTX-36** Each cell is a test. A removal or rename done by the app must be reported to the engine
  (seam `WorldRemoved`, `WorldRenamed`) and has the same effect as the command.

## 6. Rulings

These override anything above that differs.

1. History is per world and tagged by kind. `/recall` can return everything that was output to the world.
   Scripting-engine errors are standard error: kept apart, left out of `/recall` unless asked for.
2. "Home" is only a host's presentation. The engine has no tab to select: it produces one ordered
   sequence, each item tagged with context and kind and buffered per context; the app divides it through
   the seams. A typed line carries the context the app says it came from.
3. `/repeat` or `/quote` started by a trigger without `-w` goes to the foreground world (as tf).
4. World variables use an option on `/set` (working form `/set -w[world] name=value`); plain `/set`
   stays global.
5. `/set -w` variables live only for the current session of that world: gone when the session ends, not
   restored on reconnect.
