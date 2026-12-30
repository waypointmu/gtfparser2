# Security lanes, jails and grants (specification)

IDs `LANE-* JAIL-* GRANT-*`. Which capability each built-in needs: `capabilities.md`.

Three separate questions about any piece of code: its **lane** (how far it is trusted), its **jail** (which world it lives in), its **grants** (which capabilities it holds). By default everyone may do a lot; rules fence off chosen parts.

## 1. Lanes

| ID | Rule | Test |
|---|---|---|
| LANE-01 | Built-in lanes and ranks: `system` 100, `admin` 80, `user` 20, `untrusted` 0. `userland` is an alias of `user`. More lanes may be declared. | `/lane -c userland` = `/lane -c user` |
| LANE-02 | Every macro, trigger, hook, binding, timer, process, stream, event handler and callback records the lane and source of the code that created it and runs with them, also after the file is unloaded. | a trigger created by an untrusted macro cannot `/sh` when it fires |
| LANE-03 | The lane comes from the channel the host used to get the text, never from the text, a file name a script passed, or a variable. A source the host names as unknown is `untrusted`. A host call that names no source (the old `Exec`, `Run`, `Define` style) runs as `user` while system, admin and policy code has made no lane rule or protection, and as `untrusted` once any exists. It is never typed. | no rules: `Exec("/sh x")` runs; after an admin `/deny`: refused |
| LANE-04 | A script cannot raise its own lane. Effective authority is the lowest lane in the running chain of calls (exception LANE-40). | user macro calls an untrusted macro that runs `/sh` -> refused |
| LANE-05 | Data (game text, captures, `%*`, GMCP, names) is never code. It is substituted once and not re-read as script unless code explicitly evaluates it, then at that code's lane. | game line `%;/sh x` matched into `/echo %*` prints literally |

## 2. Declaring lanes

`/lane -r<rank> [-p'<glob>']... [-source=a,b] name`, `/lane -seal`, `/lane`, `/lane -c lane`, `/lane -w name`

| ID | Rule | Test |
|---|---|---|
| LANE-10 | Declarations, `-seal` and `/allow` are accepted only from code whose channel is `builtin`, `policy` or a system or admin file, whatever its lane (`/allow` also needs LANE-44). A user-chosen script can never declare lanes. | user rc runs `/lane -r100 me` -> denied; typed `/allow untrusted send` -> denied |
| LANE-11 | Load order: built-in code, system files, admin files and their rules run first, before any user-chosen library (including a chosen standard library), user file, package or command-line script. No start option, environment variable or developer mode skips or reorders them. | user stdlib override defines `lane`, `def`, `restrict`; admin rules still hold |
| LANE-12 | "Typed" is a flag beside the lane. The host sets it only for a line the person entered at the keyboard, by saying so (`Source.Typed`, or an entry point that means a keyboard line); it is used up by that command. Host text is never typed by default. Pasted, uploaded, menu-built, link, script and injected lines are not typed. | a trigger calling a typed-only command is refused; so is `Exec` of one |
| LANE-13 | In system and admin code, names and relative `/load` paths resolve only to system and admin definitions and directories. | user puts `site.tf` earlier on the path; admin `/load site.tf` still gets the admin one |
| LANE-14 | `/lane -seal` ends declarations for everyone. `/deny`, `/allow`, `/protect`, `/lockset` remain under their own rules. | after seal `/lane -r5 x` -> error |
| LANE-15 | `-p` globs assign a lane to files whose checked real path matches; a glob never bypasses section 3. Several matches: lowest rank wins. | file matching admin and user globs -> user |
| LANE-16 | With no lane rules, system, admin and user behave as an ordinary single-user client; packages, peers, server content and links are still untrusted. | plain engine: typed `/sh` works, from a peer it does not |

## 3. Path ownership checks (file sources)

| ID | Rule | Test |
|---|---|---|
| LANE-20 | A file gets a lane above `user` only if neither it nor any directory up to the root can be written by anyone ranked below that lane. | admin directory mode 0777 -> not run as admin |
| LANE-21 | The check applies to the file actually read; swapping the file between check and read has no effect. | replace after check: old content runs or nothing |
| LANE-22 | A symbolic link gets the lane of its real target, and only if the link's own directory chain also passes. | link in `/etc/app` to a home file -> not admin |
| LANE-23 | A file failing the check for its configured lane is **not run**; a warning names file and reason. It is not silently run lower. A deployment may require start-up to abort instead. | writable admin file -> warning, its commands absent |
| LANE-24 | On systems with access lists an equivalent check applies; where it cannot be made, no admin lane from that location. | |
| LANE-25 | `./.tfrc` in the current directory is `user` only if owned by the user and not writable by others, else `untrusted`. | world-writable -> untrusted |
| LANE-26 | Loading a file never gives it a higher lane than its channel. A lower lane loading a higher file runs it at the caller's lane or is refused. Where the ownership checks of section 3 cannot be made (no file system seam that reports owner and writability), the file runs at the lower of the caller's lane and `user`; `/load` still needs `fs:read` for the path. | user `/load /etc/app/common.rc` -> no admin rights; system code loading without the seam -> file is `user` |

## 4. Sources without a file path

| ID | `-source=` | What it is | Default lane | Typed |
|---|---|---|---|---|
| LANE-30 | builtin | code in the program or signed web bundle | system | no |
| LANE-31 | policy | rules the deployment serves, fetched by the host from its own origin | admin | no |
| LANE-32 | typed | keyboard line | user | yes |
| LANE-33 | paste, upload, editor | text the user chose to run, from elsewhere | user | no |
| LANE-34 | console | devtools console | user | no |
| LANE-35 | menu, launcher, palette | string built by the UI | lane of whoever supplied it (a package's entry: that package) | no |
| LANE-36 | package | installed package script | untrusted; holds its granted capabilities | no |
| LANE-37 | download, link, page, server | fetched text, clicked link, page input, server offer | untrusted (the deployment's own page script: user) | no |
| LANE-38 | peer, remote | paired device, remote-control tool | untrusted with per-role grants | no |
| LANE-39 | restore, import, sync | saved state, imported or synced files | recorded lane, never above user; unaccepted imports untrusted | no |

This table is the one list of source names; the host seam and other notes use the same names.

Test for each row: run `/lane -w` on a macro defined through that source; it shows the lane given.

| ID | Rule | Test |
|---|---|---|
| LANE-39a | World files hold world definitions only; other commands in them are not run with the file's authority. | world file with `/sh x` -> refused |
| LANE-39b | Without a real file system (browser): system = bytes in the signed or same-origin build (paths are only names); admin = `policy` source, never read back from browser storage; user = anything under the home tree. Lanes here protect the user from content, not the deployment from the user; hard limits belong on the relay. | script writes a file under the system path in browser storage -> loads as user |

## 5. Capabilities: /deny and /allow

`/deny lane cap...`, `/allow lane cap...`, `/deny lane -c command...`

Names are the ones Lua and JavaScript packages use; TF adds names only for things packages have no name for.

| ID | Rule | Test |
|---|---|---|
| LANE-41 | Shared names: `send`, `lines`, `input`, `net:<host>`, `fs:read:<dir>`, `fs:write:<dir>`, `notify`, `media`, `process`, `exec:<path>`, `store`, `clipboard:read`, `clipboard:write`, `worlds:read`, `worlds:connect`, `worlds:all`, `session:connect:<host>`, `packages:install`, `call:<pkg>/<name>`, `command:<name>`, `gmcp:<pkg>`, `gmcp:send:<msg>`, `ui:*`, `translate`. TF-only: `define`, `hook`, `bind`, `timer`, `eval`, `script.lua`, `script.js`, `world.define`, `listen`, `remote.control`, `env.read`, `log`, `history`, `var.write:<name>`, `client.control`. | `/deny untrusted net` blocks every connect and fetch |
| LANE-42 | A capability covers every route: command, function, `/quote`, `%|` pipes, Lua, JS, host calls. | `/deny user process`: `/sh`, `/quote !`, `tfopen(..,"p")`, Lua all refused |
| LANE-43 | Scopes and covering follow packages: a path covers below it, `fs:write` covers `fs:read`, `net:*.domain` covers hosts, `gmcp:X` covers `X.*`, a bare name covers its scoped forms. Paths are compared after resolving links and `..`. | allowed `fs:write:~/myapp`: writing `~/myapp/../x` refused |
| LANE-44 | Only a higher-ranked lane makes rules about a lane. `/allow` for one's own lane or higher is refused; `/deny` of one's own lane only restricts and is allowed from any channel. A `user` script or typed line may `/deny untrusted` but not `/allow` it (LANE-10). | user `/allow user process` -> denied |
| LANE-45 | Precedence: a higher-ranked setter beats a lower one. Same rank: the more specific scope wins (a scoped allow is an exception to a broad deny); equal: deny wins. | admin `/deny user fs:write`, `/allow user fs:write:~/myapp` -> only that folder |
| LANE-46 | Authority never exceeds that of any lane in the call chain. | untrusted cannot borrow user's `process` |
| LANE-47 | `/deny lane -c name...` removes one command or function by name (both forms). A product choice, not a security boundary. | `/deny user -c connect` -> `/connect` and `connect` refused |

## 6. Exported commands

| ID | Rule | Test |
|---|---|---|
| LANE-40 | A command its owner declares with `/protect -export name` runs with the owner's authority when called from a lower lane. Never the default. Arguments are data, not re-read as script. `caller_lane()` and `typed()` let it check the caller. A jailed caller can call it only with a `command:<name>` grant. | exported admin macro writes a file for a user lacking `fs:write`; argument `%;/sh` written literally |

## 7. Names: /protect and /lockset

`/protect -l open|hook|lock|private[:lane] [-core] [-lib name] [name...]`. A level restricts lanes below the protector's (with `:lane`, that lane and below).

| ID | Level | A lower lane can | cannot |
|---|---|---|---|
| LANE-50 | open | everything, except LANE-50a | |
| LANE-51 | hook | define its own macro of the name, used by its own lane's code and typed lines; add triggers or hooks that run alongside | change or remove the protected one; make the library's own calls reach its replacement; stop or outrank the library's triggers, hooks, bindings. `/@name` reaches the protected definition |
| LANE-52 | lock | call it | define the name, edit, undefine, purge, disable, rebind its keys, stop or outrank its triggers or hooks |
| LANE-53 | private | nothing | see or call it: it behaves as not defined |
| LANE-50a | With or without rules, code ranked below `user` (`untrusted`) cannot replace, edit or undefine (nor purge) a name owned by a higher lane. The attempt is refused (LANE-70) and the definition stays. | user `/def x=...`; untrusted `/def x=/echo stolen` and `/undef x` -> refused |

| ID | Rule | Test |
|---|---|---|
| LANE-54 | Most specific wins: name, then `-lib`, then `-core`. `-core` = every built-in command and function. `-lib x` covers everything declared part of x, including later additions; a library is identified by its declared name, not its path. | `lock -lib gtflib` plus `open -lib gtflib connect` -> only `connect` redefinable |
| LANE-55 | `/lockset [-tighten] name=value` sets a variable and stops lower lanes changing or unsetting it. `-tighten` lets them move it only toward stricter, only for variables with a defined strictness order. A refused change never takes effect, even briefly. | `/lockset TFLIBDIR=/x`; user `/set TFLIBDIR=y` -> denied, no `VARCHANGE` |
| LANE-56 | Policy the engine or host consults (peer restriction, pairing role, remote enable, relay, package trust, the grant store) is not writable by the lane it restricts, variable or host setting alike. | peer sends `/set peer_restrict=none` -> refused |
| LANE-57 | Private applies to variables too: lower lanes cannot read them. Admin and system code reads its own locked and private variables, never a lower lane's same-named ones. World passwords are readable only by user and above, and by jailed code never. | untrusted `world_info(w,"password")` -> "" with refusal |
| LANE-58 | A library name is reserved by the highest lane that declares it; an earlier lower claim is dropped with a warning. A lower lane's existing definition of a newly protected name is replaced, with a warning. | user tags `-lib gtflib` before admin loads gtflib -> admin's wins |
| LANE-59 | Only the owner of a name, or a higher lane, protects it. | user `/protect -l lock -core` affects only lanes below user |

## 8. Protecting while loading

`/load -lib name -protect hook|lock|private[:lane] file`

| ID | Rule | Test |
|---|---|---|
| LANE-65 | `-lib` tags everything the file defines, including files it loads. | a nested file's macro is covered |
| LANE-66 | Protection applies as each definition is made. Without `:lane` it restricts every lane below the caller's. | a trigger firing mid-load cannot redefine an earlier macro |
| LANE-67 | The option only restricts; it never changes the file's lane and targets only lanes below the caller. | user `-protect lock:admin` -> refused |
| LANE-68 | The same or a higher lane may reload the library; a lower lane is refused. | admin reload works, user reload refused |
| LANE-69 | Works on unchanged files: `/load -lib tf -protect lock:user stdlib.tf`. Prefer `hook` for the standard library because users commonly redefine its commands. | with `hook`, user's `/def world=...` works for the user; library code still calls the original |

## 9. World jails

`/load -jail [-world name] [-grant cap,...] [-expose var,...] file`. A jail is for code the loader does not want to let out of one world, at any lane. Lua and JS packages are already confined this way; TF uses the same model.

| ID | Rule | Test |
|---|---|---|
| JAIL-01 | `-jail` binds everything the file does and creates to one world (`-world`, default the current world; none current: error). Jail and lane are independent; jailing never raises a lane. | admin file loaded jailed cannot use other worlds |
| JAIL-02 | Jailed code holds only the capabilities granted (section 10), further limited by its lane's denials. Without any grant it can compute, use its own variables and macros, and print into its own world. | no grant: `/echo x` works, `/send x` refused |
| JAIL-03 | It sees only its world: its lines (`lines`), sends (`send`), connection state and events (`hook`), its timers (`timer`). Other worlds do not appear in listings or functions. | `/listworlds` shows one world; `is_open("other")` -> 0 |
| JAIL-04 | It cannot leave: `-w` naming another world, `/fg`, `/world`, defining or connecting worlds, and `dc` of others are refused. `-w` empty or naming its own world is allowed. `worlds:*` grants are ignored inside a jail. | `/send -wother x` -> refused |
| JAIL-05 | `/eval`, `eval()`, `/quote`, delayed work and calls into Lua or JS run inside the same jail with the same grants. | jail `/eval /send -wother x` -> refused; Lua called from it cannot reach another world |
| JAIL-06 | Macros, triggers, hooks, bindings and variables of a jail are private: invisible to and not callable by outside code except as shared (JAIL-08), and they never replace outside names. | jail defines `send`; the user's `/send` is unchanged |
| JAIL-07 | Globals are read-only and limited to: its own world's `world_*` (never the password), and names listed with `-expose`. `/set` inside creates or changes a jail variable. | jail `/set borg=off` does not change the user's `%borg` |
| JAIL-08 | Sharing is explicit: `/export name` inside a jail makes that name available to the loader. A command the player can type needs `command:<name>`. | unexported macro typed by player -> no such command |
| JAIL-09 | A jail's triggers never stop, outrank or compete in random choice with triggers outside it; outside selection happens as if the jail were absent. Its gag and substitute affect the line and need `lines`. | jail priority-999 non-`-F` trigger; user's trigger on the same line still runs |
| JAIL-10 | Seeing or rewriting what the player types (input hooks, `SEND` hooks on the player's lines, key bindings, input functions) needs `input`. | without `input`, jail `SEND` hook does not see typed lines |
| JAIL-11 | A jail may make a narrower jail (subset of grants, same world), never a wider one. | nested `-grant process` not held by parent -> refused |
| JAIL-12 | Unloading a jail removes everything it created. Removing the world removes the jail; disconnecting does not. | after unload, no jail timers in `/ps` |
| JAIL-13 | A jail's limits (budgets, send rate 50 per second, disable after 3 breaches in 60 s) follow those of packages. | 100 sends in one second -> excess dropped |

| JAIL-14 | Exception to JAIL-06: jailed code may call macros of libraries loaded outside the jail (the standard library, other `-lib` libraries). Such a macro runs as jail code: the jail's lane, grants, world and variables; it sees no more than the jail does. It is not a way out. | jail without `send` calls a library macro that sends -> refused; with `send` it reaches only the jail's world |
| JAIL-15 | Loading a file into a jail again, for the same world, replaces the earlier jail and everything it created (JAIL-12), unless a higher lane loaded that one. With `-o` it is not run again. | load twice -> its trigger runs once |
| JAIL-16 | Jails are saved state (SEAM-STATE-10), however they were loaded: world, outer jail, grants (with those given later), exposed names, lane, origins, disabled state and recent breaches, and what they made (macros with their shares, variables, timers, processes). A restart that loads the state has them as before; one that loads none (a full restart) does not. A restored grant is checked against the loader again, and the refusals in the engine's own permission store come back; a host's own Gate keeps its answers itself. A jail a package had a part in is not saved. | load by hand, save, load into a new engine -> trigger runs, `-grant` unchanged |
| JAIL-17 | A jail the start files have loaded before the state is (same file, world and outer jail) is not made twice: it is narrowed to what the saved one allowed too, and takes the saved definitions it lacks. If the file has changed since, the new file's definitions stand and only the saved variables are added. | boot loads it with one grant more -> the grant is gone after the restart |

## 10. Grants and the permission store

| ID | Rule | Test |
|---|---|---|
| GRANT-01 | TF, Lua and JS share one permission store, one `/grant` command and one refusal wording. A grant made for a package covers its TF, Lua and JS parts. | grant `send` once; TF and Lua parts can both send |
| GRANT-02 | A grant is keyed by world, script identity (package id and signer, else content hash of the file) and capability. A changed unsigned file must be granted again. | edit the file -> asked again |
| GRANT-03 | `-grant` on `/load` is the loader granting for this load. A loader grants only what it holds itself; a player's typed `-grant` may be remembered, a script's may not widen anything. | untrusted `/load -jail -grant process f` -> process not granted |
| GRANT-04 | A capability used without a grant: if the script declared it (package manifest) and the client can ask, the player is asked once / always / deny for this session / all worlds; otherwise refused. No way to ask means deny. | headless: refused |
| GRANT-05 | A package never holds `process` or access to another world (as Lua and JS packages). A game-pushed world package never gets covering overlays or speech capture. | grant `process` to a package -> refused |
| GRANT-06 | A world package's implicit capabilities for TF equal those of its Lua/JS parts: `store`, `media`, `ui:world`, `send` and line capture in its own world, GMCP receive. | world package sends without a prompt |

## 11. Relation to /restrict

| ID | Rule | Test |
|---|---|---|
| LANE-60 | `/restrict` and host policy stay. Level shell = deny `process`; file = also `fs:read`, `fs:write`, `log`; world = also `world.define` and connecting to addresses not already defined. A request must pass restriction, policy, lane and grants. | lane allows `process`, `/restrict shell` -> refused |

## 12. Refusals and inspection

| ID | Rule | Test |
|---|---|---|
| LANE-70 | A refusal changes nothing, returns 0 (functions: their failure value), is logged with source file and line, and reads `permission denied: <who> needs the "<cap>" permission, which it does not have`; names: `permission denied: <name> is protected by <lane> (<level>)`. | as LANE-42 |
| LANE-71 | `/lane` lists lanes, ranks, sources and skipped files with reasons; `/lane -c lane` its capabilities and the rule setting each; `/lane -w name` owner lane, source, jail, grants, protection, export. Private names are not revealed. | `/lane -w world` |

## 13. Cross-language, delayed work, persistence, resources

| ID | Rule | Test |
|---|---|---|
| LANE-80 | Calls between TF, Lua and JS keep lane, jail and grants in both directions, including definitions made through them. Unknown context is untrusted with no grants. | untrusted TF calls Lua which calls TF `/sh` -> refused |
| LANE-81 | Delayed work (trigger, hook, timer, `/repeat`, `/quote`, process, callback, event) keeps the creator's lane, jail and grants. A grant revoked later applies to it at once. | revoke `send`; an existing repeat stops sending |
| LANE-82 | Low lanes cannot write files a higher channel loads at start, and code without `define` cannot produce an auto-loaded file that would run with more authority (`/save`, `/saveworld`, `fwrite`, logs). | untrusted write to `~/.tfrc` refused |
| LANE-83 | Saved state records lanes, jails and grants; restoring never raises or widens them; a state file cannot claim system or admin unless its own location passes section 3. | edited state claiming admin -> user |
| LANE-84 | Budgets (statements, time, queues, timers, processes, memory) are per lane and per jail; exhausting a low one leaves higher ones running. | untrusted endless timers; admin timers still fire |

## 14. Known limits

Accepted properties of the design. Do not present lanes as stopping these.

| ID | Limit |
|---|---|
| LANE-90 | Game events can drive higher-lane triggers: text and protocol data from a server run the user's or admin's triggers with their authority, with the data chosen by the sender. A trigger must treat captures as data (LANE-05) and not evaluate them. |
| LANE-91 | An exported command runs with its owner's full authority for whoever may call it. It must check its arguments and caller. |
| LANE-92 | `process` is full trust: a shell ignores lanes, file and network rules. Denying `exec:<path>` does not limit `/sh`. |
| LANE-93 | Access lists on macOS are not checked by the path ownership checks of section 3 (an exception to LANE-24). |
