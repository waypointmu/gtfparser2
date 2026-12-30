# movement and timer helpers: map, speedwalk, tick (`MOV-*`)

Script names: `map.tf`, `spedwalk.tf`, `tick.tf`; load on request. See `00-conventions.md`. The other tintin
command names are left to the application.
**Protection**: default open. **Private helpers**: expansion and reversal helpers. Public: `_map_hook`
(the mapping recorder; speedwalk depends on it existing while mapping).
**Override points**: `tick_warn`, `tick_action`, `ticksize`, `path`.

## Map
| ID | Rule | Example -> expected |
|---|---|---|
| MOV-01 | `/mark`: `% Will start mapping here.`, empty `path`, record typed lines that are exactly one of `n s e w ne sw nw se u d`; they are still sent. | typed `n`,`look`,`sw`,`north`,`n ` -> `path` ` n sw` |
| MOV-02 | `/map <dir>` appends; `/path` prints `% Path: <path>` (leading space); `/unpath` drops the last; `/unmark` clears, stops, `% Mapping disabled.` | - |
| MOV-03 | `/revert` drops the last and sends its opposite (n/s e/w ne/sw nw/se u/d) without recording; other word: `% Don't know how to revert from "<w>".`, kept. | after `sw` -> sends `ne` |
| MOV-04 | `/savepath <name>` defines invisible `<name>` replaying the path. `/dopath <item>...`: execute each; a number before another item repeats it. A bare word is sent, `/x` runs. | `/dopath 2 n e` -> `n n e`; `/dopath look 2` -> `look`,`2` |
| MOV-05 | A user's non-fall-through SEND hook between the recorder's priority (9999) and default can block the send while the move is still recorded (as `tf`). | - |

## Speedwalk
| ID | Rule | Example -> expected |
|---|---|---|
| MOV-10 | `/speedwalk` toggles: `% Speedwalk enabled.` / `% Speedwalk disabled.` | - |
| MOV-11 | While on, a typed line made only of groups `[digits]` + one of `n s e w u d` is sent as repeated single moves; other lines unchanged. | `ne3ses` -> `n e s s s e s`; `n 3e` unchanged |
| MOV-12 | Hook priority `maxpri`, not fall-through; with mapping on, each expanded move is recorded and the raw line is not. | `2w` -> `path` gains `w w` |

## Tick
| ID | Rule | Example -> expected |
|---|---|---|
| MOV-20 | `ticksize` 75, `next_tick` 0 = stopped. `/tickon`, `/tickset` (re)start; `/tickoff` stops; `/ticksize <n>` sets. | `/tickoff` -> `next_tick` 0 |
| MOV-21 | `/tick`: `% <seconds> seconds until tick` or `% Tick counter is not running.` | stopped -> second |
| MOV-22 | 10 s before each tick `/tick_warn` (default `% Next tick in 10 seconds.`); at it `/tick_action` (default `% TICK`); then restart. | redefine `tick_action` -> it runs |
| MOV-23 | **DIFFERENCE**: with `ticksize` <= 10 no warning is scheduled. | `/ticksize 5`, `/tickon` -> only TICK |

All quoted messages are `[literal]`.
