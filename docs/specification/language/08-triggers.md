# 08. Triggers

A macro with `-t` runs when a line from a world (or given to `/trigger`) matches. `/trigger text`
runs the same selection on `text`.

**LTRG-1** A trigger runs with the line as its argument text: `%*`, `%1`…, `%#`, `%-n`; regexp
triggers also get captures. `%0` is the name, or `#number`.
`-t"* tells you *"`: `/trigger Bob tells you hi  there` with
`[%1][%2][%3][%*][%#][%0][%-2]` => `[Bob][tells][you][Bob tells you hi  there][5][a][you hi  there]`
; an unnamed one prints `#751`-style names.

**LTRG-2** Order: higher priority first (`-p`, default 1); at equal priority fall-through (`-F`)
before others; among fall-through ones newer before older.
`a`, then `b`, both `-p1 -F` => `b` runs first.

**LTRG-3** All matching fall-through macros run. The first priority with a matching non-fall-through
macro is the last one considered; among the matching non-fall-through macros of that priority exactly
one is chosen at random and runs after the fall-through ones.
`A(-p2 -F) B(-p1) C(-p1) D(-p1 -F) E(-p0 -F)` => `A`, `D`, then B or C; never E.

**LTRG-4** `-n N` removes the macro after N runs; `-c P` runs with P percent chance (0 never). With
`-n2` three matching lines run it twice.

**LTRG-5** `-E expr` must be true at match time.

**LTRG-6** `%borg` off: no trigger bodies run.

**LTRG-7** `/trigger` returns the number of non-quiet (`-q` excluded) non-empty bodies run: bodies
`-q /echo q`, empty, and `/echo c` => `c`, `q`, status 1; with borg off 0.

**LTRG-8** A macro removed during a pass does not run later in that pass.
`a(-p2 -F) = /undef b`, `b(-p1 -F) = /echo B-ran`: `/trigger go` prints nothing.

## On received lines

**LTRG-9** Trigger output appears before the line that caused it; the line is shown (as possibly
rewritten) after the bodies ran.

**LTRG-10** `-w<world>` restricts a trigger to that world; unrestricted ones apply to all. A trigger
for another world does not run.

**LTRG-11** `/trigger` with no current world considers only unrestricted macros; `-w<name>` considers
only that world's.


**LTRG-12** `/gag pattern` defines a gagging trigger: the line is not shown; other matching triggers
still run.

**LTRG-13** `/gag` and `/hilite` split at the first `=`: `/gag x = y` gags `x` with body `y`.
`/trigpc priority chance pattern = body` defines a trigger with that priority and chance.

**LTRG-14** `substitute(text)` replaces the received line. Outside a trigger it returns 0 and warns
`not called from trigger` [literal].

**LTRG-15** After a rewrite, **later triggers match the new text**, not the original.
`a(-p5) = substitute("has new text")`, `b(-p4, "*old*")`, `c(-p3, "*new*")`, `d(-p2, "*")`, all `-F`;
line `an old line`: `b` does not run; `c` and `d` get `has new text`; the screen shows `has new text`.


**LTRG-16** The body that calls `substitute()` keeps its own parameters: after it, `%*` and `%2` are
still the original line's (`an old line`, `old`).

**LTRG-17** `-a` attributes (and `-ag` gag) apply to the line when the macro is selected, even if the
chance roll fails or `%borg` is off; `%gag` / `%hilite` off disable them.

**LTRG-18** `-A attrs` matches only lines carrying exactly those attributes; `-P` colours matched
parts of the line and requires regexp.

**LTRG-19** Rate limit: more than about `%max_trig` runs within about 10 seconds sets `%borg` off with
`Trigger rate exceeded %max_trig (N) in less than 10s.  Setting %borg off.` [literal]
The boundary is not exact: `tf` refused the run number N inside one macro, and allowed N+1
separately typed runs. Tests must use a count well above N.

**LTRG-20** Prompts (unterminated server lines) do not run triggers; they go to hook PROMPT.
