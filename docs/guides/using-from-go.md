# Using the library from a Go app

```sh
go get github.com/waypointmu/gtfparser2/v2
```

You give the engine two things: somewhere to show text and somewhere to send it. This is the whole
program ([examples/goapp](../../examples/goapp/main.go)):

```go run
package main

import (
	"fmt"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type app struct{}

func (app) Output(o engine.Output) {
	if !o.Gag && o.Kind != engine.Trace {
		fmt.Println("screen:", o.Text)
	}
}

func (app) Send(_ engine.Context, line string) error {
	fmt.Println("send:  ", line)
	return nil
}

func main() {
	e, err := engine.Open(engine.Seams{Display: app{}, Network: app{}})
	if err != nil {
		panic(err)
	}
	e.DefineWorld(engine.WorldDef{Name: "game"})
	e.SetFront("game")
	e.Connected("game")

	e.TypeIn(engine.System, `/def -t"* waves." back = wave %1`)   // a command
	e.ProcessLine(engine.Line{World: "game", Text: "Ann waves."}) // from your game
	e.TypeIn(engine.World("game"), "look")                        // typed by the player
}
```

```text
screen: % Connected to game.
send:   wave Ann
screen: Ann waves.
send:   look
```

The four calls you will use:

| Call | When |
|---|---|
| `TypeIn(context, line)` | the player typed a line |
| `ProcessLine(line)` | a line came from the game |
| `NextDue()` and `RunDue()` | timers: wait until `NextDue`, then `RunDue` |
| `Connected(world)`, `Disconnected(world, reason)` | the connection changed |

One goroutine owns the engine. Make every call from it (only `Interrupt` may be called from another),
and do not block in `Output` or `Send`.

Next: the [telnet client tutorial](tutorial-telnet-app.md), then the [integration guide](integration.md).
