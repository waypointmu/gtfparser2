# Macros

A macro is a named piece of script. It is the thing everything else is built from: your own
commands, [triggers](triggers.md), [hooks](hooks.md) and [key bindings](keys.md) are all macros
with different options. All commands here are built in.

- [/def](#def) define
- [/edit](#edit) change
- [/list](#list) show
- [/undef](#undef), [/undefn](#undefn), [/purge](#purge) remove
- [/@name and /!name](#name-and-name) call a built-in, negate a result
- Saving them: [/save](files.md#save) and the [/save* shorthands](../gtflib/definitions.md#saving-definitions)

Guide: [macros and control flow](../../guides/tfscripting.md#2-macros-and-control-flow).

## How macros work

`/def name = body` creates a macro; `/name` runs it. In the body:

- `%;` separates commands.
- `%1`, `%2` ... are the arguments, `%*` all of them, `%#` how many, `%{1-default}` the first one or
  a default.
- A line that starts with `/` is a command; anything else is sent to the game.

```tf
/def greet = wave %1%; /echo You greeted %{1-nobody}.
```

```session
> /greet Ann
>> wave Ann
You greeted Ann.
```

Names ignore case. Defining a name again replaces the old macro and says so. A macro of your own may
take the name of a built-in command; [`/@name`](#name-and-name) still reaches the built-in.

## /def

```text
/def [options] [name] [= body]
```

Returns the macro's number, or 0 if nothing was defined. The name may be left out, which is normal
for triggers and hooks. The body starts after the first `=`.

Option values are written against the letter (`-p5`, not `-p 5`). Quote a value that holds spaces
with `'`, `"` or a backquote.

| Option | Meaning | Default |
|---|---|---|
| `-t<pattern>` | [trigger](triggers.md): run when a line matches | |
| `-h'EVENT [pattern]'` | [hook](hooks.md): run on an event | |
| `-b<keys>` | [bind](keys.md#bind) to a key sequence | |
| `-B<name>` | bind to a named key; old form, warns | |
| `-m<style>` | pattern style: `glob`, `regexp`, `simple`, `substr` | `%matching` (`glob`) |
| `-p<n>` | priority; higher is tried first | 1 |
| `-c<n>` | percent chance that it runs | 100 |
| `-n<n>`, `-1` | run this many times, then remove itself | unlimited |
| `-F` | fall through: let lower-priority matches run too | off |
| `-w<world>` | only for that world; `-w` alone means the current one | any |
| `-T<pattern>` | only for worlds whose type matches | any |
| `-E<expr>` | only while the expression is true | |
| `-a<attrs>`, `-f<attrs>` | [show the matched line](triggers.md#attributes) this way | |
| `-P<n><attrs>` | style one part of the line (regexp group `n`; none = whole match) | |
| `-A<attrs>` | only for lines that already have exactly these attributes | |
| `-i`, `-I` | invisible: left out of `/list`, `/purge`, `/save` | off |
| `-q` | quiet: running it does not count as a match | off |

```tf
/def -t"* waves." -p5 -aB back = wave %1
```

```session
> /list back
% 414: /def -p5 -aB -mglob -t'* waves.' back = wave %1
<< Ann waves.
>> wave Ann
Ann waves.
```

(The number depends on how many macros were made before.)

Pitfalls:

- A name cannot start with `#`, `@`, `!` or `/`, contain a blank, or be a keyword such as `if` or
  `set`.
- A new unnamed macro never replaces an older one, so loading a file twice can double its unnamed
  triggers. Give them names.
- With `%redef` off, redefining a name fails instead of replacing.

```tf
/def a = /echo 1
```

```session
> /def a = /echo 2
% DEF: Redefined macro a
> /set redef=off
> /def a = /echo 3
% DEF: macro a already exists
> /a
2
```

## /edit

```text
/edit [options] name [= body]
```

Changes only the parts you give and keeps the rest and the number. Takes the options of
[`/def`](#def).

```tf
/def -p3 greet = /echo hi
```

```session
> /edit greet = /echo hello
> /edit -p7 greet
> /greet
hello
> /edit nosuch = x
% EDIT: macro nosuch does not exist
```

## /list

```text
/list [-s] [-S] [-u] [-i | -I] [def options] [name pattern] [= body pattern]
```

Shows macros as `/def` lines. Any `/def` option narrows the list: `/list -t*` shows triggers,
`/list -h` hooks, `/list -b` bindings. All conditions given must match.

| Option | Meaning |
|---|---|
| `-s` | short form |
| `-S` | sort by name |
| `-u` | add use counts |
| `-i` | include invisible macros (those of the script library) |
| `-I` | only invisible ones |

Returns the number of the last macro listed, 0 if none.

```tf
/def hp_low = flee
/def -t"You are hungry." eat = eat bread
```

```session
> /list hp*
% 414: /def hp_low = flee
> /list -s -t* eat
% 415: (trig) 'You are hungry.' eat
```

For lists by kind use [`/listtrig`, `/listgag`](../gtflib/definitions.md#listing) and friends.

## /undef

```text
/undef name|#number ...
```

Removes macros. Returns how many it removed and warns about each name it did not find.

```tf
/def a = /echo a
```

```session
> /undef a b
% UNDEF: Macro "b" was not defined.
> /a
% a: no such command or macro
```

To remove a trigger by its pattern use [`/untrig`](../gtflib/definitions.md#untrig).

## /undefn

```text
/undefn number ...
```

Removes by number, which is how to remove an unnamed macro. Find the number with `/list`.

```tf
/def -t"noise" = /echo noise heard
```

```session
> /list -t*
% 414: /def -p1 -mglob -t'noise' = /echo noise heard
> /undefn 414
<< noise
noise
```

## /purge

```text
/purge [def options] [name pattern] [= body pattern]
```

Removes everything that [`/list`](#list) with the same arguments would show, and returns the count.
With no argument it removes **all** your visible macros. Invisible ones, such as the script
library's, stay.

```tf
/def tmp1 = /:
/def tmp2 = /:
```

```session
> /purge tmp*
> /list tmp*
```

## /@name and /!name

`/@name` runs the built-in command `name` even when a macro has taken its name. `/!name` runs a
command and reverses its result: success becomes failure.

```tf
/def echo = /@echo mine: %*
```

```session
> /echo hi
mine: hi
> /@echo hi
hi
```

See also [`/not`](../gtflib/base.md#not).

## See also

[Triggers](triggers.md), [hooks](hooks.md), [keys](keys.md),
[protecting a macro](system.md#protect), [guide: defining and removing
macros](../../guides/tfscripting.md#defining-and-removing-macros).

## Further reading

- [make helpers invisible](../../guides/tips-and-tricks.md#make-helpers-invisible)
