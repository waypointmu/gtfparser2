# color variables (`COL-*`)

In the engine (`lang/colors.go`); there is no `color.tf`, and `/require color.tf` and `/load color.tf` do
nothing. See `00-conventions.md`. The engine reads these to choose terminal codes; a graphical client maps
color names itself and may ignore them. A variable is made when its name is first looked up, all of them
when variables are listed, so they cost nothing until used. `/color_on` and `/color_off` are commands, and
a macro of either name takes their place. `TERM` and the feature are read when the first variable is made
and again by `/color_on`. `cylon.tf` and the color chart are dropped.
**Protection**: default open. **Private helpers**: none. **Override points**: every variable.

| ID | Rule (`E` = ESC) | Example -> expected |
|---|---|---|
| COL-01 | `start_color_{black,red,green,yellow,blue,magenta,cyan,white}` = `E[30m`..`37m`; `bg` forms `40`..`47`. | `start_color_red` = `E[31m` |
| COL-02 | `gray` and `bright{red,green,yellow,blue,magenta,cyan,white}` = `90`..`97`; `bg` forms `100`..`107`. `end_color` = `E[39;49;0m`. | `start_color_brightwhite` = `E[97m` |
| COL-03 | `TERM` containing `aixterm`: `white` `97`, `bgwhite` `107`, `end_color` `E[97;40;0m`. | - |
| COL-04 | With feature `256colors`: `start_color_gray0`..`gray23` = `E[38;5;<232+i>m`, `bggray` = `48;5`. | `gray0` -> 232 |
| COL-05 | **DIFFERENCE**: the full cube `start_color_rgb<r><g><b>` and `bgrgb<r><g><b>`, digits 0-5, index 16+36r+6g+b (`tf` creates only six of each, a defect). | `start_color_rgb123` = `E[38;5;67m` |
| COL-06 | `/color_off` unsets all these and `end_color` and redraws; `/color_on` restores the defaults and redraws. Both invisible. | off then on -> `start_color_red` back |
| COL-07 | **EXTENSION (P15 true color)**: color names for 24-bit values come from the engine, not from new variables. | - |
