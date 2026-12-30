# Answering a game's character set menu (`charset.tf`)

**Needs** `/require charset.tf`, and an application with a `/charset_menu` command.

Some games ask you to choose an encoding by number when you connect. With this file loaded, the
library picks UTF-8 if offered, else KOI8-R, else GBK, sends the number and sets the connection's
encoding. It answers Big5 yes/no questions with "no". It only looks during the first 30 seconds of
a connection and answers once.

| Setting | Default | |
|---|---|---|
| `gtf_charset_menu` | on | `off` disables |
| `gtf_cs_wait` | 30 | seconds to watch |

It prints what it did:
`% Character set menu: answered 3 and set utf-8. (/set gtf_charset_menu=off stops this.)`

It defines no commands.
