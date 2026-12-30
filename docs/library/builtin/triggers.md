# Triggers, gags and highlights

A trigger is a [macro](macros.md) with a pattern (`/def -t`). When a line from the game matches,
it can run commands, restyle the line, hide it or rewrite it.

- [How triggers are chosen](#how-triggers-are-chosen)
- [Patterns](#patterns), [captured text](#captured-text), [attributes](#attributes)
- [/gag](#gag), [/hilite](#hilite), [/trigpc](#trigpc)
- [/substitute](#substitute), [/trigger](#trigger)
- Shorthands from the script library: [`/trig`, `/trigp`, `/partial`,
  `/untrig`](../gtflib/definitions.md)

Guide: [triggers and patterns](../../guides/tfscripting.md#4-triggers-and-patterns).

## A first trigger

```tf
/def -t"* tells you *" bell = /echo -aB Message from %1.
```

```session
<< Ann tells you hello
Message from Ann.
Ann tells you hello
```

The trigger runs before the line is shown.

## How triggers are chosen

1. Triggers are tried from the highest priority (`-p`, default 1) down.
2. Every matching **fall-through** (`-F`) trigger runs.
3. The first matching trigger that is not fall-through sets a floor. Fall-through triggers at that
   priority still run; **one** of the ordinary ones at that priority is picked at random; nothing
   below runs.

```tf
/def -p5 -F -t"*gold*" note = /echo note: gold
/def -p3 -t"*gold*" take = get gold
/def -p1 -t"*gold*" never = /echo not reached
```

```session
<< You see gold.
note: gold
>> get gold
You see gold.
```

Other conditions can rule a trigger out: `-w` world, `-T` world type, `-E` expression, `-c` chance,
`-A` line attributes. `-n` and `-1` remove it after it has run that many times.

```tf
/def -1 -t"Welcome*" greet = say hi all
/set afk=0
/def -E'afk' -t"* waves." busy = say brb
```

```session
<< Welcome to the game.
>> say hi all
Welcome to the game.
<< Welcome to the game.
Welcome to the game.
<< Ann waves.
Ann waves.
> /set afk=1
<< Ann waves.
>> say brb
Ann waves.
```

Matching can be switched off altogether with `/set borg=off` (gags and highlights have their own
switches, `%gag` and `%hilite`). A flood of matches also switches `%borg` off: see
[`%max_trig`](variables.md#variables-the-engine-reads).

## Patterns

Set the style with `-m`, or for all with `/set matching=...`.

| Style | Rules |
|---|---|
| `glob` (default) | the whole line must match; `*` any text, `?` one character, `[a-z]` a set, `{a\|b}` one of these words; case is ignored |
| `regexp` | PCRE, matches anywhere unless anchored with `^` `$`; case matters only if the pattern has a capital |
| `substr` | the text appears anywhere |
| `simple` | the whole line equals the text |

```tf
/def -t"{ann|bob} *" who = /echo from a friend
/def -mregexp -t"^HP: (\d+)/(\d+)" hp = /echo %P1 of %P2
```

```session
<< Ann jumps.
from a friend
Ann jumps.
<< HP: 40/100
40 of 100
HP: 40/100
```

More: [guide: pattern styles](../../guides/tfscripting.md#pattern-styles).

## Captured text

In the body, the line's words are the arguments: `%1`, `%2`, `%*` the whole line. With a glob, `%1`
is the first word of the line, not the first `*`. After a regexp, `%P1` ... are the groups, `%PL`
the text before the match and `%PR` the text after it.

```tf
/def -t"* gives you *" got = /echo first=%1 rest=%-3
/def -mregexp -t"(\d+) coins" n = /echo [%PL][%P1][%PR]
```

```session
<< Ann gives you a cake
first=Ann rest=a cake
Ann gives you a cake
<< You find 12 coins here
[You find ][12][ here]
You find 12 coins here
```

Text from the game is never run as script just by being captured. Do not pass it to
[`/eval`](control.md#eval).

## Attributes

`-a<attrs>` styles the whole line, `-P` part of it. Attribute letters may be written together
(`-aBu`); colours are separated by commas (`-aB,Cred`).

| Code | Effect |
|---|---|
| `n` | none |
| `B` `u` `r` `d` `f` `i` `b` | bold, underline, reverse, dim, flash, italic, bell |
| `g` | gag: do not show |
| `h` | the style in `%hiliteattr` (bold by default) |
| `G` `L` `A` | do not record in history, in logs, as activity |
| `C<colour>`, `Cbg<colour>` | text and background colour, e.g. `Cred`, `Cbgblue`, `Crgb520`, `C255,128,0` |

## /gag

```text
/gag
/gag pattern [= body]
```

With a pattern, hides matching lines (and runs `body`, if given). With none, switches all gags on.
The new trigger's priority is `%gpri`. Returns its number. The pattern cannot contain `=`.

```tf
/def setup = /gag *advert*
```

```session
> /setup
<< an advert here
<< news
news
```

Remove with [`/nogag`](../gtflib/definitions.md#nogag).

## /hilite

```text
/hilite
/hilite pattern [= body]
```

Like `/gag`, but shows matching lines in `%hiliteattr` (bold). Priority `%hpri`.

```tf
/def setup = /hilite *dragon* = /echo (a dragon!)
```

```session
> /setup
<< A dragon lands.
(a dragon!)
A dragon lands.
```

Remove with [`/nohilite`](../gtflib/definitions.md#nohilite).

## /trigpc

```text
/trigpc priority chance pattern [= body]
```

Makes an unnamed trigger with a priority and a percent chance.

```tf
/def setup = /trigpc 5 100 *bell* = /echo ding
```

```session
> /setup
<< the bell rings
ding
the bell rings
> /trigpc x 1 a
% TRIGPC: invalid or missing numeric argument
```

## /substitute

```text
/substitute [-a<attr>] [-p] text
```

Inside a trigger or hook, replaces the line being processed. `-p` reads
[`@{...}` codes](output.md#echo), `-a` styles the new text. The function
[`substitute()`](functions-output.md#substitute) does the same.

```tf
/def -t"* waves." wv = /substitute %1 waves (again).
```

```session
<< Ann waves.
Ann waves (again).
```

Lower fall-through triggers see the new text.

## /trigger

```text
/trigger [-g] [-w[world]] [-h<event>] [-n | -l] text
```

Runs your triggers on `text`, to test them. The text itself is not shown. `-n` or `-l` only lists
which would run. `-g` uses only triggers not tied to a world, `-w` those of one world. `-h` runs
[hooks](hooks.md) of an event instead.

```tf
/def -t"You are hungry." eat = eat bread
```

```session
> /trigger You are hungry.
>> eat bread
> /trigger -n You are hungry.
% One of the following macros would be applied:
%            1 eat
% Text would have triggered 1 macro.
```

## See also

[Macros](macros.md), [hooks](hooks.md), [definitions helpers](../gtflib/definitions.md),
[guide: which triggers run](../../guides/tfscripting.md#which-triggers-run),
[guide: testing triggers](../../guides/tfscripting.md#testing-triggers),
[tips](../../guides/tips-and-tricks.md).

## Further reading

- [match less](../../guides/tips-and-tricks.md#match-less-get-less-surprise)
- [test a trigger without the game](../../guides/tips-and-tricks.md#test-a-trigger-without-the-game)
- [a trigger that ignores itself](../../guides/tips-and-tricks.md#one-trigger-that-ignores-itself)
- [do not slow the game down](../../guides/tips-and-tricks.md#do-not-slow-the-game-down)
