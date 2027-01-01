// Command goapp is the smallest program with TF scripting in it.
//
//	go run ./examples/goapp
//
// See docs/guides/using-from-go.md.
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
