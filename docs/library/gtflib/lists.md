# Word lists, stacks and queues (`lisp.tf`, `stack-q.tf`)

**Loaded on first use.** A list here is just words separated by blanks. For real containers see
[lists and maps](../builtin/functions-data.md).

- [/car, /cadr, /caddr, /cdr, /cddr, /cdddr](#car)
- [/length, /reverse](#length), [/remove, /unique](#remove), [/mapcar, /maplist](#mapcar)
- [/push, /pop](#push), [/enqueue, /dequeue](#enqueue)

<a id="car"></a><a id="cadr"></a><a id="caddr"></a><a id="cdr"></a><a id="cddr"></a><a id="cdddr"></a>

## /car, /cadr, /caddr, /cdr, /cddr, /cdddr

```text
/car words...    /cadr words...    /caddr words...
/cdr words...    /cddr words...    /cdddr words...
```

The first, second or third word; or what is left after the first one, two or three.

```tf
/def demo = /echo [$(/car a b c d)] [$(/cadr a b c d)] [$(/cdr a b c d)] [$(/cdddr a b c d)]
```

```session
> /demo
[a] [b] [b c d] [d]
```

<a id="length"></a><a id="reverse"></a>

## /length, /reverse

```text
/length words...
/reverse words...
```

```session
> /length a b c
3
> /reverse a b c
c b a
```

<a id="remove"></a><a id="unique"></a>

## /remove, /unique

```text
/remove word words...
/unique words...
```

`/remove` drops exact matches of a word; `/unique` keeps the first of each.

```tf
/def demo = /echo [$(/remove b a b c b)] [$(/unique a b a c)]
```

```session
> /demo
[ a c] [a b c ]
```

<a id="mapcar"></a><a id="maplist"></a>

## /mapcar, /maplist

```text
/mapcar command words...
/maplist command words...
```

`/mapcar` runs the command once per word. `/maplist` runs it with the whole list, then the list
without its first word, and so on.

```session
> /mapcar /echo a b
a
b
> /maplist /echo a b c
a b c
b c
c
```

<a id="push"></a><a id="pop"></a>

## /push, /pop

```text
/push word [variable]
/pop [variable]
```

A stack in a variable (default `stack`): `/pop` takes the last word pushed.

```tf
/def demo = /push a%; /push b%; /echo [$(/pop)] [$(/pop)] [$(/pop)]
```

```session
> /demo
[b] [a] []
```

<a id="enqueue"></a><a id="dequeue"></a>

## /enqueue, /dequeue

```text
/enqueue word [variable]
/dequeue [variable]
```

A queue (default `queue`): first in, first out.

```tf
/def demo = /enqueue a zz%; /enqueue b zz%; /echo $(/dequeue zz), left: $[zz]
```

```session
> /demo
a, left: b
```

## Further reading

- [data structures](../../guides/tfscripting.md#6-data-structures)
