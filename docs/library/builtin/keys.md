# Keys and the input line

Binding keys to commands and editing the line you are typing. The commands here are built in, but
they need an application with an input line; many of the editing macros and all the default keys come
from the [script library](../gtflib/keys.md). The default keys are listed in [keys.md](../../keys.md).

- [/bind](#bind), [/unbind](#unbind), [/dokey](#dokey), [/input](#input)
- [Input line functions](functions-world.md#input-line-functions)

Guide: [keys](../../guides/tfscripting.md#keys).

## /bind

```text
/bind keys [= body]
```

Runs `body` when the key sequence is typed. Returns 1, or 0 for an empty sequence.

| Written | Means |
|---|---|
| `^X` | Ctrl+X; `^?` is DEL, `^[` is Esc |
| `\nnn`, `\0nnn`, `\0x..` | a byte by decimal, octal or hex number |

`/bind` replaces a binding written the same way. `/def -b'keys' name = body` does the same with a
[macro name](macros.md#def). A sequence that is the start of another binding, or starts with one, is
refused. Named keys (arrows, function keys) are better set up by defining `key_<name>`, for example
`/def key_f5 = /who`.

```tf
/def setup = /bind ^Xw = who
```

```session
> /setup
> /list -i -b'^Xw'
% 416: /def -b'^Xw' = who
```

(The number depends on your script. Listing bindings needs `-i` here.)

## /unbind

```text
/unbind keys
```

Removes the binding. The text must be written as it was in `/bind`.

```session
> /unbind ^Xq
% UNBIND: No binding for ^Xq
```

## /dokey

```text
/dokey name
```

Does one editing action. A count in `%kbnum` repeats it.

| Name | Action |
|---|---|
| `LEFT RIGHT UP DOWN HOME END WLEFT WRIGHT` | move the cursor |
| `BSPC DCH BWORD DWORD DEOL DLINE` | delete back, forward, word, to end, line |
| `RECALLB RECALLF RECALLBEG RECALLEND` | older, newer, oldest, newest input |
| `SEARCHB SEARCHF` | search history for what is typed |
| `PAGE PAGEBACK HPAGE HPAGEBACK LINE LINEBACK` (also `PGUP PGDN`) | scroll |
| `FLUSH SELFLUSH CLEAR REDRAW REFRESH` | screen |
| `NEWLINE LNEXT PAUSE` | submit, literal next, pause |
| `SOCKETB SOCKETF` | previous, next world |

```session
> /dokey bword
% bell: not supported by this client
```

An action that changes nothing rings the bell (this session has no bell). An unknown name says
`No editing function`.

## /input

```text
/input text
```

Types `text` into the input line at the cursor.

## See also

[Library keys and `kb_` commands](../gtflib/keys.md), [completion](../gtflib/completion.md).
