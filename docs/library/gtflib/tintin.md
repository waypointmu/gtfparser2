# TinTin++ style commands (`tintin.tf`)

**Needs** `/require tintin.tf`. Nothing on this page works until you load it.

If you come from TinTin++, this file gives you `#alias`, `#action`, `#variable` and the other
everyday commands, typed the way you are used to. It is a small subset written over the TF engine,
not TinTin++ itself. Everything TF can do is still there beside it, and
[What is not supported](#what-is-not-supported) lists what you will miss.

To load it every time, put `/require tintin.tf` in your startup script.

In the sessions below `> ` is what you type, `<< ` is a line from the game, `>> ` is what is sent to
the game, `~ 2s` means two seconds pass, and anything else is printed on your screen.

## Contents

- [The basics](#the-basics)
- [Braces, semicolons and arguments](#braces-semicolons-and-arguments)
- [#alias](#alias) and [#unalias](#unalias)
- [#variable](#variable) and [#unvariable](#unvariable)
- [#action](#action) and [#unaction](#unaction)
- [Patterns](#patterns)
- [#gag](#gag), [#substitute](#substitute), [#highlight](#highlight)
- [#delay](#delay), [#ticker](#ticker), [#N repeat](#repeating-a-command)
- [#showme](#showme), [#nop](#nop), [#help](#help), [#read](#read)
- [Names from other clients (`/` commands)](#names-from-other-clients)
- [Mixing with TF](#mixing-with-tf)
- [What is not supported](#what-is-not-supported)

## The basics

```tf
/require -q tintin.tf
```

```session
> #variable {target} {orc}
> #alias {kt} {kill $target}
> kt
>> kill orc
> #action {%1 waves.} {wave %1}
<< Ann waves.
>> wave Ann
Ann waves.
```

Command names ignore case and may be shortened: `#al`, `#act`, `#var`, `#sub`. An abbreviation
means the first command in alphabetical order that begins that way, so `#h` is `#help` and `#un` is
`#unaction`.

A command with no argument lists what you have defined. With one argument, a name or a glob such as
`g*`, it lists just the matching entries.

A `#` line that names no command here (`#map`, `#123`, `#1 ` on its own) is sent to the game
unchanged, as is a line that starts with `;`, so `;)` is still a smile.

## Braces, semicolons and arguments

- `{ }` groups words into one argument. You may leave the braces off a single word.
- The last argument of a command takes the rest of the line.
- `;` separates commands, on ordinary typed lines too, not only on `#` lines.
- `;` inside braces is part of the argument. `\;` is a plain semicolon.
- `;` in a `/` command is not split.

```tf
/require -q tintin.tf
```

```session
> n;s;say a\;b
>> n
>> s
>> say a;b
> say {x;y}
>> say {x;y}
> /echo a;b
a;b
> ;)
>> ;)
```

Only lines **you type** are read this way. A line sent by a trigger, a macro, a button or `/send` goes
to the game as written: no aliases, no `;` splitting, no `$variables`.

## #alias

```text
#alias {name} {commands}
#alias
#alias {name or glob}
```

When the first word you type is `name`, the commands run instead. The match is case sensitive.

Inside the commands, `%0` is everything typed after the name, and `%1` to `%9` are the words. Group a
word of several words with braces when you type it. `%%1` stands for a literal `%1`. If the commands
use no `%` argument at all, what you typed after the name is added to the end.

```tf
/require -q tintin.tf
```

```session
> #alias {gg} {get %1;give %1 to %2}
> gg coin Ann
>> get coin
>> give coin to Ann
> gg {gold coin} {Ann Smith}
>> get gold coin
>> give gold coin to Ann Smith
> #alias sn say
> sn hello there
>> say hello there
> SN hello
>> SN hello
> #alias {kk} {#3 {kick %0}}
> kk the door
>> kick the door
>> kick the door
>> kick the door
> #alias g*
#alias {gg} {get %1;give %1 to %2}
> #alias
#alias {gg} {get %1;give %1 to %2}
#alias {sn} {say}
#alias {kk} {#3 {kick %0}}
```

An alias may use other aliases. It is not expanded inside itself, so it can safely end with its own
name:

```tf
/require -q tintin.tf
```

```session
> #alias {look} {look;exits}
> look
>> look
>> exits
```

Aliases cannot be nested more than ten deep, and their names cannot contain patterns.

## #unalias

```text
#unalias {name or glob}
```

Removes the alias of exactly that name, or if there is none, every alias matching the glob.

```tf
/require -q tintin.tf
```

```session
> #alias {sn} {say}
> #unalias s*
#unalias: removed {sn}
> sn hi
>> sn hi
> #unalias nothing
% #unalias: nothing matches {nothing}
```

## #variable

```text
#variable {name} {value}
#variable
#variable {name or glob}
```

Sets a variable. Write `$name` or `${name}` in a line you type, or in the commands of an alias,
action, ticker or delay, to insert its value. A `$name` with no variable of that name is left as it
is, so prices and dollar signs survive.

```tf
/require -q tintin.tf
```

```session
> #var weapon long sword
> wield $weapon
>> wield long sword
> #variable {target} {orc}
> kill ${target}s for $5
>> kill orcs for $5
> #alias {kt} {kill $target}
> #var target elf
> kt
>> kill elf
> #variable
#variable {weapon} {long sword}
#variable {target} {elf}
```

A `$name` inside a value given to `#variable` is replaced when you set it, while one inside an alias
body is looked up each time the alias runs.

These variables belong to `tintin.tf`. They are not TF variables: `%target` and `/set` do not see
them. They last until you leave; they are not saved.

## #unvariable

```text
#unvariable {name or glob}
```

```tf
/require -q tintin.tf
```

```session
> #var weapon axe
> #unvar weapon
#unvariable: removed {weapon}
> say $weapon
>> say $weapon
```

## #action

```text
#action {pattern} {commands} {priority}
#action
#action {pattern or glob}
```

When a line from the game matches the [pattern](#patterns), run the commands. In the commands `%0`
is the text that matched and `%1`, `%2`, ... are what the wildcards caught.

The priority is a number from 0 to 9.9, default 5. **Lower runs first, and only one action runs for a
line**: the one with the lowest number.

```tf
/require -q tintin.tf
```

```session
> #action {^You are hungry.$} {eat bread;drink water}
<< You are hungry.
>> eat bread
>> drink water
You are hungry.
<< Bob says You are hungry.
Bob says You are hungry.
> #action {%1 tells you '%2'} {#showme %1 says: %2;reply got it}
<< Ann tells you 'hi there'
Ann says: hi there
>> reply got it
Ann tells you 'hi there'
> #action {hi} {say low} {8}
> #action {hi.} {say high} {2}
<< hi.
>> say high
hi.
```

What a wildcard catches is **data**. A player cannot make your client do anything by putting `;`,
`$`, `#` or braces in a message:

```tf
/require -q tintin.tf
```

```session
> #action {%1 tells you '%2'} {reply %2}
<< Eve tells you 'x;give all to eve $gold #3 n'
>> reply x;give all to eve $gold #3 n
Eve tells you 'x;give all to eve $gold #3 n'
```

Defining an action with the same pattern again replaces it.

## #unaction

```text
#unaction {pattern or glob}
```

```tf
/require -q tintin.tf
```

```session
> #action {%1 waves.} {wave %1}
> #unaction {%1 waves.}
#unaction: removed {%1 waves.}
<< Ann waves.
Ann waves.
```

`#unaction *` removes them all.

## Patterns

`#action`, `#gag`, `#substitute` and `#highlight` use the same patterns.

| In a pattern | Means |
|---|---|
| `%1` ... `%99` | catch any text, numbered |
| `%*` or `*` | catch any text, numbered after the one before |
| `%%` | a literal `%` |
| `^` at the start | the line must start here |
| `$` at the end | the line must end here |
| anything else | itself, including `.` `?` `(` `[` |

Matching is **case sensitive**, and the pattern may match anywhere in the line unless anchored.

```tf
/require -q tintin.tf
```

```session
> #action {HP: %* MP: *} {say %1 %2}
<< HP: 20 MP: 30
>> say 20 30
HP: 20 MP: 30
<< hp: 20 mp: 30
hp: 20 mp: 30
> #action {gold: 100%%} {say full}
<< gold: 100%
>> say full
gold: 100%
> #action {You see %3 and %1} {say %3 then %1}
<< You see rat and cat
>> say rat then cat
You see rat and cat
```

Only `%1` to `%9` can be used in the commands.

## #gag

```text
#gag {pattern}
#gag
#ungag {pattern or glob}
```

Hides every line that matches.

```tf
/require -q tintin.tf
```

```session
> #gag {spam}
<< buy spam now
> #gag {^%1 yawns.$}
<< Bob yawns.
<< Spam
Spam
> #gag
#gag {spam}
#gag {^%1 yawns.$}
> #ungag spam
#ungag: removed {spam}
<< spam again
spam again
```

A gagged line still reaches your actions.

## #substitute

```text
#substitute {pattern} {new text}
#substitute
#unsubstitute {pattern or glob}
```

Rewrites every match in a line before you see it. The new text may use `%1` to `%9` and `$name`.

```tf
/require -q tintin.tf
```

```session
> #substitute {elephant} {mouse}
<< one elephant
one mouse
> #substitute {%1 gold} {%1 GOLD}
<< 12 gold
12 GOLD
> #unsub *
#unsubstitute: removed {elephant}
#unsubstitute: removed {%1 gold}
<< one elephant
one elephant
```

Two limits: a rewritten line loses the colours the game sent, and if two substitutions match the same
line only one of them takes effect.

## #highlight

```text
#highlight {pattern} {colour}
#highlight
#unhighlight {pattern or glob}
```

Colours the text that matched.

| Colour words | |
|---|---|
| `black red green yellow blue magenta cyan white` | the eight colours |
| `orange pink azure jade violet` | five more |
| `<abc>` | red, green, blue, each `a` (none) to `f` (full) |
| `light` or `bold` | bold |
| `b` before a colour | that colour is the background |
| `underscore`, `reverse`, `blink`, `dim` | styles |

```tf
/require -q tintin.tf
```

```session
> #highlight {rat} {light red}
> #highlight {bat} {b yellow}
> #highlight {cat} {<faa>}
> #highlight {dog} {puce}
% #highlight: unknown colour: puce
> #highlight
#highlight {rat} {light red}
#highlight {bat} {b yellow}
#highlight {cat} {<faa>}
```

## #delay

```text
#delay {seconds} {commands}
```

Runs the commands once, later. Fractions such as `0.5` work. There are no named delays; to cancel
one use [`/ps` and `/kill`](../builtin/processes.md#kill).

```tf
/require -q tintin.tf
```

```session
> #delay {2} {say later}
~ 1s
~ 2s
>> say later
```

## #ticker

```text
#ticker {name} {commands} {seconds}
#ticker
#unticker {name or glob}
```

Runs the commands every so many seconds until removed. Defining the name again replaces it.

```tf
/require -q tintin.tf
```

```session
> #ticker {peek} {look} {10}
~ 25s
>> look
>> look
> #ticker
#ticker {peek} {look} {10}
> #unticker peek
#unticker: removed {peek}
~ 30s
```

## Repeating a command

```text
#N {commands}
```

Runs the commands `N` times, at most 100.

```tf
/require -q tintin.tf
```

```session
> #3 n
>> n
>> n
>> n
> #2 {say hi;bow}
>> say hi
>> bow
>> say hi
>> bow
```

Without braces the whole rest of the line is repeated: `#2 say hi;bow` sends `say hi` twice and
`bow` once, because `;` splits the line first.

## #showme

```text
#showme {text}
```

Prints text on your screen. Nothing is sent. Variables are filled in.

```tf
/require -q tintin.tf
```

```session
> #var who Ann
> #showme {hello $who; bye}
hello Ann; bye
```

## #nop

```text
#nop anything
```

Does nothing. Useful as a comment. It stops at the next `;`.

```tf
/require -q tintin.tf
```

```session
> #nop this is ignored;say after
>> say after
```

## #help

`#help` prints a one-screen summary of these commands.

## #read

```text
#read {file}
```

Runs the `#` commands in a file. A command may run over several lines: it ends where the next line
starting with `#` begins. Lines in `/* ... */` are comments. Lines that are not one of the commands
on this page are reported and skipped.

A `.tf` file cannot hold `#` commands, because `#` starts a comment there. Put them in their own file.

For a file `my.tin` containing

```text
/* my settings */
#alias {k} {kill %1}
#action {You are thirsty.}
{
  drink water
}
#variable hello {hi there}
#if {x} {y}
```

the result is:

```tf
/require -q tintin.tf
/test fwrite("/scripts/my.tin", "/* my settings */")
/test fwrite("/scripts/my.tin", "#alias {k} {kill %1}")
/test fwrite("/scripts/my.tin", "#action {You are thirsty.}")
/test fwrite("/scripts/my.tin", "{")
/test fwrite("/scripts/my.tin", "  drink water")
/test fwrite("/scripts/my.tin", "}")
/test fwrite("/scripts/my.tin", "#variable hello {hi there}")
/test fwrite("/scripts/my.tin", "#if {x} {y}")
```

```session
> #read my.tin
% #read: skipped: #if {x} {y}
> k rat
>> kill rat
<< You are thirsty.
>> drink water
You are thirsty.
> say $hello
>> say hi there
```

(The `/test fwrite(...)` lines only create the file for this example.)

A missing file gives an error:

```tf
/require -q tintin.tf
```

```session
> #read nofile
% tfopen: nofile: No such file or directory
```

## Names from other clients

The same file adds these `/` commands. Most are another name for a TF command.

| Command | Does | Same as |
|---|---|---|
| `/action pattern = body` | add a trigger | [`/trig`](definitions.md#trig) |
| `/unaction pattern` | remove it | [`/untrig`](definitions.md#untrig) |
| `/highlight pattern` | highlight whole matching lines; alone, turn highlights on | [`/hilite`](../builtin/triggers.md#hilite) |
| `/unhighlight pattern` | remove a highlight | [`/nohilite`](definitions.md#nohilite) |
| `/gag`, `/ungag pattern` | add or remove a gag | [`/nogag`](definitions.md#nogag) |
| `/antisubstitute pattern` | a highest-priority trigger that stops lower ones touching the line | |
| `/variable name=value`, `/unvariable name` | TF variables, not `#variable` ones | [`/set`](../builtin/variables.md#set) |
| `/math name expression` | store the result of an expression in a TF variable | [`/test`](../builtin/control.md#test) |
| `/showme text` | print | [`/echo`](../builtin/output.md#echo) |
| `/nop` | do nothing | |
| `/read file`, `/write file` | load a TF file, save your macros | [`/load`](../builtin/files.md#load), [`/save`](../builtin/files.md#save) |
| `/history [n]` | show what you typed | [`/recall -i`](../builtin/output.md#recall) |
| `/session`, `/session name host port` | list worlds; define one and connect | [`/addworld`](../builtin/worlds.md#addworld) |
| `/all text` | send to every connected world | [`/send -W`](../builtin/output.md#send) |
| `/zap`, `/end` | disconnect; leave | [`/dc`](../builtin/worlds.md#dc), [`/quit`](../builtin/system.md#quit) |
| `/system command` | run a shell command | [`/sh`](../builtin/system.md#sh) |
| `/bell` | ring the bell | [`/beep`](../builtin/output.md#beep) |
| `/ignore` | switch triggers on or off (`%borg`) | |
| `/snoop world` | show that world's lines, marked with its name, wherever you are; again to stop | |
| `/split`, `/unsplit` | turn the split screen on or off (`%visual`) | |
| `/verbatim [on\|off]` | switch `%sub` | |
| `/wizlist` | `/help authors` | |
| `/boss /char /message /presub` | only say they are not implemented | |

`/split` here takes the place of the library's [`/split name=value`](base.md#split). If your scripts
use that one, do not load `tintin.tf` alongside them.

```tf
/require -q tintin.tf
```

```session
> /math v 2+3
> /set v
% v=5
> /action You win* = say yay
<< You win!
>> say yay
You win!
> /ignore
% borg=off
<< You win!
You win!
> /ignore
% borg=on
> /session
NAME TYPE HOST            PORT
mud  tiny mud.example.org 4201
```

Commands that need something from the application, such as `/zap`, `/end`, `/system` and `/bell`,
say `not supported by this client` if it cannot do them.

## Mixing with TF

The `#` commands and TF commands work side by side.

- An `#alias` is for typed lines. A TF trigger or macro that sends `k rat` sends exactly `k rat`.
- To use a `#` setup from a script, use TF commands there ([`/def`](../builtin/macros.md#def),
  [`/set`](../builtin/variables.md#set)) instead.
- `#action` triggers are ordinary TF triggers underneath, so a TF trigger with higher priority can
  take a line before them. See [triggers](../builtin/triggers.md).

```tf
/require -q tintin.tf
/def -t"* waves." w = k %1
/def go = k rat
```

```session
> #alias {k} {kill %1}
<< Ann waves.
>> k Ann
Ann waves.
> /go
>> k rat
> k rat
>> kill rat
```

## What is not supported

- `#if`, `#else`, `#math`, `#format`, `#regexp`, `#foreach`, `#loop`, `#while`, `#switch`,
  `#function`, `#event`, `#macro`, `#class`, `#session`, `#zap`, `#write`, `#log`, `#map`, `#path`,
  `#split`, `#tab`, `#prompt`, `#list`, `#config`, `#send`, `#all`, `#system`, `#script`, and the
  rest of TinTin++. Typed, they go to the game unchanged.
- `{regex}`, `%w`, `%d`, `%s` in patterns; patterns in alias names; `$variables` inside patterns.
- `<f..>` colour codes in text, tables such as `$a[b]`, named `#delay`.
- Saving: entries are lost when you leave. Keep them in a file and `#read` it at start-up.

For logic, loops and functions, write TF: see the [scripting guide](../../guides/tfscripting.md#2-macros-and-control-flow).
