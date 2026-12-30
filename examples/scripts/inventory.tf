; Keep a list of what you pick up.  /load inventory.tf, then /loot
/test bag := list_new()
/def -t"You pick up *." got = /test list_push(bag, {-3})
/def loot = /echo Carrying: $[list_join(bag, ", ")]
