# Completion (`completions.tf`, `complete.tf`)

**Loaded on first use**, and **off** until you switch it on. It needs an application with an input
line; it is not offered on web or mobile.

## /completions

```text
/completions [on | off]
```

```session
> /completions on
```

## /complete

```text
/complete [kind]
```

Completes the word before the cursor. Esc Tab does the same, and Tab when output is not paused. If
several words fit, it completes as far as they agree; try again to see the list.

| Kind | Completes | Key with `kb-tf.tf` |
|---|---|---|
| `context` (default) | whatever fits where you are | Esc Tab |
| `user_defined` | words in `%completion_list` | Esc ; |
| `input_history` | words you typed | Esc i |
| `filename` | files | Esc / |
| `hostname` | hosts | Esc @ |
| `variable` | variables | Esc % |
| `macroname` | commands and macros | Esc $ |
| `worldname` | worlds | Esc Ctrl+W |

Add a kind of your own by defining `complete_<kind>`; `_complete_from_list` does the work:

```tf
/def complete_herbs = /_complete_from_list %1 sage thyme mint
```

Then `/complete herbs` completes `th` to `thyme`.
