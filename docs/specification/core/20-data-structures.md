# Data structures

IDs `DATA-*`. None of these exists in `tf`.

## Model

| ID | Rule | Test |
|---|---|---|
| DATA-01 | Six kinds: list, map (hash table), set, queue (or ring), table (indexed records), pattern set. They are **values**, like numbers and strings, made only by their constructors: `list_new(a,...)`, `map_new(k,v,...)`, `set_new(a,...)`, `queue_new(a,...)`, `ring_new(size)`, `table_new(key[,indexes])`, `patset_new([style])`. | `list_len(list_new(1,2))` -> 2; `/test list("x")` still lists macros |
| DATA-02 | Value semantics: assignment, argument passing and return give an independent copy (the engine may share storage until a change). There are no references, so there are no cycles and nothing to free. | `a:=list_new(1)`, `b:=a`, `list_push(b,2)` -> `list_len(a)` = 1 |
| DATA-03 | Lifetime and scope are those of the variable holding the value: local, parameter, global, or none (a temporary). `/unset` or leaving the scope frees it. Nothing persists across restarts unless stored (`store_set`, PROP-60). | a `/let` list is gone after the macro returns |
| DATA-04 | Typed values travel only through expressions (`:=`, function arguments, `/return`, `/result`). Text substitution gives the JSON text (DATA-60), and `/set`, `/let` with `=` store that string. A data function given a string fails; convert with `json_decode`. | `/set s=$[list_new(1)]`, `list_len(s)` -> error `not a list`; `list_len(json_decode(s))` -> 1 |
| DATA-05 | A function that changes a container takes the **name** of a variable (`x`, not `%x`), found by the usual scoping. A missing variable is an error, except that `map_set list_push set_add queue_push` create it, scoped as an assignment with `:=` would be. | `/test list_push(n,1)`, `list_len(n)` -> 1 |
| DATA-06 | Truth: non-empty is true. In arithmetic a container is 0. `=~` compares the JSON text; `data_eq(a,b)` compares contents. `whatis(x)` gives the kind name. | `whatis(map_new())` -> `map` |
| DATA-07 | Indexes start at 0; negative counts from the end. Reading outside, or a missing key, gives "" (or the given default); writing outside is an error. | `list_get(list_new("a","b"),-1)` -> `b` |
| DATA-08 | Errors (wrong kind, bad argument, limit) abort the expression with `name: message`, change nothing, and are catchable by `/try`. | |

## Lists

| ID | Rule | Test |
|---|---|---|
| DATA-10 | `list_len(l)`, `list_get(l,i[,def])`, `list_set(n,i,v)`, `list_push(n,v...)`, `list_pop(n)`, `list_insert(n,i,v)`, `list_del(n,i[,count])`, `list_find(l,v[,from])` (index or -1), `list_concat(a,b)`, `list_reverse(l)`, `list_join(l,sep)`, `list_split(s,sep)`. | `list_join(list_split("a,b",","),"+")` -> `a+b` |
| DATA-11 | `list_slice(l,start[,end[,step]])`: elements from start up to but not including end; negative positions from the end; out-of-range clipped; step may be negative, not 0. | `list_slice(list_new(0,1,2,3,4),1,-1)` -> `[1,2,3]`; step -2 from 4 to -6 -> `[4,2,0]` |
| DATA-12 | `list_sort(l[,how])` returns a sorted copy; stable. `how` is a blank-separated set: `num` (numeric; default is by character code), `icase`, `desc`, `key=<field or index>` for lists of maps or lists. Non-numbers under `num` sort after numbers in their original order. | `list_sort(list_new("b","a","C"),"icase")` -> `["a","b","C"]` |
| DATA-13 | Custom order: `list_sort(l,"by=NAME")` calls macro NAME as a function with the two elements; containers arrive as JSON text (DATA-04). It returns negative, 0 or positive. An error, or a non-terminating comparator stopped by budget, leaves no result. An inconsistent comparator gives some permutation of the input, never a crash, loss or duplication. | comparator `/return {2}-{1}` -> numbers descending |
| DATA-14 | `list_bsearch(l,x[,how])` on a list sorted the same way: index of the first equal element, else `-(insert position)-1`. On an unsorted list the result is unspecified but safe. | `list_bsearch(list_new(1,3,5),3,"num")` -> 1; for 4 -> -3 |
| DATA-15 | `list_range(l,lo,hi[,how])` on a sorted list: the slice of elements with `lo <= e <= hi`. | `list_range(list_new(1,3,5,7),2,5,"num")` -> `[3,5]` |
| DATA-16 | Block search: `list_block(l,x[,how])` where each element of `l` is a list starting `lo, hi` (more items allowed), sorted by `lo`, not overlapping: index of the block with `lo <= x <= hi`, else -1. | blocks `[[1,9,"a"],[20,29,"b"]]`, 25 -> 1; 15 -> -1 |

## Maps (hash tables) and sets

| ID | Rule | Test |
|---|---|---|
| DATA-20 | Map keys are strings, case-sensitive; insertion order is kept (replacing a value keeps the position). `map_get(m,k[,def])`, `map_set(n,k,v)`, `map_del(n,k)` (1/0), `map_has(m,k)`, `map_len(m)`, `map_keys(m)`, `map_values(m)`. | set `b` then `a` -> keys `["b","a"]` |
| DATA-21 | Lookup, insert and delete take time that does not grow noticeably with size. | benchmark: 10 vs 100,000 keys |
| DATA-25 | Sets hold distinct strings in insertion order: `set_add(n,v...)` (number added), `set_del(n,v)`, `set_has(s,v)`, `set_len(s)`, `set_items(s)`, `set_union(a,b)`, `set_inter(a,b)`, `set_diff(a,b)`. 1 and "1" are the same element. | `set_len(set_new("a","a","b"))` -> 2 |

## Queues and ring buffers

| ID | Rule | Test |
|---|---|---|
| DATA-30 | `queue_push(n,v...)` adds at the back, `queue_pop(n)` removes and returns the front ("" if empty), `queue_push_front(n,v)`, `queue_pop_back(n)`, `queue_peek(q[,i])`, `queue_len(q)`, `queue_items(q)`. All ends are constant time. | push 1,2; pop -> 1 |
| DATA-31 | `ring_new(size)` is a queue holding at most `size` (1 or more); pushing when full drops from the other end. `queue_*` work on it. | size 2, push 1,2,3 -> `[2,3]` |

## Record tables

| ID | Rule | Test |
|---|---|---|
| DATA-40 | A record is a map. `table_new(keyfield[,list_of_index_fields])`. `table_put(n,rec)` inserts or replaces by the key field: 1 new, 0 replaced; a record without the key field is an error. `table_get(t,key)` gives the record or "". `table_del(n,key)` 1/0. `table_len(t)`, `table_keys(t)`, `table_rows(t)`. | put `{id:"a",hp:1}` twice -> len 1 |
| DATA-41 | `table_find(t,field,value)` returns the matching records in insertion order (text equality, case-sensitive). `table_range(t,field,lo,hi[,"num"])` returns those in range, ordered by the field then insertion. Records without the field never match. | find `hp`,1 -> both records with hp 1 |
| DATA-42 | An index changes speed only, never results. `table_index(n,field)` adds one later. | same query before and after -> same result |

## Pattern sets

| ID | Rule | Test |
|---|---|---|
| DATA-50 | `patset_add(n,id,pattern[,style])` adds or replaces pattern `id`; style is one of `simple glob regexp substr` (default: the set's, else glob). A bad pattern warns as `=/` does and returns 0. `patset_del(n,id)`, `patset_len(p)`. | add `[ab` glob -> 0 |
| DATA-51 | `patset_match(p,text)` returns the list of ids whose pattern matches, in the order added. Each result is exactly what testing that pattern alone would give, including its case rules. It does not set captures. | ids `x`:`a*`, `y`:`*z` on `abz` -> `["x","y"]` |
| DATA-52 | `patset_first(p,text)` returns the first matching id or ""; if that pattern is a regexp it sets `%P0..` as `regmatch` does. | |
| DATA-53 | For sets of mostly literal or prefix patterns, the time to match a line must grow much more slowly than the number of patterns. | benchmark: 10 vs 5,000 patterns |

## Iteration

| ID | Rule | Test |
|---|---|---|
| DATA-55 | `/foreach name[,value] in expr` ... `/done` (a block only when its `/done` is present) takes a copy of the value when it starts: changing the variable inside the loop never affects the iteration. Lists, sets, queues give elements; maps key and value; tables key and record. | push into the looped list -> loop runs the original count |

## JSON

| ID | Rule | Test |
|---|---|---|
| DATA-60 | `json_encode(v)` (also the text form): list, set, queue, ring -> array; map -> object in insertion order; table -> array of its records; pattern set -> array of `[id,style,pattern]`. Integers and decimals stay numbers; strings are escaped; invalid UTF-8 becomes U+FFFD. Compact, no blanks. | `strcat(map_new("a",1))` -> `{"a":1}` |
| DATA-61 | `json_decode(s)` gives lists, maps, numbers, strings; `true` -> 1, `false` -> 0, `null` -> "". Set, queue, table and pattern-set identity is not preserved; rebuild with the constructors (`set_from(list)`, `queue_from(list)`, `table_from(key,list)`). Bad input aborts `json_decode: ...`. | decode `[true,null]` -> `[1,""]` |

## Passing to Lua and JavaScript

| ID | Rule | Test |
|---|---|---|
| DATA-70 | Values cross as copies through the JSON mapping (`interop.md`) and arrive as native tables, arrays or objects. Returned objects become maps (key order as given by the sender, unspecified from Lua), arrays lists. Functions and cyclic structures are an error. In JavaScript, integers beyond 2^53 arrive as strings. | export echoing its argument returns equal data |

## Lanes, jails and limits

| ID | Rule | Test |
|---|---|---|
| DATA-80 | A container needs no capability. The variable holding it follows the usual rules: `/lockset`, private (LANE-57), and `var.write` for another's global (CAP-60). A mutator is a write: refused means unchanged. | untrusted `list_push` on a user global -> refused |
| DATA-81 | In a jail, containers are jail variables. Exposed outside values (JAIL-07) are read-only copies. Comparators and iteration run at the caller's lane, jail and grants. | jail changes its copy; the user's is unchanged |
| DATA-82 | Limits per value: 16 MiB as JSON, 1,000,000 elements, depth 64. Memory counts against the lane or jail budget (LANE-84). Exceeding aborts the operation and leaves the old value. The host may lower them. | depth 65 -> error |
