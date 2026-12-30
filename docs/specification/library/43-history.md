# history and logs (`HIS-*`)

Script name: `relog.tf`; load on request. See `00-conventions.md`. All `?` except HIS-01.
**Protection**: default open. Needs `history` and `fs:read` / `fs:write`; files are owner-only readable.
**Private helpers**: none. **Override points**: none.

| ID | Rule | Example -> expected |
|---|---|---|
| HIS-01 | `/relog <file> <recall args...>`: append the recalled lines, then log to the file; prints `% Recalling to log file <file>` `[literal]`; cannot open: 0. | recalled lines, then new output, in file |

Keeping history between sessions is the application's job: `savehist.tf` only says so when loaded.
