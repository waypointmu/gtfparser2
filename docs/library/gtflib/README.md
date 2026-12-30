# The script library

The library is a set of `.tf` files in `gtflib/`. An application loads it by loading `stdlib.tf`.
Without it you have only the [built-in commands](../builtin/README.md).

A file is one of three kinds:

- **At start**: read by `stdlib.tf`. Its commands are simply there.
- **On first use**: not read until you use one of its commands. There is nothing for you to do
  (see [autoload](autoload.md)).
- **With `/require`**: nothing happens until you write `/require <file>`.

What the library defines are ordinary macros. Your own `/def` of the same name replaces one, and
`/list -i name` shows how it is written.

| Page | Files | Loaded |
|---|---|---|
| [Basics](base.md) | `base.tf` | at start |
| [Sending and small commands](io.md) | `io.tf` | at start |
| [Worlds, login, retry](worlds.md) | `worlds.tf` | at start |
| [Trigger, list and save shorthands](definitions.md) | `defs.tf` | at start |
| [Status line extras](status.md) | `tfstatus.tf` | at start |
| [Tick timer](tick.md) | `tick.tf` | at start |
| [Activity](activity.md) | `world-q.tf` | at start |
| [Activity](activity.md#the-activity-field) | `activity_status.tf`, `activity_status2.tf` | `/require` |
| [Keys](keys.md) | `kbbind.tf` | at start |
| [Keys](keys.md) | `kbfunc.tf` | on first use |
| [Keys](keys.md#other-key-sets) | `kb-tf.tf`, `kb-emacs.tf`, `kb-bash.tf`, `kbregion.tf` | `/require` |
| [Completion](completion.md) | `completions.tf`, `complete.tf` (desktop) | on first use |
| [Autoload](autoload.md) | `autoload.tf` | at start |
| [Running at a time](at.md) | `at.tf` | on first use |
| [Aliases](alias.md) | `alias.tf` | on first use |
| [Mapping and speedwalk](movement.md) | `map.tf`, `spedwalk.tf` | on first use |
| [Word lists, stacks, queues](lists.md) | `lisp.tf`, `stack-q.tf` | on first use |
| [Text tools](text.md) | `textencode.tf`, `tr.tf` | on first use |
| [Text tools](text.md#pipes) | `textutil.tf`, `grep.tf` | `/require` |
| [Editing helpers](tools.md) | `tools.tf` | on first use |
| [Quoting to the game](quoting.md) | `quoter.tf`, `qmac.tf` | on first use |
| [Watching for players](watch.md) | `watch.tf` | on first use |
| [File transfer](filexfer.md) | `filexfer.tf` | on first use |
| [History to a log](history.md) | `relog.tf` | on first use |
| [Character set menu](charset.md) | `charset.tf` | `/require` |
| [TinTin++ commands](tintin.md) | `tintin.tf` | `/require` |

Also in the directory: `pcmd.tf`, `savehist.tf` and `interop.tf` exist so that old scripts which
`/require` them keep working; what they refer to is described in [io](io.md) and
[history](history.md).
