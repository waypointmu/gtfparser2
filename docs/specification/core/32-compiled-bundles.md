# Compiled bundles and symbol files (CB)

Compiled libraries are built with `gtfx compile`.
The container layout is in `33-bundle-format.md`.

## Three kinds of file

| File | Holds | Shipped |
|---|---|---|
| `lib.gtfx` | compiled code | yes, to every device |
| `lib.gtfx.map` | symbols: line table, names, source checksums | only where debugging is wanted |
| the `.tf` sources | the text | no; kept by the author |

## Rules

- **CB-01** `lib.gtfx` loads and runs alone. Neither the symbol file nor the sources are needed.
- **CB-02** The symbol file maps each instruction to source file, line and column, and records macro,
  variable and local names used for debugging, and a checksum of each source file. It holds no source.
- **CB-03** The symbol file records the checksum of the `.gtfx` it was built with. A symbol file that
  does not match is ignored, with one message.
- **CB-04** With a matching symbol file: errors name file and line; the debugger breaks and steps by
  file and line. With sources that match the recorded checksums it also shows the text; a changed
  source is not shown as if it matched.
- **CB-05** Without a symbol file: the library runs the same; errors name the macro; the debugger
  offers macro breakpoints only.
- **CB-06** `.gtfx` records the instruction-set version. An engine that cannot run that version says
  so and does not run it. Rebuilding from source is the remedy; a source bundle still works.
- **CB-07** A source bundle remains a supported build choice.
- **CB-08** Behaviour is the same from source and from compiled code, including macro redefinition,
  lanes and permissions. A compiled file grants no authority of its own.
- **CB-09** Loading compiled code validates it first: a damaged or hand-made file must fail cleanly,
  never crash the engine or reach beyond what source could do.
- **CB-11** What runs is what the text says. Nothing in a file shows that stored code is that of its
  body's text, so by default it is not decoded or run: each body is compiled from the text. The one
  exception is a host that vouches for a bundle (`MountVouchedBundle`): its stored code runs on
  trust. Only the host's Go code can ask, only for a supplier above the user lane, and only for bytes
  it gives itself; no command, option or variable does, and a `.gtfx` named to `/load` is never
  vouched for. The host must not vouch for bytes that a user or a script can write. A later mount or
  load of the same name is not vouched for unless it asks again. A stripped file has no text to
  compile, so it loads only vouched.
- **CB-12** A source is shown for a compiled file only if it has the checksum in the symbol file and
  also gives the same logical lines, notes and warnings as the `.gtfx`, at the places the symbol
  file records.

## Sources

- **CB-10** A source package is optional and separate. The debugger finds sources in a configured
  folder (through the file seam), accepts a folder the person points to, and checks each file
  against the recorded checksum.

## Implementation

- A compiled file of a bundle holds its logical lines (joined, comments gone, except what `;;;` lines tell the loader:
  `;;; /load -s`, `;;; /load -s end` and a saved world's `;;; -i` and `;;; -x`) and the code of each
  macro body a `/def` line writes out. Lines run as source lines do; the code is used only in a
  vouched bundle (CB-11). Bodies using pipes, `/try` or
  `/foreach`, and those with compile warnings or errors, stay text only, as does anything built at
  run time.
- A new built-in takes the next permanent number and needs no new `InstructionSet`: files built
  before run unchanged. `/ref` is such a built-in, with no new instruction. An engine older than a
  built-in does not run stored code that names it.
- Stored code that will be run is checked before anything of its file runs, more strictly than the
  compiler's own output (`strictVerify`). The check makes it safe to run, not equal to the text. `InstructionSet` must rise when built code would run differently.
- The symbol file is `name.gtfx.map`, read from beside the bundle when a line number is first
  wanted. A host that mounts bytes gives it with `Bundle.SetSymbols`. Sources are searched in
  `SetSourceDirs` / `Debugger.AddSourceDir`, at the path in the bundle.
- Names of macros and variables are in the `.gtfx` (running needs them) and also listed in the map.
- Body text is kept. `-strip` replaces it with a placeholder; only a vouching host can load the
  result (CB-11), and it is **not** behaviour-neutral:
  `/list`, `/savedef`, `${name}`, `/purgedef` by body, identical redefinition, `%mecho` and
  breakpoints inside `/eval` and `/for` text see the placeholder.
- In a vouched bundle, `/list` and code need not agree: that is what the host takes on trust.
- What a `.gtfx` or its map can still say that is not checked: with no source at hand, the map's
  line and column numbers in messages and `/whence`, and its list of breakpoint places, are taken as
  they are (they change nothing that runs). Comments of a source that matches are not compared
  (other than `;;;` notes, which are). A `.gtfx` is itself the text: whether it was built from the
  sources its author publishes is shown only by CB-12, with those sources.
- Testing: `-tags gtfxall` runs every loaded script from its compiled form (add `gtfxstrip` to
  strip), so the suites compare the two; those builds vouch for what they have just compiled.
