# Moving files through the game's editor (`filexfer.tf`)

**Loaded on first use.** Copies a text file to or from an object or file on the server, using the
server's line editor.

<a id="putfile"></a><a id="putfile_MUCK"></a><a id="putfile_UNIX"></a><a id="putfile_LP"></a>

## /putfile, /putfile_MUCK, /putfile_UNIX, /putfile_LP

```text
/putfile file object
/putfile_MUCK file object   /putfile_UNIX file object   /putfile_LP file object
```

Sends `file` into the editor. The plain form chooses by the world's type; the others force the
editor style.

<a id="getfile"></a><a id="getfile_MUCK"></a><a id="getfile_UNIX"></a><a id="getfile_LP"></a>

## /getfile, /getfile_MUCK, /getfile_UNIX, /getfile_LP

```text
/getfile file object
/getfile_MUCK file object   /getfile_UNIX file object   /getfile_LP file object
```

Reads the listing from the server and writes it to `file`.

Test with a file you can afford to lose: the result depends on the server's editor.
