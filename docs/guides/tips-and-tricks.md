# Tips and tricks

## Match less, get less surprise

Glob triggers ignore letter case and must match the whole line. Add `*` at the ends when you mean
"contains". Use `-msimple` for an exact line.

## Keep game text out of `/eval`

A captured word is data. It becomes code only if you run it again with `/eval`, `eval()`, `/repeat`,
`/quote` or by building a `/def` from it.

## Test a trigger without the game

```tf
/def -t"* attacks you!" defend = /echo defend against %1
```

```session
> /trigger A rat attacks you!
defend against A
> /trigger -n A rat attacks you!
% One of the following macros would be applied:
%            1 defend
% Text would have triggered 1 macro.
```

`%1` is one word: `A`, not `A rat`. Use a regular expression for more:

```tf
/def -mregexp -t"^(.+) attacks you!$$" defend = /echo defend against %{P1}
```

```session
> /trigger A rat attacks you!
defend against A rat
```

## Watch what runs

`/set mecho=on` shows each statement of your macros as it runs.

## One trigger that ignores itself

`-n<count>` or `-1` removes a trigger after it has fired; good for reading the reply to one command.

## Timers you can stop

Keep the number `/repeat` returns:

```tf
/def autolook = \
    /if (look_pid) /kill %{look_pid}%; /set look_pid=0%; /echo off%; \
    /else /repeat -60 i look%; /set look_pid=%?%; /echo on%; \
    /endif
```

```session
> /autolook
on
~ 61s
>> look
> /autolook
off
```

## Prefer containers to numbered variables

```tf
/test seen := set_new()
/def -t"* has arrived." arrived = \
    /if (!set_has(seen, {1})) /test set_add(seen, {1})%; say Welcome %1%; /endif
```

```session
<< Ann has arrived.
>> say Welcome Ann
Ann has arrived.
<< Ann has arrived.
Ann has arrived.
```

## Make helpers invisible

`/def -i` keeps a helper out of `/list` and the save commands.

## Do not slow the game down

Thousands of triggers are cheap, but a body that loops over large data on every line is not.
`/profile on`, play, `/profile report` shows where the time goes. `/set max_instr` caps runaway loops.

## When something is silent

- Is `%borg` off? Triggers do not run then.
- Did another trigger of higher priority without `-F` take the line?
- `/list name` shows what was really defined: check your `%%`, `$$` and `\`.
