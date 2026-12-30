# Built-in functions: calling, strings, math, regex, evaluation, time, files

IDs `FN-*`. Values and operators: `../language/`. Capabilities: `capabilities.md`.

## Calling

| ID | Rule | Example -> expected |
|---|---|---|
| FN-C01 | `name(a, b)`; arguments left to right; a bare variable-name argument is read after the others; `=` compares, `:=` assigns. | `strcat(a, a:="x")` -> `xx` |
| FN-C02 | Resolution: built-in function (case-sensitive), user macro (any case), built-in command, else `name: no such function`. A macro cannot replace a built-in function; `@name(...)` is a syntax error. Functions added beyond `tf` give way to a user macro of that name (PROP-00), except in the code of a library (`/load -lib`): there only the library's own macro, or one of a higher lane, takes the function's place. | `/def strlen=/result 9`, `strlen("ab")` -> 2; `/def version=/result 7`, `version()` -> 7 |
| FN-C03 | Argument counts are fixed and checked when the expression is compiled; on error nothing runs, except that a `/test`, `/return` or `/result` written out in a body fails alone: `NAME: found N arguments, expected M` / `between A and B` / `at least A`. | `/test x:=1, strlen()` -> error, `x` unset |
| FN-C04 | A built-in command as a function takes 0 or 1 argument (its argument line, not substituted again): `CMD: command called as function must have 0 or 1 argument`. `exit()` is refused. | `set("a=1")` sets `a` |
| FN-C05 | A macro as a function: each argument is one positional parameter; returns its `/return` or `/result` value, else the last status; an empty body sends an empty line (language LMAC-12) and returns the status. | `/def f=/result {#}`, `f("a b","c")` -> 2 |
| FN-C06 | Errors either abort the expression (`name: message`) or warn and return a failure value. A disabled function aborts `name: disabled`. | |

## Strings

Positions count characters from 0.

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-strlen | strlen(s) | characters | `strlen("héllo")` -> 5 |
| FN-substr | substr(s,start[,len]) | negative start from end; negative len = rest minus n | `substr("hello",2,-1)` -> `ll` |
| FN-strcat | strcat(a,...) | concatenate | `strcat("a",1)` -> `a1` |
| FN-strstr | strstr(s,sub[,start]) | position or -1; negative start from end | `strstr("abab","b",2)` -> 3 |
| FN-strchr | strchr(s,set[,start]) | first char in set, or -1 | `strchr("abc","cb")` -> 1 |
| FN-strrchr | strrchr(s,set[,start]) | last at or before start | `strrchr("abab","a")` -> 2 |
| FN-strcmp | strcmp(a,b) | 0 or difference of first differing bytes | `strcmp("abc","ab")` -> 99 |
| FN-strncmp | strncmp(a,b,n) | first n bytes; n<0 unlimited | `strncmp("abc","abd",2)` -> 0 |
| FN-strrep | strrep(s,n) | repeat; n<=0 empty; size limit | `strrep("ab",3)` -> `ababab` |
| FN-pad | pad(s[,w[,s2,w2...]]) | positive width right-justifies, negative left; no truncation | `pad("a",3,"b",-3)` -> `  ab  ` |
| FN-tolower | tolower(s[,n]) | first n (negative: all but last n) characters, any alphabet (differs from `tf`) | `tolower("ABC",1)` -> `aBC` |
| FN-toupper | toupper(s[,n]) | same | `toupper("straße")` -> `STRAßE` |
| FN-replace | replace(old,new,s) | literal, non-overlapping; empty old no change; a result over 16 MiB is refused with a warning | `replace("a","b","aaa")` -> `bbb` |
| FN-char | char(n) | the Unicode character n, invalid "" (differs from `tf`: `tf` gives a byte for 1-255) | `char(233)` -> `é` |
| FN-ascii | ascii(s) | code point of the first character (differs from `tf`: `tf` gives the first byte) | `ascii("é")` -> 233 |

## Math

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-abs | abs(x) | integer stays integer | `abs(-3)` -> 3 |
| FN-sqrt | sqrt(x) | negative -> nan | `sqrt(16)` -> `4.` |
| FN-pow | pow(x,y) | overflow inf | `pow(2,3)` -> `8.` |
| FN-exp | exp(x) | | `exp(0)` -> `1.` |
| FN-ln | ln(x), log(x) | natural; 0 -> -inf | `ln(1)` -> `0.` |
| FN-log10 | log10(x) | | `log10(100)` -> `2.` |
| FN-sin | sin(x), cos(x), tan(x) | radians | `cos(0)` -> `1.` |
| FN-asin | asin(x), acos(x), atan(x) | out of range nan | `atan(0)` -> `0.` |
| FN-mod | mod(a,b) | integer remainder, sign of a; b=0 aborts `division by zero` | `mod(-7,3)` -> -1 |
| FN-trunc | trunc(x) | toward zero; non-numeric 0 | `trunc(-1.9)` -> -1 |
| FN-rand | rand([a[,b]]) | 0..2^63-1; 0..a-1; a..b inclusive | `rand(5,5)` -> 5 |

## Regex, evaluation, introspection

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-regmatch | regmatch(pat,s) | PCRE syntax (engine: `go-pcre`), dot matches newline, smart case, unanchored; 0 or 1+highest group; sets `%P0..`, `%PL`, `%PR` for this scope and the caller, clears them on failure; bad pattern warns (`regexp error:` prefix; rest of text need not equal `tf`), 0 | `regmatch("b(c)","abc")` -> 2, `{P1}` = `c` |
| FN-eval | eval(s[,level]) | run s as a body in the CALLER's scope (level ignored); returns last result | `eval("/result 3")+1` -> 4 |
| FN-test | test(expr) | evaluate a string as an expression | `test("1+1")` -> 2 |
| FN-getopts | getopts(spec[,init]) | parse leading options of the macro's arguments into `opt_x`; `:` string, `#` integer, `@` time; `--` ends; removes them; 1/0 | args `-a -n3 x`, `getopts("an#")` -> `opt_n` = 3, `%*` = `x` |
| FN-substitute | substitute(s[,attrs[,inline]]) | replace the line being triggered; outside a trigger warns `not called from trigger`, 0 | at top level -> 0 |
| FN-whatis | whatis(v) | `int decimal float string atime dtime enum`; bare variable `id:<type>`, `id:` if absent | `whatis(1)` -> `int` |
| FN-systype | systype() | `unix` | -> `unix` |
| FN-getpid | getpid() | process id | positive |
| FN-gethostname | gethostname() | machine name or "" | |
| FN-macro_origin | macro_origin(name) | name or `#n`; origin of a macro, "" host, 0 unknown; a user macro of this name wins | unknown -> 0 |
| FN-current_origin | current_origin() | origin of the running code; a user macro wins | typed -> "" |

## Time

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-time | time() | now; atime - atime = duration | `time()-time() <= 0` -> 1 |
| FN-ftime | ftime([fmt[,t]]) | strftime codes plus `%@` (sec.micro), `%.` (micro); no format = `sec.micro` trimmed; `""` = `%c`; English; zone `%TZ` | `/set TZ=UTC`, `ftime("%Y",0)` -> `1970` |
| FN-mktime | mktime(y[,mo,d,h,mi,s,us]) | local time, out-of-range rolls over; bad usec -1.0 | `ftime("%m-%d",mktime(2025,2,30))` -> `03-02` |
| FN-cputime | cputime() | processor time | non-decreasing |

## Files and streams

All file access goes through the host file layer. Handles: `i o e a`, or numbers from `tfopen` (from 1, not reused); a bad handle warns.

| ID | Function | Behaviour | Example -> value |
|---|---|---|---|
| FN-tfopen | tfopen([[name,]mode]) | one argument is the MODE; `r w a p P q` (p read a command, P also write to it, q memory queue); -1 on bad mode, refusal, OS error | `tfopen("q")` -> positive handle |
| FN-tfclose | tfclose(h) | 0, pipe exit status, -1 failure; closing `o` silences output of this call | close a queue -> 0 |
| FN-tfwrite | tfwrite([h,]text) | line to screen, file or queue; files turn newlines into spaces; 1 or -1 | write then read a queue -> same text |
| FN-tfread | tfread([h,]var) | read a line into var; length in bytes, -1 end or error; `i` = pipe input | empty queue -> -1 |
| FN-tfreadable | tfreadable(h) | 1 if a read would not block | queue -> 1 |
| FN-tfflush | tfflush(h[,flag]) | 1, -1 if not writable | read handle -> -1 |
| FN-fwrite | fwrite(file,text) | append a line, open-write-close; 1/0; new files owner-only | two calls -> two lines |
| FN-filename | filename(p) | expand `~`, `~/x` (from `%HOME`), `~user` | `/set HOME=/h`, `filename("~/a")` -> `/h/a` |
| FN-nlog | nlog() | open logs | new engine -> 0 |
| FN-nmail | nmail() | mailboxes with new mail, as the host last reported; the engine watches no files | no mail seam -> 0, and says once that it is not supported |
