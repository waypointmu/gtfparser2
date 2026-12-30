# File and time functions

Built in. File access needs an application that allows it, and the right to use it (see
[`/restrict`](system.md#restrict)). A name starting with `~` is under your home directory.

Commands that use files: [`/load` and `/save`](files.md), [`/log`](output.md#log).

## Streams

A **handle** is a number from `tfopen()`, or `i` (input), `o` (output), `e` (error), `a` (alert).

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="tfopen"></a>`tfopen([[name,]mode])` | open: `r` read, `w` write, `a` append, `p` read a shell command, `q` a queue in memory; -1 on failure |  |  |
| <a id="tfclose"></a>`tfclose(h)` | close |  |  |
| <a id="tfwrite"></a>`tfwrite([h,]text)` | write a line |  |  |
| <a id="tfread"></a>`tfread([h,]var)` | read a line into `var`; its length, -1 at the end |  |  |
| <a id="tfreadable"></a>`tfreadable(h)` | 1 if a read would not wait |  |  |
| <a id="tfflush"></a>`tfflush(h[,flag])` | write what is buffered |  |  |

```tf
/def demo = \
    /test h := tfopen("notes.txt", "w")%; \
    /test tfwrite(h, "first")%; \
    /test tfwrite(h, "second")%; \
    /test tfclose(h)%; \
    /test h := tfopen("notes.txt", "r")%; \
    /while (tfread(h, line) >= 0) \
        /echo read: %{line}%; \
    /done%; \
    /test tfclose(h)
```

```session
> /demo
read: first
read: second
```

A queue (`tfopen("q")`) lives in memory:

```tf
/def demo = /test q := tfopen("q")%; /test tfwrite(q, "x")%; /echo $[tfreadable(q)] $[tfread(q, v)] %{v}%; /test tfclose(q)
```

```session
> /demo
1 1 x
```

See [`/liststreams`](worlds.md#liststreams).

## Whole files

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="fwrite"></a>`fwrite(file,text)` | append one line, opening and closing the file; 1 or 0 | `fwrite("x.txt","hello")` | `1` |
| <a id="file_write"></a>`file_write(path,list[,how])` | write a list as lines; `replace` (default) or `append`; 1 or 0 | `file_write("y.txt",list_new("a","b"))` | `1` |
| <a id="file_lines"></a>`file_lines(path[,max])` | the lines of a file, as a list | `file_lines("y.txt")` | `["a","b"]` |
| <a id="file_mkdir"></a>`file_mkdir(path)` | make a directory |  |  |
| <a id="file_private"></a>`file_private(path)` | make a file or directory readable by you only |  |  |
| <a id="dir_list"></a>`dir_list(path)` | names in a directory; directories end in `/` |  |  |
| <a id="filename"></a>`filename(path)` | expand `~` |  |  |

## Time

A time is a number of seconds since 1970; the difference of two times is a duration.

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="time"></a>`time()` | now | `time() > 0` | `1` |
| <a id="ftime"></a>`ftime([format[,t]])` | format a time with `strftime` codes (`%Y %m %d %H %M %S`); `%@` seconds and microseconds | `ftime("%Y-%m-%d",mktime(2025,2,30))` | `2025-03-02` |
| <a id="mktime"></a>`mktime(year[,month,day,hour,min,sec,usec])` | a time from local date parts; overflow rolls on | `ftime("%H:%M",mktime(2025,1,1,13,5))` | `13:05` |
| <a id="cputime"></a>`cputime()` | processor time used | `cputime() >= 0` | `1` |

Guide: [time and chance](../../guides/tfscripting.md#time-and-chance).

## System

| Function | Meaning | Example | Result |
|---|---|---|---|
| <a id="systype"></a>`systype()` | kind of system | `systype()` | `unix` |
| <a id="getpid"></a>`getpid()` | process number | `getpid() > 0` | `1` |
| <a id="gethostname"></a>`gethostname()` | machine name, or empty |  |  |
| <a id="nlog"></a>`nlog()` | number of open logs | `nlog()` | `0` |
| <a id="nmail"></a>`nmail()` | mailboxes with new mail, as the application reports |  |  |
| <a id="features"></a>`features(name)` | 1 if the engine has a feature; see [`/features`](system.md#features) | `features("float")` | `1` |
