# Running at a clock time (`at.tf`)

**Loaded on first use.**

## /at

```text
/at [-v] [date] time command
```

Runs the command once at that time. `time` is `h:mm` or `hh:mm:ss`; `date` is `yyyy-mm-dd`,
`mm-dd` or `mm/dd`. A time already past today means tomorrow. `-v` prints when it will run. It is a
[process](../builtin/processes.md): `/ps` lists it and `/kill` cancels it.

```session
> /at -v 12:05 look
% /at: 2030-01-01 12:05:00.000000
~ 6m
> /at 2000-01-01 1:00 look
% /at: date and time must be in the future.
```

(The documentation tests start their clock at 12:00 on 1 January 2030.)

For a delay rather than a clock time use [`/repeat`](../builtin/processes.md#repeat).

## Further reading

- [timers](../../guides/tfscripting.md#timers)
