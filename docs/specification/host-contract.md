# Host contract: every seam in one place

IDs `SEAM-APP-*`. Contexts and streams: `core/31-context-scopes.md`. The code is `engine/seams.go`.
A step-by-step version is the [integration guide](../guides/integration.md).

## 1. Minimal working app

The compiled and tested form is `Example_minimalApp` in `engine/example_test.go`.

```go
type app struct{ conns map[string]net.Conn }

func (a *app) Output(o engine.Output) { fmt.Printf("[%s %s] %s\n", o.Context.Name, o.Kind, o.Text) }
func (a *app) Send(c engine.Context, line string) error {
	conn := a.conns[c.Name]
	if conn == nil {
		return engine.ErrNotConnected
	}
	_, err := fmt.Fprintf(conn, "%s\r\n", line)
	return err
}

a := &app{conns: map[string]net.Conn{}}
e, err := engine.Open(engine.Seams{Display: a, Network: a}) // everything else has a default
if err != nil { ... }                                       // only if a required seam is nil

e.DefineWorld(engine.WorldDef{Name: "A", Host: "h", Port: "23"})
e.SetFront("A")
e.Connected("A")                                          // runs CONNECT in A
e.ProcessLine(engine.Line{World: "A", Text: "You wave."}) // triggers, in A
e.TypeIn(engine.World("A"), "look")                       // typed in A's view
e.TypeIn(engine.System, "/echo hello from Home")
// host loop: wait until e.NextDue(), then e.RunDue()
fmt.Print(e.Wiring())                                     // what is still unwired
```

## 2. The checklist

Do them in this order. "Default" is what the engine does if you skip the step.

| # | Seam (`Seams` field) | Need | You implement | Default | If absent, scripts see |
|---|---|---|---|---|---|
| 1 | `Display` | **required** | `Output(Output)` | none | `Open` fails |
| 2 | `Network` | **required** | `Send(Context, string) error` | none | `Open` fails |
| 3 | input calls | **obligation** | call `TypeIn`, `ProcessLine`, `ProcessPrompt` | - | nothing runs; `Wiring` says `never called` |
| 4 | front and lifecycle calls | **obligation** | call `SetFront`, `Connected`, `Disconnected`, `WorldRenamed`, `WorldRemoved` | front = none | `fg_world()` empty, `CONNECT` hooks never run |
| 5 | clock and timers | **obligation** | wait for `NextDue`, call `RunDue` (or `Submit`/`Pump`) | system clock | `/repeat` never fires; `Wiring` reports overdue work |
| 6 | `Views` | optional | `Focus(Context) error` | engine just records the front | `/fg` changes `fg_world()` but the screen does not move; reported |
| 7 | `Worlds` | optional | `WorldStore`: has, type, list, add, remove, rename | built-in in-memory table | full behaviour, not persisted |
| 8 | `Connections` | optional | `Connect`, `Disconnect`; also `SocketHost`, `RawSender`, `ControlHost` | sockets derived from step 4 calls | `/connect`, `/dc`, `/send -n`: not supported |
| 9 | `Files`, `Locations` | optional | `vfs.FS` (section 2a); `Locations` for library dirs, start files, `~` | the disk (`vfs.Disk`); no library dirs, no start files | - |
| 10 | `Permissions` | optional | a `*perm.Policy` | built-in lanes, no rules, no gate | jailed and packaged code is refused what needs a grant |
| 11 | `Shell` | optional | `Shell(Context, command, dir, env)` | **absent, never a real shell** | `/sh`, `/quote !`: not supported |
| 12 | `Operations` | optional | `Operator`: `StartOp`, `CancelOp` | absent | `op_http`, `capture` fail with reason `error` |
| 13 | `Terminal` | optional | any of `Screen`, `Pager`, `InputHost`, `DokeyHost`, `Keyboard`, `KeyIdler`, `Beller`, `LimitHost`, `StatusDrawer` | 80x24, not a terminal | state-changing calls: not supported; queries: documented default |
| 14 | `History` | optional | `HistorySupplier` and/or `HistoryReceiver` | engine keeps buffers | - |
| 15 | `Logs` | optional | `LogHost`, to write logs the app's own way | the engine writes each line through `Files` | - |
| 16 | `Client` | optional | `ClientHost`: named app actions (`quit`, `suspend`, `edit`, `help`, `localecho`) | absent | the command: not supported |
| 17 | languages | optional | `RegisterRuntime` for Lua, JavaScript, after `Open` | none | `/loadlua`: no interpreter |
| 18 | extensions | optional | `RegisterCommand`, `RegisterFunction`, `Listen`, `Emit` | none | - |
| 19 | `Debugger` | optional | `Debugging() (Viewer, DebugHooks)`, or `AttachDebugger` later (`core/debugging.md`) | none attached | nothing: script cannot reach it |
| 20 | `Identity` | optional | `Identity() Identity`, asked by `Open`; `SetIdentity` after. A `version` command of the app's own replaces the output | the library names itself | `/version`, `/ver`, `%version` (ENH-18) |
| 21 | `Platform` | optional | `Platform() Platform`, asked by `Open`; `SetPlatform` after | platform variables unset | `%gtf_platform`, `%gtf_os` and the rest empty; a keyboard is assumed (SEAM-APP-72) |
| 22 | `Storage` | optional | `Get`, `Set`, `Delete`, `Keys`, `Size`: JSON text by module and world | in memory, lost on exit | - |
| 23 | typed-line reads | **calls** | `TypeIn` gives the line by itself; `Reading()` says a script waits, `EndRead` at end of input, `CancelReads` | - | `tfread()` of the keyboard waits for the next typed line |
| 23b | `Translator`, `Mail` | optional | `Translate`/`CancelTranslation`; `WatchMail(files, every)` | absent | `op_translate` fails; mail: not supported |
| 24 | bundles | calls, optional | `MountBundle` then `LoadFile` of the entry, for a `.gtfx` the app ships (`MountVouchedBundle`: see below) | `/load x.gtfx` from `Files` | - |

Two interfaces are required. Steps 3-5 are calls you make, which `Wiring` and the test kit check.

`MountBundle` compiles the macro bodies of a compiled bundle from their text. `MountVouchedBundle` runs the
stored code on trust, and is the only way a stripped bundle loads: use it only for bytes that no user and no
script can write, with a source above the user lane (`core/32-compiled-bundles.md`, CB-11).

## 2a. Files and locations

Every file a script can name goes through `Seams.Files`: `/load`, `/require`, bundles, `/save`, world files,
`tfopen()`, `/quote '`, `file_lines()`, `file_write()`, `fwrite()`, `dir_list()`, `/lcd`, logs and the start files.
Package `vfs` has the interface and the pieces; `engine/vfs_test.go` proves a memory-only host touches no disk.

```go
type FS interface { // vfs.FS
	Getwd() (string, error)
	Resolve(path string) (string, error) // rewrite a name; idempotent
	Stat(path string) (vfs.Info, error)  // no link following; Dir, Link, Writers
	ReadFile(path string) ([]byte, error)
	OpenWrite(path string, appendTo bool) (io.WriteCloser, error)
	ReadDir(path string) ([]string, error) // directory names end "/"
}
```

- **Replace it** with `vfs.NewMem(files)` or your own type: no disk is used.
- **Middleware** embeds `vfs.FS` and overrides what differs; ready made: `vfs.Redirect`, `vfs.Hook` (log, deny),
  `vfs.ReadOnly`, `vfs.NewCache` (read-through), `vfs.Overlay(upper, lower)`. They stack:

```go
files := vfs.Hook(
	vfs.Redirect(
		vfs.Overlay(vfs.NewMem(nil), vfs.ReadOnly(vfs.Disk{})),
		"/app", "/srv/app"),
	func(op vfs.Op, path string) error { log.Println(op, path); return nil })
e, err := engine.Open(engine.Seams{Display: a, Network: a, Files: files})
```

- **SEAM-APP-60** Order: `~` expanded, made absolute, `Resolve`, permission check, operation. Move files in
  `Resolve`: rules and lanes then see where the name leads. A wrapper that opens another file inside `ReadFile` or
  `OpenWrite` is trusted code that the rules do not see. `Hook` sees names, not link targets; `/deny` follows links.
- **SEAM-APP-61** With a `vfs.FS` other than the plain disk, the engine sets `perm.Policy.FS` to it (`vfs.Perm`),
  replacing what was there: lane ownership checks read `Writers` from the same stack. Unknown is 0; `Mem` files are
  user-owned until `Own` says otherwise. One policy per engine.
- **SEAM-APP-62** A narrower `FS` (only `ReadFile`, plus `WriteFS`, `ListFS`, `DirFS`) still works, but loaded
  files run no higher than user and names are passed as written. Give it `Getwd() (string, error)` or
  `Locations.WorkDir` so that one file has one identity.
- **SEAM-APP-63** A custom `Logs` seam receives resolved names and writes them itself.

**Locations** (`engine.Locations`; `Seams.Locations`, `WithLocations`, `SetLocations` at any time):

| Field | Meaning | `TerminalLocations()` |
|---|---|---|
| `Home` | `~` while the variable `HOME` is unset; a script's `HOME` never moves the paths below | the user's |
| `WorkDir` | relative names; `""` = `Getwd` | `""` |
| `LibDirs` | searched in order for relative `/load`, `/require`: an earlier one hides a later one, file by file | `~/.local/share/gtfparser2/lib`, `/usr/local/share/gtfparser2/lib`, `/usr/share/gtfparser2/lib` |
| `InstalledLibDir` | `%TFLIBDIR` (else the first `LibDirs`); follows `SetLocations` unless a script set it | `/usr/local/share/gtfparser2/lib` |
| `SystemFiles`, `AdminFiles` | every one that exists, in that lane, if ownership passes | none; none |
| `UserFiles` | the first that exists; `./` ones are untrusted unless only the user can write them | `~/.tfrc`, `~/tfrc`, `./.tfrc`, `./tfrc` (tf's order) |

Nothing is loaded until `LoadStartFiles(libraries...)`: system, administrator, libraries, user. The environment is
never read for paths (`ImportEnvironment` is the host's call). `TFHELP` is an ordinary variable; `/help` is `Client`.

## 2b. Attributes, and running code for a world

- **SEAM-APP-64** `Output.Attrs` is for the whole line; `Output.Spans` (and `HistorySpan`, `LineResult.Spans`)
  are for parts of `Text`, in order and not overlapping: what `/def -P` added, `@{...}` markup, and the
  `Line.Spans` the application gave. History and `/recall` keep them.
- **SEAM-APP-65** Package `attr` reads and merges attribute strings (`Parse`, `Merge`), overlays spans (`Add`),
  cuts a line into styled runs (`Runs`) and converts to and from ANSI (`ToANSI`, `FromANSI`).
- **SEAM-APP-66** `ExecIn(world, line, src)` runs a line to its end with `world` as the current one;
  `EvalIn(world, expr, src)` evaluates an expression there. Neither counts as typing: no input history, no
  typed authority, no answer to a waiting read, no change of front. An unknown world is `ErrNoWorld`.

## 2c. The application's own output, and engine state as data

- **SEAM-APP-67** `Echo(Line)` and `Warn(world, text)` go through `Display`, history, `/log` and, for `Echo`
  called from a command inside `$(...)`, the capture.
- **SEAM-APP-68** `Definition`, `DefinitionByNumber`, `Definitions`, `KeyBindings`, `Undefine(n)` give macros
  as data. `StatusRow(row, width, value)` draws a status row (width in screen columns, SEAM-APP-70).
- **SEAM-APP-69** `Sockets()` lists connections with state, host, port, address and login flag; an application
  without a `SocketHost` reports the last three with `SetSocket`. `DefineWorld` refuses with `ErrWorldName`
  or `ErrWorldAddress`. A redefinition, by a script or by `DefineWorld` or `PutWorld`, changes only the fields
  given (WORLD-03): the engine merges it with the record `WorldList` has and passes the host's `AddWorld` the
  whole result. To clear a field, change the host's own record. `SetFeature` and `SetLocalEcho` tell the engine what the application can do and does.

- **SEAM-APP-72** `Platform.NoKeyboard` says there is no keyboard to press keys on. The zero value means there
  is one. Scripts read `%gtf_keyboard` (`1` or `0`; unset before any `SetPlatform`, which
  counts as `1`). Say what the device has, not what it is: a phone or tablet with a hardware keyboard has one.
  Set it before the library loads (`PlatformHost`, or `WithPlatform`); without a keyboard the library binds no
  keys, while `/key_*`, `/dokey_*`, `/kb_*`, `/keyboard` and `/complete` stay callable. When a keyboard is
  attached, call `SetPlatform` with `NoKeyboard` false, from where the app calls the engine. The engine raises
  `KEYBOARD attached`, and the library's hook binds everything it left out, once (`/gtf_bind_keys`); keys a
  person bound meanwhile stay theirs. Detaching raises `KEYBOARD detached` and unbinds nothing. Each
  `SetPlatform` replaces the whole `Platform`, so keep the other fields filled.

  With no `Keyboard` seam under `Open`, the library asks for no key codes, so loading it says nothing; its
  table of sequences is still bound. A script's own `keycode()` reports the absent seam.

- **SEAM-APP-77** What each application declares, before the library loads:

  | application | `NoKeyboard` | `OwnEditor` | default keys |
  |---|---|---|---|
  | terminal, the engine editing the line | false | false | all |
  | GUI, web or mobile with a keyboard, editing its own line | false | true | function and paging keys, scrollback, world switching |
  | phone or tablet without a keyboard | true | true | none, until a keyboard is attached |
  | headless | true | either | none |

  `Platform.OwnEditor` says the application edits its own input line. The zero value is that the engine does.
  Scripts read `%gtf_own_editor`. The library then binds no key that moves the cursor,
  edits, recalls input history or completes. What the person binds themselves always applies, and
  `/dokey_*` and `/kb_*` are callable everywhere. `/defaultkeys on|off|auto` overrides from a person's file.
  The keys are listed in `docs/keys.md`. Offer every key sequence to `PressKey`: besides the bindings it runs the
  `key_<name>` macro of a named key that has none (SKY-07), which `KeyBindings` lists.

- **SEAM-APP-78** `/connect -r [relay]` (`/rconnect`): implement `RelayConnector` (`ConnectRelay(relay, ConnectRequest)`)
  on the host, or on `Connections` under `Open`. `relay` is "" when none was named. Without it, or returning
  `ErrNoRelay`, the person is told relays are not supported.

- **SEAM-APP-73** A line the app hides or rewrites must be amended before it is recorded, in the `after` filter
  of `SetLineFilters` (or `Line.Amend`): history, `/recall`, the logs and a `HistoryReceiver` get what it
  leaves. Hidden for privacy: set `NoHistory` and `NoLog` (`Gag` alone keeps it for `/recall -ag`). Rewritten:
  set `Text`; the line's `Styled` form and old spans are then dropped. `Added` (from `echo_under()`) is not
  recorded with `NoHistory`; otherwise clear entries that repeat hidden text. A line cannot be amended after
  `ProcessLine` has returned, and copies a trigger made itself (`/recordline`, `/echo`) are the script's own.
- **SEAM-APP-74** `LiftRestriction(origin, level)` lowers the level `/restrict` or `RestrictOrigin` raised on
  one origin's code, everything it created included; `Policy().OriginLevel(origin)` reads it. No script can
  reach it; call it only on the owner's action. The level for everyone is never lowered.
- **SEAM-APP-75** `Socket.Label` (or `SocketStatus.Label` with `SetSocket`) is the name `/listsockets` shows,
  as `w (2)` for the session `w#2`. Scripts, patterns and `/listsockets -s` keep `World`.
- **SEAM-APP-76** `SetWorldNameMessage(func(name) string)` words the refusal of a world name from a script;
  `DefineWorld` returns an error for which `errors.Is(err, ErrWorldName)` holds.

## 2d. Text width

- **SEAM-APP-70** Screen layout counts columns, not characters: East Asian wide characters and emoji take two,
  combining marks none (package `width`). This covers `pad()`, `strwidth()`, status rows, `/listworlds`,
  `/listsockets`, `/ps` and editing the input line (a character is a whole cluster). `SetWidth` replaces the
  measure with the screen's own. `strlen()`, `substr()` and `ascii()` still count characters, as tf.
- **SEAM-APP-71** The engine works in UTF-8. Converting GBK, Big5 and the like is the application's job.

## 2e. Translation

The engine translates nothing and has no translation code of its own; these are the parts one would need.

- **SEAM-APP-90** `Translator` is optional: `Translate(TranslateRequest{ID, Text, From, To, Direction, World,
  Timeout})` must not block; the application answers with `CompleteTranslation(id, text, err)`, at once or
  later. `CancelTranslation(id)` follows a cancelled or timed-out request. Scripts use
  `op_translate(text, to[, from[, "in"|"out"]])` with `/await` or `/async` (result map: `ok`, `reason`,
  `result`) and ask `translate_available()`. Without a `Translator` the operation fails with the result
  `not available`. Capability: `translate`.
- **SEAM-APP-91** Incoming: in a trigger, `line_ref()` numbers the line and `echo_under(ref, text[, attrs])`
  puts text under it, also after `/await`. No trigger or hook sees that text, and the original and what
  matched it are unchanged. `ref` 0 is the line being processed. `LineResult.Ref`/`Added` and
  `Output.Ref`/`Under` carry it; an application that cannot insert under an earlier line appends.
- **SEAM-APP-92** Outgoing: a counted `SEND` hook holds a typed line. A hook cannot `/await`, so it uses
  `/async` and the callback sends: `/def -hSEND out = /async sender op_translate({*}, "zh", "en", "out")`,
  `/def sender = /if ({1}) /test send(map_get(event_data(), "result"))%; /endif`. `send()` without the `h`
  flag does not run the hook again. Answers may arrive out of order; `/async -o` keeps
  them in order: callbacks of the same macro and world run in the order their operations were started,
  one that was cancelled being passed over.
- **SEAM-APP-93** While input is secret (`SetSecretInput(true)` or local echo off), a typed line goes to the
  server only: no `SEND` hook, no input history, no task label, not quoted in warnings. `op_translate` is
  refused for any text.

## 2f. What an application declares

The engine names no application. Whatever is an application's own, it says:

- **SEAM-APP-80** Start files: the engine knows no configuration file of an application's. Name the person's
  startup files in `Locations.UserFiles`, and administrator or system files in `AdminFiles` and `SystemFiles`
  (all empty unless set; `TerminalLocations()` gives tf's `UserFiles` and no others). A list replaces the one
  before it, so keep tf's names in it if `~/.tfrc` is to be read too. Then `LoadStartFiles`.
- **SEAM-APP-81** The platform: `WithPlatform`/`SetPlatform`, read by scripts as `%gtf_platform`, `%gtf_os`,
  `%gtf_terminal`, `%gtf_capabilities`, `%gtf_dialogs`, `%gtf_has_charset_menu`, `%gtf_clipboard`,
  `%gtf_reader`, `%gtf_keyboard`, `%gtf_own_editor`; all read-only.
- **SEAM-APP-82** End of start-up: `EnableHookEvents("GTF_BOOT_DONE")` before anything hooks it, and raise it
  once (`FireHook`, or `/trigger -hGTF_BOOT_DONE`).
- **SEAM-APP-83** `typed()` needs `Source.Typed` (or `Type`) on lines the person typed, and on no others.
- **SEAM-APP-84** Earlier names are a library's business, not the engine's. `var_alias(old, name)` makes `old`
  another name of the variable `name`: one value, set, unset and read-only alike, and `VARCHANGE` is raised for
  both. A value `old` has moves over if `name` has none and is not one of the read-only ones. `hook_alias(old, event)` makes `old` another name of a
  hook event in `/def -h`, `/trigger -h`, `/purge -h` and `FireHook`; enabling stays by the event's own name.
  Both are refused to a jail and to lanes below user, and for a name in use otherwise. A library calls them as
  it loads, before anything uses the old name.

## 3. Core types

```go
type ContextKind uint8 // KindSystem, KindWorld
type Context struct {
	Kind ContextKind
	Name string // world name now; "" for system
	ID   uint32 // stable across rename; 0 in values the app builds
}
var System Context
func World(name string) Context

type Kind uint8 // Out, Error, Alert, Notice, WorldLine, Prompt, Sent, TypedLine, Trace, Debug
type Output struct {
	Context  Context
	Kind     Kind
	Text     string
	Attrs    string        // as /def -a writes them
	Spans    []HistorySpan // attributes of parts
	Styled   any           // the app's own form, returned unchanged (recall)
	Event    string        // Notice: the event name
	Gag      bool
	Recalled bool
}
type Display interface{ Output(Output) }
type Network interface{ Send(Context, string) error } // Context.Kind is always KindWorld
```

`Sent` and `TypedLine` come with `%secho` and `%kecho`, `Debug` with `%mecho`, `Alert` when a limit turns
something off. An `Error` or `Alert` carries the script file and line it arose at, and a `WorldLine` the
`NoLog`, `NoHistory`, `NoActivity` and `Bell` its triggers asked for. `Debugger.Producer` says what is
running, asked from inside `Output` or `Send`.

**Mail** (optional seam `Mail`, field `Seams.Mail`). Looking for mail is the application's work; the engine
opens no mailbox. `WatchMail(files, every)` tells it what scripts want watched (`%TFMAILPATH`, else `%MAIL`,
every `%maildelay`; no files or 0: stop) whenever one of those changes. It answers with
`Engine.ReportMail(files)`, the mailboxes that hold new mail now: `%nmail` and `nmail()` are their number, and
each one not in the last report raises `MAIL` and shows its notice. Without the seam, the first script that
sets `MAIL`, `TFMAILPATH` or `maildelay`, or calls `nmail()` outside a status field, is told
`% Mail checking is not supported on this platform.`; nothing is said at start-up. The fake is
`engine/nullhost`; the test kit checks it as SEAM-APP-54 (`Subject.Mail`), and as SEAM-APP-47 when absent.

- **SEAM-APP-01** All output reaches the app through `Output`: script output, diagnostics, engine notices,
  hook messages, received lines after triggers, recalled lines, script log lines (`Trace`). There is no
  second path.
- **SEAM-APP-02** Every `Output` has a context and a kind. System items are what the app shows in "Home".
- **SEAM-APP-03** A world's errors have that world's context. An app that wants them in Home as well
  mirrors items with `Kind == Error && Context.Kind == KindWorld`.
- **SEAM-APP-04** `Send` is called only with a world context. The engine never passes an empty name.

## 4. One entry point, and what is wired

```go
type Seams struct {
	Display Display   // required
	Network Network   // required
	Views Views; Worlds WorldStore; Connections Connections; Files FS
	Permissions *perm.Policy; Shell Shell; Operations Operator
	Terminal any; History any; Logs LogHost; Client ClientHost
	Platform PlatformHost; Storage Storage; Identity IdentityHost
}
func Open(Seams, ...Option) (*Engine, error)
func SeamsOf(app any) Seams // fills each field app implements

type SeamStatus struct {
	Name     string // "network", "terminal.input-line"
	Required bool
	State    string // "connected", "default", "absent"
	Affects  string // commands and functions
	Note     string // "never called: Connected", "3 timers overdue: call RunDue"
}
func (e *Engine) Wiring() Wiring // []SeamStatus; String() prints the list
```

`New(Host)` still works as before; its `Wiring` is empty and it gives no warnings for absent parts.

Script side: `identity`, `platform`, `storage` and `bundles` are listed too; `input` notes scripts that wait for a typed
line. Removing a world ends the reads of that world.

`/seams` lists the same table and returns the number of entries; `seam(name)` returns
`connected`, `default`, `absent`, or empty for an unknown name. A user macro named `seam` wins. A jail sees
only names and states. `/features` does not answer from this table.

- **SEAM-APP-10** A nil field means default or absent, never a panic. A field may implement part of a group
  only through the group's documented sub-interfaces, and `Wiring` lists each part separately.
- **SEAM-APP-11** `Wiring` also reports what it observes: front never set; no line processed; a line from a
  world with no `Connected` call; timers more than 2 s overdue; operations still not completed when the
  engine gave up on them at their time limit.
- **SEAM-APP-12** Seams are fixed at `Open`; languages and extensions are added after.

## 5. No silent no-ops

- **SEAM-APP-20** A command or function that *does* something and needs an absent seam writes
  `<name>: not supported by this client` to err of the run context and returns 0.
- **SEAM-APP-21** A pure query with an absent seam returns its documented default without a warning
  (`columns()` 80, `lines()` 24, `isatty()` 0, `kbpoint()` 0); `seam()` tells them apart.
- **SEAM-APP-22** A failing seam (returned error) is reported the same way with the error's text.

These rules apply to engines made by `Open`. Under `New(Host)`, and in `lang` alone, `/limit`, `/dokey`,
bell, `keycode()` and raw send keep `tf`'s silence or fallback.

## 6. Threading, reentrancy, call order

- **SEAM-APP-30** One goroutine owns an engine and makes every call; `Interrupt` alone is safe elsewhere.
  The engine starts no goroutines.
- **SEAM-APP-31** Seams are called on that goroutine, synchronously, before the engine call that caused
  them returns. They must not block; long work goes through `Operations` and returns with `CompleteOp`.
- **SEAM-APP-32** A seam may call back into the engine. A nested call that runs script names its context;
  unnamed is system. It never picks up the context of the run that is calling the seam.
- **SEAM-APP-33** `Output` and `Send` are called in the order the script produced them.
- **SEAM-APP-34** Order for a world: define -> `Connected` -> `ProcessLine`/`ProcessPrompt` ->
  `Disconnected` -> (`WorldRenamed`) -> `WorldRemoved`. A line for a world the app never introduced is
  processed in that world and reported once in system.
- **SEAM-APP-35** Boot order: `Open` -> define worlds -> load start files (`LoadFile`, system context) ->
  `SetFront` -> connect. Messages of boot are system items.
- **SEAM-APP-36** `Disconnected` runs the `DISCONNECT` hook in the world, then ends captures and `-d`
  waits. `WorldRenamed` and `WorldRemoved` have the effects of CTX-36. The `/renameworld` and `/unworld`
  commands call the `Worlds` seam; the app must not report those back a second time (it may, harmlessly).

## 7. Reference hosts and test kit

| Package | What it is |
|---|---|
| `engine/nullhost` | implements every seam, records each call with its context; for tests and as a template |
| `engine/refhost` | a small complete terminal host: TCP worlds, one screen, timers; no shell unless given one; no TLS |
| `engine/hosttest` | a test kit an app runs against its own wiring |

```go
func TestMyWiring(t *testing.T) {
	hosttest.Run(t, func(t *testing.T) hosttest.Subject {
		app := newTestApp(t) // the app's real adapters over fake sockets and views
		return hosttest.Subject{
			Engine:   app.Engine,
			Connect:  app.FakeConnect,  // (world): define, connect to a fake server, call Connected
			Received: app.FakeReceived, // (world) -> lines the fake server has had
			View:     app.ViewText,     // (context) -> text the user would see there
			Step:     app.LoopOnce,     // the app's own loop, so timers are really driven
			Front:    app.ShownView,    // optional
			Rename:   app.RenameWorld,  // optional, as the app's UI does it
			Remove:   app.RemoveWorld,  // optional
		}
	})
}
```

The kit drives two worlds, A and B, and Home.

| ID | Check |
|---|---|
| SEAM-APP-40 | a line from B fires a trigger whose reply reaches B's server while A is in front |
| SEAM-APP-41 | that trigger's `/echo` and a forced error appear in B's view only; a typed `/echo` in Home |
| SEAM-APP-42 | text typed in A's view goes to A, in B's to B; bare text typed in Home is sent nowhere and says so |
| SEAM-APP-43 | `/repeat -1 -wB` and `/repeat -S -wB` reach B through the app's loop |
| SEAM-APP-44 | `/fg B` moves the app's view; a following bare line goes to B |
| SEAM-APP-45 | `CONNECT` and `DISCONNECT` hooks run in the right world |
| SEAM-APP-46 | rename and removal through the app's UI carry or end macros |
| SEAM-APP-47 | each absent seam of those with a harmless probe warns |
| SEAM-APP-48 | a command that calls back into the engine does not change the running run's context |
| SEAM-APP-49 | a line typed while a script reads goes to the script and is not sent |
| SEAM-APP-50 | an `/ondone` callback runs from the app's loop |
| SEAM-APP-51 | the platform variables are filled |
| SEAM-APP-52 | a stored value comes back (the store is left as it was) |
| SEAM-APP-53 | `/ver` prints the version number that `/version` reports |
| SEAM-APP-54 | new mail reported by the app is announced and counted |

A check that cannot run is skipped and says so; wired seams that are not probed are logged. The kit also checks
that the required seams `input` and `timers` are `connected` once driven, that a load message with no world is in
Home (SEAM-APP-35), and that a timer survives a rename (SEAM-APP-46). The engine keeps no record of which optional
`connected` seams were ever called (SEAM-APP-47).

## 8. Relation to `New(Host)`

`engine.New(Host)` and its optional interfaces are unchanged, and `Open` is built on them: a private host
forwards each interface to the seam that has it. So an application moves over when it likes, and there is
no `engine.Legacy`. The difference in behaviour is only in how things are wired, plus section 5 and 4's
`/seams`.

| `New(Host)` | `Open(Seams)` |
|---|---|
| `Echo`, `Warn`, `AttrEchoer`, `Receiver`, `HookDisplayer`, `RecallDisplayer`, `ScriptLogger`, `PromptHost` | `Display.Output` with context and kind |
| `Send(world,line) bool`, `RawSender` | `Network.Send(Context,line) error`; raw in `Connections` |
| `Engine.SetWorld` | `SetFront`, `Front`; `TypeIn` names the context |
| `Foregrounder` | `Views.Focus` |
| `Worlds`, `WorldLister`, `WorldAdder`, `WorldRemover`, `WorldRenamer` | `Worlds` |
| `SocketHost`, `Connector`, `Disconnecter`, `ControlHost` | `Connections` |
| `Sheller`, `ShellContext` | `Shell`, with the context |
| terminal interfaces | `Terminal` |
| `HistorySupplier`, `HistoryReceiver`, `LogHost`, `ClientHost`, `OpHost` | `History`, `Logs`, `Client`, `Operations` |
| `WithFS`, `WithPolicy` | `Files`, `Permissions`; `WithLibDirs`, `WithClock` stay options |
| no way to report an app-side removal or rename | `WorldRenamed`, `WorldRemoved`, `Connected`, `Disconnected` |

`SeamsOf(app)` fills every seam an application's one type implements.

## 9. Other things an application may set

Ceilings, environment import, automation pause, history restore, limit test, built-in disable and
help, line filters, preview, match styles: `core/30-differences.md`; the calls are in
`engine/appapi.go`.

## Loading the library
Load `gtflib/stdlib.tf` as a start file (Policy.FS), not by typing /load on the admin channel; otherwise it is only user-owned and sourceless host calls can reach its private helpers.

## Blocking and suspending calls

- `Submit`/`Pump` is the path for anything that may `/await` or be paused by the
  debugger: game lines, typed input (`Work.Input`), key bindings (`Work.Key`) and expressions (`Work.Expr`).
  `ProcessLine`, `Type`, `Exec` and `PressKey` run to the end before they return:
  `/await` fails there with `cannot wait here`, and a breakpoint only reports
  `would pause`. After `PumpPaused`, call `Resume` and then `Pump` again.
- `/dokey newline` needs no host help when the Terminal has an input line.
- With `%kecho` or `%secho` on, `Display` gets the echo with kind `TypedLine`
  or `Sent`.
- A `Views` that implements `QuietViews` is told of `/fg -q`.
- `Engine.Running` says where the script calling the host came from.

## Making a debugger pause hold

A pause holds only when all of this is true (tested: a game line, typed input,
a key, a due timer and a `Pause()` request):

1. The work was given to `Submit` and run by `Pump`. `ProcessLine`, `Type`,
   `Exec`, `PressKey`, `RunDue`, `FireHook`, `Connected` and the other direct
   calls finish before they return; there the debugger can only call
   `WouldPause`. A host that wants every trigger and timer to be debuggable
   submits `Work{Line}` and `Work{Due}` (with `NextDue` as its clock) instead.
2. The `Stop` callback is nil or returns `DebugPause`. Its zero value is
   `DebugContinue`, which runs on.
3. After `Pump` returns `PumpPaused` the host shows the stop and returns to its
   own loop. `Pump` then does nothing; `Resume(mode)` followed by `Pump` goes
   on. Lines that arrive while paused are submitted as usual: they are shown at
   once and their triggers run after the pause.

`Pause()` is a request: it lands at the next statement a submitted run reaches,
and does nothing while nothing runs.
