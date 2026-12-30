# Core specifications

| File | Content | IDs |
|---|---|---|
| 10-macros-triggers.md | /def and relatives, trigger processing | MAC, TRG |
| 11-hooks.md | /hook, every event | HOOK |
| 12-keys-input-history-log.md | keys, /dokey, histories, /limit, /log | KEY, HIST, LIM, LOG |
| 13-language-process.md | variables, control, /load, processes | VARC, CTL, LOAD, PROC |
| 14-worlds-connections.md | worlds, sending, connections | WORLD, CONN |
| 15-system-status-limits.md | system, status line, restriction, limits, stubs | SYS, STAT, RES, STUB |
| 16-variables.md | special variables | VAR |
| 17-functions-general.md | calling, strings, math, regex, time, files | FN |
| 18-functions-world-screen.md | worlds, screen, input line, output, protocol | FN |
| 19-client-additions.md | what clients register on top | CLI |
| security-lanes.md | lanes, protection, world jails, grants | LANE, JAIL, GRANT |
| capabilities.md | capability needed by each built-in and host call | CAP |
| 20-data-structures.md | lists, maps, sets, queues, record tables, pattern sets | DATA |
| 21-async.md | /await, /async, operations, cancellation | ASYNC |
| 22-try-async-events.md | script and host forms: /try, /await, events, /foreach | - |
| 30-differences.md | deliberate differences from `tf`; these win over `tf` | ENH |
| 31-context-scopes.md | system and world contexts, streams, workspaces | CTX |
| 32-compiled-bundles.md | compiled libraries and symbol files | CB |
| 33-bundle-format.md | the .gtfx container | - |
| 34-world-files.md | saved world files | SEAM-WORLD |
| 35-saved-state.md | live restart | SEAM-STATE |
| additions.md | language features beyond `tf` | PROP |
| debugging.md | freeze and step, script control, profiling | DBG |
| capabilities.md, security-lanes.md, interop.md | see above and their headings | |

## Conventions
- IDs are clause numbers; they are never reused or renumbered.
- "Example -> expected" or "Test" shows the clause at work. Tables of variables, hooks and capabilities give one such rule for all rows.
- "Returns" means the command status `%?`. Text in backticks in a behaviour is exact output.
- "host" = supplied by the client. Without it: the stated fallback, else `not supported by this client` and 0.
- "differs" marks a rule where the behaviour is intentionally not that of `tf`.
