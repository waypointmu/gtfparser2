# Watching for players (`watch.tf`)

**Loaded on first use.** Asks `WHO` every minute and tells you when a name shows up. The
application must be able to capture replies.

## /watch

```text
/watch [name]
```

Watches for `name`; without one, lists whom you watch. The name must appear as a whole word at the
start of a `WHO` line. When found you get `# name has connected.` and the watch ends.

```session
> /watch Bob
> /watch Bob
% You are already watching for that person!
> /watch
% You are watching for: bob|
```

## /unwatch

```text
/unwatch name | -a
```

```session
> /watch Bob
> /unwatch Bob
> /unwatch Bob
% You already weren't watching for that person!
```
