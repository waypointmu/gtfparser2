# Help

This is the reference for the TF script language as gtfparser2 runs it: what each command and
function does, and how to work with them. It is in two parts:

- **[Built in](builtin/README.md)**: part of the engine, always there.
- **[Script library](gtflib/README.md)**: macros added by `stdlib.tf` and the files around it.

If you are new to the language, read the [scripting guide](../guides/tfscripting.md) first; for
recipes see [tips and tricks](../guides/tips-and-tricks.md).

## Reading the reference

```text
/command [-option] [-n<number>] argument [optional] ...
```

Square brackets mark what may be left out, `...` what may be repeated, `a | b` a choice. Don't type
the brackets.

In examples:

```tf
/def greet = /echo Hello %1
```

```session
> /greet Ann
Hello Ann
<< Bob waves.
Bob waves.
```

The first block is a script file. In the second, `> ` is something you type, `<< ` a line from the
game, `>> ` a line sent to the game, `~ 5s` time passing, and anything else what appears on screen.

## How commands work

- A line starting with `/` is a command; anything else is sent to the game.
- Options come first: `/def -p5 -t"pattern" name = body`. Several flags can share one `-`. Use `-`
  or `--` to end the options, so that following text may start with `-`.
- In a script file, a line ending in `\` continues on the next; lines starting `;` are comments.
- In a macro body, `%;` separates commands.

### Substitution

In a macro body these are replaced when the command runs (details in
[variables](builtin/variables.md) and the guide's
[substitution](../guides/tfscripting.md#substitution)):

| Written | Becomes |
|---|---|
| `%1`, `%*`, `%#` | an argument, all arguments, how many |
| `%{name}` | a variable |
| `%?` | the result of the last command |
| `%P0`, `%P1` | what a regexp pattern matched |
| `$[expression]` | the value of an [expression](../guides/tfscripting.md#3-expressions) |
| `$(command)` | what the command prints |
| `${macro}` | the body of a macro |
| `%%` | a single `%`, for a later pass |

A line you type at the input line is not substituted; `/eval` does it.

### Results

Every command has a result, read with `%?`: non-zero usually means it worked. `/if /command%; /then`
tests it. A function call gives a value. Set your own with
[`/return` or `/result`](builtin/control.md#return).

## Topics

| Topic | In short | Reference | Guide |
|---|---|---|---|
| Macros | Named scripts; `/def` also makes triggers, hooks and key bindings | [macros](builtin/macros.md), [managing them](builtin/managing-macros.md) | [macros](../guides/tfscripting.md#2-macros-and-control-flow) |
| Triggers | Run something when a line arrives. Priority decides order; fall-through (`-F`) lets more than one run; attributes (`-a`) colour or hide | [triggers](builtin/triggers.md), [shorthands](gtflib/definitions.md) | [triggers](../guides/tfscripting.md#4-triggers-and-patterns) |
| Hooks and events | Run something when the client does something: connect, send, disconnect | [hooks](builtin/hooks.md) | [hooks](../guides/tfscripting.md#hooks) |
| Variables | Values, local and global, and the settings that change behaviour | [variables](builtin/variables.md) | [variables](../guides/tfscripting.md#variables) |
| Control flow | if, while, foreach, errors | [control](builtin/control.md) | [conditions and loops](../guides/tfscripting.md#conditions-and-loops) |
| Data | Lists, maps, sets, queues, tables, JSON | [data functions](builtin/functions-data.md), [word lists](gtflib/lists.md) | [data structures](../guides/tfscripting.md#6-data-structures) |
| Text | Cut, join, match, replace, filter | [string functions](builtin/functions-strings.md), [text tools](gtflib/text.md) | [strings](../guides/tfscripting.md#strings) |
| Worlds | The games you connect to; login, retry, several at once | [worlds](builtin/worlds.md), [library](gtflib/worlds.md), [activity](gtflib/activity.md) | [other worlds](../guides/tips-and-tricks.md) |
| Timers and processes | Repeat, delay, feed a file or command output line by line | [processes](builtin/processes.md), [at](gtflib/at.md), [tick](gtflib/tick.md) | [timers](../guides/tfscripting.md#timers) |
| Waiting | Pause a script until something happens | [waiting](builtin/waiting.md) | [waiting](../guides/tfscripting.md#waiting) |
| Output and history | Print, send, recall, limit what you see, log | [output](builtin/output.md), [files](builtin/files.md) | [files](../guides/tfscripting.md#files) |
| Files | Load scripts, save definitions, read and write | [files](builtin/files.md), [file functions](builtin/functions-files.md) | [files](../guides/tfscripting.md#files) |
| Keys and input | Bindings, editing, completion | [keys](builtin/keys.md), [library keys](gtflib/keys.md), [completion](gtflib/completion.md), [default keys](../keys.md) | [keys](../guides/tfscripting.md#keys) |
| Screen | Status line, bell, redraw | [screen](builtin/screen.md), [status extras](gtflib/status.md) | |
| Safety | What scripts may do, limits | [system](builtin/system.md) | [other people's scripts](../guides/tfscripting.md#running-other-peoples-scripts) |
| Debugging | Tracing, listing, profiling | [system](builtin/system.md) | [debugging](../guides/debugging.md) |
| TinTin++ | `#action`, `#alias` and friends | [tintin](gtflib/tintin.md) | |

### Triggers in one minute

```tf
/def -t"* waves." wave = /echo saw a wave
/def -p5 -F -t"Ann *" ann = /echo it was Ann
```

```session
<< Ann waves.
it was Ann
saw a wave
Ann waves.
```

The priority 5 trigger runs first; because it has `-F` (fall-through), the next one gets the line
too. Without `-F`, only the highest-priority match runs.

## Index

Every command (`/name`) and function (`name()`), marked built in or from the library.

### A

- [`abs()`](builtin/functions-math.md#abs) builtin
- [`acos()`](builtin/functions-math.md#acos) builtin
- [`/act`](gtflib/definitions.md#act) gtflib
- [`/activity_color`](gtflib/activity.md#activity_color) gtflib
- [`/adddiku`](gtflib/worlds.md#adddiku) gtflib
- [`/addlp`](gtflib/worlds.md#addlp) gtflib
- [`/addlpp`](gtflib/worlds.md#addlpp) gtflib
- [`/addtelnet`](gtflib/worlds.md#addtelnet) gtflib
- [`/addtiny`](gtflib/worlds.md#addtiny) gtflib
- [`/addworld`](builtin/worlds.md#addworld) builtin
- [`addworld()`](builtin/functions-world.md#addworld) builtin
- [`/alias`](gtflib/alias.md#alias) gtflib
- [`/all_but_last`](gtflib/base.md#all_but_last) gtflib
- [`/allow`](builtin/system.md#allow) builtin
- [`ascii()`](builtin/functions-strings.md#ascii) builtin
- [`asin()`](builtin/functions-math.md#asin) builtin
- [`/async`](builtin/waiting.md#async) builtin
- [`/at`](gtflib/at.md#at) gtflib
- [`atan()`](builtin/functions-math.md#atan) builtin
- [`atcp()`](builtin/functions-script.md#atcp) builtin
- [`/autoload`](gtflib/autoload.md#autoload) gtflib
- [`/await`](builtin/waiting.md#await) builtin

### B

- [`/background`](gtflib/definitions.md#background) gtflib
- [`/bamf`](gtflib/definitions.md#bamf) gtflib
- [`/beep`](builtin/output.md#beep) builtin
- [`/bg`](gtflib/io.md#bg) gtflib
- [`/bind`](builtin/keys.md#bind) builtin
- [`bind_keynames()`](builtin/functions-world.md#bind_keynames) builtin
- [`bind_unbound()`](builtin/functions-world.md#bind_unbound) builtin
- [`/borg`](gtflib/definitions.md#borg) gtflib
- [`/break`](builtin/control.md#break) builtin

### C

- [`/caddr`](gtflib/lists.md#caddr) gtflib
- [`/cadr`](gtflib/lists.md#cadr) gtflib
- [`caller_lane()`](builtin/functions-script.md#caller_lane) builtin
- [`/calllua`](builtin/system.md#calllua) builtin
- [`calllua()`](builtin/functions-script.md#calllua) builtin
- [`capture()`](builtin/functions-script.md#capture) builtin
- [`/car`](gtflib/lists.md#car) gtflib
- [`/cat`](gtflib/io.md#cat) gtflib
- [`/cd`](gtflib/io.md#cd) gtflib
- [`/cdddr`](gtflib/lists.md#cdddr) gtflib
- [`/cddr`](gtflib/lists.md#cddr) gtflib
- [`/cdr`](gtflib/lists.md#cdr) gtflib
- [`char()`](builtin/functions-strings.md#char) builtin
- [`/cleardone`](gtflib/definitions.md#cleardone) gtflib
- [`/clearfull`](gtflib/definitions.md#clearfull) gtflib
- [`/clock`](gtflib/status.md#clock) gtflib
- [`/color_off`](builtin/output.md#color_off) builtin
- [`/color_on`](builtin/output.md#color_on) builtin
- [`columns()`](builtin/functions-world.md#columns) builtin
- [`/complete`](gtflib/completion.md#complete) gtflib
- [`/completions`](gtflib/completion.md#completions) gtflib
- [`/connect`](builtin/worlds.md#connect) builtin
- [`/control`](builtin/system.md#control) builtin
- [`control()`](builtin/functions-world.md#control) builtin
- [`control_mine()`](builtin/functions-world.md#control_mine) builtin
- [`/copyio`](gtflib/text.md#copyio) gtflib
- [`/core`](builtin/system.md#core) builtin
- [`cos()`](builtin/functions-math.md#cos) builtin
- [`cputime()`](builtin/functions-files.md#cputime) builtin
- [`current_lib()`](builtin/functions-script.md#current_lib) builtin
- [`current_origin()`](builtin/functions-script.md#current_origin) builtin

### D

- [`data_eq()`](builtin/functions-data.md#data_eq) builtin
- [`/dc`](builtin/worlds.md#dc) builtin
- [`decode_ansi()`](builtin/functions-output.md#decode_ansi) builtin
- [`decode_attr()`](builtin/functions-output.md#decode_attr) builtin
- [`/def`](builtin/macros.md#def) builtin
- [`/defaultkeys`](gtflib/keys.md#defaultkeys) gtflib
- [`/deny`](builtin/system.md#deny) builtin
- [`/dequeue`](gtflib/lists.md#dequeue) gtflib
- [`dir_list()`](builtin/functions-files.md#dir_list) builtin
- [`/dokey`](builtin/keys.md#dokey) builtin
- [`/dopath`](gtflib/movement.md#dopath) gtflib

### E

- [`/_echo`](gtflib/io.md#_echo) gtflib
- [`/echo`](builtin/output.md#echo) builtin
- [`echo()`](builtin/functions-output.md#echo) builtin
- [`echo_under()`](builtin/functions-output.md#echo_under) builtin
- [`/edit`](builtin/macros.md#edit) builtin
- [`/edmac`](gtflib/tools.md#edmac) gtflib
- [`/edvar`](gtflib/tools.md#edvar) gtflib
- [`/edworld`](gtflib/tools.md#edworld) gtflib
- [`/egrep`](gtflib/text.md#egrep) gtflib
- [`/emit`](builtin/hooks.md#emit) builtin
- [`emit()`](builtin/functions-script.md#emit) builtin
- [`encode_ansi()`](builtin/functions-output.md#encode_ansi) builtin
- [`encode_attr()`](builtin/functions-output.md#encode_attr) builtin
- [`/enqueue`](gtflib/lists.md#enqueue) gtflib
- [`/escape`](gtflib/base.md#escape) gtflib
- [`/eval`](builtin/control.md#eval) builtin
- [`eval()`](builtin/functions-script.md#eval) builtin
- [`event_data()`](builtin/functions-script.md#event_data) builtin
- [`event_lane()`](builtin/functions-script.md#event_lane) builtin
- [`event_source()`](builtin/functions-script.md#event_source) builtin
- [`/exit`](builtin/control.md#exit) builtin
- [`exp()`](builtin/functions-math.md#exp) builtin
- [`/export`](builtin/system.md#export) builtin
- [`export_call()`](builtin/functions-script.md#export_call) builtin
- [`export_call_async()`](builtin/functions-script.md#export_call_async) builtin
- [`export_exists()`](builtin/functions-script.md#export_exists) builtin
- [`/expr`](gtflib/base.md#expr) gtflib

### F

- [`fake_recv()`](builtin/functions-world.md#fake_recv) builtin
- [`/false`](builtin/control.md#false) builtin
- [`/features`](builtin/system.md#features) builtin
- [`features()`](builtin/functions-files.md#features) builtin
- [`/fg`](builtin/worlds.md#fg) builtin
- [`fg_world()`](builtin/functions-world.md#fg_world) builtin
- [`/fgrep`](gtflib/text.md#fgrep) gtflib
- [`file_lines()`](builtin/functions-files.md#file_lines) builtin
- [`file_mkdir()`](builtin/functions-files.md#file_mkdir) builtin
- [`file_private()`](builtin/functions-files.md#file_private) builtin
- [`file_write()`](builtin/functions-files.md#file_write) builtin
- [`filename()`](builtin/functions-files.md#filename) builtin
- [`/first`](gtflib/base.md#first) gtflib
- [`/fmt`](gtflib/text.md#fmt) gtflib
- [`/for`](gtflib/base.md#for) gtflib
- [`/for_range`](builtin/control.md#for_range) builtin
- [`ftime()`](builtin/functions-files.md#ftime) builtin
- [`fwrite()`](builtin/functions-files.md#fwrite) builtin

### G

- [`/gag`](builtin/triggers.md#gag) builtin
- [`/getfile`](gtflib/filexfer.md#getfile) gtflib
- [`/getfile_LP`](gtflib/filexfer.md#getfile_LP) gtflib
- [`/getfile_MUCK`](gtflib/filexfer.md#getfile_MUCK) gtflib
- [`/getfile_UNIX`](gtflib/filexfer.md#getfile_UNIX) gtflib
- [`gethostname()`](builtin/functions-files.md#gethostname) builtin
- [`/getline`](gtflib/tools.md#getline) gtflib
- [`getopts()`](builtin/functions-script.md#getopts) builtin
- [`getpid()`](builtin/functions-files.md#getpid) builtin
- [`gmcp()`](builtin/functions-script.md#gmcp) builtin
- [`/gpri`](gtflib/definitions.md#gpri) gtflib
- [`/grab`](gtflib/io.md#grab) gtflib
- [`/grant`](builtin/system.md#grant) builtin
- [`/grep`](gtflib/text.md#grep) gtflib

### H

- [`/head`](gtflib/text.md#head) gtflib
- [`/help`](builtin/system.md#help) builtin
- [`/hilite`](builtin/triggers.md#hilite) builtin
- [`/hilite_page`](gtflib/definitions.md#hilite_page) gtflib
- [`/hilite_whisper`](gtflib/definitions.md#hilite_whisper) gtflib
- [`/histsize`](builtin/output.md#histsize) builtin
- [`/hook`](builtin/hooks.md#hook) builtin
- [`hook_alias()`](builtin/functions-script.md#hook_alias) builtin
- [`/hpri`](gtflib/definitions.md#hpri) gtflib

### I

- [`idle()`](builtin/functions-world.md#idle) builtin
- [`/input`](builtin/keys.md#input) builtin
- [`/insert`](gtflib/definitions.md#insert) gtflib
- [`/interop`](builtin/system.md#interop) builtin
- [`interop()`](builtin/functions-script.md#interop) builtin
- [`interop_call()`](builtin/functions-script.md#interop_call) builtin
- [`is_connected()`](builtin/functions-world.md#is_connected) builtin
- [`is_open()`](builtin/functions-world.md#is_open) builtin
- [`isatty()`](builtin/functions-world.md#isatty) builtin
- [`/isize`](gtflib/definitions.md#isize) gtflib
- [`/ismacro`](gtflib/definitions.md#ismacro) gtflib
- [`/isvar`](gtflib/definitions.md#isvar) gtflib

### J

- [`/js`](gtflib/io.md#js) gtflib
- [`json_decode()`](builtin/functions-data.md#json_decode) builtin
- [`json_encode()`](builtin/functions-data.md#json_encode) builtin

### K

- [`/kb_copy_region`](gtflib/keys.md#other-key-sets) gtflib
- [`/kb_cut_region`](gtflib/keys.md#other-key-sets) gtflib
- [`/kb_exchange_point_and_mark`](gtflib/keys.md#other-key-sets) gtflib
- [`/kb_paste_buffer`](gtflib/keys.md#other-key-sets) gtflib
- [`/kb_set_mark`](gtflib/keys.md#other-key-sets) gtflib
- [`kbcharback()`](builtin/functions-world.md#kbcharback) builtin
- [`kbcharfwd()`](builtin/functions-world.md#kbcharfwd) builtin
- [`kbdel()`](builtin/functions-world.md#kbdel) builtin
- [`kbgoto()`](builtin/functions-world.md#kbgoto) builtin
- [`kbhead()`](builtin/functions-world.md#kbhead) builtin
- [`kblen()`](builtin/functions-world.md#kblen) builtin
- [`kbmatch()`](builtin/functions-world.md#kbmatch) builtin
- [`kbpoint()`](builtin/functions-world.md#kbpoint) builtin
- [`kbtail()`](builtin/functions-world.md#kbtail) builtin
- [`kbwordleft()`](builtin/functions-world.md#kbwordleft) builtin
- [`kbwordright()`](builtin/functions-world.md#kbwordright) builtin
- [`/kecho`](gtflib/io.md#kecho) gtflib
- [`keycode()`](builtin/functions-world.md#keycode) builtin
- [`/kill`](builtin/processes.md#kill) builtin

### L

- [`/lane`](builtin/system.md#lane) builtin
- [`/last`](gtflib/base.md#last) gtflib
- [`/lcd`](builtin/files.md#lcd) builtin
- [`/length`](gtflib/lists.md#length) gtflib
- [`/let`](builtin/variables.md#let) builtin
- [`/limit`](builtin/output.md#limit) builtin
- [`line_ref()`](builtin/functions-output.md#line_ref) builtin
- [`lines()`](builtin/functions-world.md#lines) builtin
- [`/list`](builtin/macros.md#list) builtin
- [`/list_active_worlds`](gtflib/activity.md#list_active_worlds) gtflib
- [`list_block()`](builtin/functions-data.md#list_block) builtin
- [`list_bsearch()`](builtin/functions-data.md#list_bsearch) builtin
- [`list_concat()`](builtin/functions-data.md#list_concat) builtin
- [`list_del()`](builtin/functions-data.md#list_del) builtin
- [`list_find()`](builtin/functions-data.md#list_find) builtin
- [`list_get()`](builtin/functions-data.md#list_get) builtin
- [`list_insert()`](builtin/functions-data.md#list_insert) builtin
- [`list_join()`](builtin/functions-data.md#list_join) builtin
- [`list_len()`](builtin/functions-data.md#list_len) builtin
- [`list_new()`](builtin/functions-data.md#list_new) builtin
- [`list_pop()`](builtin/functions-data.md#list_pop) builtin
- [`list_push()`](builtin/functions-data.md#list_push) builtin
- [`list_range()`](builtin/functions-data.md#list_range) builtin
- [`list_reverse()`](builtin/functions-data.md#list_reverse) builtin
- [`list_set()`](builtin/functions-data.md#list_set) builtin
- [`list_slice()`](builtin/functions-data.md#list_slice) builtin
- [`list_sort()`](builtin/functions-data.md#list_sort) builtin
- [`list_split()`](builtin/functions-data.md#list_split) builtin
- [`/listbind`](gtflib/definitions.md#listing) gtflib
- [`/listdef`](gtflib/definitions.md#listing) gtflib
- [`/listfullhilite`](gtflib/definitions.md#listing) gtflib
- [`/listgag`](gtflib/definitions.md#listing) gtflib
- [`/listhilite`](gtflib/definitions.md#listing) gtflib
- [`/listhook`](gtflib/definitions.md#listing) gtflib
- [`/listpartial`](gtflib/definitions.md#listing) gtflib
- [`/listsockets`](builtin/worlds.md#listsockets) builtin
- [`/liststreams`](builtin/worlds.md#liststreams) builtin
- [`/listtrig`](gtflib/definitions.md#listing) gtflib
- [`/listvar`](builtin/variables.md#listvar) builtin
- [`/listworlds`](builtin/worlds.md#listworlds) builtin
- [`ln()`](builtin/functions-math.md#ln) builtin
- [`/load`](builtin/files.md#load) builtin
- [`/loadbind`](gtflib/definitions.md#loadbind) gtflib
- [`/loadcall`](builtin/system.md#loadcall) builtin
- [`/loaddef`](gtflib/definitions.md#loaddef) gtflib
- [`/loaded`](builtin/files.md#loaded) builtin
- [`loaded_files()`](builtin/functions-script.md#loaded_files) builtin
- [`/loadgag`](gtflib/definitions.md#loadgag) gtflib
- [`/loadhilite`](gtflib/definitions.md#loadhilite) gtflib
- [`/loadhook`](gtflib/definitions.md#loadhook) gtflib
- [`/loadlua`](builtin/system.md#loadlua) builtin
- [`/loadtrig`](gtflib/definitions.md#loadtrig) gtflib
- [`/loadworld`](gtflib/worlds.md#loadworld) gtflib
- [`/localecho`](builtin/worlds.md#localecho) builtin
- [`/lockset`](builtin/variables.md#lockset) builtin
- [`/log`](builtin/output.md#log) builtin
- [`log10()`](builtin/functions-math.md#log10) builtin
- [`/login`](gtflib/definitions.md#login) gtflib
- [`/lp`](gtflib/definitions.md#lp) gtflib
- [`/lpquote`](gtflib/definitions.md#lpquote) gtflib
- [`/lua`](gtflib/io.md#lua) gtflib

### M

- [`macro_delete()`](builtin/functions-script.md#macro_delete) builtin
- [`macro_enable()`](builtin/functions-script.md#macro_enable) builtin
- [`macro_lines()`](builtin/functions-script.md#macro_lines) builtin
- [`macro_origin()`](builtin/functions-script.md#macro_origin) builtin
- [`macro_query()`](builtin/functions-script.md#macro_query) builtin
- [`macro_select()`](builtin/functions-script.md#macro_select) builtin
- [`/man`](gtflib/io.md#man) gtflib
- [`/map`](gtflib/movement.md#map) gtflib
- [`map_del()`](builtin/functions-data.md#map_del) builtin
- [`map_get()`](builtin/functions-data.md#map_get) builtin
- [`map_has()`](builtin/functions-data.md#map_has) builtin
- [`map_keys()`](builtin/functions-data.md#map_keys) builtin
- [`map_len()`](builtin/functions-data.md#map_len) builtin
- [`map_new()`](builtin/functions-data.md#map_new) builtin
- [`map_set()`](builtin/functions-data.md#map_set) builtin
- [`map_values()`](builtin/functions-data.md#map_values) builtin
- [`/mapcar`](gtflib/lists.md#mapcar) gtflib
- [`/maplist`](gtflib/lists.md#maplist) gtflib
- [`/mark`](gtflib/movement.md#mark) gtflib
- [`/mecho`](gtflib/io.md#mecho) gtflib
- [`mktime()`](builtin/functions-files.md#mktime) builtin
- [`mod()`](builtin/functions-math.md#mod) builtin
- [`/more`](gtflib/definitions.md#more) gtflib
- [`morepaused()`](builtin/functions-world.md#morepaused) builtin
- [`morescroll()`](builtin/functions-world.md#morescroll) builtin
- [`moresize()`](builtin/functions-world.md#moresize) builtin
- [`msdp()`](builtin/functions-script.md#msdp) builtin

### N

- [`nactive()`](builtin/functions-world.md#nactive) builtin
- [`/name`](gtflib/tools.md#name) gtflib
- [`names()`](builtin/functions-script.md#names) builtin
- [`nlog()`](builtin/functions-files.md#nlog) builtin
- [`nmail()`](builtin/functions-files.md#nmail) builtin
- [`/nogag`](gtflib/definitions.md#nogag) gtflib
- [`/nohilite`](gtflib/definitions.md#nohilite) gtflib
- [`/nohilite_page`](gtflib/definitions.md#nohilite_page) gtflib
- [`/nohilite_whisper`](gtflib/definitions.md#nohilite_whisper) gtflib
- [`/nolog`](gtflib/definitions.md#nolog) gtflib
- [`/nologin`](gtflib/definitions.md#nologin) gtflib
- [`/noquiet`](gtflib/definitions.md#noquiet) gtflib
- [`/not`](gtflib/base.md#not) gtflib
- [`/nowrap`](gtflib/definitions.md#nowrap) gtflib
- [`nread()`](builtin/functions-world.md#nread) builtin
- [`/nth`](gtflib/base.md#nth) gtflib

### O

- [`/offer`](builtin/system.md#offer) builtin
- [`/on`](builtin/hooks.md#on) builtin
- [`/ondone`](builtin/processes.md#ondone) builtin
- [`op_call()`](builtin/functions-script.md#op_call) builtin
- [`op_cancel()`](builtin/functions-script.md#op_cancel) builtin
- [`op_capture()`](builtin/functions-script.md#op_capture) builtin
- [`op_eval()`](builtin/functions-script.md#op_eval) builtin
- [`op_http()`](builtin/functions-script.md#op_http) builtin
- [`op_sleep()`](builtin/functions-script.md#op_sleep) builtin
- [`op_translate()`](builtin/functions-script.md#op_translate) builtin
- [`option102()`](builtin/functions-script.md#option102) builtin
- [`output_captured()`](builtin/functions-output.md#output_captured) builtin

### P

- [`pad()`](builtin/functions-strings.md#pad) builtin
- [`/partial`](gtflib/definitions.md#partial) gtflib
- [`/paste`](gtflib/io.md#paste) gtflib
- [`/path`](gtflib/movement.md#path) gtflib
- [`patset_add()`](builtin/functions-data.md#patset_add) builtin
- [`patset_del()`](builtin/functions-data.md#patset_del) builtin
- [`patset_first()`](builtin/functions-data.md#patset_first) builtin
- [`patset_len()`](builtin/functions-data.md#patset_len) builtin
- [`patset_match()`](builtin/functions-data.md#patset_match) builtin
- [`patset_new()`](builtin/functions-data.md#patset_new) builtin
- [`/pcmd`](gtflib/io.md#pcmd) gtflib
- [`/pfcmd`](gtflib/io.md#pfcmd) gtflib
- [`/pfxgen`](gtflib/io.md#pfxgen) gtflib
- [`/pfxoff`](gtflib/io.md#pfxoff) gtflib
- [`/pfxon`](gtflib/io.md#pfxon) gtflib
- [`/pop`](gtflib/lists.md#pop) gtflib
- [`pow()`](builtin/functions-math.md#pow) builtin
- [`/profile`](builtin/system.md#profile) builtin
- [`profile_data()`](builtin/functions-script.md#profile_data) builtin
- [`/prompt`](builtin/output.md#prompt) builtin
- [`prompt()`](builtin/functions-world.md#prompt) builtin
- [`/protect`](builtin/system.md#protect) builtin
- [`/proxy_command`](gtflib/worlds.md#proxy_command) gtflib
- [`/proxy_connect`](gtflib/worlds.md#proxy_connect) gtflib
- [`/ps`](builtin/processes.md#ps) builtin
- [`/psh`](gtflib/io.md#psh) gtflib
- [`/ptime`](gtflib/definitions.md#ptime) gtflib
- [`/purge`](builtin/macros.md#purge) builtin
- [`/purgealias`](gtflib/alias.md#purgealias) gtflib
- [`/purgebind`](gtflib/definitions.md#purgebind) gtflib
- [`/purgedef`](gtflib/definitions.md#purgedef) gtflib
- [`/purgedeft`](gtflib/definitions.md#purgedeft) gtflib
- [`/purgegag`](gtflib/definitions.md#purgegag) gtflib
- [`/purgehilite`](gtflib/definitions.md#purgehilite) gtflib
- [`/purgehook`](gtflib/definitions.md#purgehook) gtflib
- [`/purgelua`](builtin/system.md#purgelua) builtin
- [`/purgetrig`](gtflib/definitions.md#purgetrig) gtflib
- [`/purgeworld`](gtflib/worlds.md#purgeworld) gtflib
- [`/push`](gtflib/lists.md#push) gtflib
- [`/putfile`](gtflib/filexfer.md#putfile) gtflib
- [`/putfile_LP`](gtflib/filexfer.md#putfile_LP) gtflib
- [`/putfile_MUCK`](gtflib/filexfer.md#putfile_MUCK) gtflib
- [`/putfile_UNIX`](gtflib/filexfer.md#putfile_UNIX) gtflib
- [`/pwd`](gtflib/io.md#pwd) gtflib
- [`/python`](builtin/system.md#python) builtin
- [`python()`](builtin/functions-script.md#python) builtin
- [`/python_call`](builtin/system.md#python_call) builtin
- [`/python_kill`](builtin/system.md#python_kill) builtin
- [`/python_load`](builtin/system.md#python_load) builtin

### Q

- [`/qdef`](gtflib/quoting.md#qdef) gtflib
- [`/qecho`](gtflib/io.md#qecho) gtflib
- [`/qfile`](gtflib/quoting.md#qfile) gtflib
- [`/qmac`](gtflib/quoting.md#qmac) gtflib
- [`/qmud`](gtflib/quoting.md#qmud) gtflib
- [`/qsh`](gtflib/quoting.md#qsh) gtflib
- [`/qtf`](gtflib/quoting.md#qtf) gtflib
- [`queue_from()`](builtin/functions-data.md#queue_from) builtin
- [`queue_items()`](builtin/functions-data.md#queue_items) builtin
- [`queue_len()`](builtin/functions-data.md#queue_len) builtin
- [`queue_new()`](builtin/functions-data.md#queue_new) builtin
- [`queue_peek()`](builtin/functions-data.md#queue_peek) builtin
- [`queue_pop()`](builtin/functions-data.md#queue_pop) builtin
- [`queue_pop_back()`](builtin/functions-data.md#queue_pop_back) builtin
- [`queue_push()`](builtin/functions-data.md#queue_push) builtin
- [`queue_push_front()`](builtin/functions-data.md#queue_push_front) builtin
- [`/quiet`](gtflib/definitions.md#quiet) gtflib
- [`/quit`](builtin/system.md#quit) builtin
- [`/quitdone`](gtflib/definitions.md#quitdone) gtflib
- [`/quote`](builtin/processes.md#quote) builtin
- [`/qworld`](gtflib/quoting.md#qworld) gtflib

### R

- [`/rand`](gtflib/io.md#rand) gtflib
- [`rand()`](builtin/functions-math.md#rand) builtin
- [`/randline`](gtflib/text.md#randline) gtflib
- [`range()`](builtin/functions-data.md#range) builtin
- [`read()`](builtin/functions-world.md#read) builtin
- [`/readfile`](gtflib/text.md#readfile) gtflib
- [`/reboot`](builtin/system.md#reboot) builtin
- [`/recall`](builtin/output.md#recall) builtin
- [`recall()`](builtin/functions-output.md#recall) builtin
- [`/recordline`](builtin/output.md#recordline) builtin
- [`/redef`](gtflib/definitions.md#redef) gtflib
- [`/reedit`](gtflib/tools.md#reedit) gtflib
- [`/ref`](builtin/variables.md#ref) builtin
- [`regmatch()`](builtin/functions-strings.md#regmatch) builtin
- [`/relimit`](builtin/output.md#relimit) builtin
- [`/relog`](gtflib/history.md#relog) gtflib
- [`/remove`](gtflib/lists.md#remove) gtflib
- [`/renameworld`](builtin/worlds.md#renameworld) builtin
- [`/repeat`](builtin/processes.md#repeat) builtin
- [`/replace`](gtflib/base.md#replace) gtflib
- [`replace()`](builtin/functions-strings.md#replace) builtin
- [`/reply`](gtflib/definitions.md#reply) gtflib
- [`/require`](builtin/files.md#require) builtin
- [`/require_once`](gtflib/base.md#require_once) gtflib
- [`/rest`](gtflib/base.md#rest) gtflib
- [`/restrict`](builtin/system.md#restrict) builtin
- [`/result`](builtin/control.md#result) builtin
- [`/retry`](gtflib/worlds.md#retry) gtflib
- [`/retry_off`](gtflib/worlds.md#retry_off) gtflib
- [`/return`](builtin/control.md#return) builtin
- [`/reverse`](gtflib/lists.md#reverse) gtflib
- [`/revert`](gtflib/movement.md#revert) gtflib
- [`ring_new()`](builtin/functions-data.md#ring_new) builtin
- [`/runtime`](gtflib/io.md#runtime) gtflib

### S

- [`/save`](builtin/files.md#save) builtin
- [`/savebind`](gtflib/definitions.md#savebind) gtflib
- [`/savedef`](gtflib/definitions.md#savedef) gtflib
- [`/savegag`](gtflib/definitions.md#savegag) gtflib
- [`/savehilite`](gtflib/definitions.md#savehilite) gtflib
- [`/savehook`](gtflib/definitions.md#savehook) gtflib
- [`/savepath`](gtflib/movement.md#savepath) gtflib
- [`/savetrig`](gtflib/definitions.md#savetrig) gtflib
- [`/saveworld`](builtin/worlds.md#saveworld) builtin
- [`/script`](builtin/system.md#script) builtin
- [`seam()`](builtin/functions-script.md#seam) builtin
- [`/seams`](builtin/system.md#seams) builtin
- [`/send`](builtin/output.md#send) builtin
- [`send()`](builtin/functions-world.md#send) builtin
- [`/set`](builtin/variables.md#set) builtin
- [`set_add()`](builtin/functions-data.md#set_add) builtin
- [`set_del()`](builtin/functions-data.md#set_del) builtin
- [`set_diff()`](builtin/functions-data.md#set_diff) builtin
- [`set_from()`](builtin/functions-data.md#set_from) builtin
- [`set_has()`](builtin/functions-data.md#set_has) builtin
- [`set_inter()`](builtin/functions-data.md#set_inter) builtin
- [`set_items()`](builtin/functions-data.md#set_items) builtin
- [`set_len()`](builtin/functions-data.md#set_len) builtin
- [`set_new()`](builtin/functions-data.md#set_new) builtin
- [`/set_status_abbr`](gtflib/activity.md#set_status_abbr) gtflib
- [`set_union()`](builtin/functions-data.md#set_union) builtin
- [`/setenv`](builtin/variables.md#setenv) builtin
- [`/sh`](builtin/system.md#sh) builtin
- [`shell_quote()`](builtin/functions-strings.md#shell_quote) builtin
- [`/shift`](builtin/variables.md#shift) builtin
- [`/shpause`](gtflib/definitions.md#shpause) gtflib
- [`sidle()`](builtin/functions-world.md#sidle) builtin
- [`sin()`](builtin/functions-math.md#sin) builtin
- [`/sockmload`](gtflib/definitions.md#sockmload) gtflib
- [`/speedwalk`](gtflib/movement.md#speedwalk) gtflib
- [`/split`](gtflib/base.md#split) gtflib
- [`sqrt()`](builtin/functions-math.md#sqrt) builtin
- [`/squat`](builtin/system.md#squat) builtin
- [`/status_abbr`](gtflib/activity.md#status_abbr) gtflib
- [`/status_add`](builtin/screen.md#status_add) builtin
- [`/status_clear`](builtin/screen.md#status_clear) builtin
- [`/status_defaults`](gtflib/status.md#status_defaults) gtflib
- [`/status_edit`](builtin/screen.md#status_edit) builtin
- [`status_fields()`](builtin/functions-world.md#status_fields) builtin
- [`/status_int_more`](gtflib/status.md#status_int_more) gtflib
- [`/status_label`](gtflib/activity.md#status_label) gtflib
- [`/status_restore`](gtflib/status.md#status_restore) gtflib
- [`/status_rm`](builtin/screen.md#status_rm) builtin
- [`/status_save`](gtflib/status.md#status_save) gtflib
- [`status_width()`](builtin/functions-world.md#status_width) builtin
- [`store_delete()`](builtin/functions-script.md#store_delete) builtin
- [`store_get()`](builtin/functions-script.md#store_get) builtin
- [`store_keys()`](builtin/functions-script.md#store_keys) builtin
- [`store_set()`](builtin/functions-script.md#store_set) builtin
- [`strcat()`](builtin/functions-strings.md#strcat) builtin
- [`strchr()`](builtin/functions-strings.md#strchr) builtin
- [`strcmp()`](builtin/functions-strings.md#strcmp) builtin
- [`strcmpattr()`](builtin/functions-output.md#strcmpattr) builtin
- [`strip_attr()`](builtin/functions-output.md#strip_attr) builtin
- [`strlen()`](builtin/functions-strings.md#strlen) builtin
- [`strncmp()`](builtin/functions-strings.md#strncmp) builtin
- [`strrchr()`](builtin/functions-strings.md#strrchr) builtin
- [`strrep()`](builtin/functions-strings.md#strrep) builtin
- [`strstr()`](builtin/functions-strings.md#strstr) builtin
- [`strwidth()`](builtin/functions-strings.md#strwidth) builtin
- [`/sub`](gtflib/definitions.md#sub) gtflib
- [`/substitute`](builtin/triggers.md#substitute) builtin
- [`substitute()`](builtin/functions-output.md#substitute) builtin
- [`substr()`](builtin/functions-strings.md#substr) builtin
- [`/suspend`](builtin/system.md#suspend) builtin
- [`/sys`](builtin/system.md#sys) builtin
- [`systype()`](builtin/functions-files.md#systype) builtin

### T

- [`table_del()`](builtin/functions-data.md#table_del) builtin
- [`table_find()`](builtin/functions-data.md#table_find) builtin
- [`table_from()`](builtin/functions-data.md#table_from) builtin
- [`table_get()`](builtin/functions-data.md#table_get) builtin
- [`table_index()`](builtin/functions-data.md#table_index) builtin
- [`table_keys()`](builtin/functions-data.md#table_keys) builtin
- [`table_len()`](builtin/functions-data.md#table_len) builtin
- [`table_new()`](builtin/functions-data.md#table_new) builtin
- [`table_put()`](builtin/functions-data.md#table_put) builtin
- [`table_range()`](builtin/functions-data.md#table_range) builtin
- [`table_rows()`](builtin/functions-data.md#table_rows) builtin
- [`tan()`](builtin/functions-math.md#tan) builtin
- [`/tee`](gtflib/text.md#tee) gtflib
- [`/telnet`](gtflib/worlds.md#telnet) gtflib
- [`/test`](builtin/control.md#test) builtin
- [`test()`](builtin/functions-script.md#test) builtin
- [`test_mode()`](builtin/functions-script.md#test_mode) builtin
- [`/textdecode`](gtflib/text.md#textdecode) gtflib
- [`/textencode`](gtflib/text.md#textencode) gtflib
- [`tfclose()`](builtin/functions-files.md#tfclose) builtin
- [`tfflush()`](builtin/functions-files.md#tfflush) builtin
- [`tfopen()`](builtin/functions-files.md#tfopen) builtin
- [`tfread()`](builtin/functions-files.md#tfread) builtin
- [`tfreadable()`](builtin/functions-files.md#tfreadable) builtin
- [`tfwrite()`](builtin/functions-files.md#tfwrite) builtin
- [`/throw`](builtin/control.md#throw) builtin
- [`/tick`](gtflib/tick.md#tick) gtflib
- [`/tick_action`](gtflib/tick.md#tick_action) gtflib
- [`/tick_warn`](gtflib/tick.md#tick_warn) gtflib
- [`/tickoff`](gtflib/tick.md#tickoff) gtflib
- [`/tickon`](gtflib/tick.md#tickon) gtflib
- [`/tickset`](gtflib/tick.md#tickset) gtflib
- [`/ticksize`](gtflib/tick.md#ticksize) gtflib
- [`/time`](gtflib/io.md#time) gtflib
- [`time()`](builtin/functions-files.md#time) builtin
- [`/to_active_or_prev_world`](gtflib/activity.md#to_active_or_prev_world) gtflib
- [`/to_active_world`](gtflib/activity.md#to_active_world) gtflib
- [`/toggle`](gtflib/base.md#toggle) gtflib
- [`tolower()`](builtin/functions-strings.md#tolower) builtin
- [`toupper()`](builtin/functions-strings.md#toupper) builtin
- [`/tr`](gtflib/text.md#tr) gtflib
- [`translate_available()`](builtin/functions-script.md#translate_available) builtin
- [`/trig`](gtflib/definitions.md#trig) gtflib
- [`/trigc`](gtflib/definitions.md#trigc) gtflib
- [`/trigger`](builtin/triggers.md#trigger) builtin
- [`/trigp`](gtflib/definitions.md#trigp) gtflib
- [`/trigpc`](builtin/triggers.md#trigpc) builtin
- [`/true`](builtin/control.md#true) builtin
- [`trunc()`](builtin/functions-math.md#trunc) builtin
- [`typed()`](builtin/functions-script.md#typed) builtin

### U

- [`/unalias`](gtflib/alias.md#unalias) gtflib
- [`/unbind`](builtin/keys.md#unbind) builtin
- [`/undef`](builtin/macros.md#undef) builtin
- [`/undefn`](builtin/macros.md#undefn) builtin
- [`/undeft`](gtflib/definitions.md#undeft) gtflib
- [`/unhook`](gtflib/definitions.md#unhook) gtflib
- [`/uniq`](gtflib/text.md#uniq) gtflib
- [`/unique`](gtflib/lists.md#unique) gtflib
- [`/unlimit`](builtin/output.md#unlimit) builtin
- [`/unload`](builtin/files.md#unload) builtin
- [`/unmark`](gtflib/movement.md#unmark) gtflib
- [`/unoffer`](builtin/system.md#unoffer) builtin
- [`/unpath`](gtflib/movement.md#unpath) gtflib
- [`/unset`](builtin/variables.md#unset) builtin
- [`/unset_status_abbr`](gtflib/activity.md#unset_status_abbr) gtflib
- [`/untrig`](gtflib/definitions.md#untrig) gtflib
- [`/unwatch`](gtflib/watch.md#unwatch) gtflib
- [`/unworld`](builtin/worlds.md#unworld) builtin
- [`/update_activity`](gtflib/activity.md#update_activity) gtflib

### V

- [`var_alias()`](builtin/functions-script.md#var_alias) builtin
- [`var_exists()`](builtin/functions-script.md#var_exists) builtin
- [`/ver`](builtin/system.md#ver) builtin
- [`vercmp()`](gtflib/io.md#vercmp) gtflib
- [`/version`](builtin/system.md#version) builtin
- [`/visual`](gtflib/definitions.md#visual) gtflib

### W

- [`/watch`](gtflib/watch.md#watch) gtflib
- [`/watchdog`](builtin/worlds.md#watchdog) builtin
- [`/watchname`](builtin/worlds.md#watchname) builtin
- [`/wc`](gtflib/text.md#wc) gtflib
- [`whatis()`](builtin/functions-data.md#whatis) builtin
- [`/whence`](builtin/system.md#whence) builtin
- [`winlines()`](builtin/functions-world.md#winlines) builtin
- [`words()`](builtin/functions-script.md#words) builtin
- [`/world`](gtflib/worlds.md#world) gtflib
- [`world_info()`](builtin/functions-world.md#world_info) builtin
- [`/wrap`](gtflib/definitions.md#wrap) gtflib
- [`/wrapspace`](gtflib/definitions.md#wrapspace) gtflib
- [`/writefile`](gtflib/text.md#writefile) gtflib

### Other

- [`/:`](builtin/control.md#:) builtin
