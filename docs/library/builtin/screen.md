# Status line

The status line is made of fields. The application draws it; if it cannot, the layout is still kept.
These commands are built in; [saving layouts, the clock and the paging
text](../gtflib/status.md) come from the script library.

- [/status_add](#status_add), [/status_edit](#status_edit), [/status_rm](#status_rm), [/status_clear](#status_clear)

For filtering the screen see [`/limit`](output.md#limit).

## Fields

A field is `[name][:[-]width][:attrs]`.

- `name` is a quoted text (`"HP"`), a variable name, one of `@more @world @read @active @log @mail
  @clock`, or empty (padding).
- `width` is in columns; negative right-justifies; 0 takes the rest of the line (one per row).
- `attrs` as in [attributes](triggers.md#attributes).

A variable field shows the variable's value, or the value of the expression in
`%status_var_<name>`. Up to six rows exist; `%status_height` of them are shown.

## /status_add

```text
/status_add [-A[field] | -B[field]] [-s<n>] [-r<row>] [-x] [-c] field ...
```

Adds fields, at the end by default. `-A` after a field, `-B` before it, `-s` padding (default 1),
`-r` which row, `-x` skip fields already there, `-c` replace the row.

```tf
/set hp=50
/def add = /status_add -A@world hp:4
```

```session
> /add
> /eval /echo $[status_fields()]
@more:8:rB :1 @world :1 hp:4 :1 @read:6 :1 @active:11 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5
```

## /status_edit

```text
/status_edit [-r<row>] field
```

Replaces the first field of that name.

```session
> /status_edit @world:20
> /eval /echo $[status_fields()]
@more:8:rB :1 @world:20 :1 @read:6 :1 @active:11 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5
```

## /status_rm

```text
/status_rm [-r<row>] name
```

Removes a field and its padding.

```session
> /status_rm @clock
> /status_rm nosuch
% STATUS_RM: nosuch: no such field
```

## /status_clear

```text
/status_clear -r<row>
```

Empties a row. Without `-r` it does nothing. [`/status_defaults`](../gtflib/status.md#status_defaults)
puts the standard layout back.

```session
> /status_clear -r0
> /eval /echo [$[status_fields()]]
[]
```

## See also

[`status_fields()` and `status_width()`](functions-world.md#status_fields).

## Further reading

- [hooks](../../guides/tfscripting.md#hooks)
