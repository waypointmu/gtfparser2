# The .gtfx library bundle

One read-only file holding a whole library, such as `gtflib.gtfx`.

## Layout
| Part | Content |
|---|---|
| Header | magic `GTFX`, format version, instruction-set version, flags |
| Section table | per section: kind, file, offset, size, stored size, SHA-256 |
| `manifest` | library name and version, entry file, required engine features |
| `files` | inner paths (`stdlib.tf`, `lists/sort.tf`), one id each |
| `source` | per file, DEFLATE compressed. Required |
| `code` | per file, compiled form. Optional |

Sections are located by offset, so only what is needed is read. Source and maps are read only for debugging,
errors, or recompiling.

## Behaviour
- `/load gtflib.gtfx` runs the entry file; `/load` and `/require` inside it resolve inside the bundle first.
- Every file has its own name: `gtflib:lists/sort.tf`, line 42. Errors, stack traces, breakpoints, the debugger,
  `/loaded` and unload use it, exactly as for files on disk.
- A source-only bundle is valid. Line information of compiled code is in the separate symbol file
  (`32-compiled-bundles.md`, CB-02).
- A compiled file is held as code *in place of* its source, so there is nothing to fall back to: a
  bundle of another instruction-set version is refused (CB-06).
- Inside a bundle, a file on disk never silently overrides a bundled one; replacing is explicit, and
  lanes apply.
- Lane comes from who supplied the bundle, never from its contents.
- A failed hash or check refuses the file. Stored code runs only if the host vouches for the bundle;
  otherwise macro bodies are compiled from their text (CB-11).
- Loading runs top-level commands as usual: a bundle stores code, not the state it creates.
- Built by a command-line tool from a folder; the same folder gives byte-identical output.

## Names from outside a package

After `/load x.gtfx`, `/load` and `/require` anywhere also find the files inside it, by the names they
have in the package, its entry included.

- **BUN-01** The disk comes first: a file found by the normal search wins over the package's. A file
  that is there but refused is not replaced by the package's.
- **BUN-02** Only packages that were loaded are searched. A `.gtfx` lying in a folder is never opened for
  a name in it, and `/load x.tf` never loads `x.gtfx`.
- **BUN-03** A name starting `/`, `~` or `.` asks for the disk. `name:path` names one package's file.
- **BUN-04** With two packages holding a name, the one loaded first answers. A package stays available
  after `/unload`, which removes what its files created.
- **BUN-05** Lanes and permissions are those of `name:path`: the caller must be allowed to read the
  package file, the file runs no higher than the package's supplier or the caller, and code above the
  user lane finds nothing in a package of a lower lane (LANE-13).

A bundle the application mounts is different: with `search`, its files are found ahead of the disk;
without, only by `name:path`.
