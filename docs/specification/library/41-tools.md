# tools: editing helpers, command markers, quoting, watch, alias (`TOL-*`)

Script names: `tools.tf`, `pcmd.tf`, `quoter.tf`, `qmac.tf`, `watch.tf`, `alias.tf`; all load on request. See
`00-conventions.md`.
**Protection**: default open; lockable `hook`. `/edworld` shows a password, so it needs the right to read
that world's password. `/qsh` needs `process`, `/qfile` `fs:read`; game text never becomes a command.
**Private helpers**: quoting and watch helpers, temporary triggers. Public: `~alias_body_<n>`, `~alias_call_<n>`.
**Override points**: the `*_prefix` variables, `outputprefix`/`outputsuffix`, `alias` variable.

## Editing helpers
| ID | Rule | Example -> expected |
|---|---|---|
| TOL-01 | `/edmac <name>` (`/reedit`) puts the macro's `/def` line in the input line; missing: line cleared. | `/def mm=b`, `/edmac mm` -> `/def mm = b` |
| TOL-02 | `/edvar <name>` puts `/set name=value`. | `x=1` -> `/set x=1` |
| TOL-03 | `/edworld <name>` puts a `/test addworld(...)` line recreating it, password included. | running it redefines the world |
| TOL-04 | `/getline <n>` puts input history line n in the input line. | - |
| TOL-05 | `/name [<new>]` (default the world's character): type `tiny.mush*` sends `@name me=<new>`; other `tiny*` sends `@name me=<new> <password>`; other types first print `% name: Assuming this is a TinyMUD-like server.` `[literal]` and send the password form. | mush world: `/name Zed` -> `@name me=Zed` |

## Command markers (`pcmd.tf`)
| ID | Rule | Example -> expected |
|---|---|---|
| TOL-10 | Variables `outputprefix` = `<pre:N:R>`, `outputsuffix` = `<suf:N:R>` (counter, random); new pair on load, by `/pfxgen`, and after each `pfcmd`. Scripts set triggers on them before calling: this is the contract. | two pairs differ |
| TOL-11 | `/pfxon [[-w]<world>]` sends `OUTPUTPREFIX <outputprefix>` and `OUTPUTSUFFIX <outputsuffix>`; `/pfxoff` sends the two bare words. `[literal]` | - |
| TOL-12 | `pfcmd(cmd, world)` / `/pfcmd`: pfxon, send cmd, pfxoff, new pair; status 1, or 0 if sending fails. `/pcmd [-w<world>] <cmd...>` is `pfcmd` of all the text. | server sees prefix, suffix, cmd, prefix, suffix lines in that order |

## Quoting to the current world (`quoter.tf`)
Prefix: the optional leading argument(s) before the last word, else the named variable, else `:|` `[literal]`;
each line is prefix, space, text.
| ID | Command | Sends | Variable | Example -> expected |
|---|---|---|---|---|
| TOL-20 | `/qdef [<p>] <name>` | the macro's `/def` listing | `qdef_prefix` | `/qdef mm` -> `:\| /def mm = b` |
| TOL-21 | `/qworld [<p>] <name>` | the world listing with header | `qworld_prefix` | - |
| TOL-22 | `/qfile [<p>] <file>` | the file's lines | `qfile_prefix` | 2-line file -> 2 sends |
| TOL-23 | `/qtf <command>` | `<p> <command>`, then each output line | `qtf_prefix` | - |
| TOL-24 | `/qsh <cmd>` | `<p>! <cmd>`, then output | `qsh_prefix` | `/qsh echo x` -> `:\|! echo x`, `:\| x` |
| TOL-25 | `/qmud [-w<world>] <cmd>` | run on that world with its reply hidden; send to the current world `<p> <world>> <cmd>` and each reply line prefixed; marker lines not forwarded (needs OUTPUTPREFIX) | `qmud_prefix` | - |
| TOL-26 | `/qmac [<p>] <name>` (`qmac.tf`) | every `/def` of `<name>` found in the macro's own file, `~/.tfrc`, `*.tf` and `tiny.*` here and `%TFLIBDIR/*.tf`, sent as the file has it (to the first line, not a comment, without a final `\`), comments inside included; loaded or not. No shell or `awk`. | `qmac_prefix` | 2-line definition -> 2 sends; unknown name -> nothing |

As observed on `tf`, but the name is compared as written (`tf` takes a regexp) and the same text is sent once. **Platforms**: `/qmac` is not defined on web or mobile; `/qsh` neither there nor without a shell.

## Watch (`watch.tf`)
| ID | Rule | Example -> expected |
|---|---|---|
| TOL-30 | `/watch <name>` adds it (lowercased) and polls `WHO` every 60 s after each reply; listed already: `% You are already watching for that person!` | `/watch Bob` twice -> message |
| TOL-31 | `/watch`: `% You are watching for: <list>`, list as `zed\|bob\|`, newest first. | - |
| TOL-32 | `/unwatch <name>`; not listed: `% You already weren't watching for that person!`; `-a` all; bare: `% Use /unwatch <name> or /unwatch -a for all.` Polling stops when empty. | - |
| TOL-33 | The whole bracketed reply is hidden; a line starting (ignoring case) with a watched name prints `# <name> has connected.` and unwatches it. | line `bob is here` -> `# bob has connected.` |
| TOL-34 | **DIFFERENCE**: the name must be a whole word. | watching `al`, line `alice` -> nothing |

All TOL-3x messages are `[literal]`.

## Alias (`alias.tf`)
| ID | Rule | Example -> expected |
|---|---|---|
| TOL-40 | `/alias <name> <body>` defines or redefines; `/alias [<glob>]` lists as `/alias <name> <body>`; `/unalias <name>` (unknown: `% unalias: "<name>": no such alias` `[literal]`); `/purgealias` removes all. | `/alias hi /echo yo`, `/alias` -> `/alias hi /echo yo` |
| TOL-41 | A typed line whose first word matches an alias (ignoring case) is not sent; the body runs with the following words as arguments. | `HI up` matches; `hix y` is sent |
| TOL-42 | Body may hold several commands. | `/alias ll /send A %1%;/send B %*`, `ll zz` -> `A zz`,`B zz` |
| TOL-43 | With `%alias` = `old`: loading prints `Note: you have alias=old, so argument substitutions will follow the old style, where %1 is the alias name, %2 is the first argument, etc.` `[literal]`, and the name stays as `%1`. | - |
