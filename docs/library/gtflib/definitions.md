# Trigger, list and save shorthands (`defs.tf`)

**Loaded at start.** Short forms of [`/def`](../builtin/macros.md#def),
[`/list`](../builtin/macros.md#list), [`/purge`](../builtin/macros.md#purge) and
[`/save`](../builtin/files.md#save).

- Make: [/trig](#trig), [/trigp](#trigp), [/trigc](#trigc), [/act](#act), [/partial](#partial)
- Remove: [/untrig](#untrig), [/undeft](#undeft), [/nogag](#nogag), [/nohilite](#nohilite), [/unhook](#unhook)
- Ask: [/ismacro](#ismacro), [/isvar](#isvar)
- [Listing](#listing), [purging](#purging), [saving](#saving-definitions)
- [Page and whisper highlighting](#hilite_page), [settings shorthands](#settings-shorthands)

Guide: [triggers](../../guides/tfscripting.md#4-triggers-and-patterns).

## /trig

```text
/trig pattern = body
```

A trigger at priority 0. The pattern is everything before `=`, written without quotes.

```tf
/def setup = /trig You win* = cheer
```

```session
> /setup
<< You win the duel.
>> cheer
You win the duel.
> /untrig You win*
<< You win again.
You win again.
```

## /trigp

```text
/trigp priority pattern = body
```

```session
> /trigp 5 *gold* = get gold
<< gold here
>> get gold
gold here
```

## /trigc

```text
/trigc chance pattern = body
```

Runs only that percent of the time. [`/trigpc`](../builtin/triggers.md#trigpc) gives both.

## /act

```text
/act pattern = body
```

Same as [`/trig`](#trig).

## /partial

```text
/partial regexp
```

Highlights just the matching part of lines.

```tf
/def setup = /partial dragon
```

```session
> /setup
<< a dragon
a dragon
```

## /untrig

```text
/untrig [-a<attr>] pattern
```

Removes every trigger whose pattern text is exactly `pattern`.

```session
> /untrig nothing
% No trigger on nothing.
```

## /undeft

```text
/undeft pattern
```

The same, whatever attributes they have.

## /nogag

```text
/nogag [pattern]
```

Removes gags on exactly `pattern`. Without one, switches gags off.

```session
> /gag *noise*
<< noise
> /nogag *noise*
<< noise
noise
> /nogag
% Gags disabled.
```

## /nohilite

```text
/nohilite [pattern]
```

The same for highlights.

## /unhook

```text
/unhook EVENT [pattern]
```

Removes hooks with exactly that event and pattern.

```session
> /unhook SEND foo
% No hook on SEND foo.
```

## /ismacro

```text
/ismacro selection
```

Status non-zero if a macro matches the [`/list`](../builtin/macros.md#list) selection. Prints
nothing.

```tf
/def mm = /:
/def demo = /if /ismacro mm%; /then /echo yes%; /else /echo no%; /endif
```

```session
> /demo
yes
```

## /isvar

```text
/isvar name
```

Status 1 if a variable of exactly that name exists.

```tf
/def demo = /if /isvar borg%; /then /echo yes%; /endif
```

```session
> /demo
yes
```

## Listing

| Command | Shows |
|---|---|
| `/listdef [list arguments]` | the same as `/list` |
| `/listtrig [pattern]` | triggers that do not restyle the whole line |
| `/listgag [pattern]` | gags |
| `/listfullhilite [pattern]` | whole-line highlights |
| `/listpartial [pattern]` | partial highlights |
| `/listhilite [pattern]` | both kinds of highlight |
| `/listbind [keys]` | key bindings |
| `/listhook [event [pattern]]` | hooks |

```tf
/gag *spam*
```

```session
> /listgag
% 415: /def -p0 -ag -mglob -t'*spam*'
```

## Purging

<a id="purgedef"></a><a id="purgedeft"></a><a id="purgetrig"></a><a id="purgegag"></a><a id="purgehilite"></a><a id="purgebind"></a><a id="purgehook"></a>

`/purgedef [name]` (named macros, triggers included), `/purgedeft [pattern]` (named triggers),
`/purgetrig`, `/purgegag`, `/purgehilite [pattern]`, `/purgebind [keys]`,
`/purgehook [event [pattern]]`. They leave the library's own macros alone.

```tf
/gag *spam*
```

```session
> /purgegag
<< spam
spam
```

## Saving definitions

<a id="savedef"></a><a id="savegag"></a><a id="savetrig"></a><a id="savehilite"></a><a id="savebind"></a><a id="savehook"></a><a id="loaddef"></a><a id="loadgag"></a><a id="loadtrig"></a><a id="loadhilite"></a><a id="loadbind"></a><a id="loadhook"></a>

`/savedef`, `/savegag`, `/savetrig`, `/savehilite`, `/savebind`, `/savehook [file]` write that kind
of definition, replacing the file (default the matching `...FILE` name). `/loaddef`, `/loadgag`,
`/loadtrig`, `/loadhilite`, `/loadbind`, `/loadhook`, `/loadworld [file]` load it.

```tf
/gag *spam*
```

```session
> /savegag /scripts/gags.tf
% Writing macros to /scripts/gags.tf
> /purgegag
> /loadgag /scripts/gags.tf
% Loading commands from /scripts/gags.tf.
<< spam
```

<a id="hilite_page"></a><a id="nohilite_page"></a><a id="hilite_whisper"></a><a id="nohilite_whisper"></a>

## /hilite_page, /nohilite_page, /hilite_whisper, /nohilite_whisper

```text
/hilite_page        /nohilite_page
/hilite_whisper     /nohilite_whisper
```

Highlight pages and whispers in the usual game formats, or stop.

```session
> /hilite_page
> /hilite_whisper
<< Ann pages, "yo"
Ann pages, "yo"
```

## Settings shorthands

<a id="background"></a><a id="bamf"></a><a id="borg"></a><a id="clearfull"></a><a id="cleardone"></a><a id="insert"></a><a id="login"></a><a id="lp"></a><a id="lpquote"></a><a id="quiet"></a><a id="quitdone"></a><a id="redef"></a><a id="shpause"></a><a id="sockmload"></a><a id="sub"></a><a id="visual"></a><a id="gpri"></a><a id="hpri"></a><a id="isize"></a><a id="ptime"></a><a id="wrapspace"></a><a id="reply"></a><a id="nolog"></a><a id="nowrap"></a><a id="nologin"></a><a id="noquiet"></a><a id="wrap"></a><a id="more"></a>

`/background /bamf /borg /clearfull /cleardone /insert /login /lp /lpquote /quiet /quitdone /redef
/shpause /sockmload /sub /visual /gpri /hpri /isize /ptime /wrapspace` are each
`/set <that name> value`. `/reply` sets `borg`. `/nolog` is `/log off`; `/nowrap`, `/nologin` and
`/noquiet` switch those off. `/wrap [on|off|width]` and `/more [on|off]` set wrapping and paging.

```session
> /quiet on
> /set quiet
% quiet=on
> /noquiet
> /set quiet
% quiet=off
> /wrap 40
> /set wrapsize
% wrapsize=40
```
