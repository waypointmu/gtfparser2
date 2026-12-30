# Activity in other worlds (`world-q.tf`, `activity_status.tf`)

`world-q.tf` is **loaded at start**. `activity_status.tf` and `activity_status2.tf` **need
`/require`**.

- [/to_active_world, /to_active_or_prev_world, /list_active_worlds](#to_active_world)
- [The activity field](#the-activity-field)

A world you are not looking at that receives text is **active**. The application reports this.

<a id="to_active_world"></a><a id="to_active_or_prev_world"></a><a id="list_active_worlds"></a>

## /to_active_world, /to_active_or_prev_world, /list_active_worlds

```text
/to_active_world
/to_active_or_prev_world
/list_active_worlds
```

Switch to the next world with unread text; the second goes back to the previous world if there is
none. Esc w runs the second.

```session
> /to_active_world
% No active worlds.
> /list_active_worlds
% No active worlds.
```

## The activity field

<a id="status_abbr"></a><a id="status_label"></a><a id="set_status_abbr"></a><a id="unset_status_abbr"></a><a id="update_activity"></a><a id="activity_color"></a>

```text
/require activity_status.tf
/status_label world
/set_status_abbr world text      /unset_status_abbr world
/status_abbr width name
/activity_color attributes
/update_activity
```

Replaces `(Active:n)` with each busy world and its unread line count, such as `(Cee:2 !Bee:1)`;
`!` marks a disconnected one. Long names are abbreviated, or set your own text with
`/set_status_abbr`. `/activity_color`, run from a trigger in a background world, colours its entry.
`activity_status2.tf` is the same with narrower read, insert and log markers.

```tf
/require -q activity_status.tf
/def demo = /echo $(/status_abbr 12 Mighty_Kingdom-of.Things)
```

```session
> /demo
Mighty_K-o.T
```

## See also

[`/fg`](../builtin/worlds.md#fg), [hooks `ACTIVITY` and `BGTEXT`](../builtin/hooks.md#the-events).
