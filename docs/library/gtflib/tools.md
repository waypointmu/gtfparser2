# Editing helpers (`tools.tf`)

**Loaded on first use.** These put something into your input line so you can change and resubmit it;
they need an application with an input line, except `/name`.

- [/edmac](#edmac), [/reedit](#reedit), [/edvar](#edvar), [/edworld](#edworld), [/getline](#getline), [/name](#name)

The output markers `/pfxon` and friends are in [io](io.md#pfxon).

## /edmac

```text
/edmac name
```

Puts the macro's `/def` line in the input line.

## /reedit

```text
/reedit name
```

The same as `/edmac`.

## /edvar

```text
/edvar name
```

Puts `/set name=value` in the input line.

## /edworld

```text
/edworld name
```

Puts a `/test addworld(...)` line that recreates the world, **password included**, in the input
line.

## /getline

```text
/getline n
```

Puts line `n` of the input history in the input line.

## /name

```text
/name [new]
```

Sends the game command that renames your character (default: the world's character name), in the
form for TinyMUD style servers.

```tf
/def demo = /addworld -Ttiny.mush zz ann pw h 1%; /name Zed
```

```session
> /demo
>> @name me=Zed
```
