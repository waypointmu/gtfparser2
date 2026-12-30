# Timers and processes

A process runs a command later or again and again. All built in, and they need an application that
runs timers.

- [/repeat](#repeat), [/quote](#quote)
- [/ps](#ps), [/kill](#kill), [/ondone](#ondone)
- [`/at`](../gtflib/at.md) (run at a clock time) and [sending files a line at a
  time](../gtflib/quoting.md) are in the script library.

Guide: [timers](../../guides/tfscripting.md#timers). To pause inside one script, see
[waiting](waiting.md).

Each process has a number, the **pid**, which `/repeat` and `/quote` return in `%?`.

## /repeat

```text
/repeat [-w<world>] [-n] [-S] [-P] [-<delay>] count|i command
```

Runs `command` `count` times, or for ever with `i`, one delay apart.

| Option | Meaning | Default |
|---|---|---|
| `-<delay>` | seconds, or `h:mm[:ss]` | `%ptime` |
| `-n` | run the first one at once | first after one delay |
| `-S` | run them all now, without a delay; no process is made | |
| `-P` | run when a prompt arrives instead of by time | |
| `-w<world>` | send the command's text to that world | current |

```tf
/def knock = /repeat -10 2 knock door
/def three = /repeat -S 3 /echo tap
```

```session
> /knock
~ 25s
>> knock door
>> knock door
> /three
tap
tap
tap
```

The command is substituted each time it runs. Stop an endless one with [`/kill`](#kill):

```tf
/def start = /repeat -30 i look%; /set looker=%?
```

```session
> /start
~ 65s
>> look
>> look
> /eval /kill %{looker}
~ 65s
```

Pitfall: `-S i` would never end and is refused.

## /quote

```text
/quote [-S] [-d<how>] [-w<world>] [-<delay>] [prefix] 'file
/quote [...] [prefix] !shell command
/quote [...] [prefix] `tf command`
/quote [...] [prefix] #history range
```

Takes lines from somewhere and handles them one at a time: `prefix` followed by the line.

| Source | Lines come from |
|---|---|
| `'file` | a file |
| `!command` | a shell command (needs a shell) |
| `` `command `` | the output of a TF command |
| `#range` | [history](output.md#recall) |

With no prefix each line is sent to the game. With one, the result is run as a command. `-d<how>`
chooses `send`, `echo` or `exec`. `-S` does all lines at once; otherwise one per delay.

```tf
/test fwrite("/scripts/list.txt", "apple")
/test fwrite("/scripts/list.txt", "pear")
/def show = /quote -S /echo fruit: 'list.txt
/def give = /quote -S put 'list.txt
/def slow = /quote -5 eat 'list.txt
```

```session
> /show
fruit: apple
fruit: pear
> /give
>> put apple
>> put pear
> /slow
~ 6s
>> eat apple
~ 6s
>> eat pear
```

Do not use `/quote` with a prefix that runs a command on text another player wrote.

## /ps

```text
/ps [-s] [-r] [-q]
```

Lists processes. `-s` pids only, `-r` repeats only, `-q` quotes only. `T` is `r` for repeat or `q`
for quote, `COUNT` the runs left (`i` for no limit).

```tf
/def start = /repeat -100 3 /echo aa
```

```session
> /start
> /ps
  PID     NEXT T D WORLD       PTIME COUNT COMMAND
    1  0:01:40 r             0:01:40     3 /echo aa
```

## /kill

```text
/kill pid ...
```

Stops processes. Returns 1 if all were stopped.

```session
> /kill 999
% KILL: no process 999
```

## /ondone

```text
/ondone -p<pid> = body
/ondone -c<world> = body
/ondone -h<handle> = body
```

Runs `body` once when a process ends, a connection attempt finishes, or a stream closes. In the body
`event_data()` is a map with `ok`, `reason`, `result`.

```tf
/def demo = /repeat -1 2 /echo tick%; /ondone -p%? = /echo finished
```

```session
> /demo
~ 3s
tick
tick
finished
```

## See also

[Waiting](waiting.md), [hooks `PROCESS` and `KILL`](hooks.md#the-events), [library tick
timer](../gtflib/tick.md).

## Further reading

- [timers you can stop](../../guides/tips-and-tricks.md#timers-you-can-stop)
