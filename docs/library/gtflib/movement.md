# Mapping and speedwalk (`map.tf`, `spedwalk.tf`)

**Loaded on first use.**

- [/mark](#mark), [/map](#map), [/path](#path), [/unpath](#unpath), [/unmark](#unmark), [/revert](#revert)
- [/savepath](#savepath), [/dopath](#dopath), [/speedwalk](#speedwalk)

## /mark

```text
/mark
```

Starts recording the directions you type (`n s e w ne nw se sw u d`). They are still sent.

```session
> /mark
% Will start mapping here.
> n
>> n
> look
>> look
> e
>> e
> /path
% Path:  n e
```

## /map

```text
/map direction
```

Adds a direction by hand.

## /path

```text
/path
```

Prints the recorded path.

## /unpath

```text
/unpath
```

Drops the last step.

## /revert

```text
/revert
```

Drops the last step and walks back.

## /unmark

```text
/unmark
```

Stops recording and clears the path.

```session
> /map n
> /map e
> /unpath
> /path
% Path: n
> /map s
> /revert
>> n
> /unmark
% Mapping disabled.
```

## /savepath

```text
/savepath name
```

Makes a command `name` that walks the current path.

```session
> /map n
> /map n
> /map e
> /savepath home
> /home
>> n
>> n
>> e
```

## /dopath

```text
/dopath step ...
```

Performs the steps. A number repeats the step after it. A step starting `/` runs as a command.

```session
> /dopath 2 n e
>> n
>> n
>> e
```

## /speedwalk

```text
/speedwalk
```

Switches speedwalking on and off. While on, a typed line made only of directions, each with an
optional count, is sent as single moves. Other lines are untouched.

```session
> /speedwalk
% Speedwalk enabled.
> ne3ses
>> n
>> e
>> s
>> s
>> s
>> e
>> s
> look north
>> look north
> /speedwalk
% Speedwalk disabled.
> 2n
>> 2n
```
