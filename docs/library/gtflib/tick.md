# Tick timer (`tick.tf`)

**Loaded at start.** For games with a regular tick.

- [/tick](#tick), [/tickon, /tickoff](#tickon), [/tickset](#tickset), [/ticksize](#ticksize)

The tick is `%ticksize` seconds (default 75). Ten seconds before it `/tick_warn` runs, and at it
`/tick_action`; redefine these to do what you like.

<a id="tick_warn"></a><a id="tick_action"></a>

## /tick

```text
/tick
```

Shows the time to the next tick.

```session
> /tick
% Tick counter is not running.
> /tickon
> /tick
% 75 seconds until tick
~ 66s
% Next tick in 10 seconds.
~ 10s
% TICK
> /tickoff
```

<a id="tickon"></a><a id="tickoff"></a>

## /tickon, /tickoff

```text
/tickon
/tickoff
```

Start and stop the timer.

## /tickset

```text
/tickset
```

Starts the count again now: use it when you see a tick happen.

## /ticksize

```text
/ticksize seconds
```

```tf
/def tick_action = /echo TICK, heal up
/def demo = /ticksize 20%; /tickon
```

```session
% /scripts/example.tf, line 1: DEF: Redefined macro tick_action
> /demo
~ 21s
% Next tick in 10 seconds.
TICK, heal up
```

With a size of 10 or less there is no warning.

## Further reading

- [timers](../../guides/tfscripting.md#timers)
- [timers you can stop](../../guides/tips-and-tricks.md#timers-you-can-stop)
