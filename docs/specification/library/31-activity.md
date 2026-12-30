# stacks, queues, active-world queue (`ACT-*`)

Script names: `stack-q.tf`, `world-q.tf`. See `00-conventions.md`. The per-world line-count status field is `activity_status.tf` and
`activity_status2.tf`, loaded only by `/require`: ACT-2x below.
**Protection**: default open. **Private helpers**: the tracking hooks.
**Override points**: the commands, `^[w`, variables `active_worlds`, `prev_worlds`, `fg_world`.
Under a jail the queue names only the script's world.

| ID | Rule | Example -> expected |
|---|---|---|
| ACT-01 | Stacks and queues are words in a named variable. `/push <w> [<name>]` adds in front (default `stack`); `/pop [<name>]` removes and returns the front. | push a, push b -> `stack` = `b a ` (trailing space); `$(/pop)` -> `b` |
| ACT-02 | `/enqueue <w> [<name>]` adds at the end (default `queue`); `/dequeue [<name>]` removes and returns the front. | enqueue x, y -> ` x y` (leading space); `$(/dequeue)` -> `x` |
| ACT-03 | Taking from an empty or unset name gives nothing. | `$(/pop nosuch)` -> empty |
| ACT-10 | A background world with unseen lines is added once to `active_worlds`. | two lines -> one entry |
| ACT-11 | The current world's name is kept in `fg_world`. On world change, the world left goes back to `active_worlds` if it still has unseen lines, else to the front of `prev_worlds` without duplicates; the world entered leaves `active_worlds`. A world named `rwho` is never recorded. | switch a->b -> `prev_worlds` starts `a` |
| ACT-12 | `/to_active_world`: switch to the first queued; else `% No active worlds.` `[literal]` | - |
| ACT-13 | `/to_active_or_prev_world` (`^[w`): first queued, else the most recent still-connected previous world (dead ones discarded); status 1 on that path. | - |
| ACT-14 | `/list_active_worlds`: `% Active worlds:  <names>` or `% No active worlds.` `[literal]` | - |

## The activity field (`ACT-2x`): `activity_status.tf`, `activity_status2.tf`

Loaded only by `/require`; without them the status bar keeps `(Active:NN)`. Written from observing a
running `tf`.

| ID | Rule | Example -> expected |
|---|---|---|
| ACT-20 | Loading `activity_status.tf` sets the layout `@more:8:rB :1 @world:11 :1 activity_status :1 @read:6 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5`. The field is `(<label>:<n> <label>:<n>)`, nothing when there is no entry. | - |
| ACT-21 | One entry per background world with unseen lines, in the order they became active; `n` is `nactive(<world>)`, so gagged lines are not counted. A disconnected world is prefixed `!`. Visiting a world removes its entry. `%activity_status` holds the entries without parentheses; `/update_activity` refreshes it, as do text in a background world, a connect or disconnect, a change of world and a resize. | `(Cee:2 !Bee:1)` |
| ACT-22 | A label has `trunc(field width / entries) - 5` columns (one entry is assumed when there is none). A name that fits is written whole; else the world's own short text, as it is; else the abbreviation. `/status_label <world>` gives the label. The world is the whole argument text, spaces included. | - |
| ACT-23 | `/status_abbr <width> <name>`: a word is a capital and the small letters after it, or a run of small letters. While too long, the last word of two letters or more loses its last one; then the first character that is neither letter nor digit is dropped, repeatedly. Words and digits are never dropped. A width that is no number is 0. | `12 Mighty_Kingdom-of.Things` -> `Mighty_K-o.T`; `0 Typhon Accords` -> `TA` |
| ACT-24 | `/set_status_abbr <world> <text>`: the last argument is the text, those before it the world; with fewer than two nothing happens. `/unset_status_abbr <world>`. Stored in `status_abbr__<textencode(world)>`. | `/set_status_abbr Two Words 2W` -> `status_abbr__Two_32_Words` |
| ACT-25 | `/activity_color <attributes>`, run by a trigger of a background world, colours that world's entry; attributes add up and the last colour wins. Visiting the world forgets them. Stored in `activity_color_<textencode(world)>`. | - |
| ACT-26 | `activity_status2.tf` loads the first and shows read as `R` and insert off as `O` (one column each, reverse) and logging as `L`: `... activity_status :1 @read:1:r insert:1:r @log:1 :1 @mail:6 :1 kbnum:4 :1 @clock:5`. | - |

The application supplies the counts (`Socket.Unseen`, updated before it raises `BGTEXT`) and raises the hooks.

Differences from `tf`: letters of every alphabet make words (`tf` drops non-ASCII letters as punctuation);
the field is redrawn on a resize; `/status_label` with no entry gives a label instead of a division error.

**Engine**: a named status field whose text is empty is drawn without its attributes, as `tf` draws it
(STAT-01).
