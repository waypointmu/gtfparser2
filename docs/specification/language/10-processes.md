# 10. Timers and processes

`/repeat` and `/quote` create timed processes; their runs happen between other commands, when the
host lets time pass.

**PRC-1** `/repeat [options] count command`: count is a positive integer or `i` (forever). Without
options the first run is one delay after creation; the delay defaults to `%ptime`; `-N` sets it in
seconds (decimals or `h:m[:s]`).
`/repeat -0.2 3 /t` => three runs of `t`.

**PRC-2** `-n` runs the first one at once.

**PRC-3** `-S` runs all iterations immediately, no process. `/repeat -S 2 /echo sync` => `sync` twice.


**PRC-4** Each run substitutes the command again (so one written in a body is substituted twice).
`/repeat -S 3 /echo r %%?` at file level => `r %?` three times.

**PRC-5** Errors: `invalid repeat count (0)`, `invalid repeat count (x /ec)` (first five characters)
[literal, prefixed `REPEAT:`].

**PRC-6** A process has a positive integer id, returned by the command; `%?` holds it.
`/kill id` stops it; unknown: `no process 99` [literal]. `/ps` lists processes.
`/ps` prints `tf`'s table (layout: core PROC-08).

**PRC-7** `-w<world>` sends the command's plain text to that world; `-P` runs on each prompt instead
of on time.

**PRC-8** `/quote [options] [prefix]C source` produces prefix + each line of source, where C is `'`
(file), `!` (shell), `` ` `` (output of a command) or `#` (recall). `-S` does it at once. With a blank
prefix lines are sent to the world, else run as a command line.
``/quote -S /echo A: `/echo one%; /echo two`` => `A: one`, `A: two`
`/quote -S /echo got: !printf 'l1\nl2\n'` => `got: l1`, `got: l2`

**PRC-9** Quote characters in the command's output are kept: `` `/echo "q" `` => `"q"`.

**PRC-10** In the `` ` `` form the command is run with substitution: written inside a macro it is
substituted twice. ``q = /quote -S /echo p: `/echo x%%y``, `/q` => `p: x`.

**PRC-11** Without `-S` one line is produced per delay.

**PRC-12** A process runs with no access to the caller's locals or parameters.
