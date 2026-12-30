# Saved state (live restart)

IDs `SEAM-STATE-*`.

`SaveState(w)` and `LoadState(r)` on the engine write and read this engine's own format
(magic `gtfparser2-state`, format 1; SEAM-STATE-10 to -13). Another format is refused with
`ErrStateIncompatible`. A suspended or running script gives `ErrStateBusy`. Saved: global variables
(containers come back as lists, maps or sets), definitions of user rank and below, histories,
processes, jails with what they made (JAIL-16, JAIL-17), and the worlds when the engine keeps them. It holds world passwords. Connections are not
state: the application calls `Connected` again.

- **SEAM-STATE-14** Also saved: open log files the engine writes itself (a host's own logger keeps its
  own), the status rows, the `/lcd` directory and the origins of each saved definition and process.
- **SEAM-STATE-15** Of the policy, what narrows is saved: restriction levels (everyone's and each
  origin's), denied capabilities and commands, protections, locks, reserved library names and the seal.
  Loading adds them to what the start files have set up, after everything else is back. It loosens
  nothing and gives nothing the system lane. Allowances and lane declarations are the start files' to
  make again. An entry comes back with the authority of the least trusted code that had a part in it.
- **SEAM-STATE-16** A state written by another engine cannot be read (`ErrStateIncompatible`). To move a
  running session from one, the application starts the new engine as at any start, keeps its
  connections and calls `Connected` for each (which raises `CONNECT` again). What the old engine held
  only in memory has to be written out by it first, with `/save` and `/saveworld`.
- **SEAM-STATE-17** A saved timer or quote that the start files have already started again (same
  command, interval, world, kind, lane and jail) is not started twice: the one there takes the saved
  time to its next run, runs left and remaining lines. They are paired one for one, so identical ones
  beyond what the start files make are added. One stopped by hand before the restart, but made by a
  start file, is running again.
