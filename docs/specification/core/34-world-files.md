# World files

IDs `SEAM-WORLD-*`.

`/saveworld` writes this file and `/load` reads it. A host may also write and read it through
`WorldDefinitions()` and `LoadFile`.
- **SEAM-WORLD-21** Each world is one line `/test addworld("name", "type", "host", "port", "char",
  "password", "mfile", "flags", "srchost")`; strings are double-quoted with `\"` and `\\` escapes;
  trailing empty arguments are omitted (observed: `/test addworld("a", "")`). Flags: `x` = SSL,
  `p` = no proxy, `e` = echo.
- **SEAM-WORLD-22** Data with no argument slot goes on a comment line **before** the world's line:
  `;;; -x{"charset":"utf-8"}` or `;;; -x{"link":"l1","opts":{"k":"v"}}` (JSON). Loading must restore it.
  A charset that was only defaulted is not written (`WorldDef.DefaultedCharset` records it; a world
  store that keeps it keeps this across a restart).
- **SEAM-WORLD-24** `WorldFile()` reports the file `/saveworld` targets (from the `WORLDFILE` macro,
  which a host defines with `/def -i WORLDFILE=<path>` and remove with `/undef`).
  `/saveworld <path>` cannot take a path with blanks; check that the file exists afterwards.
