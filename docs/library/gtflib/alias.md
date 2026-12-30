# Aliases (`alias.tf`)

**Loaded on first use.** An alias is a word you type that runs something else.

- [/alias](#alias), [/unalias](#unalias), [/purgealias](#purgealias)

## /alias

```text
/alias name body
/alias [pattern]
```

With a body, defines the alias. Without one, lists aliases (matching the pattern). The words after
the alias name are the arguments of the body. Names ignore case.

```tf
/def setup = /alias gg get gold from corpse%; /alias k kill %%1%%; get %%1
```

```session
> /setup
> gg
>> get gold from corpse
> k rat
>> kill rat
>> get rat
> /alias g*
/alias gg get gold from corpse
```

Typed at the input line, write the body as it should run: `/alias hi /echo hello %*`. Inside a
macro, double the `%` as above.

A body that does not use `%` arguments ignores what you type after the name. Aliases act only on
typed lines. The other way to make a command word is a [`SEND` hook](../builtin/hooks.md), and
`tintin.tf` has [`#alias`](tintin.md#alias).

## /unalias

```text
/unalias name
```

```session
> /unalias nothing
% unalias: "nothing": no such alias
```

## /purgealias

```text
/purgealias
```

Removes all aliases.

## Further reading

- [hooks](../../guides/tfscripting.md#hooks)
