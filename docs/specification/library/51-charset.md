# gtflib: answering a game's character set menu (`CHS-*`)

**EXTENSION** (`charset.tf`, loaded by name). It needs the application command `/charset_menu <world> <charset>`, which
sets the connection's encoding if the world allows, and `%gtf_has_charset_menu`.
**Protection**: default open; lockable `hook`. Needs `send` and `lines`; under a jail it watches only that world.
**Private helpers**: all watching macros and state; they disappear when watching ends.
**Override points**: `%gtf_charset_menu` (`off` disables), `%gtf_cs_wait` (seconds, 30);
the patterns `%gtf_cs_re_option` `_utf8` `_koi8` `_gbk` `_ask` `_big5` `_big5_yesno` `_big5_using` `_big5_choose`, set before or
after loading.
Settings are read with `gtf__setting <name>`, `%gtf_<name>`; a library loaded later may redefine it to
accept other names.

Game text is only ever data.

| ID | Rule | Example -> expected |
|---|---|---|
| CHS-01 | Acts only if the client has `/charset_menu` and `gtf_charset_menu` is not `off`. | off -> nothing sent |
| CHS-02 | Watches each new connection for `gtf_cs_wait` s; answers at most once; independent per connection. | menu at 60 s -> ignored |
| CHS-03 | A numbered option is a 1-2 digit number (optionally in `[]`) followed by `)` `.` `:` `=` `-` or ` for `, then the name: UTF-8 (`utf8`, `utf-8`), KOI8 (`koi8`, `koi-8`, `koi8-r`), GB (`gb`, `gbk`), any case. | `3. KOI-8R`, `[2] - KOI8`, `2 for UTF8` |
| CHS-04 | It answers only at a prompt that asks about the set (words: charset, code page, encoding, keytable, kodirov, "select one", "you select"; a prompt without letters is read with the previous line) after at least two numbered options were shown. | `Enter charset:` after a list -> answer |
| CHS-05 | Preference: UTF-8, else KOI8-R, else GBK; the answer sent is the option's number. | options `1) Win 2) KOI8-R 3) UTF-8` -> `3` |
| CHS-06 | A Big5 yes/no question ("using Big5 font/code? (y/n)" or yes/no) is answered `n`/`no` with GBK; "select/input/choose GB or Big5" with `gb`. | `... (y/n)` -> `n` |
| CHS-07 | If the client refuses the encoding (the user set a different one), nothing is sent and another option may be tried. | world set to KOI8-R, menu has UTF-8 and KOI8 -> KOI8 number |
| CHS-08 | On answering print in that world `% Character set menu: answered <a> and set <charset>. (/set gtf_charset_menu=off stops this.)` | as stated |
| CHS-09 | A line with a numbered menu is counted even when it names Big5, and answered as CHS-05. A one-line menu that is itself the prompt and asks is answered at once. A Big5 question (CHS-06) is answered only at a prompt, and not once a menu has been listed. | `1) GB 2) BIG5 3) UTF-8` -> `3` |
