// Gtfx packs or compiles a script library into a .gtfx bundle and lists one.
//
//	gtfx pack [-name n] [-version v] [-entry file] [-add file] -o out.gtfx dir
//	gtfx compile [the same flags] [-strip] -o out.gtfx dir
//	gtfx list file.gtfx
//
// pack takes the *.tf files under dir, leaving out those starting with ".";
// -add takes another file of dir. The same folder gives the same bytes.
// compile holds code in place of the scripts and writes the symbol file
// beside the bundle, as out.gtfx.map; -strip leaves macro body text out, and
// only an application that vouches for such a bundle can load it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

const usage = "usage: gtfx pack [-name n] [-version v] [-entry file] [-add file] -o out.gtfx dir\n       gtfx compile [the same] [-strip] -o out.gtfx dir\n       gtfx list file.gtfx"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "gtfx:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "pack", "compile":
		return pack(args[0] == "compile", args[1:], out)
	case "list":
		if len(args) == 2 {
			return list(args[1], out)
		}
	}
	return errors.New(usage)
}

func pack(compile bool, args []string, out io.Writer) error {
	f := flag.NewFlagSet("pack", flag.ContinueOnError)
	strip := f.Bool("strip", false, "compile: leave macro body text out")
	name := f.String("name", "", "library name (default: the folder's)")
	version := f.String("version", "", "library version")
	entry := f.String("entry", "stdlib.tf", "file that /load runs")
	output := f.String("o", "", "bundle to write")
	var extra []string
	f.Func("add", "another file to include (may repeat)", func(s string) error {
		extra = append(extra, s)
		return nil
	})
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 || *output == "" || *strip && !compile {
		return errors.New(usage)
	}
	dir, err := filepath.Abs(f.Arg(0))
	if err != nil {
		return err
	}
	if *name == "" {
		*name = filepath.Base(dir)
	}
	files, err := bundle.Collect(os.DirFS(dir), extra...)
	if err != nil {
		return err
	}
	man := bundle.Manifest{Name: *name, Version: *version, Entry: *entry}
	var data, symbols []byte
	var stats lang.CompileStats
	if compile {
		data, symbols, stats, err = lang.Compile(man, files, lang.CompileOptions{Strip: *strip})
	} else {
		data, err = bundle.Build(man, files)
	}
	if err != nil {
		return err
	}
	if err := os.WriteFile(*output, data, 0o644); err != nil {
		return err
	}
	raw := 0
	for _, d := range files {
		raw += len(d)
	}
	fmt.Fprintf(out, "%s: %d files, %d bytes of source in %d\n", *output, len(files), raw, len(data))
	if compile {
		if err := os.WriteFile(*output+".map", symbols, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s.map: %d bytes\n%d macro bodies compiled (%d without text), %d left as text\n",
			*output, len(symbols), stats.Bodies, stats.Stripped, stats.AsText)
	}
	return nil
}

func list(path string, out io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	b, err := bundle.Open(f, st.Size())
	if err != nil {
		return err
	}
	m := b.Manifest()
	fmt.Fprintf(out, "%s, version %q, entry %s", m.Name, m.Version, m.Entry)
	if isa := b.InstructionSet(); isa != 0 {
		fmt.Fprintf(out, ", compiled for instruction set %d", isa)
	}
	if len(m.Requires) > 0 {
		fmt.Fprintf(out, ", needs %s", strings.Join(m.Requires, " "))
	}
	fmt.Fprintln(out)
	var bad error
	for _, fi := range b.Files() {
		// Listing also checks every file.
		note := ""
		if _, err := b.Section(fi.Path); err != nil {
			note, bad = "  DAMAGED", errors.Join(bad, err)
		}
		fmt.Fprintf(out, "%8d %8d  %s%s\n", fi.Size, fi.Stored, fi.Path, note)
	}
	return bad
}
