# Managing macros and key bindings from a script

Triggers, hooks and key bindings are all macros. These functions let a script find them and change
them, which is what a key binding manager or a trigger manager needs. They are not part of classic
TinyFugue, which has only `/list`.

| Function | Does |
|---|---|
| `macro_query([filter])` | a list of maps, one for each macro that matches |
| `macro_select([args])` | the numbers of the macros `/list args` would show, as a set |
| `macro_lines(numbers[,numbered])` | their `/def` lines |
| `macro_enable(numbers, on)` | switch off (0) or on (1) |
| `macro_delete(numbers)` | remove; returns how many |

`numbers` is one macro's number, or a list or set of them.

## What `macro_query()` tells you

Each map has: `id` (the macro's number), `name`, `body`, `trigger`, `hook`, `bind` (the key),
`attrs`, `invisible`, `enabled`, `world`, `priority`, `lane` (who defined it), `source` (the file)
and `line` (its `/def` command).

A filter is a map of fields that must be equal to what you give. It is not a pattern match. To ask
for "anything with a key", loop and test the field yourself.

```tf
/def -b'^Xq' hello = /echo hello

/def mykey = \
  /foreach _m in macro_query(map_new("name", "hello")) %; \
    /echo -- $[map_get(_m, "bind")] runs $[map_get(_m, "name")]: $[map_get(_m, "body")]%; \
    /done
```

```session
> /mykey
^Xq runs hello: /echo hello
```

## A small key binding manager

`/keys [text]` lists the bindings, `/keyoff key` and `/keyon key` switch one off and on, and
`/keydel key` removes it.

```tf
/def keys = \
  /foreach _m in macro_query() %; \
    /let _key=$[map_get(_m, "bind")]%; \
    /let _body=$[map_get(_m, "body")]%; \
    /if (_key !~ "" & strstr(_body, {*}) >= 0) \
      /echo -- $[pad(_key, -8)] $[map_get(_m, "enabled") ? "on " : "off"] %{_body}%; \
    /endif%; \
  /done

/def keyid = \
  /foreach _m in macro_query(map_new("bind", {1})) %; \
    /result map_get(_m, "id")%; \
  /done%; \
  /result 0

/def keyoff = /test macro_enable(keyid({1}), 0)
/def keyon  = /test macro_enable(keyid({1}), 1)
/def keydel = /test macro_delete(keyid({1}))

/def -b'^Xq' = /echo hello
```

```session
> /keys hello
^Xq      on  /echo hello
> /keyoff ^Xq
> /keys hello
^Xq      off /echo hello
> /keydel ^Xq
> /keys hello
```

## The same with `/list` arguments

`macro_select()` takes what `/list` takes, so you can use its patterns:

```tf
/def -t"* waves." greet = wave
/def show = /foreach _line in macro_lines(macro_select("-t*waves*")) %; /echo -- %{_line}%; /done
```

```session
> /show
/def -p1 -mglob -t'* waves.' greet = wave
```

## What a script is allowed to see

A caller sees only the macros its lane may see, and can change only those it may change. Private
definitions of a higher lane do not appear. Use `lane` and `source` to tell a person's own bindings
from the library's.

See also [/bind](keys.md#bind), [/unbind](keys.md#unbind), [/list](macros.md#list) and
[the function list](functions-script.md).
