# Client additions (registered by hosts, not part of the core)

IDs `CLI-*`. Their behaviour belongs to the client; the core only has to let them exist.

| ID | Rule | Example -> expected |
|---|---|---|
| CLI-01 | A host can register commands and functions under any name not used by the language; registering replaces a built-in; the previous implementation stays callable by the wrapper. | host wraps `/connect` and calls the original |
| CLI-04 | "Typed only" client commands run only for the line the player submitted, once; the core provides the typed flag (LANE-12). | a trigger calling one -> refused |
| CLI-05 | Every host registration declares the capability it needs (`capabilities.md`). One that declares none is refused to jailed and untrusted code. | undeclared host command from a jail -> permission denied |
