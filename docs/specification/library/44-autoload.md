# autoload: loading a file on first use (`AUL-*`)

`gtflib/autoload.tf` (script) over one engine command, `/loadcall`. The library's table of what waits is in
`gtflib/stdlib.tf`.

| ID | Behaviour | Test |
|---|---|---|
| AUL-01 | `/autoload <file> <name>...` makes each name a stand-in: an invisible macro whose whole body is `/@loadcall <file>`. A name that is a macro already is left alone. | `/def car=x` first -> kept |
| AUL-02 | First use (typed, from a macro, trigger or function) loads the file and goes on as the macro it defines, with the same parameters (not re-split), as a command or a function as called. | `textencode("a  b")` -> `a_32__32_b` |
| AUL-03 | A macro defined elsewhere in the meantime is kept when the file loads, on first use or by `/require`. | own `/car` after `/cadr` loads `lisp.tf` |
| AUL-04 | The file is loaded with the authority of the stand-in's definer and belongs to its library; it is looked for beside the declaring library first, then as `/load` looks. `%restrict` of level file or above stops it. | compiled bundle, `./lisp.tf` present |
| AUL-05 | A file that cannot be loaded, or does not define the name, says so once; its stand-ins are removed. | missing file |
| AUL-06 | `/autoload` lists what is still to load, one `/autoload <file> <name>...` line per file. | - |
| AUL-07 | `/autoload -r <name>...` removes stand-ins; `/autoload -r -f <file>` all of a file's. A person's own macro is never removed. | from a user file |
| AUL-08 | `gtf_autoload=0`, set before the library loads, loads every file of the table at once. | - |

## Differences from loading at start
- Before first use `/list -i <name>`, `/save*` with `-i` patterns and `macro_query()` show the stand-in.
- A file's variables and helper macros appear only once it is loaded.
- Lanes: a stand-in is an ordinary macro, so `/undef` and `-r` follow the usual permission to remove one.
- `/restrict` set before first use stops the load.

## What stays loaded
Anything that sets a hook, binding, trigger or a variable start-up needs: `base`, `autoload`, `io`, `worlds`,
`defs`, `tfstatus`, `kbbind`, `world-q`, `tick` (its `tick_warn` and
`tick_action` defaults).
