# 01. Lines, comments, continuation, statements

Read `INDEX.md` first for conventions and markers.

## Script files

**LEX-1** A script file is read line by line. A trailing carriage return on a line is ignored.
A file with CRLF endings holding `/echo a ; b # c` and `/echo d` prints `a ; b # c`, `d`.

**LEX-2** A line is a comment only when `;` or `#` is its first character. There are no trailing
comments.
`/echo a ; b # c` => `a ; b # c`

**LEX-3** Blank lines are ignored. Leading spaces and tabs of a line are removed.
`    /echo indented` => `indented`

**LEX-4** After joining (LEX-6), every command in a file must begin with `/`. Otherwise loading
stops at that line: earlier commands have run, later ones do not. [literal] `Invalid command. Aborting.`,
followed by `last command is incomplete because of trailing \` (also printed in this case).

    /echo before
    hello
    /echo after
=> `before`, the two messages (both naming line 2); `after` never prints.

**LEX-5** An indented `;` or `#` is not a comment, so on its own it triggers LEX-4.
A file line `  ; indented` => `Invalid command. Aborting.`

## Continuation

**LEX-6** A line ending in `\` is joined with the next one. The `\` is removed, the next line's
leading spaces and tabs are removed, and nothing is inserted: blanks before the `\` are the only
separation. Joining happens before anything else sees the text, so it can split a word.

| Source lines | Result |
|---|---|
| `/echo one \` + `     two\` + `three` | `one twothree` |
| `/ec\` + `ho joined` | `joined` |
| `/echo [a\` + `b]` | `[ab]` |
| `/def t = /echo x %; \` + `    /echo y`, then `/t` | `x`, `y` |



**LEX-7** A comment line (LEX-2) inside a continued command is skipped and the continuation goes on.
`/echo a \` + `; in middle` + `b` => `a b`

**LEX-8** A blank line ends a continuation.
`/echo a \` + (empty) + `/echo b` => `a`, `b`

**LEX-9** A line ending in `%\` is not continued: `%\` is a statement separator (LEX-19), here with
nothing after it. `/def t = /echo a%\` then a line `/echo next` => `next` prints when the file loads;
`/t` prints `a`.

**LEX-10** A `\` followed only by blanks does not continue. Warning [literal]
`Warning: whitespace following final '\'`.
`/echo a \ ` then `/echo b` => warning, `a \`, `b`

**LEX-11** An indented line that starts a new command directly after a command line, without a
continuation, is still run on its own and warns (naming the line before it)
`Warning: possibly missing trailing \` [literal].
`/echo a` then `    /echo b` => `a`, the warning, `b`

**LEX-12** Continuation and comments exist only for files. Typed lines and strings given to the
engine by a host are taken as they are.

## Lines run from a file, and typed lines

**LEX-13** A command line in a file, or a typed line while `%sub` is off, is run without
substitution (chapter 02) and without splitting at `%;` or `%|`. This is why `/def` in a file stores
its body exactly as written. Expression commands (`/test`, `/return`) still evaluate their expression.
`/echo a%;/echo b` at file level => `a%;/echo b`
`/set v=1` then `/echo %v $[1+1]` at file level => `%v $[1+1]`

**LEX-14** Exception: control statements (chapter 06) work at file level on one (joined) line. Their
bodies still are not substituted.
`/if (1) /echo %x $[1]%; /endif` => `%x $[1]`

**LEX-15** A typed line not starting with `/` is sent to the current world verbatim.
typed `typed line %1 $[1]` => the server receives exactly that.

**LEX-16** Command, macro and keyword names are matched without regard to case.
`/(` is not a name: it starts an expression statement (06-control.md, LCTL-30 to LCTL-34).
`/ECHO Upper` => `Upper`

## Statements in a body

A *body* is text run with substitution: a macro, trigger or hook body, `/eval` text, `$(...)`.

**LEX-17** `%;` separates statements. Spaces before it and spaces after it are not part of either
statement. Splitting is decided on the body as written: substituted values never add separators
(SUB-20).
`/def t = /echo a%;/echo b  %;   /echo c`, `/t` => `a`, `b`, `c`

**LEX-18** An empty statement followed by a separator (also one holding only blanks) sends an empty line
to the current world; nothing is sent for the empty rest after a final separator. `x%;%;y` sends `x`,
an empty line, `y`; `%;x` sends an empty line and `x`; `x%;` sends `x`; `x%;%;` sends `x` and an empty
line.

**LEX-19** `%\` is a separator exactly like `%;`: `/def t = /echo x%\/echo y`, `/t` => `x`, `y`.
`%;` and `%\` do not separate inside `$(...)` (there they separate the inner list), after a `\`, or
when preceded by another `%` (SUB-17). `/def t = /echo a%%;b \%; c`, `/t` => `a%;b %; c`

**LEX-20** A `%;` inside a quoted string or `$[...]` in a body:
`/def t = /echo $[strcat("a%;b")]%;/echo after`, `/t` => `a%;b`, `after`.

**LEX-21** `a %| b` runs `a`, collects the lines it prints, then runs `b` with those lines as its
input stream (read with `tfread()`). Unread lines are discarded.

    /def w = /echo one%;/echo two
    /def r = /while (tfread(line) >= 0) /echo got %line%; /done
    /def t = /w %| /r
    /t
=> `got one`, `got two`

**LEX-22** Both sides of `%|` must be `/` commands; the left side may not be a control keyword,
`/let`, `/set`, `/setenv`, `/test`, `/return` or `/result`; a trailing `%|` is an error. These reject
the whole body (ERR-3). Messages are in chapter 11.
`/echo a %| hello` => `Piping input to a server command is not allowed.`; `/echo a %|` =>
`'%|' must be followed by another command.`
