# Script and application functions

Built in. See [the function index](functions.md).

## Evaluation and arguments

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="eval"></a>`eval(s[,level])` | run `s` as a macro body where you are; the value of its last command | `eval("/return 3") + 1` | `4` |
| <a id="test"></a>`test(expr)` | evaluate a string as an expression | `test("1+1")` | `2` |
| <a id="getopts"></a>`getopts(spec[,init])` | take options off a macro's arguments into `opt_x`; in `spec`, `:` after a letter takes text, `#` a number, `@` a time |  |  |
| <a id="words"></a>`words(s)` | split on blanks into a list | `words("a  b c")` | `["a","b","c"]` |

`eval` runs what you give it. Never pass it text from the game.

```tf
/def opts = /if (!getopts("an#", "")) /return 0%; /endif%; /echo a=%{opt_a} n=%{opt_n} rest=%*
```

```session
> /opts -a -n3 one two
a=1 n=3 rest=one two
> /opts -z
% opts -z: invalid option
% opts: options: -a -n<integer>
```

## Variables, names and macros

More, with examples: [Managing macros and key bindings from a script](managing-macros.md).

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="var_exists"></a>`var_exists(name)` | 1 if a variable of exactly this name is set | `var_exists("borg")` | `1` |
| <a id="names"></a>`names(kind[,prefix])` | names of `macro variable world socket inputword command function` | `names("world")` | `["mud"]` |
| <a id="var_alias"></a>`var_alias(old,name)` | make `old` another name of variable `name` |  |  |
| <a id="hook_alias"></a>`hook_alias(old,event)` | make `old` another name of a hook event |  |  |
| <a id="macro_query"></a>`macro_query(filter)` | macros matching a map of `name trigger hook bind attrs invisible world lane source`; a list of maps | `list_len(macro_query(map_new("name","trig","invisible",1)))` | `1` |
| <a id="macro_select"></a>`macro_select([args])` | the numbers of the macros `/list args` would show, as a set |  |  |
| <a id="macro_lines"></a>`macro_lines(numbers[,numbered])` | their `/def` lines |  |  |
| <a id="macro_delete"></a>`macro_delete(ids)` | remove by number; how many |  |  |
| <a id="macro_enable"></a>`macro_enable(ids,on)` | switch macros off (0) or on without removing them |  |  |
| <a id="macro_origin"></a>`macro_origin(name)` | which origin defined a macro; empty for you, 0 if unknown | `macro_origin("nosuch")` | `0` |
| <a id="current_origin"></a>`current_origin()` | origin of the running code | `current_origin()` | (empty) |
| <a id="current_lib"></a>`current_lib()` | library the running code was loaded as | `current_lib()` | (empty) |
| <a id="loaded_files"></a>`loaded_files()` | files loaded so far, first first |  |  |

A switched-off macro's trigger, hook or key does not fire:

```tf
/def -t"* waves." w = wave %1
/def demo = \
    /test ids := macro_select("-mglob w")%; \
    /echo $[macro_lines(ids)]%; \
    /test macro_enable(ids, 0)%; \
    /echo off: $(/trigger -n Ann waves.)%; \
    /test macro_enable(ids, 1)%; \
    /trigger Ann waves.%; \
    /test macro_delete(ids)%; \
    /trigger Ann waves.
```

```session
> /demo
["/def -p1 -mglob -t'* waves.' w = wave %1"]
off: % Text would have triggered 0 macros.
>> wave Ann
```

## Who is running this

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="typed"></a>`typed()` | 1 in what the person typed, 0 in a trigger or process |  |  |
| <a id="caller_lane"></a>`caller_lane()` | rank of the caller |  |  |
| <a id="test_mode"></a>`test_mode()` | 1 while lines are being fed for testing | `test_mode()` | `0` |
| <a id="export_exists"></a>`export_exists(name)` | 1 if Lua or JavaScript export `module#name` exists | `export_exists("a#b")` | `0` |
| <a id="export_call"></a>`export_call(name,args...)` | call it |  |  |

## Events

See [events](hooks.md#on).

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="emit"></a>`emit(name[,data])` | raise an event; returns how many handlers ran | `emit("nobody")` | `0` |
| <a id="event_data"></a>`event_data()` | the value the handler was given |  |  |
| <a id="event_lane"></a>`event_lane()` | rank of whoever raised it |  |  |
| <a id="event_source"></a>`event_source()` | where it came from |  |  |

## Waiting

Used with [`/await` and `/async`](waiting.md). Each returns a handle like `op:1`.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="op_sleep"></a>`op_sleep(seconds)` | finish after a delay |  |  |
| <a id="op_capture"></a>`op_capture(commands[,options])` | send commands and collect the reply |  |  |
| <a id="op_http"></a>`op_http(url[,options])` | web request |  |  |
| <a id="op_call"></a>`op_call([language,]name,args...)` | call `module#name` in Lua or JavaScript |  |  |
| <a id="op_eval"></a>`op_eval(language,code)` | run code in another language |  |  |
| <a id="op_translate"></a>`op_translate(text,to[,from[,direction]])` | translate, where the application can |  |  |
| <a id="op_cancel"></a>`op_cancel(handle)` | stop an operation; 1 if it was still running | `op_cancel(op_sleep(5))` | `1` |
| <a id="capture"></a>`capture(commands,macro[,options])` | short for `/async macro op_capture(...)` |  |  |
| <a id="export_call_async"></a>`export_call_async(name,macro,args...)` | short for calling an export that waits |  |  |
| <a id="translate_available"></a>`translate_available()` | 1 if the application translates | `translate_available()` | `0` |

## Storage

Values the application keeps between sessions, one set per script and world.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="store_set"></a>`store_set(key,value[,scope])` | save; scope `"global"` for all worlds | `store_set("hp", 40)` | `1` |
| <a id="store_get"></a>`store_get(key[,default])` | read | `store_get("hp")` | `40` |
| <a id="store_keys"></a>`store_keys([prefix])` | the keys | `store_keys()` | `["hp"]` |
| <a id="store_delete"></a>`store_delete(key)` | remove | `store_delete("hp")` | `1` |

Without storage from the application the values are lost when you leave.

## Other languages and game protocols

These need the application; without it they warn and return 0.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="interop"></a>`interop(language,code)` | run code; see [`/interop`](system.md#interop) |  |  |
| <a id="interop_call"></a>`interop_call(language,name,args...)` | call `module#function` |  |  |
| <a id="calllua"></a>`calllua(name,args...)` | call a Lua function |  |  |
| <a id="python"></a>`python(expr)` | evaluate Python |  |  |
| <a id="gmcp"></a>`gmcp(message[,w])` | send a GMCP message |  |  |
| <a id="msdp"></a>`msdp(data[,w])` | send MSDP |  |  |
| <a id="atcp"></a>`atcp(message[,w])` | send ATCP |  |  |
| <a id="option102"></a>`option102(data[,w])` | send telnet option 102 |  |  |

`lua(code)` and `js(code)` are [library macros](../gtflib/io.md#lua-and-js).

## Engine information

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="seam"></a>`seam(name)` | `connected`, `default` or `absent`: what the application provides (see [`/seams`](system.md#seams)) | `seam("display")` | `connected` |
| <a id="profile_data"></a>`profile_data()` | the [profile](system.md#profile) as a list |  |  |

## Further reading

- [events](../../guides/tfscripting.md#events)
- [waiting](../../guides/tfscripting.md#waiting)
- [running other people's scripts](../../guides/tfscripting.md#running-other-peoples-scripts)
