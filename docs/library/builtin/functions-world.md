# World, screen and input line functions

Built in. See [the function index](functions.md), [worlds](worlds.md) and [keys](keys.md). A world
argument is a world's name; left out, it means the current world.

The examples run with one connected world called `mud` and no screen or keyboard.

## Worlds and connections

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="addworld"></a>`addworld(name,type[,host,port,char,password,mfile,flags,src])` | define a world; 1 or 0; flags: `x` TLS, `p` no proxy, `e` echo | `addworld("new","tiny","example.org",23)` | `1` |
| <a id="world_info"></a>`world_info([[world,]field])` | a field of a world: `name type character password host port mfile login proxy src cipher` | `world_info("mud","host")` | `mud.example.org` |
| <a id="fg_world"></a>`fg_world()` | name of the world in front | `fg_world()` | `mud` |
| <a id="is_connected"></a>`is_connected([w])` | 1 if connected | `is_connected("nosuch")` | `0` |
| <a id="is_open"></a>`is_open([w])` | 1 if connected or open without a connection | `is_open("nosuch")` | `0` |
| <a id="nactive"></a>`nactive([w])` | worlds with unseen text, or unseen lines in `w` | `nactive()` | `0` |
| <a id="idle"></a>`idle([w])` | time since the last keystroke, or since `w` last sent something |  |  |
| <a id="sidle"></a>`sidle([w])` | time since you last sent to `w` |  |  |
| <a id="send"></a>`send(text[,world[,flags]])` | send a line; flag `h` lets `SEND` hooks take it |  |  |
| <a id="prompt"></a>`prompt(text)` | set the current world's prompt |  |  |
| <a id="fake_recv"></a>`fake_recv(text[,world[,flags]])` | treat text as received from a world; triggers run; flag `r` splits lines |  |  |
| <a id="control"></a>`control([w])` | who controls a shared connection, or empty | `control()` | (empty) |
| <a id="control_mine"></a>`control_mine([w])` | 1 if this client controls it | `control_mine()` | `1` |

```tf
/def -t"You are hungry." eat = eat bread
/def test_it = /test send("look")%; /test fake_recv("You are hungry.")
```

```session
> /test_it
>> look
>> eat bread
You are hungry.
```

`fake_recv` is handy for testing triggers.

## Screen and paging

The application answers these; without one you get the value shown.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="columns"></a>`columns()` | screen width | `columns()` | `80` |
| <a id="lines"></a>`lines()` | screen height | `lines()` | `24` |
| <a id="winlines"></a>`winlines()` | height of the output window | `winlines()` | `23` |
| <a id="isatty"></a>`isatty()` | 1 on a terminal | `isatty()` | `0` |
| <a id="morepaused"></a>`morepaused([w])` | 1 if output is paused at "More" | `morepaused()` | `0` |
| <a id="moresize"></a>`moresize([flags[,w]])` | lines waiting below the screen; `n` new, `l` limited, `a` all | `moresize()` | `0` |
| <a id="morescroll"></a>`morescroll(n)` | scroll `n` lines (negative: back); lines moved |  |  |
| <a id="status_fields"></a>`status_fields([row])` | the fields of a [status line](screen.md) row | `status_fields(3)` | (empty) |
| <a id="status_width"></a>`status_width(field)` | columns a field takes | `status_width("@world")` | `21` |
| <a id="keycode"></a>`keycode(name)` | bytes a key sends: `Up`, `Down`, `Home`, `PgUp`, `F1`, `Delete` and so on |  |  |

## Input line functions

These work on the line being typed, so they need an application with an editable input line. Positions
count from 0. In the meaning column the buffer is `ab cd` with the cursor at the end.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="kbhead"></a>`kbhead()` | text before the cursor: `ab cd` |  |  |
| <a id="kbtail"></a>`kbtail()` | text from the cursor on: empty |  |  |
| <a id="kbpoint"></a>`kbpoint()` | cursor position: 5 |  |  |
| <a id="kblen"></a>`kblen()` | length: 5 |  |  |
| <a id="kbgoto"></a>`kbgoto(p)` | move the cursor, returns the position |  |  |
| <a id="kbdel"></a>`kbdel(p)` | delete from the cursor to `p` |  |  |
| <a id="kbcharback"></a>`kbcharback(n)` | position `n` characters back, without moving |  |  |
| <a id="kbcharfwd"></a>`kbcharfwd(n)` | position `n` characters on |  |  |
| <a id="kbwordleft"></a>`kbwordleft([p])` | start of the word before |  |  |
| <a id="kbwordright"></a>`kbwordright([p])` | end of the word after |  |  |
| <a id="kbmatch"></a>`kbmatch([p])` | position of the bracket matching the next `()[]{}`, or -1 |  |  |
| <a id="nread"></a>`nread()` | how many keyboard reads are waiting | `nread()` | `0` |
| <a id="read"></a>`read()` | obsolete; warns and returns empty |  |  |

## Keys

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="bind_keynames"></a>`bind_keynames(level[,names])` | make named keys with no binding run `key_<name>` macros: 0 off, 1 all, 2 function and paging keys |  |  |
| <a id="bind_unbound"></a>`bind_unbound(keys,command)` | bind only if nothing uses those keys; 1 if bound |  |  |

## Further reading

- [keys](../../guides/tfscripting.md#keys)
