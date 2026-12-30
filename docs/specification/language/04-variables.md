# 04. Variables and scoping

**LVAR-1** Names are `[A-Za-z_][A-Za-z0-9_]*` and case-sensitive. `/set Ab=1`: `[%Ab] [%ab]` =>
`[1] []`. A bad name: `SET: illegal variable name: 1bad` [literal].

**LVAR-2** There is one global table and a chain of local scopes. Macro calls, trigger and hook
bodies, `/eval` and `$(...)` each open a scope. `/if` and `/while` do not.
`/if (1)%; /let z=in%; /endif%; /echo z [%z]` => `z [in]`; `/eval /let q=1%;/echo q [%q]` => `q []`


**LVAR-3** Scope is dynamic: a read searches the current scope, then each caller, then globals.
`outer = /let v=outerlocal%;/inner`, `inner = /echo %v` => `outerlocal`

**LVAR-4** `/set name=value` or `/set name value` always writes the global, even when a local of that
name is visible. With `=`, everything after it is kept, leading and trailing blanks included; in the
space form leading blanks are dropped. The value is a string.
`/set b  hello  world  ` => `[hello  world  ]`
`v` global `g`; `o2 = /let v=loc%;/chg%;/echo %v`, `chg = /set v=new%;/echo %v` => `loc`, `loc`,
and afterwards the global is `new`.

**LVAR-5** `/set name = v` stores `= v` and warns `Warning: '=' following space is part of value.`
[literal]

**LVAR-6** `/set name` prints `% name=value` or `% name not set globally` [literal].
A blank left after the name, as when a substitution gave nothing (`/set v %*` with no arguments),
sets it to the empty string; written blanks at the end of a statement do not count.

**LVAR-7** `/let` creates or changes a local in the current scope. Creating one that hides a global
warns (hook SHADOW) [literal, two spaces after `Warning:`]
`Warning:  Local variable "v" overshadows global variable of same name.`

**LVAR-8** A `/let` at the top level of a file or typed line is gone when that line ends.
`/let tl=1`, then a macro `/echo [%tl]` => `[]`. As `tf`.

**LVAR-9** `/unset name` removes the global only; a visible local is untouched.
`/let c=5%;/unset c%;/echo [%c]` => `[5]`

**LVAR-10** Expression assignment (`:=` `+=` … `++` `--`) updates the nearest existing variable
(innermost scope first); if there is none it creates a global, never a local.
`o3 = /let v=loc3%;/as%;/echo %v`, `as = /test v := "assigned"` => `assigned`, global unchanged;
`/test nv := 4` inside a macro leaves `nv` visible globally.

**LVAR-11** `/let` inside `/eval` is local to the eval. `/let` inside `$(...)` is not: it acts in the
surrounding scope (SUB-15).
`/def t = /eval /let q=1%;/echo [%q]`, `/t` => `[]`

**LVAR-12** Positional parameters and regexp captures belong to scopes, not to variable tables.
Variables named like a selector (`L`, `R`, `PL`, `PR`, `P<digits>`, `L<digits>`) are shadowed by the selector in `%` form. Creating one with `/set` or `/let` warns [literal]: `Warning: "NAME" conflicts with the name of a special substitution, so it will not be accessible with a "%NAME" or "{NAME}" substitution.` `R2`, `P`, `PX` do not warn.

**LVAR-13** `/shift [n]` drops the first n parameters; `%*`, `%#`, `%n` follow and the remaining
spacing is kept. Shifting past the end leaves none and gives status 0.
`/echo %#:%*%;/shift%;/echo %#:%*%;/shift 5%;/echo %#:[%*] [%?]` with `a  b   c` =>
`3:a  b   c`, `2:b   c`, `0:[] [0]`

**LVAR-14** Special variables are predefined globals with a kind: string, integer ≥ 0, integer ≥ 1,
duration, or word list. A rejected value leaves the old one.
`/set borg=2` => `Invalid borg value "2".  Valid values are: off (0), on (1)` [literal];
`/set borg=ON` then `/set borg` => `% borg=on`; `/set ptime=5` => `% ptime=5.0`;
`/set max_recur=-1` => `max_recur must be an integer greater than or equal to 0` [literal]
The list of variables belongs to the core specs.

**LVAR-15** Environment variables appear as global variables; `/setenv` and `/export` mark names that
child processes receive.

**LVAR-16** `/ref local=name` makes `local` a local name for another variable. `name` is found as a
read of `%{name}` there would find it: a local of this or a calling scope, else the global, which need
not exist yet. Reading or writing `local` in any way (`%{local}`, expressions, `++`, `:=`, `/let`)
reads or writes that variable, and whatever watches it hears of the change.
`incr = /ref n=%{1}%; /test ++n`; `/set hits=0`, `/incr hits`, `/echo %hits` => `1`

**LVAR-17** A reference ends with its scope, as a `/let` local does, and is allowed wherever `/let`
is. It never reaches itself: the local being declared is passed over, so `/ref n=n` means the outer
`n`. A reference to a reference reaches the real variable.

**LVAR-18** `/ref` again in the same scope points the local elsewhere, and turns a `/let` local into
a reference. `/let` on a reference in its own scope writes through it. As with any local, `/set` and
`/unset` of the local's name act on the global of that name, not on what is referred to.

**LVAR-19** Each access is checked against the variable reached and the code making it (private,
locked, protected, read-only, lanes, jails), with the rules in force at that time. A reference is not
seen across a change of lane or jail, upwards included.

**LVAR-20** A bad call gives `REF: syntax error: expected local=name` or
`REF: illegal variable name: NAME`. Creating a local that hides a global warns as `/let` does, except
`/ref n=n` of a global. If the variable referred to was a local that is no longer there, it reads
empty and cannot be written.
