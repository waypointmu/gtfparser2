# Text tools and filters (`textencode.tf`, `tr.tf`, `textutil.tf`, `grep.tf`)

`textencode.tf` and `tr.tf` are **loaded on first use**. `textutil.tf` and `grep.tf` **need
`/require`**.

- [/textencode, /textdecode](#textencode), [/tr](#tr)
- Pipe filters (`textutil.tf`): [/grep, /fgrep, /egrep](#grep), [/head, /wc](#head),
  [/fmt, /uniq, /randline](#fmt), [/copyio, /tee, /readfile, /writefile](#copyio)
- [grep.tf](#greptf)

See also [word lists](lists.md), [`/split`, `/replace`, `/escape`](base.md) and the
[string functions](../builtin/functions-strings.md).

<a id="textencode"></a><a id="textdecode"></a>

## /textencode, /textdecode

```text
/textencode text
/textdecode text
```

Turns every character that is not a letter or digit into `_code_`, so that any text can be part of
a variable or macro name. Also usable as a function.

```session
> /textencode Hello World!
Hello_32_World_33_
> /textdecode _65__66_
AB
```

## /tr

```text
/tr from to text
```

Replaces each character of `from` by the one at the same place in `to`; characters with no partner
are deleted.

```session
> /tr abc xyz aabbcc
xxyyzz
> /tr ab x abab
xx
```

## Pipes

`command %| filter` feeds what one command prints to another. The filters work only in a pipe, and
return the number of matching lines.

```tf
/require -q textutil.tf
/def fruit = /echo apple%; /echo banana%; /echo banana%; /echo cherry
/def demo_match = /fruit %| /grep *an*
/def demo_nomatch = /fruit %| /grep -v *an*
/def demo_plain = /fruit %| /fgrep -i APP
/def demo_re = /fruit %| /egrep ^c
/def demo_top = /fruit %| /head -n2
/def demo_count = /fruit %| /wc
/def demo_join = /fruit %| /fmt
/def demo_dedup = /fruit %| /uniq
/def demo_pick = /fruit %| /randline
```

```session
> /demo_match
banana
banana
> /demo_nomatch
apple
cherry
> /demo_plain
apple
> /demo_re
cherry
> /demo_top
apple
banana
> /demo_count
4 4 23
> /demo_join
apple banana banana cherry
> /demo_dedup
apple
banana
cherry
> /demo_pick
apple
```

<a id="grep"></a><a id="fgrep"></a><a id="egrep"></a>

## /grep, /fgrep, /egrep

```text
/grep [-cvi] glob        whole-line pattern, ignores case
/fgrep [-cvi] text       plain substring
/egrep [-cvi] regexp     regular expression
```

`-c` prints only the count, `-v` the lines that do not match, `-i` ignores case.

<a id="head"></a><a id="wc"></a>

## /head, /wc

```text
/head [-n<count>] [handle]     first lines (10)
/wc [-lwc] [handle]            lines, words, characters
```

<a id="fmt"></a><a id="uniq"></a><a id="randline"></a>

## /fmt, /uniq, /randline

```text
/fmt          join neighbouring lines into paragraphs
/uniq         drop a line equal to the one before
/randline     one input line at random
```

<a id="copyio"></a><a id="tee"></a><a id="readfile"></a><a id="writefile"></a>

## /copyio, /tee, /readfile, /writefile

```text
/copyio [in [out]]          copy one stream to another
/tee handle                 copy to a stream and pass on
/readfile file              print a file
/writefile [-a] file        write the input to a file
```

```tf
/require -q textutil.tf
/def say = /echo saved line
/def keep = /say %| /writefile out.txt
/def show = /readfile out.txt
```

```session
> /keep
> /show
saved line
```

## grep.tf

```text
/require grep.tf
/grep pattern command      /fgrep text command      /egrep regexp command
```

An older form: the command is an argument instead of the left side of a pipe. It uses the same
names as `textutil.tf`; load only one of the two.

```tf
/require -q grep.tf
/def fruit = /echo apple%; /echo banana
/def demo = /grep *an* /fruit
```

```session
> /demo
banana
```

## Further reading

- [strings](../../guides/tfscripting.md#strings)
- [text and JSON](../../guides/tfscripting.md#text-and-json)
