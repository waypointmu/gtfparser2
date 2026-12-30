# Tutorial: a telnet client with scripting

This builds a very small program that connects to a text game, shows what it says, sends what you
type, and understands TF scripts. You need Go 1.24 or newer. No telnet or scripting knowledge is assumed.

The finished program is in [examples/telnet](../../examples/telnet/): `main.go` (the client),
`telnet.go` (cleaning up the server's bytes) and `main_test.go` (a test against a pretend server).

## Step 1: a place for text to go

The engine does not own your screen or your network. You give it two methods:

```text
type app struct {
	conn io.Writer // the game
	out  io.Writer // your screen
}

func (a app) Output(o engine.Output) {
	if !o.Gag && o.Kind != engine.Trace {
		fmt.Fprintln(a.out, o.Text)
	}
}

func (a app) Send(_ engine.Context, line string) error {
	_, err := io.WriteString(a.conn, line+"\r\n")
	return err
}
```

`Gag` marks lines a script has hidden.

## Step 2: start the engine

A "world" is the engine's name for one connection.

```text
e, err := engine.Open(engine.Seams{Display: a, Network: a})
e.DefineWorld(engine.WorldDef{Name: "game"})
e.SetFront("game") // the one on screen
e.Connected("game")
```

## Step 3: clean up what the server sends

A telnet server mixes text with negotiation bytes, each starting with byte 255 ("IAC"). `telnet.go`
removes them and answers "no" to every option the server asks for, which every server accepts. A
sequence can be cut in half between two network reads, so the filter remembers where it was.

The server's bytes then become lines. Control characters are dropped, so that a server cannot send
escape sequences to your terminal. A prompt such as `Name:` has no newline, so text that has waited
200 milliseconds is treated as a line.

## Step 4: one goroutine calls the engine

The engine must not be used by two goroutines at once. So one goroutine reads the network, another
reads the keyboard, and both only pass what they read over a channel. A single loop receives from them,
and from a timer, and makes every engine call:

```text
for {
	var timer <-chan time.Time
	if at, ok := e.NextDue(); ok {
		timer = time.After(time.Until(at))
	}
	select {
	case data := <-server:  // give each line to the engine
	case text := <-typed:   // give it the typed line
	case <-timer:           // run timers that are due
	}
}
```

The loop hands work to the engine with `Submit` and `Pump`, so that a script can pause with `/await`.

## Step 5: run it

```sh
go run ./examples/telnet example.org 4000
```

Use the host and port of a game you have an account on. Press Ctrl-D to leave. This client speaks plain
telnet: what you type, passwords included, is not encrypted and is shown as you type it.

## A sample session

Lines you type are marked `>`; everything else is what appears. The marks are not part of the program's output.

```text
Welcome to the game.
Name:
> mira
You are in a square.
> /def -t"* waves." back = wave %1
Ann waves.
(the client sends: wave Ann)
> /repeat -60 i look
(every 60 seconds the client sends: look)
> /list
> /ps
> /kill 1
```

- `/def` made a trigger: whenever a line matches `* waves.`, wave back.
- `/repeat` made a timer. `/ps` lists timers and `/kill` stops one.
- `/list` shows your definitions.

## Step 6: test without a game

```sh
go test ./examples/telnet
```

The test opens a local server that sends lines and negotiation bytes and checks what comes back.

## Where to go next

- Keep your scripts in a file: type `/load my.tf`.
- Add the standard library (aliases, speed walking and more): see the [integration guide](integration.md#the-standard-library).
- Learn the language: the [TF scripting guide](tfscripting.md).
