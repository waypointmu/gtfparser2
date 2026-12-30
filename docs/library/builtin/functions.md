# Functions

Functions are used in expressions: inside `$[...]`, in `/test`, `/if (...)`, `/while (...)`,
`/return` and `-E`. All functions are built into the engine. A library macro can be called like a
function too: see [the script library](../gtflib/README.md).

```tf
/def demo = /echo $[strlen("hello") * 2] $[toupper("ok")]
```

```session
> /demo
10 OK
```

| Page | Covers |
|---|---|
| [Strings and patterns](functions-strings.md) | cut, search, compare, pad, change case, regular expressions |
| [Numbers](functions-math.md) | arithmetic, random numbers |
| [Lists, maps and other containers](functions-data.md) | lists, maps, sets, queues, tables, pattern sets, JSON |
| [Worlds, screen and input line](functions-world.md) | connections, sending, screen size, editing the input line |
| [Output and colours](functions-output.md) | printing, attributes, ANSI |
| [Files and time](functions-files.md) | reading and writing, dates |
| [Scripts and applications](functions-script.md) | evaluation, macros, variables, events, waiting, storage, protocols, other languages |

## How to read the tables

`[x]` means an optional argument. Positions in strings and lists count from 0. A function that
needs something the application does not provide returns a fallback value and may print
`not supported by this client`. In the Result column, `(empty)` is the empty string.

Calling a function with the wrong number of arguments is an error before anything runs. A user macro
cannot replace a built-in function of TinyFugue; newer functions give way to a macro of your own
with the same name.

A built-in command can also be called as a function with one argument, its argument line:
`echo("hi")`, `set("a=1")`.

Guide: [expressions](../../guides/tfscripting.md#3-expressions),
[strings](../../guides/tfscripting.md#strings), [operators](../../guides/tfscripting.md#operators).
