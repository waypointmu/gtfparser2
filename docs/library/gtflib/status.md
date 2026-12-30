# Status line extras (`tfstatus.tf`)

**Loaded at start.** The field commands [`/status_add` and others](../builtin/screen.md) are built
in; this file sets up the standard layout and adds:

- [/status_defaults](#status_defaults), [/status_save and /status_restore](#status_save)
- [/clock](#clock), [/status_int_more](#status_int_more)

## The standard layout

```session
> /eval /echo $[status_fields()]
@more:8:rB :1 @world :1 @read:6 :1 @active:11 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5
```

| Field | Shows |
|---|---|
| `@more` | paging state |
| `@world` | current world, `!` if disconnected, `(no world)` |
| `@read` | `(Read)` while a script reads the keyboard |
| `@active` | `(Active:n)` worlds with unread text |
| `@log` | `(Log)` while logging |
| `@mail` | mail waiting |
| `insert` | `(Over)` when not inserting |
| `kbnum` | key count |
| `@clock` | the time, `%clock_format` (`%H:%M`) |

To change what a field shows, set `%status_int_<name>` to an expression.

## /status_defaults

```text
/status_defaults
```

Restores the standard layout and variables, dropping your own fields.

<a id="status_save"></a><a id="status_restore"></a>

## /status_save, /status_restore

```text
/status_save name
/status_restore name
```

```tf
/def demo = /status_save mine%; /status_rm @clock%; /status_restore mine%; /echo $[status_width("@clock")]
```

```session
> /demo
5
> /status_restore nothing
% No saved status "nothing".
```

## /clock

```text
/clock [on | off | format]
```

Shows or hides the clock, or sets its [time format](../builtin/functions-files.md#ftime).

```session
> /clock off
> /clock %H:%M:%S
> /eval /echo $[status_fields()]
@more:8:rB :1 @world :1 @read:6 :1 @active:11 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:8
```

## /status_int_more

The text of the `More` indicator: `More` or `LIM` with the number of waiting lines, or `LIMIT ON`.
Override it to change that.
