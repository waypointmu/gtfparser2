# Saved state (live restart)

IDs `SEAM-STATE-*`.

`SaveState(w)` and `LoadState(r)` on the engine write and read this engine's own format
(magic `gtfparser2-state`, format 1; SEAM-STATE-10 to -13). Another format is refused with
`ErrStateIncompatible`. A suspended or running script gives `ErrStateBusy`. Saved: global variables
(containers come back as lists, maps or sets), definitions of user rank and below, histories,
processes, and the worlds when the engine keeps them. It holds world passwords. Connections are not
state: the application calls `Connected` again.
