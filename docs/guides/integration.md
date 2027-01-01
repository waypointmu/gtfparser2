# Integration guide

How to put the engine into a product. Start with [using it from Go](using-from-go.md), which is the
minimum, or build the [telnet client](tutorial-telnet-app.md). The exact interface is the
[host contract](../specification/host-contract.md).

## Seams

A seam is a place where the engine asks your application for something. `engine.Open(engine.Seams{...})`
takes them all. Only `Display` and `Network` are required; a missing one has a default, or the feature
that needs it says it is not supported.

| Seam | Give it to get |
|---|---|
| `Display` | text on your screen (required) |
| `Network` | lines to the game (required) |
| `Views`, `Connections`, `Worlds` | several windows, connecting from script, your own world list |
| `Files`, `Locations` | a sandboxed or virtual file system; where libraries and start files are |
| `Permissions` | your security policy |
| `Shell`, `Operations`, `Translator` | `/sh`; `/await` of HTTP, captures and calls; translation |
| `Terminal` | paging, keys, the input line, bell, status bar |
| `History`, `Logs`, `Storage`, `Mail` | history, `/log`, `store_set()`, mail counts |
| `Client`, `Identity`, `Platform` | `/quit` and `/help`; your name in `/version`; what device this is |
| `Debugger` | [debugging](debugging.md) |

`e.Wiring()` reports what is and is not connected.

## Threads and time

One goroutine owns the engine; only `Interrupt` may be called from another. Seam methods are called on
that goroutine and must not block. For timers, wait until `NextDue()` and call `RunDue()`.

To allow `/await` and pausing in a debugger, give work to `Submit` and then call `Pump` until it
returns something other than `engine.PumpMore`, instead of calling `TypeIn` and `ProcessLine`.

## The standard library

`gtflib/` is a folder of TF files: aliases, triggers shorthands, timers, keys and more. Ship it with
your application, say where it is, and load it once at start.

```go run
package main

import (
	"fmt"
	"os"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type app struct{}

func (app) Output(o engine.Output)               { fmt.Println(o.Text) }
func (app) Send(_ engine.Context, l string) error { fmt.Println("send:", l); return nil }

func main() {
	e, err := engine.Open(
		engine.Seams{
			Display:   app{},
			Network:   app{},
			Locations: &engine.Locations{LibDirs: []string{os.Getenv("GTFLIB")}},
		},
		engine.WithPlatform(engine.Platform{Kind: "desktop", NoKeyboard: true}),
	)
	if err != nil {
		panic(err)
	}
	if err := e.LoadStartFiles("stdlib.tf"); err != nil {
		panic(err)
	}
	e.DefineWorld(engine.WorldDef{Name: "game"})
	e.SetFront("game")
	e.TypeIn(engine.System, `/def t = /echo $(/reverse one two three)`)
	e.TypeIn(engine.System, `/t`)
}
```

```text
three two one
```

Here `GTFLIB` is an environment variable chosen by this program; use any way you like to find the folder.
`engine.TerminalLocations()` gives the usual folders for a terminal program.

## Telling the engine about the device

`engine.WithPlatform` (or the `Platform` seam) sets `%gtf_platform` (`terminal`, `desktop`, `web`,
`mobile`) and whether there is a keyboard, clipboard or screen reader. The library uses this to decide
which keys to bind and which commands to offer. Declare `NoKeyboard: true` if you cannot deliver key
presses. A keyboard seam (`Keycode`) is optional: without it the library asks for no key codes and binds
only the sequences of its own table, which `PressKey` runs.

## Packages

A folder of scripts can be shipped as one `.gtfx` file:

```sh
go run github.com/waypointmu/gtfparser2/v2/cmd/gtfx pack -name mylib -version 1.0 -entry main.tf -o mylib.gtfx mylib/
```

`gtfx list mylib.gtfx` shows what is inside. A script or person runs `/load mylib.gtfx`: the entry file
runs, and later `/load` and `/require` find files inside the package (files on disk win; `name:path` asks
for one package). From Go, use `bundle.Parse`, then `MountBundle` and `LoadFile`.

`gtfx compile` stores compiled bodies. They are used only if your application vouches for the file with
`MountVouchedBundle`; otherwise the text is compiled as usual. Do not expect a speed gain.

## Security lanes and jails

Every piece of script runs in a lane: `system` (100), `admin` (80), `user` (20) or `untrusted` (0). The
lane comes from where the code came in, which your application states with `engine.Source`. Text from a
game is never code.

- A protected definition (`/protect`, `/load -lib`) cannot be replaced or read by lower lanes.
- A jail (`/load -jail -world w -grant send,lines,define,hook file.tf`) confines a script to one world
  and the rights listed.
- `Permissions` is where your policy goes; `/restrict` lets a person give up rights.

Know the limits: a trigger written by a higher lane still fires on text the game chooses; a command you
export runs with your authority and must check its arguments; the `process` right means full trust.
See [security lanes](../specification/core/security-lanes.md).

## Lua and JavaScript

The engine runs TF. To let scripts use another language, register a runtime (`RegisterRuntime`);
[examples/interop](../../examples/interop) does this for Lua and JavaScript.

## Testing your host

`engine/hosttest` checks that your wiring behaves: give `hosttest.Run` your engine and functions to
connect, read what was received and step. `engine/nullhost` and `engine/refhost` are ready hosts to
read or test against.
