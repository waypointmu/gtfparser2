# Benchmarks: tf, gtfparser1 and gtfparser2

Keep this file up to date: rerun after each performance change and replace the numbers, with the date.

gtfparser1 is the earlier GPL engine; gtfparser2 is this one.

Lower is better. 1 ms = 1,000 µs. Figures are per operation, the best of 5 runs.

## Read this first

- **Run:** 2026-12-29, 18:41 to 18:44, load average 4 to 6 on 10 cores. The quietest run so far; earlier figures were measured under much heavier load and were about twice as slow across all engines.
- Treat any gap under 1.3x as too close to call.
- **Short runs mislead.** Each measurement includes a one-time cost (about 0.1 ms). The `/eval` rows use only 1,000 operations.
- **tf's times include drawing on a terminal**, the others' do not.
- **Each engine uses its own library**: tf and gtfparser1 load tf's `stdlib.tf`, gtfparser2 loads gtflib.

## Startup, whole process

| Test | Operations per run | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|---:|
| start, load the library and 500 definitions | 1 | 5.0 ms | 7.6 ms | 6.0 ms |

Startup work (`/usr/bin/time -l`, best of 7; barely affected by load):

| | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|
| instructions | 55 M | 81 M | 49 M |
| peak memory | 5.1 MB | 11.3 MB | 12.2 MB |

About 16 M of gtfparser2's 49 M is any empty Go program. Instructions were measured again after the default keys
changed; the times and memory above are from before.

## Trigger matching, one game line

| Test | Operations per run | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|---:|
| no triggers | 20,000 | 4.92 µs | 3.02 µs | 2.21 µs |
| 10 triggers | 20,000 | 6.47 µs | 3.55 µs | 2.27 µs |
| 100 triggers | 20,000 | 20.0 µs | 5.57 µs | 2.31 µs |
| 500 triggers | 20,000 | 75.6 µs | 14.7 µs | 2.38 µs |
| 2,000 triggers | 20,000 | 302.4 µs | 46.4 µs | 2.56 µs |
| 2,000 triggers, 5% matching | 20,000 | 292.7 µs | 47.1 µs | 2.66 µs |
| 100 regex triggers | 20,000 | 14.4 µs | 4.46 µs | 2.52 µs |
| 500, 10% without fixed text | 20,000 | 71.7 µs | 14.8 µs | 4.07 µs |
| 500 sharing a prefix | 20,000 | 104.4 µs | 28.7 µs | 2.68 µs |
| one-shot triggers, 500 standing | 20,000 | 69.1 µs | 13.7 µs | 2.64 µs |

## Loops

| Test | Operations per run | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|---:|
| `/while`, trivial body | 100,000 | 0.11 µs | 0.61 µs | 0.06 µs |
| `/while` with integer adds | 1,000,000 | 0.14 µs | did not finish | 0.07 µs |
| `/for`, constant body | 100,000 | 0.09 µs | 0.68 µs | 0.06 µs |
| `/for` using its variable | 100,000 | 0.10 µs | 0.65 µs | 0.08 µs |
| `/for` inside `/for` | 100,000 | 0.11 µs | 0.69 µs | 0.07 µs |
| `/repeat -S` | 100,000 | 0.06 µs | 0.35 µs | 0.05 µs |
| `/while` with `/break` | 100,000 | 0.09 µs | 0.40 µs | 0.04 µs |
| `/if` / `/elseif` / `/else` | 100,000 | 0.21 µs | 1.36 µs | 0.18 µs |

## Macro and command calls

| Test | Operations per run | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|---:|
| trivial macro | 100,000 | 0.18 µs | 0.78 µs | 0.13 µs |
| 3 parameters | 100,000 | 0.22 µs | 0.91 µs | 0.15 µs |
| 10 calls deep | 20,000 | 0.81 µs | 2.53 µs | 0.61 µs |
| built-in command | 100,000 | 0.15 µs | 0.58 µs | 0.11 µs |
| macro replacing a built-in | 100,000 | 0.23 µs | 0.82 µs | 0.17 µs |
| recursion (fib) | 57,313 | 0.12 µs | 1.08 µs | 0.13 µs |

## Expressions, strings and variables

| Test | Operations per run | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|---:|
| arithmetic | 100,000 | 0.22 µs | 0.90 µs | 0.18 µs |
| `strlen`, `substr`, `strstr` | 100,000 | 0.30 µs | 0.95 µs | 0.26 µs |
| `replace` and `toupper` | 100,000 | 0.27 µs | 1.01 µs | 0.32 µs |
| `regmatch` with captures | 100,000 | 0.70 µs | 0.81 µs | 0.25 µs |
| substitution in a command | 100,000 | 0.29 µs | 0.74 µs | 0.24 µs |
| build a string with `strcat` | 10,000 | 0.33 µs | 1.18 µs | 0.14 µs |
| split a 4 KB line | 70,000 | 0.09 µs | 5.05 µs | 0.05 µs |
| `/send` built from variables | 20,000 | 5.96 µs | 10.3 µs | 3.49 µs |
| global write and read | 100,000 | 0.28 µs | 1.02 µs | 0.13 µs |
| same, 50 calls deep | 100,000 | 0.31 µs | 1.11 µs | 0.13 µs |

## Definitions and /eval

| Test | Operations per run | tf | gtfparser1 | gtfparser2 |
|---|---:|---:|---:|---:|
| `/def` the same macro again | 20,000 | 0.33 µs | 0.85 µs | 0.30 µs |
| `/def` then `/undef` | 20,000 | 0.54 µs | 1.28 µs | 0.68 µs |
| make and remove a trigger | 20,000 | 0.55 µs | 1.65 µs | 0.84 µs |
| `/eval`, new text each time | 1,000 | 0.54 µs | 1.60 µs | 0.64 µs |
| `/eval`, same text | 1,000 | 0.47 µs | 1.01 µs | 0.24 µs |

## Where gtfparser2 is behind tf

| Test | tf | gtfparser2 | |
|---|---:|---:|---|
| make and remove a trigger | 0.55 µs | 0.84 µs | 1.5x |
| startup | 5.0 ms | 6.0 ms | 1.2x (instructions 1.2x, memory 2.4x) |
| `/def` then `/undef` | 0.54 µs | 0.68 µs | 1.25x |
| `/eval` new text, `replace`, recursion | | | within 1.2x: level |

gtfparser1 stopped on the integer-add `/while` at its instruction limit (`%max_instr` 1,000,000).

## How to reproduce

From `conformance/`:

    go run . bench                                   # tf
    go run . bench -engine "<gtf2-adapter>" -stdlib -lib ../gtflib

`gtf2-adapter` is built from `cmd/gtf2-adapter`. Workloads are in `conformance/bench.go`.
