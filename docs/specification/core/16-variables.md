# Built-ins: special variables

IDs `VAR-*`.

## Kinds

| ID | Rule | Example -> expected |
|---|---|---|
| VAR-K1 | str: any text. int: >= 0 (non-numeric becomes 0, negative refused). pos: >= 1, cannot be unset. time: seconds or `h:m[:s]`, printed like `5.0`, unparsable 0. enum: a listed word (any case) or its index; on/off also 1/0; prints the word. | `/set borg=0`, `/listvar borg` -> `off` |
| VAR-K2 | Refusals: `<n> must be an integer greater than or equal to 0|1`; `Invalid <n> value "<v>".  Valid values are: a (0), b (1)`. | `/set borg=x` -> second form |
| VAR-K3 | Validation applies to every global assignment (command, expression, host), not to `/let`. None is read-only unless locked (LANE-55). | `/test borg:="x"` -> refused |
| VAR-K4 | A non-pos special may be unset; reads empty, counts as off or 0 (`matching`: glob; `max_*`: the ceiling). | `/unset borg` -> triggers off |
| VAR-K5 | At start the process environment is imported unless the host disables it; specials then get their defaults, so environment values of special names are discarded. | env `TERM=x` -> `%TERM` empty |
| VAR-K6 | Effects on display and status take effect no later than the next screen, status or keyboard operation. | set `status_height` -> visible on next redraw |

## Table

Test per row: on a new engine without host overrides, `/listvar NAME` shows the default (empty: `NAME=`). ID of a row = `VAR-<name>`. "host" = stored by the engine, acted on by the host; "-" = stored, no defined effect.

| Name | Kind (values) | Default | Effect |
|---|---|---|---|
| LANG, LC_ALL, LC_CTYPE, LC_TIME, TERM, TFPATH | str | empty | - |
| MAIL | str | empty | mail file, for the host that watches mail |
| TFMAILPATH | str | empty | blank-separated mail files; `\ ` escapes a blank |
| TZ | str | empty | time zone (`UTC`, `GMT`, zone name) |
| TFLIBDIR | str | library dir | set by each file load |
| alert_attr | str | Br | host: alert style |
| alert_time | time | 5.0 | host |
| ansi_log | off,on | off | logs carry ANSI attributes |
| atcp, gmcp, msdp, mccp, option102 | off,on | on | host: protocol switches |
| auto_fg | off,on | off | host |
| background | off,on | on | host |
| backslash | off,on | on | off: backslash escapes left raw |
| bamf | off,on,old | off | host |
| beep | off,on | on | off silences beeps |
| bg_output | off,on | on | host |
| binary_eol | LF,CR,CRLF | LF | host |
| borg | off,on | on | off stops trigger bodies |
| cecho | off,on,all | off | - |
| cecho_attr | str | Cgreen | - |
| cleardone, clearfull | off,on | off | host |
| connect, gethostbyname | blocking,nonblocking | nonblocking | - |
| default_charset | str | UTF-8 | copied into new worlds |
| defcompile | off,on | off | - |
| emulation | raw,print,ansi_strip,ansi_attr,debug | ansi_attr | host; `raw` ignores `%wrapsize` for window-size reports |
| error_attr, warning_attr, info_attr | str | empty | message styles |
| expand_tabs | off,on | on | host |
| expnonvis | off,on | off | host display |
| gag | off,on | on | gag attributes and watchdog |
| gpri, hpri | int | 0 | priority of `/gag`, `/hilite` |
| hilite | off,on | on | highlight attributes |
| hiliteattr | str | B | what `h` means |
| histsize | pos | 1000 | history capacity |
| hook | off,on | on | hook bodies |
| iecho | off,on,all | off | - |
| iecho_attr | str | Cred | - |
| insert | off,on | on | input insert or overwrite |
| interactive | off,on | off | - |
| isize | pos | 3 | input window height |
| istrip | off,on | off | - |
| kbnum | str | empty | numeric prefix for next key |
| kecho | off,on | off | echo submitted lines |
| kecho_attr | str | empty | style of that echo |
| keepalive | off,on | on | host |
| keypad | off,on | off | host display |
| kprefix, sprefix, qprefix | str | empty | prefixes for key, send, quote echo |
| log_prefix | str | `%t # ` | before logged lines |
| log_time_format | str | %H:%M:%S | |
| login | off,on | on | host: automatic login |
| lp | off,on | off | host |
| lpquote | off,on | off | processes step on prompts |
| maildelay | time | 60.0 | for the host's mail check; <= 0 disables it. The engine only keeps it |
| matching | simple,glob,regexp,substr | glob | default match style |
| max_hook, max_trig | int | 1000 | rate limits; 0 unlimited |
| max_instr | int | 1000000 | statements per execution |
| max_recur | int | 100 | call depth |
| max_kbnum | int | 999 | numeric prefix cap |
| mecho | off,on,all | off | trace macro runs (`all`: invisible too) |
| mecho_attr | str | empty | trace style |
| mprefix | str | + | repeated by depth before trace lines |
| meta_esc | off,on,nonprint | nonprint | host keyboard |
| more | off,on | off | paging |
| oldslash, optimize | off,on | on | - |
| pedantic | off,on | off | extra warnings |
| prompt_sec, prompt_usec | str | empty | obsolete; setting warns |
| prompt_wait | time | 0.25 | wait before a partial line is a prompt |
| proxy_host | str | empty | host |
| proxy_port | str | 23 | host |
| ptime | time | 1.0 | default process delay |
| qecho | off,on | off | show quoted lines |
| qecho_attr, secho_attr | str | empty | styles |
| quiet | off,on | off | every connect quiet |
| quitdone | off,on | off | host |
| redef | off,on | on | allow redefinition |
| refreshtime | int | 100000 | - |
| scroll | off,on | on | host display |
| secho | off,on | off | show sent lines |
| shpause | off,on | on | - |
| sidescroll | pos | 999999 | - |
| sigfigs | int | 15 | digits for reals; per engine (in `tf`, one per process) |
| snarf, sockmload | off,on | off | - |
| ssl_ca_dir, ssl_ca_file | str | empty | host TLS |
| ssl_continue, ssl_verbose | off,on | on | host TLS |
| ssl_insecure | off,on | off | host TLS |
| ssl_depth | int | 10 | host TLS |
| status_attr, status_fields, status_int_clock, status_int_more, status_int_world | str | empty | status line (STAT-02) |
| status_height | pos | 1 | rows, max 6 (`status_height must be <= 6`) |
| status_pad | str | _ | padding |
| sub | off,on,full | off | substitution of typed lines |
| tabsize | pos | 8 | tab width |
| telopt | off,on | off | host |
| textdiv | off,on,always,clear | on | host |
| textdiv_str | str | ===== | host |
| tfhost | str | empty | - |
| tfpy_debug | off,on | off | - |
| time_format | str | %H:%M | recall timestamps |
| virtscreen | off,on | on | separate paging per world |
| visual | off,on | off | full screen; refused if the host cannot |
| warn_5keys, warn_curly_re, warn_def_B, warn_status | off,on | on | silence the related warnings |
| watchdog, watchname | off,on | off | SYS-08 |
| wordpunct | str | _ | extra word characters |
| wrap | off,on | on | word wrap |
| wraplog | off,on | off | wrap logs |
| wrappunct | int | 10 | host display |
| wrapsize | int | 0 | width; 0 = window |
| wrapspace | int | 4 | continuation indent |

## Set by the engine (ordinary variables)

| ID | Name | Rule | Example -> expected |
|---|---|---|---|
| VAR-version | version, app_name, app_version, TFVERSION | client identity and engine version; never a TinyFugue version | non-empty under a client |
| VAR-const | pi, e | preset | `trunc(pi)` -> 3 |
| VAR-world | world_name, world_type, world_character, world_password, world_host, world_port, world_mfile, world_login, world_proxy, world_src, world_cipher | WORLD-06 | |
| VAR-loaded | _loaded_libs | LOAD-02 | |
| VAR-status | status_var_<n>, status_attr_var_<n>, status_int_<n>, status_attr_int_<n> | user-defined, read by the status line | STAT-02 |

## Client variables
Ordinary variables to the engine: an application's own settings and preferences. Those that are security policy must not be writable by the lanes they restrict (LANE-56).
