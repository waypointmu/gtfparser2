# Examples

| Folder | What it is | Run it |
|---|---|---|
| [scripts/](scripts/) | small TF scripts: [greet](scripts/greet.tf), [combat](scripts/combat.tf), [inventory](scripts/inventory.tf) | `/load` them |
| [goapp/](goapp/main.go) | the smallest Go program with scripting ([guide](../docs/guides/using-from-go.md)) | `go run ./examples/goapp` |
| [telnet/](telnet/) | a very small telnet client ([tutorial](../docs/guides/tutorial-telnet-app.md)) | `go run ./examples/telnet host port` |
| [interop/](interop/) | calling Lua and JavaScript (a module of its own) | `cd examples/interop && go test` |
