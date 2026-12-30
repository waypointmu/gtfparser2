# status bar (`STA-*`)

Script names: `tfstatus.tf`. See `00-conventions.md`.
**Protection**: default open. **Private helpers**: none required.
**Override points**: the `status_int_*` and `status_var_insert` variables, `clock_format`, the field list
(`/status_add` and friends), `/status_int_more`.

| ID | Rule | Example -> expected |
|---|---|---|
| STA-01 | Loading applies the default layout: `status_fields()` is `@more:8:rB :1 @world :1 @read:6 :1 @active:11 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5` `[literal]` | as stated on a fresh start |
| STA-02 | Variables: `std_clock_format`=`%H:%M`, `clock_format` a copy; `status_field_defaults` the layout; for more, world, read, active, log, mail, clock a shipped `status_std_int_<x>` and the effective `status_int_<x>` copy, and `status_std_var_insert` / `status_var_insert`. | `/echo %std_clock_format` -> `%H:%M` |
| STA-03 | `@world`: current world name; `(no world)` if none; `!` before it when disconnected `[literal]`. | fresh -> `(no world)` |
| STA-04 | `@read` `(Read)` during a keyboard read; `@active` `(Active:NN)` when non-zero; `@log` `(Log)` while logging; `@mail` `(Mail)` for one unread mail file, `Mail NN` style for more; `insert` `(Over)` when insert is off; `@clock` per `clock_format`; `@more` only when limited or paused. `[literal]` | `/set insert=off` -> `(Over)` |
| STA-05 | `/status_int_more` (paging text): limited and not paused: `LIMIT ON`. Else with old queued lines: `L` or space, old (width 3), `+`, new (width 3), 1000 and up as `<n/1000>k`; with none: `LIM ` if limited else `More`, then new (width 4), 10000 and up as `<n>k`. `[literal]` | paused, 5 new lines -> `More   5` |
| STA-06 | `/status_defaults` restores all the variables and the layout, dropping custom fields, without deprecation warnings. | after `/status_rm @clock` -> clock back |
| STA-07 | `/status_save <name>`, `/status_restore <name>` keep and restore layouts; unknown: `% No saved status "<name>".` `[literal]` | save, remove a field, restore -> field back |
| STA-08 | `/clock [on\|off\|<format>]`: `0/off/no` removes `@clock`; `1/on/yes` or nothing shows it; other text sets `clock_format`. Field width = length of the formatted time; existing field keeps attributes, else appended. | `/clock off` -> gone; `/clock` -> `@clock:5`; 8-char format -> `@clock:8` |
