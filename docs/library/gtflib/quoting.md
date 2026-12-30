# Sending definitions and files to the game (`quoter.tf`, `qmac.tf`)

**Loaded on first use.** They send text a line at a time to the current world, to show others or to
paste into an editor. Each line is a prefix (default `:|`, the pose command), a space and the text.

- [/qdef](#qdef), [/qworld](#qworld), [/qfile](#qfile), [/qtf](#qtf), [/qmud](#qmud), [/qsh](#qsh), [/qmac](#qmac)

Change the prefix by giving it first, or set `%qdef_prefix`, `%qfile_prefix` and so on.

## /qdef

```text
/qdef [prefix] name
```

Sends a macro's definition.

```tf
/def greet = wave %1
```

```session
> /qdef greet
>> :| /def greet = wave %1
~ 5s
> /qdef say greet
>> say /def greet = wave %1
~ 5s
```

## /qworld

```text
/qworld [prefix] name
```

Sends a world's definition listing. It does not include the password.

## /qfile

```text
/qfile [prefix] file
```

```tf
/test fwrite("/scripts/poem.txt", "one")
/test fwrite("/scripts/poem.txt", "two")
```

```session
> /qfile say poem.txt
>> say one
>> say two
~ 5s
```

## /qtf

```text
/qtf command
```

Sends the command, then each line it prints.

```session
> /qtf /echo hello
>> :|` /echo hello
>> :| hello
~ 5s
```

## /qmud

```text
/qmud [-w<world>] command
```

Runs `command` on another world and sends its reply, hidden there, to the current one.

## /qsh

```text
/qsh command
```

Sends a shell command and its output. Needs a shell; not defined on web or mobile.

## /qmac

```text
/qmac [prefix] name
```

Like `/qdef`, but sends the definition as it is written in its file, comments and line breaks
included. Not defined on web or mobile.
