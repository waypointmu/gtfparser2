# Differences from classic TinyFugue

For people who know `tf`. Existing scripts are meant to run unchanged; this page lists what does not.
The engine-level list with clause numbers is [core/30-differences](specification/core/30-differences.md).

## It is a library

There is no program, screen or network in gtfparser2. The application draws, connects and reads keys,
so what `/connect`, `/sh`, `/help`, `/quit`, status lines or keys do depends on it. Anything it does
not offer says `not supported by this client`. `/version` names the application, never a TinyFugue release.

## Language

- Globs ignore letter case in every alphabet.
- Integers are 64-bit; on overflow they become real numbers.
- `tolower`, `toupper`, `char` and `ascii` work on characters, not bytes.
- No script crashes or hangs the engine; there are limits on recursion, instructions, sizes and triggers.
- Regular expression compile messages differ.
- `/load -o` loads once; library files are loaded once. A file of yours with a library file's name, found
  first, replaces it.
- Each world has its own context (`/set -w<world>`); the system context is called Home.

## Additions

Data structures, `/try` and `/throw`, `/await` and `/async`, `/on` and `/emit`, `/foreach`, `/ondone`,
`/( )`, `typed()`, `/ref` (change a caller's variable), security lanes and jails, `.gtfx` packages, saved state, a debugger interface, and
calls to Lua and JavaScript. See the [TF scripting guide](guides/tfscripting.md).

## Client behaviour

- Lines typed while the server hides input (passwords) are kept out of history and logs.
- `/addworld` takes `-i -n -g -o`, and URL addresses (`telnet://`, `telnets://`, `ws://`, `wss://`).
- `/recall` says nothing about errors without `-e`.
- Automation can be paused by the application; renaming a world keeps its echo and paging settings.
- On Windows, shell commands go through the system command interpreter.

## Script library

- The default keys are modern ([keys.md](keys.md)); `/require kb-tf.tf` gives `tf`'s,
  `kb-emacs.tf` and `kb-bash.tf` the others.
- Completion is off until `/completions on`.
- `savehist.tf` is gone: keeping history is the application's job. Colour names need no `color.tf`.
- `/not` with nothing does nothing. `/purgeworld` takes several patterns. `/listpartial`,
  `/listhilite` and `/savehilite` work. `/watch` matches whole names. `/randline` picks a random line.
  `/at` reads a two-digit year as 20xx. Whisper highlighting and the colour cube are complete.
  `textencode` handles any alphabet.
- `/require tintin.tf` adds TinTin-style commands.

The full list is in the [library specification](specification/library/INDEX.md).
