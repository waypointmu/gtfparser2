# gtfparser2

**TinyFugue scripting for your own application.** A Go library that runs TF scripts: macros, triggers, hooks, timers and worlds. Embed it in a terminal client, a desktop or mobile app, a web page or a bot, and your users get the scripting language MUD players already know.

- **Fast where it counts.** A game line checked against 2,000 triggers takes about 3 µs, against about 300 µs in TinyFugue.
- **Safe with other people's scripts.** Jails limit what a downloaded script can see, send and use.
- **More than classic TF.** `/try`, `/await`, maps and lists, a debugger and a profiler, and compiled libraries.
- **Checked against the real thing.** 450 cases compare its behaviour with a running `tf`.

```go
e, err := engine.Open(engine.Seams{Display: app, Network: app})
// define and connect a world, then:

e.TypeIn(engine.System, `/def -t"You wave." = wave back`)
e.ProcessLine(engine.Line{World: "A", Text: "You wave."}) // the game says it
// your app is asked to send: wave back
```

You supply two things, somewhere to show text and somewhere to send it. Everything else has a default.

## Why this exists

It began with **Go TinyFugue**, our clone of TinyFugue written in Go, now released as **wpmu**. Along the way we modernized the scripting language. When we came to publish our own application, including on Apple's App Store, the GPL was hard to reconcile with store distribution, so we wrote a new engine and script library from scratch, from written specifications and the observed behaviour of TinyFugue, and released them under the MIT license.

## Beyond classic TF

- **Security lanes and jails:** your own scripts, packages and downloaded code run with different rights, across TF, Lua and JavaScript.
- **Error handling:** `/try`, `/catch`, `/endtry`.
- **Events and waiting:** react to events, and `/await` a result without freezing the client.
- **Data structures:** lists and maps as real values.
- **Lua and JavaScript:** call them from TF, when your application provides them.
- **Developer tools:** debugger, profiler and compiled libraries.

## Documentation

- [Tutorial: a telnet client with scripting](docs/guides/tutorial-telnet-app.md): the quickest way to see it work.
- [TF scripting guide](docs/guides/tfscripting.md), from beginner to advanced.
- [Using it from Go](docs/guides/using-from-go.md) and the [integration guide](docs/guides/integration.md).
- [Command reference](docs/library/README.md), [specification](docs/specification/README.md) and
  [differences from TinyFugue](docs/differences.md).
- [Examples](examples/README.md), and the [index of all documentation](docs/README.md).

## Layout

| Path | Contents |
|---|---|
| `engine/` | the host interface: worlds, input, lines, timers; `engine/nullhost`, `engine/hosttest` and `engine/refhost` are a template, a test kit and a reference host |
| `lang/` | the language: parsing, compiling and running scripts |
| `perm/` | lanes, protection, jails and capabilities |
| `bundle/` | `.gtfx` library bundles |
| `attr/`, `vfs/`, `width/` | attributed text, file systems, column widths |
| `internal/` | pattern matching and container storage |
| `gtflib/` | the script library; load `stdlib.tf` |
| `cmd/` | `gtfx` (bundle tool), and the programs the tests drive the engine with |
| `conformance/` | compares engines with a real `tf` |
| `examples/` | scripts, a small Go program, a telnet client, and Lua and JavaScript adapters |
| `docs/` | guides, reference and specification |

## Tests

    go test ./...
    go test -tags gtfxall ./...    # every script runs from its compiled form

Tests live beside the code they test. The library's are in `gtflib/tests/`, with recorded
`.case` files that `gtflib/tests/run.sh` runs. The cases for the language and core are in
`conformance/` (see its README). `conformance/` and `examples/interop/` are separate modules.
If a `go.work` above the repository gets in the way, set `GOWORK=off`.

## License

MIT. See `LICENSE`.
