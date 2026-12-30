# Writing history to a log (`relog.tf`)

**Loaded on first use.** `/recall`, `/log` and the rest of history are
[built in](../builtin/output.md#recall).

## /relog

```text
/relog file [recall options] range [pattern]
```

Writes the recalled lines to the file, then keeps logging to it.

```session
<< Ann waves.
Ann waves.
> /relog /scripts/session.log -w 5
% Recalling to log file /scripts/session.log
% Logging to file /scripts/session.log
<< Bob waves.
Bob waves.
```

Keeping history between sessions is the application's job; `/require savehist.tf` only says so.

## Further reading

- [files](../../guides/tfscripting.md#files)
