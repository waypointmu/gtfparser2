# Output and attribute functions

Built in. Styled text is ordinary text that carries attributes: colour, bold and so on. The letters
are listed under [attributes](triggers.md#attributes). See also [`/echo`](output.md#echo).

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="echo"></a>`echo(text[,attrs[,inline[,dest]]])` | print one line; `inline` 1 reads `@{}` codes; `dest`: `o` output, `e` error, `a` alert, `r` raw, `w<world>` |  |  |
| <a id="substitute"></a>`substitute(text[,attrs[,inline]])` | replace the line a trigger is handling; see [`/substitute`](triggers.md#substitute) |  |  |
| <a id="decode_attr"></a>`decode_attr(s[,attrs[,inline]])` | turn `@{..}` codes into real attributes; `@@` is `@` | `strlen(decode_attr("@{B}hi"))` | `2` |
| <a id="encode_attr"></a>`encode_attr(s)` | the reverse: attributes to codes | `encode_attr("a@b")` | `a@@b` |
| <a id="decode_ansi"></a>`decode_ansi(s)` | turn ANSI escape codes into attributes; drops other control characters | `decode_ansi("plain")` | `plain` |
| <a id="encode_ansi"></a>`encode_ansi(s)` | attributes to ANSI codes | `encode_ansi("plain")` | `plain` |
| <a id="strip_attr"></a>`strip_attr(s)` | the text without its attributes | `strip_attr(decode_attr("@{B}hi"))` | `hi` |
| <a id="strcmpattr"></a>`strcmpattr(a,b)` | compare text and attributes: -1, 0, 1 | `strcmpattr("a","b")` | `-1` |
| <a id="line_ref"></a>`line_ref()` | a handle for the line being processed, to print under it later |  |  |
| <a id="echo_under"></a>`echo_under(ref,text[,attrs])` | print under a line shown earlier |  |  |
| <a id="recall"></a>`recall(args)` | what [`/recall`](output.md#recall) `args` would print, as text |  |  |
| <a id="output_captured"></a>`output_captured()` | 1 if output is being collected by `$(...)` or a pipe | `output_captured()` | `0` |

```tf
/def demo = /test echo("@{B}bold@{n} text", "", 1)%; /test echo("warning", "Cred")
/def -t"* waves." w = /test substitute(strcat("@{B}", {1}, "@{n} waves."), "", 1)
```

```session
> /demo
bold text
warning
<< Ann waves.
Ann waves.
```

## Further reading

- [changing the line](../../guides/tfscripting.md#changing-the-line)
