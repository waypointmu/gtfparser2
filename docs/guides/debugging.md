# Debugging

## For script writers

| Tool | Shows |
|---|---|
| error messages | file, line and macro of a failure |
| `/try ... /catch e` | the error as a value, with `file` and `line` |
| `/set mecho=on` | each statement as it runs |
| `/trigger -n text` | which triggers a line would run |
| `/list name`, `/listvar pattern` | what is really defined |
| `/ps` | waiting timers |
| `/script list` | loaded scripts, and stop, resume, unload, reload |
| `/profile on`, `/profile report` | where time goes |

```tf
/def broken = /test nofunc()
```

```session
> /broken
% broken: nofunc: no such function
```

A file that does not work as written: check that every command in it starts with `/`, that comments
start in the first column, and that `%;` is not placed straight after an `(condition)`.

## For application writers: the debugger API

The library has a debugger interface in Go: breakpoints, pause, step, frames, variables, evaluation and
traces. **It has no window and no network protocol.** You build what people see, or nothing.

Attach with a `Viewer` (who is looking, which your application decides) and hooks. A script can only be
paused when it runs through `Submit` and `Pump`; through `TypeIn` or `ProcessLine` the engine reports
`WouldPause` and carries on.

```go run
package main

import (
	"fmt"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/lang"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

type app struct{}

func (app) Output(o engine.Output)               { fmt.Println(o.Text) }
func (app) Send(_ engine.Context, l string) error { fmt.Println("send:", l); return nil }

func main() {
	e, err := engine.Open(engine.Seams{Display: app{}, Network: app{}})
	if err != nil {
		panic(err)
	}
	e.TypeIn(engine.System, `/def heal = /let amount=25%; /echo healing %{amount}`)

	d, err := e.AttachDebugger(engine.Viewer{}, engine.DebugHooks{})
	if err != nil {
		panic(err)
	}
	if _, err := d.SetBreakpoint(lang.Breakpoint{Kind: lang.BreakRow, Name: "heal", Row: 1}); err != nil {
		panic(err)
	}

	e.Submit(engine.Work{
		Input:  &engine.Input{Text: "/heal"},
		Source: engine.Source{Channel: perm.Typed, Typed: true},
	})
	for e.Pump(engine.Slice{}) == engine.PumpMore {
	}
	fmt.Println("paused:", d.Paused())
	v, err := d.Eval(0, "amount")
	fmt.Println("amount =", v.Value, err)

	d.Resume(lang.Continue)
	for e.Pump(engine.Slice{}) == engine.PumpMore {
	}
}
```

```text
paused: true
amount = 25 <nil>
healing 25
```

`Row` counts the statements of a macro from 0. Breakpoints can be at a file line, the entry or a statement of a macro, a command, a changed global, an
event or an error. A run cannot be paused at an error, only aborted. While paused, lines from the game
are shown and queued, and their triggers run after you resume.

`e.Interrupt()` stops a runaway script from any goroutine.

The rules are in the [specification](../specification/core/debugging.md).
