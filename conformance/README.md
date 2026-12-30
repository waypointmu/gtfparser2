# Testing

Each case is a script, plus typed and game input. Compared: lines shown, lines sent to the game, status.

| Layer | Expected results from |
|---|---|
| language/  one or more cases per rule of `docs/specification/language` | real `tf` |
| stdlib-load  a `stdlib.tf` kept outside this repository loads cleanly | run by hand |
| library/  inputs and outputs per command | recorded from `tf` with its stdlib; replayed on gtflib (not built yet) |
| extensions/  lanes, lists, /try, debugger | written by hand (not built yet) |

Differences are allowed only if listed with a reason. The reference library is read where it is and is
never copied into this repository.

## Running

Go, standard library only. Run from this directory. If a `go.work` above the repository gets in the
way, set `GOWORK=off`.

    go test ./...                                     # tests of the runner itself
    go run . run -engine "CMD ARGS" -name NAME [-v] [filter...]
    go run . record [filter...]                       # needs tf; rewrites expected/
    go run . stdlib-load -engine "CMD ARGS"           # output may quote library text

A filter is part of a case id or a whole rule id (`PAT-4`). `-stdlib` makes the engine load the
reference library before each case; without it, cases run on the bare engine. `-tf` and `-lib` give
the reference binary and library (default: `$TF` or `tf`, and `$TFLIBDIR`). The library is read where it is, never
copied here.

## Benchmarks

The benchmark workloads (generated in `bench.go`, fixed seed), run on any
adapter; without `-engine` they run on `tf` (`-tf`).

    go run . bench -engine "CMD ARGS" [-count 3] [-scale 0.05] [id prefix...]
    go run . bench [id prefix...]                  # the reference tf
    go run . bench -dump DIR                       # the workloads as case files

Every `tf` run has its own process group, killed when its deadline passes, whatever the harness is
blocked on (`proc.go`). Each workload checks its output. Times include the pipe and, for game lines, a JSON request per line,
so compare engines with each other and subtract the base rows `M0` (lines, no triggers) and `C0`
(the calling loop). `peak MB` is the engine process's maximum resident size (not measured on `tf`).
H1, T1, X1 and X2 need host calls the adapter contract lacks and are not here. Allocations, profiles
and WebAssembly need Go benchmarks inside the engine. Run on a quiet machine (load under about 2).

## Layout

    cases/<layer>/<spec file>/<RULE>.case
    expected/<same path>.expected      written by `record`, do not edit
    allowed.json                       listed differences

Case file (lines starting `#` are allowed before the first case):

    === PAT-4.name
    rules: PAT-4
    connect: yes            (optional; implied by a game line)
    eol: crlf               (optional; the script is written with CRLF line endings)
    worlds: 2               (optional; w in front, a second world v connected behind)
    --- script
    (a TF script file, loaded first)
    --- steps
    > a line the user types
    < a line the game sends
    <v a line world v sends (worlds: 2 only)
    ~ 1.5s                  time passes (timers and processes run)

Script files get only "keyword" substitution at top level, so checks use `/test` or a macro called
from a step. No library commands and no library code in cases.

Expected file: `show|text`, `send|text`, `status|value`. During a `~` step an adapter is sent `/test {?}` every 50 ms, because it runs due processes only\nafter a request. Status is `%?` after the last step, read by
typing `/eval /echo @@ST=%?`.

## Recording

Each case runs twice on `tf`, headless (pipes, `TERM=dumb`, empty `HOME`, UTF-8 locale) with
`/set wrap=off` and `/set more=off`, against a fake game server on 127.0.0.1. A case is not recorded
(and loses any old result) if the runs differ, `tf` exits early, exits badly or times out, or prints
an internal error or crash text. Crashes are never expected behaviour (ERR-9).

In a two-world case a line sent to v is written `send|v> text`, after those sent to w: the order
between two connections is not observable. Connection notices and the screen tf replays on `/fg` are
dropped. The library commands `/echo` and `/addworld` must exist for the prelude, so a case set can be
recorded with `-lib` naming a directory whose `stdlib.tf` defines only those two:

    /def -i echo = /test echo({*})
    /def -i addworld = /test addworld({1}, "", {2}, {3})

Only text is compared, except in a case with the header `attrs: yes`: there tf runs with
`TERM=xterm-256color` and each coloured or styled part of a line is written `{attrs}text{}`.
Output produced while connecting is not compared.

## Normalisation (the complete list)

| | What | Becomes |
|---|---|---|
| N1 | the case's temporary directory | `<dir>` |
| N2 | the library directory | `<lib>` |
| N3 | the fake server's port | `<port>` |
| N4 | `tf` only: blanks and carriage return with which it erases the input line; its echo of a typed line | removed |

One comparison rule: lines starting `% ` (messages) and other lines are each compared in order, but
not against each other (ERR-10).

## Allowed differences

`allowed.json` is a list. `engine` is the `-name` of a run, or `*`. `shown`, `sent` and `status` give
exactly what the engine must produce instead; anything else still fails. An entry for a case that
matches `tf` fails as stale.

    {"case": "PAT-9.non-ascii-case", "engine": "gtfparser2", "reason": "why",
     "shown": ["..."], "sent": [], "status": "1"}

## Adapter contract

An engine is tested through a program the runner starts once per case. It reads one JSON request per
line on stdin and answers on stdout with zero or more events, one JSON object per line, ending with
`{"ev":"done"}`. It handles requests in order and writes nothing else to stdout. It exits when stdin
closes. Its working directory is the case's temporary directory.

| Request | Meaning |
|---|---|
| `{"op":"library","libdir":D}` | make `D` the script library directory and load `D/stdlib.tf` (only with `-stdlib` and `stdlib-load`; first request) |
| `{"op":"load","path":P}` | load script file `P`, as `/load -q P` |
| `{"op":"connect","world":W}` | define world `W` and make it the current, connected world; connect messages and hooks are not reported or are ignored |
| `{"op":"type","text":T}` | the user enters `T` at the input line (default `%sub`; plain text goes to the current world) |
| `{"op":"game","text":T}` | the current world sends line `T`: run triggers and hooks, then show the line as rewritten unless gagged |

| Event | Meaning |
|---|---|
| `{"ev":"show","text":S}` | `S` appears on screen: output, game lines, messages (`% ...`). Plain text, no markup. Do not report the echo of typed input |
| `{"ev":"send","text":S}` | `S` is sent to the current world |
| `{"ev":"error","text":S}` | the engine failed (a panic, for instance); the case fails |
| `{"ev":"done"}` | the request is finished |

Events are reported in the order they happen. A request must finish within 20 seconds.
