# Default keys and editing macros (`kbbind.tf`, `kbfunc.tf`, `kb-*.tf`, `kbregion.tf`)

`kbbind.tf` is **loaded at start**, `kbfunc.tf` on first use. `kb-tf.tf`, `kb-emacs.tf`,
`kb-bash.tf` and `kbregion.tf` **need `/require`**. All need an application with an input line.

- Which key does what: [default keys](../../keys.md)
- [/defaultkeys](#defaultkeys), [/dokey_ and /kb_ macros](#editing-macros), [key_ macros](#key-macros)
- [Other key sets](#other-key-sets)

Binding your own keys is [built in](../builtin/keys.md).

<a id="defaultkeys"></a>

## /defaultkeys

```text
/defaultkeys [on | off | auto]
```

`off` removes the library's bindings (yours stay), `on` restores them all, `auto` follows the
application. Without an argument it says which is in force.

```session
> /defaultkeys
% Default keys: auto (none).
```

## Key macros

A named key runs the macro `key_<name>`; redefine it to change the key: `/def key_f5 = /who`,
`/def key_up = /dokey recallb`. Names: `up down left right home end insert delete pgup pgdn tab
f1`...`f20`, with `ctrl_`, `meta_`, `shift_` or `esc_` in front, and `nkp0`...`nkp9` for the keypad.
A key with no `key_` macro does nothing.

## Editing macros

The default keys run these; bind them to other keys as you like. `%kbnum` repeats them.

| Macros | Action |
|---|---|
| `/dokey_bspc /dokey_dch /dokey_bword /dokey_dword /dokey_deol /dokey_dline` | delete back, forward, word back, word forward, to end, line |
| `/dokey_left /dokey_right /dokey_wleft /dokey_wright /dokey_up /dokey_down /dokey_home /dokey_end` | move |
| `/dokey_recallb /dokey_recallf /dokey_recallbeg /dokey_recallend /dokey_searchb /dokey_searchf` | history |
| `/dokey_page /dokey_pageback /dokey_hpage /dokey_hpageback /dokey_line /dokey_lineback /dokey_pgup /dokey_pgdn /dokey_flush /dokey_selflush` | scroll |
| `/dokey_newline /dokey_lnext /dokey_pause /dokey_redraw /dokey_socketb /dokey_socketf` | other |
| `/kb_backward_kill_line /kb_kill_word /kb_backward_kill_word` | delete |
| `/kb_capitalize_word /kb_upcase_word /kb_downcase_word /kb_transpose_chars /kb_collapse_space` | change text |
| `/kb_last_argument /kb_expand_line /kb_nth_word /kb_goto_match` | last argument of the previous line, substitute the line, word position, matching bracket |
| `/kb_up_or_recallb /kb_down_or_recallf /kb_toggle_limit /kb_world n /kb_tab` | arrows, limit, world number `n`, Tab |

Redefining a `dokey_` or `kb_` macro warns; redefine the `key_` macro that calls it.

## Other key sets

| File | Gives |
|---|---|
| `/require kb-tf.tf` | TinyFugue's own bindings |
| `/require kb-emacs.tf` | Emacs style, with mark and cut |
| `/require kb-bash.tf` | bash style |
| `/require kbregion.tf` | cut and paste in the input line: `/kb_set_mark`, `/kb_copy_region`, `/kb_cut_region`, `/kb_paste_buffer`, `/kb_exchange_point_and_mark` |

The keys of each set are listed in [default keys](../../keys.md#other-key-sets). Your own bindings
always stay.

Guide: [keys](../../guides/tfscripting.md#keys).
