# Control flow and evaluation

Decisions, loops, return values, running text as code and handling errors. All built in.
`/for`, `/not`, `/expr` and `/toggle` come from the [script library](../gtflib/base.md).

- [/if](#if), [/while](#while), [/foreach](#foreach), [/break](#break)
- [/return](#return), [/result](#result), [/exit](#exit), [/true, /false and /:](#true)
- [/test](#test), [/eval](#eval)
- [/try, /catch and /throw](#try)

Guide: [conditions and loops](../../guides/tfscripting.md#conditions-and-loops),
[results and status](../../guides/tfscripting.md#results-and-status),
[expressions](../../guides/tfscripting.md#3-expressions),
[errors](../../guides/tfscripting.md#errors).

Every command leaves a **status** in `%?`: usually 1 for success and 0 for failure. `/if` and
`/while` test either an expression in `( )` or the status of a command.

<a id="if"></a><a id="elseif"></a><a id="else"></a><a id="endif"></a><a id="then"></a>

## /if, /elseif, /else, /endif, /then

```text
/if (expression) commands [/elseif (expression) commands] [/else commands] /endif
/if /command %; /then commands %; /endif
```

Inside a macro, separate the parts with `%;`. Do not write `%;` straight after `(expression)`: that
is an empty statement, which sends an empty line to the game.

```tf
/def hp = \
    /if ({1} < 20) \
        flee%; \
    /elseif ({1} < 50) \
        rest%; \
    /else \
        /echo Fine.%; \
    /endif
```

```session
> /hp 10
>> flee
> /hp 40
>> rest
> /hp 90
Fine.
```

<a id="while"></a><a id="done"></a><a id="do"></a>

## /while, /done, /do

```text
/while (expression) commands /done
```

Repeats while the expression is true. A loop that runs too long is stopped by `%max_instr`.

```tf
/def count = /let i=1%; /while (i <= {1}) /echo %i%; /test ++i%; /done
```

```session
> /count 3
1
2
3
```

To count between two numbers there is [`/for`](../gtflib/base.md#for).

## /foreach

```text
/foreach name[,value] in expression %; commands %; /done
```

Runs the commands for each item of a [list, set or queue](functions-data.md), or each key and value
of a map. It loops over a copy, so changing the container inside does not affect the loop.

```tf
/def demo = \
    /foreach name,hp in map_new("orc", 12, "elf", 30) %; \
        /echo %name has %hp%; \
    /done
```

```session
> /demo
orc has 12
elf has 30
```

## /for_range

```text
/for_range name first last body
```

Runs the body with the local variable `name` going from `first` to `last`, both whole numbers. It is
built in and does not need the library's [`/for`](../gtflib/base.md#for).

```tf
/def rows = /for_range i 1 3 /echo row %%i
```

```session
> /rows
row 1
row 2
row 3
```

## /break

```text
/break [n]
```

Leaves the innermost `n` loops (default 1).

```tf
/def demo = /let i=0%; /while (1) /test ++i%; /if (i > 3) /break%; /endif%; /echo %i%; /done
```

```session
> /demo
1
2
3
```

## /return

```text
/return [expression]
```

Leaves the macro with a value (default 0). The value is the status, and what you get when you call
the macro as a function, `name()`.

```tf
/def double = /return {1} * 2
/def demo = /echo $[double(21)]
```

```session
> /demo
42
```

## /result

```text
/result [expression]
```

Like [`/return`](#return), but also prints the value when the macro was run as a command rather than
as a function. Use it for macros that work both ways.

```tf
/def double = /result {1} * 2
/def demo = /echo twice is $[double(4)], and $(/double 5)
```

```session
> /double 4
8
> /demo
twice is 8, and 10
```

`$(command)` captures what a command prints.

## /exit

```text
/exit
```

In a file being loaded, stops loading that file. It does not leave the program; that is
[`/quit`](system.md#quit).

```tf
/echo first
/exit
/echo never
```

```session
first
```

<a id="true"></a><a id="false"></a><a id=":"></a>

## /true, /false, /:

`/true` and `/:` succeed, `/false` fails. `/:` is a handy "do nothing".

```tf
/def demo = /false%; /echo %?%; /true%; /echo %?
```

```session
> /demo
0
1
```

## /test

```text
/test expression
```

Evaluates an [expression](../../guides/tfscripting.md#3-expressions) for its effect or its status.
Assignment inside expressions is `:=`; `=` compares.

```tf
/def demo = /test total := 6 * 7%; /echo %total
```

```session
> /demo
42
```

`/( ... )` is the same as `/test`, and lets an expression run over several lines.
[`/expr`](../gtflib/base.md#expr) prints the value.

## /eval

```text
/eval [-s0] text
```

Substitutes `text` and then runs it as a macro body. `-s0` runs it without substituting. Never give
it text that came from the game: that would let another player run commands on your client.

Whether a line is a command or text for the game is decided before substitution, so `/eval %{cmd}`
typed at the input line sends the text of `cmd` to the game. Use it inside a macro, as here.

```tf
/set cmd=/echo from a variable
/def run = /eval %{cmd}
```

```session
> /run
from a variable
> /eval /echo $[2 + 3]
5
> /eval -s0 /echo $[2 + 3]
$[2 + 3]
```

<a id="try"></a><a id="catch"></a><a id="throw"></a><a id="endtry"></a>

## /try, /catch, /throw, /endtry

```text
/try %; commands %; /catch [name] %; commands %; /endtry
/throw text
```

If a command in the `/try` part hits an error, the `/catch` part runs instead of the message being
shown. `name` is a map with `message`, `kind`, `file` and `line`. `/throw` raises an error yourself.
A command that merely fails (status 0) is not an error.

```tf
/def demo = \
    /try %; \
        /throw no gold%; \
        /echo not reached%; \
    /catch e %; \
        /echo %{kind-caught}: $[map_get(e, "message")] ($[map_get(e, "kind")])%; \
    /endtry
```

```session
> /demo
caught: no gold (throw)
> /throw boom
% THROW: boom
```

## See also

[Waiting](waiting.md) (`/await`), [processes](processes.md), [files](files.md).

## Further reading

- [keep game text out of /eval](../../guides/tips-and-tricks.md#keep-game-text-out-of-eval)
