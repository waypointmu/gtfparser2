# Specification

The full, numbered description of the language, the engine, the script library and the host interface.
It is what the conformance cases and the tests are checked against. For learning, start with the
[TF scripting guide](../guides/tfscripting.md) instead.

| Part | Contents |
|---|---|
| [language/](language/INDEX.md) | files, substitution, expressions, variables, macros, control flow, patterns, triggers, hooks, timers, errors |
| [core/](core/INDEX.md) | built-in commands and functions, variables, data structures, waiting and events, security lanes and capabilities, contexts, bundles, world files, saved state, Lua and JavaScript, debugging, differences from `tf` |
| [library/](library/INDEX.md) | gtflib, the script library |
| [host-contract.md](host-contract.md) | every seam between the engine and an application |

Each clause has a number (`PAT-9`, `LANE-04`, `SEAM-APP-40`). Source comments, tests and conformance cases cite
them. Where `core/30-differences.md` and another file disagree about `tf` behaviour, `30-differences.md` wins.
