# Variables

All commands here are built in.

- [Using variables](#using-variables), [variables the engine reads](#variables-the-engine-reads)
- [/set](#set), [/let](#let), [/ref](#ref), [/unset](#unset), [/listvar](#listvar)
- [/setenv](#setenv), [/export](#export)
- [/shift](#shift), [/lockset](#lockset), [hiding and locking](#hiding-and-locking-a-variable)

Guide: [variables](../../guides/tfscripting.md#variables), [substitution](../../guides/tfscripting.md#substitution).

## Using variables

`%name` or `%{name}` inserts a variable into a macro body. `%{name-default}` gives a default when
it is empty. In an [expression](control.md#test) write the name alone: `count + 1`. `$[...]`
inserts the result of an expression into text, and `${name}` the body of a macro.

`/set` makes a **global** variable, seen everywhere. `/let` makes a **local** one that disappears
when the macro returns. A line you type is not substituted, so use a macro or
[`/eval`](control.md#eval) to look inside a variable.

```tf
/set hp=100
/def hurt = /set hp=$[hp - {1}]%; /echo HP is %{hp}.
```

```session
> /hurt 30
HP is 70.
> /set hp
% hp=70
```

Each world also has its own set of variables: `/set -w<world> name=value`.

## /set

```text
/set name=value
/set name value
/set name
/set
```

With a value, sets the global. After `=` leading spaces are part of the value (the example gives 2: a space and `x`). With only a
name it shows the value and returns 1, or 0 if it is not set. `/set` alone does nothing. Names are
letters, digits and `_`, not starting with a digit.

```tf
/def demo = /set a= x %; /echo $[strlen(a)]
```

```session
> /demo
2
> /set nosuch
% nosuch not set globally
> /set 1x=2
% SET: illegal variable name: 1x
> /set b =v
% SET: Warning: '=' following space is part of value.
> /set b
% b==v
```

The last example shows a common slip: no space may go before `=`.

## /let

```text
/let name=value
/let name
```

A local variable of the running macro. Macros it calls can see it.

```tf
/def show = /echo show sees [%x]
/def demo = /let x=1%; /show
```

```session
> /demo
show sees [1]
> /show
show sees []
```

Hiding a global with `/let` warns:

```tf
/set x=global
/def demo = /let x=local%; /echo %x
```

```session
> /demo
% demo: Warning:  Local variable "x" overshadows global variable of same name.
local
```

## /ref

```text
/ref local=name
```

Makes `local` a local name for the variable `name`, so a macro can change a variable of its caller.

```tf
/def incr = /ref n=%{1}%; /test ++n
/def demo = /let tries=5%; /incr tries%; /echo tries is %{tries}
/set hits=0
```

```session
> /incr hits
> /set hits
% hits=1
> /demo
tries is 6
```

`name` is the variable that `%{name}` would read at that point: a local of this macro or a caller,
else the global, which is made when first assigned. `/ref n=n` means the outer `n`, and a reference to
a reference reaches the real variable.

The reference lasts as long as a `/let` local made in the same place. `/ref` again points it
elsewhere; `/let` writes through it; `/set` and `/unset` of the local's name act on the global of
that name, as they do beside any local. It gives no extra rights: each read and write is checked as
one of the real variable by the code making it, and code of another lane or a jail does not see it.

## /unset

```text
/unset name
```

Removes a global. Returns 1 if there was one. Some special variables cannot be removed.

```session
> /set a=1
> /unset a
> /set a
% a not set globally
> /unset histsize
% UNSET: histsize must be a positive integer, so can not be unset.
```

## /listvar

```text
/listvar [-s] [glob]
```

Shows globals, sorted. `-s` shows only the names. Returns how many.

```session
> /set zz_a=1
> /set zz_b=two words
> /listvar zz_*
/set zz_a=1
/set zz_b=two words
> /listvar -s zz_*
zz_a
zz_b
```

## /setenv

```text
/setenv name=value
```

Like [`/set`](#set), and also passes the variable to shell commands ([`/sh`](system.md#sh)).

```session
> /setenv GREETING=hello
> /set GREETING
% GREETING=hello
```

## /export

```text
/export name
```

Marks an existing global to be passed to shell commands.

```session
> /set PAGE=1
> /export PAGE
> /export nosuch
% EXPORT: nosuch not defined.
```

## /shift

```text
/shift [n]
```

Inside a macro, drops the first `n` arguments (default 1), so `%1` becomes the next one.

```tf
/def each = /while ({#}) /echo - %1%; /shift%; /done
```

```session
> /each a b c
a
b
c
```

## /lockset

```text
/lockset name
```

Protects a global from being changed by scripts that run with lower rights. It does not stop you.
See [security](system.md#security).

```session
> /set zz=1
> /lockset zz
> /set zz=2
> /set zz
% zz=2
```

See also [hiding and locking a variable](#hiding-and-locking-a-variable).

## Variables the engine reads

The most useful settings. Change them with [`/set`](#set).

| Variable | Default | Does |
|---|---|---|
| `matching` | `glob` | default [pattern style](triggers.md#patterns) |
| `borg` | on | triggers run |
| `gag`, `hilite` | on | gags and highlights apply |
| `hiliteattr` | `B` | the style `/hilite` uses |
| `hook` | on | hook bodies run |
| `gpri`, `hpri` | 0 | priority of `/gag` and `/hilite` |
| `redef` | on | a name may be redefined |
| `sub` | `off` | substitute typed lines |
| `max_trig` | 1000 | trigger runs in ten seconds before `borg` goes off |
| `max_recur` | 100 | how deep macros may call each other |
| `max_instr` | 1000000 | statements one command may run |
| `histsize` | 1000 | lines of history per world |
| `quiet` | off | fewer messages |
| `mecho`, `qecho`, `kecho` | off | show what macros, quotes and typed lines run; see [debugging](../../guides/debugging.md) |

```session
> /set borg
% borg=on
> /set matching
% matching=glob
> /set hiliteattr
% hiliteattr=B
> /set max_instr
% max_instr=1000000
```

## Hiding and locking a variable

An administrator (or the system) can keep a variable from the ranks below, in two ways:

| Command | Lower ranks can read it | Lower ranks can change it |
|---|---|---|
| `/protect -l private name` | no | no |
| `/protect -l lock name` | yes | no |
| [`/lockset name=value`](#lockset) | yes | no |

See [`/protect`](system.md#protect) for the command and [ranks](system.md#security) for who is
below whom. In this example the lines marked `admin>` run with an administrator's rights, as lines
in an administrator's file would; lines marked `>` are typed by the player.

```session
admin> /set apikey=s3cret
admin> /protect -l private apikey
admin> /def keysize=/echo the key has $[strlen(apikey)] characters
> /eval /echo key: [%apikey]
key: []
> /set apikey
% apikey not set globally
> /set apikey=mine
% permission denied: apikey is protected by admin (private)
> /unset apikey
% UNSET: permission denied: apikey is protected by admin (private)
> /listvar apikey
> /eval /echo $[var_exists("apikey")] $[strlen(apikey)]
0 0
> /keysize
the key has 6 characters
```

To the player the variable reads as empty and unset, and cannot be set or unset. The
administrator's own macro still reads it, even when the player is the one who calls it. The rule
applies as well to a variable that already exists, and to one created after the rule.
Making a local or a [`/ref`](#ref) of the same name opens nothing: the local is the player's own,
and commands that look at the global still treat it as private.

### What private does not hide

- **What the administrator's code does with the value.** If a macro prints it, the player sees it
  on screen and in [`/recall`](output.md#recall). If a macro copies it to another variable, the copy
  is an ordinary variable; protect that one too.
- **Text written in a macro.** `/list` shows a macro's body, so a value typed into a body is visible
  unless the macro is private as well.
- **Answers about the value.** A command that compares the value with what the caller passes, and is
  exported to lower ranks, lets them test guesses.
- **That the name is taken.** The refusal names the variable and says it is private.

```session
admin> /set apikey=s3cret
admin> /protect -l private apikey
admin> /def leak=/set copy=%apikey
> /leak
> /set copy
% copy=s3cret
admin> /def fixed=/echo the key is s3cret
> /list fixed
% 415: /def fixed = /echo the key is s3cret
```

A rule on a variable holds for every name `var_alias()` gives it, and `var_alias()` refuses a name
that is locked or private to the caller, whether or not it is set yet.

If the variable is also put in the environment (`/setenv`), treat it as readable by shell commands.

## See also

[`/toggle`](../gtflib/base.md#toggle), [`/isvar`](../gtflib/definitions.md#isvar),
[`var_exists()`](functions-script.md#var_exists), [guide: variables](../../guides/tfscripting.md#variables).
