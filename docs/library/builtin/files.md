# Files and scripts

Loading script files, saving definitions and moving around directories. These are built in and need
an application that lets the engine read and write files. For reading and writing data from a script
see the [file functions](functions-files.md).

- [/load](#load), [/require](#require), [/loaded](#loaded), [/unload](#unload)
- [/save](#save)
- [/lcd](#lcd)
- `/cd`, `/pwd` are in the [library](../gtflib/io.md#cd)

Guide: [files](../../guides/tfscripting.md#files), [keeping names apart](../../guides/tfscripting.md#keeping-names-apart).

## Script files

A `.tf` file holds commands, each starting with `/`. Lines starting with `;` or `#` are comments,
blank lines are ignored, leading blanks are removed, and a `\` at the end of a line continues it.

```text
; my.tf
/def greet = \
    wave %1
```

## /load

```text
/load [-q] [-o] [-s] file
/load -lib name [-protect level] file
/load -jail [-world w] [-grant rights] file
```

Runs a file. A name starting `/`, `.` or `~` is used as it is; others are looked for in the current
directory and then the library directories. Returns 1, or 0 if it could not be loaded.

| Option | Meaning |
|---|---|
| `-q` | do not print "Loading commands from" |
| `-o` | skip if this file was already loaded |
| `-s` | no "Redefined" or "conflicts" notices while it loads |
| `-lib name` | load as a library whose helpers lower ranks cannot see |
| `-jail` | run it confined to what you grant, optionally one world |

See [security](system.md#security) for the last two.

```tf
/test fwrite("/scripts/my.tf", "/echo my.tf is running")
```

```session
> /load my.tf
% Loading commands from /scripts/my.tf.
my.tf is running
> /load -q my.tf
my.tf is running
> /load -o -q my.tf
> /load nosuch.tf
% LOAD: nosuch.tf: No such file or directory
```

(The first line of the script above only creates the example file.)

## /require

```text
/require [load options] file
```

[`/load`](#load), but it honours the `/loaded` mark: a file that carries one, and any file of the
script library, is not run a second time. It is how you ask for the optional parts of the library,
such as `/require textutil.tf`. A file with no `/loaded` line runs every time, as here.

```tf
/test fwrite("/scripts/once.tf", "/echo hello from once.tf")
```

```session
> /require -q once.tf
hello from once.tf
> /require -q once.tf
hello from once.tf
```

A file of yours with the same name as a library file, found first, takes its place.

## /loaded

```text
/loaded token
```

Put it at the top of a file of your own: if the token was already recorded and the file is being
`/require`d, the rest of it is skipped. `/load` still runs it again.

```tf
/test fwrite("/scripts/lib.tf", "/loaded my_lib")
/test fwrite("/scripts/lib.tf", "/echo setting up")
```

```session
> /load -q lib.tf
setting up
> /require -q lib.tf
> /load -q lib.tf
setting up
```

## /unload

```text
/unload file
```

Removes what a file created: its macros, triggers, hooks, keys and timers. Give the name shown by
[`/script list`](system.md#script).

```tf
/test fwrite("/scripts/extra.tf", "/def extra = /echo here")
```

```session
> /load -q extra.tf
> /extra
here
> /unload /scripts/extra.tf
% Unloaded /scripts/extra.tf: 1 macros, 0 processes, 0 variables, 0 streams.
> /extra
% extra: no such command or macro
```

## /save

```text
/save [-a] file [def options] [name pattern]
```

Writes macros to a file as `/def` lines. Choose them as for [`/list`](macros.md#list). `-a` appends.

```tf
/def keepme = /echo kept
```

```session
> /save /scripts/saved.tf keepme
% Writing macros to /scripts/saved.tf
> /undef keepme
> /load -q /scripts/saved.tf
> /keepme
kept
```

To save by kind there are [`/savedef`, `/savegag` and others](../gtflib/definitions.md#saving-definitions);
for worlds, [`/saveworld`](worlds.md#saveworld).

## /lcd

```text
/lcd [directory]
```

Changes the engine's current directory, or shows it.

```session
> /lcd
% Current directory is /scripts
```

## See also

[`/require_once`](../gtflib/base.md#require_once), [system](system.md),
[guide: packaging](../../guides/tfscripting.md#packaging).
