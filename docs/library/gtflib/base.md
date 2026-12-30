# Basics: loops, words and strings (`base.tf`)

**Loaded at start** with the script library. These are ordinary macros, so your own `/def` of the
same name replaces one.

- [/for](#for), [/not](#not), [/expr](#expr), [/toggle](#toggle)
- [/first, /rest, /last](#first), [/all_but_last](#all_but_last), [/nth](#nth)
- [/split](#split), [/escape](#escape), [/replace](#replace)
- [/require_once](#require_once), [/defaultkeys](keys.md#defaultkeys)

More word commands are in [lists](lists.md). Guide: [conditions and
loops](../../guides/tfscripting.md#conditions-and-loops).

Many of these print their answer when you type them. Use `$(...)` to capture it in a script.

## /for

```text
/for variable min max commands
```

Runs the commands with the variable at `min`, `min`+1, ... up to `max`. `min` and `max` may be
numbers or variable names. The variable is local to the loop. Inside a macro body write `%%i`, so that the variable is
substituted on each pass and not when the macro starts.

```tf
/def rows = /for i 1 3 /echo row %%i
```

```session
> /rows
row 1
row 2
row 3
```

Nested `/for` loops are awkward for the same reason; use a second macro for the inner loop or
[`/while`](../builtin/control.md#while).

## /not

```text
/not command
```

Runs the command and reverses its status.

```tf
/def demo = /not /false%; /echo %?
```

```session
> /demo
1
```

## /expr

```text
/expr expression
```

Evaluates and prints an [expression](../../guides/tfscripting.md#3-expressions).

```session
> /expr 1 + 2 * 3
7
> /expr 7 / 2
3
> /expr 7 / 2.0
3.5
```

## /toggle

```text
/toggle variable
```

Flips a variable between 0 and 1. An unset variable counts as off.

```session
> /set afk=0
> /toggle afk
> /set afk
% afk=1
```

<a id="first"></a><a id="rest"></a><a id="last"></a>

## /first, /rest, /last

```text
/first word ...
/rest word ...
/last word ...
```

The first word, everything after it (spacing kept), and the last word. Quotes are ordinary
characters.

```tf
/def demo = /echo [$(/first a b c)] [$(/rest a b c)] [$(/last a b c)]
```

```session
> /demo
[a] [b c] [c]
> /first "a b" c
"a
```

## /all_but_last

```text
/all_but_last word ...
```

```session
> /all_but_last a b c
a b
```

## /nth

```text
/nth n word ...
```

The `n`th word, counting from 1; empty if there is none.

```session
> /nth 2 a b c
b
```

## /split

```text
/split left=right
```

Splits at the first `=` and trims both sides. The parts are in `%P1` and `%P2`; nothing is printed.
`/require tintin.tf` replaces this command with one that splits the screen.

```tf
/def demo = /split  hp  = 40 = 50 %; /echo [%P1] [%P2]
```

```session
> /demo
[hp] [40 = 50]
```

## /escape

```text
/escape characters text
```

Puts a backslash before each of the characters, and before backslashes. Useful to make text safe
inside a quoted pattern.

```session
> /escape * a*b
a\*b
```

## /replace

```text
/replace old new text
```

Replaces every `old` with `new`. Both are single words; use
[`replace()`](../builtin/functions-strings.md#replace) for anything else.

```session
> /replace a o banana
bonono
```

## /require_once

```text
/require_once file
```

[`/load -o`](../builtin/files.md#load): skip a file already loaded in any way, whether or not it has
a `/loaded` line.

## Settings the library provides

| Name | Value |
|---|---|
| `%maxpri` | the highest priority, 2147483647 |
| `%pi`, `%e` | the constants |
| `%tf_stdlib_id` | the library's version |
| `${MACROFILE}`, `${HILITEFILE}`, `${GAGFILE}`, `${TRIGFILE}`, `${BINDFILE}`, `${HOOKFILE}`, `${WORLDFILE}`, `${LOGFILE}` | default file names, `~/tiny.macros` and so on |

```session
> /eval /echo -- ${MACROFILE}
~/tiny.macros
> /eval /echo %pi
3.14159265358979
```

A file `local.tf` in the library directory is loaded after the library, for site settings.
