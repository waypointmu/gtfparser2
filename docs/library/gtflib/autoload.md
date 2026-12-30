# Loading on first use (`autoload.tf`)

**Loaded at start.** Much of the library is not read until a command is first used. This is
invisible: just use the command.

## /autoload

```text
/autoload                        list what is still waiting
/autoload file name...           declare names that load from a file
/autoload -r name...             forget names
/autoload -r -f file             forget a file's names
```

You can use it for your own files.

```tf
/test fwrite("/scripts/big.tf", "/def bigthing = /echo loaded and run")
/autoload big.tf bigthing
```

```session
> /bigthing
loaded and run
```

Before first use `/list -i` shows a short stand-in. Set `gtf_autoload=0` before the library loads
to load everything at once.

## Further reading

- [packaging](../../guides/tfscripting.md#packaging)
