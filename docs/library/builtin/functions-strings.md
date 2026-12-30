# String and pattern functions

Built in. See [the function index](functions.md) for how to read the tables, and the
[guide on strings](../../guides/tfscripting.md#strings). For text commands such as `/split` and
`/replace` see the [library](../gtflib/base.md).

## Length and pieces

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="strlen"></a>`strlen(s)` | number of characters | `strlen("héllo")` | `5` |
| <a id="strwidth"></a>`strwidth(s)` | columns it takes on screen | `strwidth("中a")` | `3` |
| <a id="substr"></a>`substr(s,start[,len])` | part of a string; negative `start` counts from the end, negative `len` drops that many from the end | `substr("hello",2,-1)` | `ll` |
| <a id="strcat"></a>`strcat(a,...)` | join | `strcat("a",1,"b")` | `a1b` |
| <a id="strrep"></a>`strrep(s,n)` | repeat `n` times | `strrep("ab",3)` | `ababab` |
| <a id="pad"></a>`pad(s,width[,s,width...])` | fit to a width: positive aligns right, negative left; never cuts | `strcat("[",pad("a",3,"b",-3),"]")` | `[  ab  ]` |

## Searching and comparing

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="strstr"></a>`strstr(s,sub[,start])` | position of `sub`, or -1 | `strstr("abab","b",2)` | `3` |
| <a id="strchr"></a>`strchr(s,set[,start])` | position of the first character that is in `set`, or -1 | `strchr("abc","cb")` | `1` |
| <a id="strrchr"></a>`strrchr(s,set[,start])` | the last such, at or before `start` | `strrchr("abab","a")` | `2` |
| <a id="strcmp"></a>`strcmp(a,b)` | 0 if equal, else the difference of the first bytes that differ | `strcmp("abc","ab")` | `99` |
| <a id="strncmp"></a>`strncmp(a,b,n)` | compare only the first `n` bytes | `strncmp("abc","abd",2)` | `0` |

## Changing

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="replace"></a>`replace(old,new,s)` | replace every `old` (plain text) by `new` | `replace("a","o","banana")` | `bonono` |
| <a id="tolower"></a>`tolower(s[,n])` | lower case; with `n`, only the first `n` characters (negative: all but the last `n`) | `tolower("ABC",1)` | `aBC` |
| <a id="toupper"></a>`toupper(s[,n])` | upper case, any alphabet | `toupper("straße")` | `STRAßE` |
| <a id="char"></a>`char(n)` | the character with code `n` | `char(233)` | `é` |
| <a id="ascii"></a>`ascii(s)` | code of the first character | `ascii("é")` | `233` |
| <a id="shell_quote"></a>`shell_quote(s)` | quote a value so a shell reads it as one word | `shell_quote("it's")` | `'it'\''s'` |

`char`, `ascii`, `tolower` and `toupper` work on characters; TinyFugue works on bytes.

## Patterns

The expression operators `=~` (equal), `!~` (not equal), `=/` (glob match) and `!/` also compare
strings; `=/` ignores case.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="regmatch"></a>`regmatch(pattern,s)` | test a regular expression (PCRE, unanchored); 0, or 1 plus the number of groups | `regmatch("b(c)","abc")` | `2` |

After a successful `regmatch`, `{P0}` is the matched text, `{P1}`... the groups, `{PL}` and `{PR}`
the text to the left and right. Case matters only if the pattern has a capital.

```tf
/def demo = /if (regmatch("(\d+) gold", {*})) /echo found %{P1} (left: %{PL})%; /else /echo none%; /endif
```

```session
> /demo you get 12 gold
found 12 (left: you get )
> /demo nothing here
none
```

**Backslashes.** Inside `$[...]` and `if (...)` write `\d` as it is. In the arguments of a command,
such as `/test`, a macro body removes one backslash, so write `\\d` there:

```tf
/def bad = /test regmatch("HP: (\d+)", "HP: 42")%; /echo [%{P1}]
/def good = /test regmatch("HP: (\\d+)", "HP: 42")%; /echo [%{P1}]
```

```session
> /bad
[]
> /good
[42]
```

More: [pattern styles](../../guides/tfscripting.md#pattern-styles).
