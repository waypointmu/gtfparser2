# 07. Patterns

## Styles

**PAT-1** Four styles: `simple`, `glob`, `regexp`, `substr` (numbers 0–3). `-m<name|number>` picks
one for a definition, else `%matching` (default `glob`) at the time of definition. `-m` accepts a whole
style name in any letter case or a digit string of value 0 to 3 (`-mGLOB`, `-m01`), not a prefix, a
sign or blanks (`-mreg` and `-m+1` are invalid).
`/set matching=simple`, `/def -t"a*" x = /echo lit`, then set back to `glob`: `/trigger a*` =>
`lit`, `/trigger abc` => nothing.

**PAT-2** Case:

| Style | Letter case |
|---|---|
| simple | sensitive; whole text |
| substr | sensitive; anywhere |
| glob | ignored, with limits (PAT-9); whole text |
| regexp | ignored unless the pattern contains an upper-case letter; anywhere |

`-msimple -t"abc"` and `-msubstr -t"abc"` do not match `ABC`; `-msimple` matches `abc`.
With `Hi There` as pattern or text: simple `"Hi There"`, substr `"Hi"`, glob `"hi*"`, regexp `"^hi"`
all match `Hi There`; only glob and regexp match `hi there`; only substr matches `say Hi There`.

**PAT-3** A bad pattern in a definition fails it (`DEF -t: <error>`); in `=/`, `!/` or `regmatch()`
it warns and does not match; both `=/` and `!/` give 0 (`"ab" !/ "{ab"` => 0). Bad `-m` [literal]:
`Invalid -m value "bogus".  Valid values are: simple (0), glob (1), regexp (2), substr (3)`

## Glob

**PAT-4** The pattern must cover the whole text. `*` any run including empty; `?` exactly one
character; `[abc]`, `[a-z]`, `[^a-c]` sets (ignoring case); `\c` the literal c.
`"Hello World"=/"h*d"`, `"hallo"=/"h?llo"`, `"ABC"=/"a[b]c"`, `"a*b"=/"a\*b"`,
`"a-b"=/"a[-]b"` => 1; `"Bob"=/"[^a-c]*"`, `"xab"=/"ab"` => 0

**PAT-5** `{a|b}` matches one whole word from the list. `"yo there"=/"{hi|yo} *"` => 1,
`"yoyo there"=/...` => 0

**PAT-6** A word here is bounded by ASCII white space (space, tab, newline, CR, VT, FF) or the end of
the text; punctuation, a no-break space and U+2003 do not end it. A literal space in the pattern does
not match the others. With `t` a tab: `"foo<t>x"=/"{foo}*"` => 1, `"x<t>foo"=/"*{foo}"` => 1,
`"foo<t>x"=/"{foo} *"` => 0, `"a<t>b"=/"{*}"` => 0 (two words); `"foo, x"=/"{foo} *"` => 0;
`"x foo y"=/"*{foo}*"` => 1. Newline, CR, VT, FF in place of the tab in the first example also give 1,
a no-break space 0.

**PAT-7** `{*}` is exactly one word: `one` => 1, `one two` => 0

**PAT-8** Malformed globs, first fault from the left [literal], each prefixed `glob error: `:

| Pattern | Message |
|---|---|
| `x{a}` | `'x' before '{' can never match` |
| `{a}x` | `'x' after '}' can never match` |
| `{a b}` | `space inside '{...}' can never match` |
| `[ab` | `unmatched '['` |
| `{ab` | `unmatched '{'` |
| `{a{b}}` | `nested '{'` |
| `{a}{b}` | `'{' after '}' can never match` |

 Allowed before `{`: start, blank, `*`, `?`, `]`. Allowed after `}`: end, blank, `*`, `?`, `[`.
The "after `}`" check also applies to a `}` with no `{`: `a}b` is an error, `a}` is not (`"a}"=/"a}"`
=> 1). The "before `{`" check looks at the written previous character, so `a\*{b}` is accepted.

A `{...}` group ends at the first unescaped `}`, even one inside `[...]`, although the checks above
skip over sets: `{x|[}]}` is accepted and matches nothing (`x` => 0).
A non-ASCII neighbour is named whole in the message (`é{a}` names `é`). `tf` names a single
byte; that defect is not copied.

**PAT-9** Case in glob. Matching ignores case in every alphabet: literal characters, `{...}` words
and sets (two letters are the same if a case-blind regexp takes them for one: final sigma, `ſ`, the Kelvin
sign and title-case letters too; `İ` and `ı` match only themselves): `"ABC"=/"abc"`, `"ÄPFEL"=/"äpfel"`,
`"Москва"=/"*москва*"`, `"É"=/"[é]"`, `"Σ"=/"[σ]"` => 1. (differs from `tf`: `tf` folds only
ASCII outside sets, so `"ÄPFEL"=/"äpfel"` => 0 there.)

## Regular expressions

**PAT-10** Dialect: PCRE (Perl-compatible), UTF-8, as provided by the library `go-pcre`. Lazy quantifiers, lookahead, backreferences, named groups (also numbered), `\b`, `\d`,
POSIX classes work. `a.*?b` on `aXbYb` captures `aXb`; `x(?=y)`, `(a)\1`, `[[:digit:]]+`, `\bfoo\b`
match as in PCRE.

**PAT-11** The search is unanchored; the leftmost match is used.

**PAT-12** Smart case: ignored unless an upper-case letter occurs; a letter right after `\` does not
count; `(?i)` / `(?-i)` override. `regmatch` of `abc`/`ABC`, `Abc`/`abc`, `(?-i)abc`/`ABC`,
`(?i)Abc`/`abc`, `a\Bc`/`ac`, `\Sbc`/`ABC` => `1 0 0 1 1 1`
`regmatch("é","É")` => 1; `regmatch("straße","STRASSE")` => 0

**PAT-13** A compile error prints a warning starting `regexp error:` and the pattern does not match
(PAT-3). The text after that prefix need not equal `tf`'s. In `tf` `(ab` gives
`regexp error: character 3: missing closing parenthesis`.
A pattern also warns that `{` has a new meaning, unless `%warn_curly_re` is off, when its **first
unescaped** `{` is followed by a digit or a comma. Later braces never matter. A `{` is escaped after
an odd number of backslashes; `[...]` classes are not skipped. `a{,3}`, `{2}x{a` and `a\\{2}` (two
backslashes) warn; `x{a}{2}`, `a{b}c{,3}`, `{{2`, `[{]a{2}` and `a\{2}` do not. The warning comes
before any compile error.

## Captures

**PAT-14** `%P0` whole match, `%Pn` group n (empty if unused or absent), `%PL` text left of the
match, `%PR` text right. Also `{P1}` in expressions.
`a(b+)c` on `xxabbbcyy` => `regmatch` 2, `abbbc`, `bbb`, `xx`, `yy`
`-mregexp -t"^x(\\d+)"` on `x42 rest`: `%P1 %P0 [%PL][%PR]` => `42 x42 [][ rest]`

**PAT-15** `regmatch()` returns 0 for no match, else 1 plus the number of the highest group that
took part. `(?<name>\w+) (x)?(y)` on `hi y` => 4, groups `[hi][][y]`, group 4 empty.

**PAT-16** Captures set by `regmatch()` stay visible in the caller after the macro ends.
`chk = /test regmatch("(b)","abc")`, `t = /chk%;/echo [%P1]` => `[b]`; a later macro also sees `[b]`.
This does not apply to a trigger run by `/trigger`: captures set in it (by its own pattern or by
`regmatch()` in its body) are not visible to the caller. `/def -t"go*" r = /test regmatch("(q)","q")`,
`t = /test regmatch("(z)","z")%;/trigger go%;/echo [%P1]` => `[z]`.

**PAT-17** A failed `regmatch()` clears the captures: after `/test regmatch("(a)","a")` and then
`/test regmatch("(z)","a")` in the same body, `/echo [%P1][%P0]` => `[][]`.

**PAT-18** A regexp search that exceeds the library's backtracking limit counts as no match, prints
nothing, and the script goes on. The search must always end. With `n` 5000 a's: `regmatch("(a+)+b",n)`
=> 0 and `regmatch("(a+)+b", strcat(n,"!b"))` => 0, each with no message.
The limit is the default of `go-pcre` (10 million steps).

## Edge cases

**PAT-19** A newline in the text is an ordinary character for glob `?` and `*`, and `.` in a regexp
matches it. `^` and `$` are only the start and end of the whole text. With `n` a newline:
`"a<n>c"=/"a?c"` => 1, `regmatch("a.c","a<n>c")` => 1, `regmatch("^c","a<n>c")` => 0,
`regmatch("c$","c<n>")` => 0.

**PAT-20** Glob works on characters, not bytes: `"é"=/"?"` => 1, `"é"=/"??"` => 0, `"é"=/"[é]"` => 1.


**PAT-21** Trailing backslash. In a glob, a lone `\` at the end of the pattern is ignored: the pattern
`a\` matches `a` and does not match the two characters `a\`; the pattern `a\\` matches `a\`. In a
regexp it is a compile error (`\ at end of pattern`).

**PAT-22** Empty pattern. `""=/""` => 1, `"x"=/""` => 0, `""=/"*"` => 1. A regexp `""` matches any
text with an empty `%P0`, empty `%PL` and the whole text in `%PR`. So `/def -t"" a` (glob) does not
fire on a non-empty line, while `/def -mregexp -t"" b` does.

**PAT-23** Only regexp matching sets captures. simple, glob and substr matching (`=/`, triggers,
hooks) neither set nor clear them: a glob trigger body still sees the captures of the code that called
`/trigger`. `/test regmatch("(z)","z")%;/trigger xyz` with `/def -t"x*" g = /echo [%P1]` => `[z]`.


**PAT-24** Sets. The first `]` closes the set, so `[]` matches nothing and `[^]` matches any one
character. Both ends of a range are case-folded, so `[Z-a]` is empty. `""=/"[]"` => 0,
`"x"=/"[]"` => 0, `"x"=/"[^]"` => 1, `"b"=/"[Z-a]"` => 0.
A set, negated or not, needs a character: `""=/"[^a]"` => 0, `"a"=/"a[^b]"` => 0. `tf` gives
1 there; that defect is not copied.

**PAT-25** A lone trailing `\` after a `*` or `*?` makes the whole glob match nothing: `"a"=/"*\"`,
`"ab"=/"a*\"`, `"a"=/"*?\"` (each pattern ending in one backslash) => 0. PAT-21 covers a trailing
`\` after a literal.

**PAT-26** `*` or `*?` followed by a non-ASCII literal matches as for any other literal: `"é"=/"*é"` =>
1, `"aß"=/"*ß"` => 1. `tf` gives 0; that defect is not copied.
