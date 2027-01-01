# TF scripting guide

How to program with the TF scripting engine, from the first command to large scripts. Each chapter
builds on the ones before it. For the exact rules, see the [specification](../specification/README.md).

If you write an application and want to put the engine in it, read the [integration guide](integration.md).

## Contents

Beginner

- [1. Tutorial](#1-tutorial)
- [2. Macros and control flow](#2-macros-and-control-flow)
- [3. Expressions](#3-expressions)

Intermediate

- [4. Triggers and patterns](#4-triggers-and-patterns)
- [5. Hooks, timers and keys](#5-hooks-timers-and-keys)
- [6. Data structures](#6-data-structures)

Advanced

- [7. Errors, waiting and events](#7-errors-waiting-and-events)
- [8. Larger scripts](#8-larger-scripts)

## Reading the examples

A script is shown as it would sit in a `.tf` file:

```tf
/def greet = /echo Hello, %{1-stranger}!
```

A session shows what happens:

```session
> /version
% gtfparser2 version 2.0.
% Copyright (C) 2026 Rick Bird.
% Engine: gtfparser2-2.0
```

| Mark | Meaning |
|---|---|
| `> text` | you type `text` |
| `<< text` | the game sends the line `text` |
| `>> text` | `text` is sent to the game |
| `~ 2s` | two seconds pass |
| anything else | a line on your screen |

The world in the examples is called `mud`. Your application may name itself differently in `/version`.

A typed line is not substituted unless `%sub` is on: `$[1+1]` typed at the input line is literal.
Put expressions in a macro, or use `/eval`.

Every `tf` and `session` example in the documentation is run by `docs/docs_test.go`.

## 1. Tutorial

This takes about fifteen minutes. Put the script blocks in a file and `/load` it, or type the
single-line ones at your input line. [How to read the examples](#reading-the-examples).

### 1. Commands and game text

A line that starts with `/` is a command for your client. Anything else goes to the game.

```session
> /echo This stays on your screen.
This stays on your screen.
> look
>> look
```

### 2. Your first macro

`/def name = body` creates a macro. Run it with `/name`.

```tf
/def greet = wave %1%; /echo You greeted %1.
```

```session
> /greet Ann
>> wave Ann
You greeted Ann.
```

Two things happened:

- `%;` separates statements in a body.
- `%1` was replaced by the first word you gave. `%*` is all of them, and `%{1-stranger}` means
  "the first word, or `stranger` if there is none".

### 3. Variables and arithmetic

`/set` makes a global variable, `/let` a local one. `%name` or `%{name}` inserts a variable and
`$[...]` inserts the result of an expression.

```tf
/set kills=0
/def killed = \
    /set kills=$[kills + 1]%; \
    /echo %{kills} so far.
```

```session
> /killed
1 so far.
> /killed
2 so far.
```

A `\` at the end of a line continues it on the next line. Lines beginning with `;` are comments.

### 4. Decisions and loops

```tf
/def health = \
    /if ({1} < 20) \
        flee%; \
    /elseif ({1} < 50) \
        rest%; \
    /else \
        /echo Health is fine.%; \
    /endif

/def count = \
    /let i=1%; \
    /while (i <= {1}) \
        /echo %{i}%; \
        /test ++i%; \
    /done
```

```session
> /health 10
>> flee
> /health 90
Health is fine.
> /count 3
1
2
3
```

Write `%;` before a keyword such as `/else`, but not straight after `(condition)`: that would be an
empty statement, and an empty statement sends an empty line to the game.

### 5. Triggers

A trigger is a macro with a pattern (`-t`). It runs when a line from the game matches.
`*` matches any run of characters, and `%1`, `%2`, ... are the words of the line.

```tf
/def -t"* tells you *" tell_bell = /echo -aB New message from %1.
/def -t"You are hungry." auto_eat = eat bread
```

```session
<< Ann tells you hello
New message from Ann.
Ann tells you hello
<< You are hungry.
>> eat bread
You are hungry.
```

The trigger runs first, then the line is shown. `-aB` made the message bold.

For more control use a regular expression and its captures:

```tf
/def -mregexp -t"^You get (\d+) gold" loot = \
    /set gold=$[gold + {P1}]%; \
    /echo Purse: %{gold}
```

```session
<< You get 12 gold coins.
Purse: 12
You get 12 gold coins.
<< You get 30 gold coins.
Purse: 42
You get 30 gold coins.
```

### 6. Hiding and changing lines

```tf
/gag *spam*
/def -t"* waves." quieter = /substitute %1 waves (again).
```

```session
<< Buy spam now!
<< Ann waves.
Ann waves (again).
```

### 7. Timers

`/repeat -<seconds> <count> command` runs a command later. The count `i` means forever.

```tf
/def keepalive = /repeat -60 2 look
```

```session
> /keepalive
~ 3m
>> look
>> look
```

`/ps` lists what is waiting and `/kill <number>` stops it.

### 8. Keeping it

Save the script as, say, `~/my.tf` and `/load ~/my.tf`. Your application decides which file, if
any, is read at start-up (classic TF uses `~/.tfrc`).

## 2. Macros and control flow

### Files and lines

A script file is read line by line. A line starting with `;` or `#` is a comment (only in the first
column: there are no trailing comments). A trailing `\` joins the next line, dropping its leading
blanks. Every command in a file starts with `/`.

Inside a macro body, `%;` separates statements. A statement that does not start with `/` is sent to the game.

### Parameters

| Write | Get |
|---|---|
| `%1` `%2` ... | one word of the arguments |
| `%*` | all of them |
| `%#` | how many |
| `%-1` | all but the first |
| `%L` | the last word |
| `%{2-default}` | word 2, or `default` when there is none |
| `%0` | the macro's own name |

```tf
/def show = /echo first=%1 rest=%-1 count=%# last=%L color=%{2-none}
```

```session
> /show red green blue
first=red rest=green blue count=3 last=blue color=green
> /show red
first=red rest= count=1 last=red color=none
```

Words are split at blanks. Quotes do not group. `/shift` drops the first parameter:

```tf
/def each = /while ({#}) /echo item %1%; /shift%; /done
```

```session
> /each a b c
item a
item b
item c
```

### Substitution

Before a statement runs, these are replaced:

| Form | Replaced by |
|---|---|
| `%name`, `%{name}` | a variable |
| `$[expr]` | the value of an expression |
| `$(commands)` | what the commands print, joined by spaces |
| `${name}` | the body of macro `name` |
| `%%`, `$$` | a literal `%`, `$` (for one level later) |
| `\x` | the character `x` with no special meaning |

```tf
/set who=Ann
/def t = /echo %{who}s $[2*21] <$(/echo a%; /echo b)> 100%% \$[x]
```

```session
> /t
Anns 42 <a b> 100% $[x]
```

Substituted text is never read again as script. A value holding `%;` or starting with `/` stays
ordinary text, which is why text from the game cannot inject commands:

```tf
/def -t"say *" parrot = /echo You said: %-1
```

```session
<< say x%;/quit
You said: x%;/quit
say x%;/quit
```

Only commands that run text again (`/eval`, `/repeat`, `/quote`) read it as script. Do not pass game
text to them.

### Variables

`/set` writes a global. `/let` makes a local, seen by the macro and everything it calls. `:=` in an
expression updates the nearest variable of that name, or makes a global.

```tf
/set total=10
/def outer = /let step=5%; /inner%; /echo step is now %{step}
/def inner = /test total := total + step%; /test step := 1
```

```session
> /outer
step is now 1
> /set total
% total=15
> /unset total
> /set total
% total not set globally
```

`/ref local=name` makes a local that stands for another variable, so a macro can change its caller's:

```tf
/def incr = /ref n=%{1}%; /test ++n
/set hits=0
```

```session
> /incr hits
> /set hits
% hits=1
```

`/listvar` lists globals by glob. Settings such as `borg`, `matching` or `max_instr` are variables
with checked values.

### Defining and removing macros

```tf
/def one = /echo 1
```

```session
> /one
1
> /undef one
> /one
% one: no such command or macro
```

A second `/def` of a name replaces it. `/list` shows definitions. The options of `/def` are in the
[command reference](../library/builtin/macros.md#def).

### Conditions and loops

```tf
/def size = \
    /if ({1} > 100) /echo big%; \
    /elseif ({1} > 10) /echo medium%; \
    /else /echo small%; \
    /endif
```

```session
> /size 500
big
> /size 50
medium
> /size 5
small
```

A condition is either `(expression)` or a command whose status decides, followed by `/then` or `/do`:

```tf
/def known = /if /ismacro %1%; /then /echo %1 exists%; /else /echo no %1%; /endif
```

```session
> /known known
known exists
> /known zzz
no zzz
```

`/while` repeats, `/break` leaves. `/for var min max command` counts.

```tf
/def odd = \
    /let n=0%; \
    /while (1) \
        /test ++n%; \
        /if (n > 6) /break%; /endif%; \
        /if (mod(n, 2)) /echo %{n}%; /endif%; \
    /done
```

```session
> /odd
1
3
5
> /for i 1 3 /echo turn %i
turn 1
turn 2
turn 3
```

### Results and status

`/return value` ends a macro with a value. `/result value` also prints it when the macro is run as a
command. A macro can be called as a function.

```tf
/def double = /result {1} * 2
/def use = /echo $[double(4) + 1] and $(/double 5)
```

```session
> /double 3
6
> /use
9 and 10
```

`%?` holds the status of the last command.

### Calling built-ins

A macro named like a built-in command replaces it. `/@name` always means the built-in; `/!name`
negates the status.

```tf
/def echo = /@echo [log] %*
```

```session
> /echo hi
[log] hi
```

## 3. Expressions

Expressions appear in `$[...]`, `/test`, `/return`, `/result`, `/( ... )`, `(conditions)` and `/def -E`.
Inside one, a bare word is a variable and `{1}` is a parameter; no `%` is needed.

```tf
/def sum = /echo $[{1} + {2}]
/def info = /echo $[whatis(1)] $[whatis(1.5)] $[whatis("s")] $[whatis(time())] $[whatis(1e3)]
```

```session
> /sum 2 3
5
> /info
int decimal string atime float
```

### Numbers

Integers are 64-bit. Decimals have six fraction digits. `h:mm` and `h:mm:ss` are durations in seconds.

```tf
/def t = /echo $[7/2] $[7/2.0] $[1.5+1.5] $[10/3.0] $[1:30] $["12abc"+1] $[mod(17,5)]
```

```session
> /t
3 3.5 3.0 3.33333333333333 5400.0 13 2
```

### Strings

Single, double and back quotes all work. `strcat`, `substr`, `strstr`, `strlen`, `replace`,
`toupper`, `tolower`, `pad` and `strrep` are the everyday ones. Positions count from 0.

```tf
/def t = \
    /let s=Hello World%; \
    /echo $[strlen(s)] $[substr(s, 6)] $[substr(s, 0, 4)] $[strstr(s, "o")]%; \
    /echo $[toupper(s)] $[replace("o", "0", s)]%; \
    /echo [$[pad("a", 4)]] [$[pad("a", -4)]]
```

```session
> /t
11 World Hell 4
HELLO WORLD Hell0 W0rld
[   a] [a   ]
```

### Operators

Highest first: `( )` and calls; `! + - ++ --` before; `* /`; `+ -`; comparisons
(`= == != < <= > >= =~ !~ =/ !/`); `&`; `|`; `? :`; `:= += -= *= /=`; `,`.

- `==` compares numbers, `=~` compares strings exactly.
- `=/` matches a glob: `name =/ "bob*"`.
- `&` and `|` return one of their operands, and skip the second when they can. There is no `&&` or `||`.

```tf
/def t = /echo $["Abc" =~ "abc"] $["Abc" =/ "a*"] $[0 | "fallback"] $[5 ?: 9] $[2 > 1 ? "yes" : "no"]
```

```session
> /t
0 1 fallback 5 yes
```

### Several statements at once

`/( a, b, c )` evaluates expressions in turn, short for `/test`.

```tf
/set hp=50
/def heal = /(hp := hp + 25, casts += 1)%; /echo %{hp} after %{casts}
```

```session
> /heal
75 after 1
```

### Time and chance

`time()` is now, `ftime(format)` formats it, `rand(a,b)` picks a whole number. Regular expressions:
`regmatch(pattern, text)` returns 0 or 1 plus the number of groups and fills `%P0`, `%P1`...

```tf
/def split_name = /test regmatch("^(\\w+)-(\\w+)$$", {1})%; /echo %P2, %P1
```

```session
> /split_name smith-john
john, smith
```

In a body, write `$$` for a `$` in a pattern, and double each backslash inside a quoted string. The full function list is in the
[command reference](../library/builtin/functions.md).

## 4. Triggers and patterns

### Defining

`/def -t"pattern" name = body` runs the body when a line from a game matches. In the body `%*` is the
line and `%1`... its words.

| Option | Meaning |
|---|---|
| `-p<n>` | priority, higher first (default 1) |
| `-F` | fall through: let lower priorities match too |
| `-c<n>` | chance in percent |
| `-n<n>`, `-1` | remove after `n` runs |
| `-E<expr>` | only when the expression is true |
| `-w<world>` | only for that world |
| `-ag` | do not show the line |
| `-a<attrs>` | style the line: `B` bold, `u` underline, `C<colour>` |
| `-P<n><attrs>` | style only what regexp group `n` matched |
| `-mregexp` `-mglob` `-msimple` `-msubstr` | pattern style |

Shorthands: `/gag pattern` and `/hilite pattern`.

### Pattern styles

| Style | Matches | Letter case |
|---|---|---|
| `glob` (default) | the whole line; `*`, `?`, `[a-z]`, `{a\|b}` | ignored |
| `regexp` | anywhere in the line; PCRE | ignored unless the pattern has a capital |
| `simple` | the whole line, exactly | exact |
| `substr` | anywhere, exactly | exact |

In a glob, `{...}` matches one whole word.

```tf
/def -t"{Ann|Bob} waves*" wave = /echo %1 waved
/def -msimple -t"You die." dead = /echo oh no
/def -mregexp -t"^(\w+) gives you (\d+) coins" coins = /echo %{P2} from %{P1}
```

```session
<< bob waves at you
bob waved
bob waves at you
<< you die.
you die.
<< Ann gives you 5 coins
5 from Ann
Ann gives you 5 coins
```

### Which triggers run

Higher priority first. All matching `-F` triggers run. The first priority that has a matching
trigger without `-F` is the last one looked at, and one of those is picked (at random if several).

```tf
/def -p5 -F -t"*gold*" spy = /echo p5 fall-through
/def -p3 -t"*gold*" chosen = /echo p3
/def -p1 -t"*gold*" unused = /echo p1
```

```session
<< a gold coin
p5 fall-through
p3
a gold coin
```

To make a helper trigger that never steals a line from others, give it `-F`.

### Changing the line

`/substitute` replaces the line, `-ag` hides it. Later triggers see the new text.

```tf
/def -p9 -F -t"* coins" big = /substitute -aB %{*}!
/def -t"*!" shout = /echo (seen: %*)
```

```session
<< 40 coins
(seen: 40 coins!)
40 coins!
```

### One-shot triggers

Set a trap, spring it once. This waits for the reply to a command:

```tf
/def ask = /def -1 -t"Your score is *" score_once = /echo Score: %%-3%; score
```

```session
> /ask
>> score
<< Your score is 99
Score: 99
Your score is 99
<< Your score is 100
Your score is 100
```

The `%%-3` is written with two `%` because the inner definition is substituted once when `/ask` runs.

### Testing triggers

`/trigger text` runs the triggers on text you supply; `/trigger -n text` lists which would run.

```tf
/def -t"* arrives." arrive = /echo %1 is here
```

```session
> /trigger Ann arrives.
Ann is here
```

Triggers stop when `%borg` is off. More than `%max_trig` runs (default 1000) in about ten seconds
turns `%borg` off, to stop two scripts from answering each other forever.

Specification: [patterns](../specification/language/07-patterns.md), [triggers](../specification/language/08-triggers.md).

## 5. Hooks, timers and keys

### Hooks

A hook runs on a client event: `/def -h"EVENT pattern" name = body`, or `/hook EVENT = body`.

```tf
/def -hSEND gag_typos = /echo you typed: %*%; /send %*
/def -h"NOMACRO" oops = /echo No such command: %1
```

```session
> look
you typed: look
>> look
> /dance
% dance: no such command or macro
No such command: dance
```

A `SEND` hook takes the line over: nothing is sent unless the hook sends it. A quiet hook (`-q`)
only watches.

Events you will use most:

| Event | When | `%*` |
|---|---|---|
| `CONNECT`, `DISCONNECT` | a world connects or drops | world name |
| `LOGIN` | time to log in | world, character, password |
| `PROMPT` | the game sent a line with no end | the text |
| `SEND` | a line is about to be sent | the line |
| `ACTIVITY`, `BGTRIG` | something happened in a background world | world |
| `WORLD` | you switched worlds | world |
| `RESIZE` | the screen changed size | columns, lines |

The full list is in the [specification](../specification/core/11-hooks.md). Which of them fire
depends on what your application reports.

### Timers

`/repeat [-n] -<delay> <count> command`. `-n` runs the first one at once; `i` repeats forever. A
delay is seconds or `h:mm:ss`.

```tf
/def nag = /repeat -10 2 /echo still there?
```

```session
> /nag
~ 25s
still there?
still there?
```

`/repeat` returns a number; `/kill` it to stop it.

```tf
/def start = /repeat -5 i /echo ping%; /set pid=%?
/def stop = /kill %{pid}
```

```session
> /start
~ 11s
ping
ping
> /stop
~ 30s
```

`/at hh:mm command` runs once at a clock time.

`/quote` produces one line per step from a file (`'`), a shell command (`!`), a TF command
(`` ` ``) or history (`#`):

```tf
/def two = /echo alpha%; /echo beta
/def show = /quote -S /echo got: `/two
```

```session
> /show
got: alpha
got: beta
```

`-S` runs everything at once; without it, lines come one per delay.

### Keys

`/def -b"^X" name = body` or `/bind` binds a key sequence. A named key such as F5 runs the macro
`key_f5` if you define one. Keys work only where your application delivers them. The defaults are
listed in [keys.md](../keys.md).

## 6. Data structures

Lists, maps, sets, queues, record tables and pattern sets are values, like numbers. TinyFugue does
not have them. Make them with `..._new()` and `:=`. Functions that change one take its **name**.

Copying is by value: changing a copy never changes the original.

```tf
/def lists = \
    /test items := list_new("axe", "rope")%; \
    /test list_push(items, "lamp")%; \
    /test copy := items%; \
    /test list_pop(copy)%; \
    /echo $[list_len(items)] $[list_get(items, -1)] $[list_join(copy, ", ")]%; \
    /echo $[list_join(list_sort(items), " ")]
```

```session
> /lists
3 lamp axe, rope
axe lamp rope
```

### Maps and loops

```tf
/def maps = \
    /test hp := map_new("Ann", 90, "Bob", 40)%; \
    /test map_set(hp, "Cid", 70)%; \
    /foreach name,value in hp%; \
        /if (value < 80) /echo %{name} needs healing (%{value})%; /endif%; \
    /done%; \
    /echo $[map_get(hp, "Dee", "unknown")] $[map_has(hp, "Ann")]
```

```session
> /maps
Bob needs healing (40)
Cid needs healing (70)
unknown 1
```

### Sets and queues

```tf
/def sets = \
    /test seen := set_new()%; \
    /test set_add(seen, "Ann", "Bob", "Ann")%; \
    /echo $[set_len(seen)] $[set_has(seen, "Bob")]%; \
    /test q := queue_new()%; \
    /test queue_push(q, "north", "east")%; \
    /echo $[queue_pop(q)] then $[queue_pop(q)]%; \
    /test last := ring_new(2)%; \
    /test queue_push(last, 1, 2, 3)%; \
    /echo $[queue_items(last)]
```

```session
> /sets
2 1
north then east
[2,3]
```

### Record tables

```tf
/def tables = \
    /test mobs := table_new("name")%; \
    /test table_put(mobs, map_new("name", "rat", "level", 1))%; \
    /test table_put(mobs, map_new("name", "ogre", "level", 9))%; \
    /test strong := table_range(mobs, "level", 5, 99, "num")%; \
    /echo $[table_len(mobs)] $[map_get(list_get(strong, 0), "name")]
```

```session
> /tables
2 ogre
```

### Pattern sets

Match one line against many patterns at once.

```tf
/def pats = \
    /test p := patset_new()%; \
    /test patset_add(p, "attack", "* hits you*")%; \
    /test patset_add(p, "tell", "* tells you *")%; \
    /echo $[patset_first(p, "Ann tells you hi")]
```

```session
> /pats
tell
```

### Text and JSON

Substituting a container gives its JSON text. `json_decode` turns JSON back into values. A variable
made with `/set` holds only the text.

```tf
/def json = \
    /test d := json_decode('{"hp": 12, "tags": ["a","b"], "ok": true}')%; \
    /echo $[map_get(d, "hp")] $[list_len(map_get(d, "tags"))] $[map_get(d, "ok")]%; \
    /echo $[json_encode(map_new("x", list_new(1,2)))]
```

```session
> /json
12 2 1
{"x":[1,2]}
```

All the functions are in the [command reference](../library/builtin/functions-data.md); the rules
are in the [specification](../specification/core/20-data-structures.md).

## 7. Errors, waiting and events

None of this exists in TinyFugue.

### Errors

A run-time error normally prints a message and abandons the macro. `/try` catches it.

```tf
/def risky = \
    /try%; \
        /test nofunc()%; \
        /echo not reached%; \
    /catch e%; \
        /echo caught $[map_get(e, "kind")]: $[map_get(e, "message")]%; \
    /endtry%; \
    /echo carried on

/def check = \
    /try%; \
        /if ({#} == 0) /throw need an argument%; /endif%; \
        /echo ok %*%; \
    /catch e%; \
        /echo $[map_get(e, "message")]%; \
    /endtry
```

```session
> /risky
caught unknown: nofunc: no such function
carried on
> /check
need an argument
> /check x
ok x
```

A command that merely fails (returns status 0) is not an error.

### Waiting

`/await [-t<seconds>] name := operation` pauses the macro, not the client, until an operation ends.

| Operation | Gives |
|---|---|
| `op_sleep(seconds)` | nothing |
| `op_capture(commands)` | the game's reply lines, hidden from screen and triggers |
| `op_http(url)` | `status`, `headers`, `body` |
| `op_call(language, "module#name", ...)` | what a Lua or JavaScript function returns |
| `op_translate(text, to)` | a translation |

The result is a map with `ok`, `reason` and `result`, and `%?` is `ok`.

```tf
/def slow = \
    get lamp%; \
    /await op_sleep(2)%; \
    light lamp
```

```session
> /slow
>> get lamp
~ 1s
~ 2s
>> light lamp
```

`/await` needs the application to run your input through its work queue. Where it cannot, you get
`await: cannot wait here`: in a function call, in `$(...)`, in a trigger that gags or substitutes,
and in an application that only uses the direct calls. `op_capture`, `op_http`, `op_call` and
`op_translate` also need the application to perform them; without it `ok` is 0.

```tf
/def wait_value = /await op_sleep(1)%; /result 5
/def bad = /test wait_value()
```

```session
> /bad
% wait_value: await: cannot wait here
~ 2s
```

`/async macro operation` does not pause: the macro runs when the operation ends, with `%1` = `ok`
and `event_data()` = the result map.

```tf
/def finished = /echo finished, ok=%1
/def start = /async finished op_sleep(1)%; /echo started
```

```session
> /start
started
~ 2s
finished, ok=1
```

### Events

`/on name = body` handles an event, `/emit name data` raises it. Data can be any value, and every
handler runs, highest priority first. `/on` takes the options of `/def`: `/on -p5` sets the priority,
`/on -w<world>` limits a handler to one world.

```tf
/on hp = /echo hp is $[map_get(event_data(), "hp")]
/def -p5 -h'user:hp' early = /echo (higher priority runs first)
/def report = /test emit("hp", map_new("hp", 42))
```

```session
> /report
(higher priority runs first)
hp is 42
```

`/on` is `/def -h'user:name'`, so `/list`, `/undef` and priorities work on handlers.

### While you wait, things change

Locals, parameters and captures are kept across `/await`. Globals, worlds and the screen may have
changed; check them again. The line a trigger was handling has been shown already.

Details: [specification](../specification/core/21-async.md).

## 8. Larger scripts

### Files

`/load file` runs a script. `/require file` runs it unless it says it is already loaded;
`/load -o file` runs it only once. A relative name is looked for in the current directory and then
the application's library folders. `/require` is how to use a module of the standard library:

```session
> /require -q tr.tf
> /tr abc xyz aabbcc
xxyyzz
```

A file that should be read once when required starts with `/loaded`:

```text
/loaded __mine__/util.tf
/def util = ...
```

A missing file can be handled:

```tf
/def extra = \
    /try%; /load -q nothing.tf%; \
    /catch e%; /echo optional file: $[map_get(e, "kind")]%; \
    /endtry
```

```session
> /extra
optional file: load
```

### Keeping names apart

All macros and variables share one table. Prefix yours (`hp_`, `hp_report`), and use `/def -i` for
helpers so that `/list` and the save commands skip them.

### Undoing

`/unload file` removes what a file created: macros, triggers, timers.

```text
/unload ~/scripts/combat.tf
```

`/script list` shows what is loaded.

### Saving

`/savedef`, `/savegag`, `/savetrig` and friends write definitions back as `/def` lines.
`/save file` with selection options writes any set of macros. `/saveworld` writes world definitions,
which include passwords.

### Running other people's scripts

A jail confines a file to one world with only the rights you grant:

```text
/load -jail -world mud -grant send,lines,define,hook friend.tf
```

Without a grant it can compute and print, nothing else. See
[security](../specification/core/security-lanes.md). The same lanes protect you from packages and
downloaded code, but never from a trigger of your own that evaluates game text: keep game text out of
`/eval`, `eval()`, `/quote` and `/repeat`.

### Packaging

A folder of scripts can be shipped as one `.gtfx` file, built with the `gtfx` tool:

```text
gtfx pack -name mylib -version 1.0 -entry main.tf -o mylib.gtfx mylib/
```

`/load mylib.gtfx` runs `main.tf`, and `/require other.tf` then also finds files inside the package.
See the [integration guide](integration.md#packages).

## Where next

[Tips and tricks](tips-and-tricks.md), [debugging](debugging.md), the
[command reference](../library/README.md), the [runnable examples](../../examples/README.md) and, if
you know TinyFugue, [what differs](../differences.md).
