# Lists, maps and other containers

Built in (TinyFugue has none of these). Guide: [data structures](../../guides/tfscripting.md#6-data-structures).

## How containers work

- They are **values**, like numbers. Assigning or passing one makes a copy.
- Make and keep them with `:=` in an expression: `/test bag := list_new()`. A plain `/set` or `%name`
  gives only the JSON text.
- Functions that **change** a container take the variable's *name*: `list_push(bag, "a")`. Those
  that only read take the value, which is also written `bag` in an expression.
- `list_push`, `map_set`, `set_add` and `queue_push` create the variable if needed; the others fail
  if it is missing.
- Reading past the end or a missing key gives an empty string; writing past the end is an error.

```tf
/def demo = \
    /test hp := map_new("orc", 12)%; \
    /test map_set(hp, "elf", 30)%; \
    /foreach name,n in hp %; \
        /echo %name %n%; \
    /done
```

```session
> /demo
orc 12
elf 30
```

In the examples below `(a := ..., b)` does two things in one expression: build, then show.

## Lists

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="list_new"></a>`list_new(a,...)` | make a list | `list_new(1,"two")` | `[1,"two"]` |
| <a id="list_split"></a>`list_split(s,sep)` | split a string | `list_split("a,b,c",",")` | `["a","b","c"]` |
| <a id="list_join"></a>`list_join(l,sep)` | join into a string | `list_join(list_new("a","b"),"+")` | `a+b` |
| <a id="list_len"></a>`list_len(l)` | number of items | `list_len(list_new(1,2,3))` | `3` |
| <a id="list_get"></a>`list_get(l,i[,default])` | item `i`; negative from the end | `list_get(list_new("a","b"),-1)` | `b` |
| <a id="list_set"></a>`list_set(name,i,v)` | change item `i` | `(x:=list_new(1,2), list_set(x,0,9), x)` | `[9,2]` |
| <a id="list_push"></a>`list_push(name,v,...)` | add at the end | `(x:=list_new(1), list_push(x,2,3), x)` | `[1,2,3]` |
| <a id="list_pop"></a>`list_pop(name)` | remove and return the last | `(x:=list_new(1,2), list_pop(x))` | `2` |
| <a id="list_insert"></a>`list_insert(name,i,v)` | insert before item `i` | `(x:=list_new(1,3), list_insert(x,1,2), x)` | `[1,2,3]` |
| <a id="list_del"></a>`list_del(name,i[,count])` | remove items | `(x:=list_new(1,2,3,4), list_del(x,1,2), x)` | `[1,4]` |
| <a id="list_find"></a>`list_find(l,v[,from])` | index of `v`, or -1 | `list_find(list_new("a","b"),"b")` | `1` |
| <a id="list_concat"></a>`list_concat(a,b)` | one list from two | `list_concat(list_new(1),list_new(2))` | `[1,2]` |
| <a id="list_reverse"></a>`list_reverse(l)` | reversed copy | `list_reverse(list_new(1,2,3))` | `[3,2,1]` |
| <a id="list_slice"></a>`list_slice(l,start[,end[,step]])` | part of a list, `end` not included | `list_slice(list_new(0,1,2,3,4),1,-1)` | `[1,2,3]` |
| <a id="list_sort"></a>`list_sort(l[,how])` | sorted copy; `how`: `num`, `icase`, `desc`, `key=<field>`, `by=<macro>` | `list_sort(list_new(10,9,100),"num desc")` | `[100,10,9]` |
| <a id="list_bsearch"></a>`list_bsearch(l,x[,how])` | index in a sorted list; negative if absent: `-(where it would go)-1` | `list_bsearch(list_new(1,3,5),4,"num")` | `-3` |
| <a id="list_range"></a>`list_range(l,lo,hi[,how])` | items of a sorted list from `lo` to `hi` | `list_range(list_new(1,3,5,7),2,5,"num")` | `[3,5]` |
| <a id="list_block"></a>`list_block(l,x[,how])` | `l` holds `[lo,hi,...]` entries: index of the one containing `x`, or -1 | `list_block(json_decode("[[1,9],[20,29]]"),25)` | `1` |
| <a id="range"></a>`range(a[,b[,step]])` | a list of the numbers from `a` to `b`, both included | `range(1,4)` | `[1,2,3,4]` |

## Maps

Keys are text, case matters, and the order of insertion is kept.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="map_new"></a>`map_new(key,value,...)` | make a map | `map_new("hp",10)` | `{"hp":10}` |
| <a id="map_get"></a>`map_get(m,key[,default])` | value for `key` | `map_get(map_new("hp",10),"mp",0)` | `0` |
| <a id="map_set"></a>`map_set(name,key,value)` | add or change | `(m:=map_new(), map_set(m,"a",1), m)` | `{"a":1}` |
| <a id="map_del"></a>`map_del(name,key)` | remove; 1 if it was there | `(m:=map_new("a",1), map_del(m,"a"))` | `1` |
| <a id="map_has"></a>`map_has(m,key)` | 1 if present | `map_has(map_new("a",1),"a")` | `1` |
| <a id="map_len"></a>`map_len(m)` | number of entries | `map_len(map_new("a",1,"b",2))` | `2` |
| <a id="map_keys"></a>`map_keys(m)` | list of keys | `map_keys(map_new("b",1,"a",2))` | `["b","a"]` |
| <a id="map_values"></a>`map_values(m)` | list of values | `map_values(map_new("b",1,"a",2))` | `[1,2]` |

## Sets

Distinct strings.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="set_new"></a>`set_new(a,...)` | make a set | `set_new("a","a","b")` | `["a","b"]` |
| <a id="set_from"></a>`set_from(list)` | a set from a list | `set_from(list_new("x","x"))` | `["x"]` |
| <a id="set_add"></a>`set_add(name,v,...)` | add; returns how many were new | `(s:=set_new("a"), set_add(s,"a","b"))` | `1` |
| <a id="set_del"></a>`set_del(name,v)` | remove | `(s:=set_new("a","b"), set_del(s,"a"), s)` | `["b"]` |
| <a id="set_has"></a>`set_has(s,v)` | 1 if in the set | `set_has(set_new("a"),"a")` | `1` |
| <a id="set_len"></a>`set_len(s)` | size | `set_len(set_new("a","b"))` | `2` |
| <a id="set_items"></a>`set_items(s)` | as a list | `set_items(set_new("a","b"))` | `["a","b"]` |
| <a id="set_union"></a>`set_union(a,b)` | in either | `set_union(set_new("a"),set_new("b"))` | `["a","b"]` |
| <a id="set_inter"></a>`set_inter(a,b)` | in both | `set_inter(set_new("a","b"),set_new("b","c"))` | `["b"]` |
| <a id="set_diff"></a>`set_diff(a,b)` | in `a` only | `set_diff(set_new("a","b"),set_new("b"))` | `["a"]` |

## Queues and rings

A queue is added to at the back and taken from the front. A ring is a queue with a largest size: it
drops the oldest.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="queue_new"></a>`queue_new(a,...)` | make a queue | `queue_new(1,2)` | `[1,2]` |
| <a id="ring_new"></a>`ring_new(size)` | a queue of at most `size` items | `(r:=ring_new(2), queue_push(r,1,2,3), r)` | `[2,3]` |
| <a id="queue_from"></a>`queue_from(list)` | a queue from a list | `queue_from(list_new(1,2))` | `[1,2]` |
| <a id="queue_push"></a>`queue_push(name,v,...)` | add at the back | `(q:=queue_new(), queue_push(q,"a","b"), q)` | `["a","b"]` |
| <a id="queue_pop"></a>`queue_pop(name)` | take from the front | `(q:=queue_new(1,2), queue_pop(q))` | `1` |
| <a id="queue_push_front"></a>`queue_push_front(name,v)` | add at the front | `(q:=queue_new(1), queue_push_front(q,0), q)` | `[0,1]` |
| <a id="queue_pop_back"></a>`queue_pop_back(name)` | take from the back | `(q:=queue_new(1,2), queue_pop_back(q))` | `2` |
| <a id="queue_peek"></a>`queue_peek(q[,i])` | look without taking | `queue_peek(queue_new("a","b"))` | `a` |
| <a id="queue_len"></a>`queue_len(q)` | size | `queue_len(queue_new(1,2))` | `2` |
| <a id="queue_items"></a>`queue_items(q)` | as a list | `queue_items(queue_new(1,2))` | `[1,2]` |

## Record tables

A table holds maps ("records") found by one key field, with optional indexes on others.

```tf
/def demo = \
    /test t := table_new("name")%; \
    /test table_put(t, map_new("name", "orc", "hp", 12))%; \
    /test table_put(t, map_new("name", "elf", "hp", 30))%; \
    /echo $[table_len(t)] $[table_keys(t)]%; \
    /echo $[table_get(t, "elf")]%; \
    /echo $[table_find(t, "hp", 12)]%; \
    /echo $[table_range(t, "hp", 20, 40, "num")]%; \
    /test table_del(t, "orc")%; \
    /echo $[table_rows(t)]
```

```session
> /demo
2 ["orc","elf"]
{"name":"elf","hp":30}
[{"name":"orc","hp":12}]
[{"name":"elf","hp":30}]
[{"name":"elf","hp":30}]
```

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="table_new"></a>`table_new(key[,indexes])` | make a table keyed by field `key` | `table_len(table_new("id"))` | `0` |
| <a id="table_from"></a>`table_from(key,list)` | a table from a list of maps | `table_len(table_from("id",list_new(map_new("id",1))))` | `1` |
| <a id="table_put"></a>`table_put(name,record)` | insert or replace; 1 if new | `(t:=table_new("id"), table_put(t,map_new("id",1)))` | `1` |
| <a id="table_get"></a>`table_get(t,key)` | the record, or empty | `table_get(table_new("id"),"x")` | (empty) |
| <a id="table_del"></a>`table_del(name,key)` | remove; 1 if it was there | `(t:=table_new("id"), table_del(t,"x"))` | `0` |
| <a id="table_len"></a>`table_len(t)` | number of records |  |  |
| <a id="table_keys"></a>`table_keys(t)` | list of keys |  |  |
| <a id="table_rows"></a>`table_rows(t)` | list of records |  |  |
| <a id="table_find"></a>`table_find(t,field,value)` | records where `field` equals `value` |  |  |
| <a id="table_range"></a>`table_range(t,field,lo,hi[,"num"])` | records with `field` between, in order |  |  |
| <a id="table_index"></a>`table_index(name,field)` | add an index; speeds searches, changes no result |  |  |

## Pattern sets

Many patterns tested at once, each with a name.

```tf
/def demo = \
    /test p := patset_new()%; \
    /test patset_add(p, "greet", "hello*")%; \
    /test patset_add(p, "hp", "HP: ([0-9]+)", "regexp")%; \
    /echo $[patset_match(p, "hello there")]%; \
    /echo $[patset_first(p, "HP: 42")] %{P1}%; \
    /echo $[patset_len(p)] $[patset_del(p, "greet")] $[patset_len(p)]
```

```session
> /demo
["greet"]
hp 42
2 1 1
```

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="patset_new"></a>`patset_new([style])` | make a set; style `glob` (default), `regexp`, `simple`, `substr` | `patset_len(patset_new())` | `0` |
| <a id="patset_add"></a>`patset_add(name,id,pattern[,style])` | add or replace pattern `id` | `(p:=patset_new(), patset_add(p,"a","x*"))` | `1` |
| <a id="patset_del"></a>`patset_del(name,id)` | remove | `(p:=patset_new(), patset_del(p,"a"))` | `0` |
| <a id="patset_len"></a>`patset_len(p)` | number of patterns |  |  |
| <a id="patset_match"></a>`patset_match(p,text)` | list of the ids that match | `(p:=patset_new(), patset_add(p,"a","x*"), patset_match(p,"xy"))` | `["a"]` |
| <a id="patset_first"></a>`patset_first(p,text)` | first id that matches, or empty | `patset_first(patset_new(),"x")` | (empty) |

## JSON and comparing

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="json_encode"></a>`json_encode(v)` | value to JSON text | `json_encode(map_new("a",list_new(1,2)))` | `{"a":[1,2]}` |
| <a id="json_decode"></a>`json_decode(s)` | JSON text to values; `true` 1, `false` 0, `null` empty | `list_len(json_decode("[1,2,3]"))` | `3` |
| <a id="data_eq"></a>`data_eq(a,b)` | 1 if the contents are equal | `data_eq(list_new(1),list_new(1))` | `1` |
| <a id="whatis"></a>`whatis(v)` | kind of a value or, for a bare name, of a variable | `whatis(map_new())` | `map` |

## Further reading

- [prefer containers to numbered variables](../../guides/tips-and-tricks.md#prefer-containers-to-numbered-variables)
