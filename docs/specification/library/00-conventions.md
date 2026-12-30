# gtflib (stdlib): conventions

gtflib is the standard library: the TF script library behaviour that scripts rely on, plus additions
(`5x-` files).

## Rules in every file
| ID | Rule | Example -> expected |
|---|---|---|
| LIB-01 | Every command here is an ordinary macro: a user's `/def` of the same name replaces it, also for other library commands that use that name. Under `hook` protection a lower lane's replacement serves only that lane's own code and typed lines (LANE-51). | `/def echo=/test 1`, then a library command that prints through `/echo` uses the user's |
| LIB-02 | Library macros are invisible: not shown by `/list` without `-i`, not removed or saved by the `/purge*` and `/save*` families. | fresh start, `/list` -> no `for` |
| LIB-03 | Arguments split on whitespace; quotes are ordinary characters. | `/length "a b" c` -> `3` |
| LIB-04 | An option value is attached to its letter (`-w<world>`). `-` or `--` ends options. An unknown option prints the engine's error and option list, status 0. | `/echo -- -x` -> `-x` |
| LIB-05 | "Status" is `%?` and the function value. A "result" is also printed when the command is typed rather than captured with `$(...)`. | `$(/first a b)` -> `a` |
| LIB-06 | A library command never raises authority. It runs with the lowest lane in the calling chain; text it evaluates or sends for the caller gets the caller's lane, grants and jail. Arguments are data: they are not re-read as script except where a command is documented to run them. | untrusted code calls `/sys id` -> refused |
| LIB-07 | A library load prints nothing unless something needs the person. | fresh start -> no "loading" lines |

## Marks
- `[literal]`: exact text or criteria a caller depends on.
- **EXTENSION**: not in `tf`.
- **DIFFERENCE**: intended difference from `tf`, listed in `INDEX.md`.

The engine clauses the library relies on are `PROP-70` to `PROP-75` (`../core/additions.md`), `LOAD-02`, `MAC-04`,
`DATA-*`, `CLI-01` and the lane clauses of `../core/security-lanes.md`.

## Protection under lanes
Levels are LANE-50..53. Nothing is protected unless a lane rule or a load option
says so. Each module gives:
- **Default**: what gtflib's own load asks for.
- **Lockable**: what a deployment can reasonably add.
Private helpers are whatever the implementation needs beyond the names listed; make them invisible and,
when loaded as a library (`-lib gtflib`), `private` to lower lanes. Do not rely on their names.

## Load order
The base loads before user configuration: base and io (10, 11), worlds (12), definitions (13), status
(30), keys (20), completion (21), activity (31), color (32), `/at` and list commands (40). Then the site
file `local.tf` if present. Everything else is loaded on request by file name (`/require`).
Stable file names a script may `/require` are listed per module.
